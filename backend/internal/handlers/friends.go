package handlers

import (
	"errors"
	"net/http"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/store"
)

func (s *Server) handleSendFriendRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	senderID := middleware.UserIDFromContext(ctx)

	var body struct {
		ReceiverID string `json:"receiverId"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.ReceiverID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Valid receiverId is required")
		return
	}
	if senderID == body.ReceiverID {
		middleware.WriteError(w, http.StatusBadRequest, "Cannot send friend request to yourself")
		return
	}

	aBlockedB, bBlockedA, err := s.store.IsBlockedEitherWay(ctx, senderID, body.ReceiverID)
	if err == nil {
		if aBlockedB {
			middleware.WriteError(w, http.StatusForbidden, "You have blocked this user. Unblock them to send a friend request.")
			return
		}
		if bBlockedA {
			middleware.WriteError(w, http.StatusForbidden, "This user is not accepting friend requests.")
			return
		}
	}

	req, err := s.store.SendFriendRequest(ctx, senderID, body.ReceiverID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "User not found")
		case errors.Is(err, store.ErrConflict):
			middleware.WriteError(w, http.StatusBadRequest, "You are already friends or a friend request already exists.")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "This user is not accepting friend requests.")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to send friend request")
		}
		return
	}

	s.hub.EmitToUser(body.ReceiverID, "friendRequestReceived", req)
	s.hub.EmitToUser(body.ReceiverID, "notification", map[string]any{
		"type":   "friend_request_received",
		"title":  "New Friend Request",
		"body":   req.Sender.Username + " sent you a friend request.",
		"sender": req.Sender,
	})

	middleware.WriteJSON(w, http.StatusCreated, req)
}

func (s *Server) handleAcceptFriendRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	receiverID := middleware.UserIDFromContext(ctx)
	requestID := r.PathValue("requestId")

	senderID, err := s.store.AcceptFriendRequest(ctx, requestID, receiverID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Friend request not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to accept this request")
		case errors.Is(err, store.ErrInvalidInput):
			middleware.WriteError(w, http.StatusBadRequest, "This friend request is no longer pending")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "An error occurred while accepting the request")
		}
		return
	}

	s.invalidateUserCache(senderID)
	s.invalidateUserCache(receiverID)

	receiver, _ := s.store.GetUserByID(ctx, receiverID)
	if receiver != nil {
		s.hub.EmitToUser(senderID, "notification", map[string]any{
			"type":  "friend_request_accepted",
			"title": "Friend Request Accepted",
			"body":  receiver.Username + " accepted your friend request.",
			"sender": map[string]any{
				"_id":        receiver.ID,
				"username":   receiver.Username,
				"profilePic": receiver.ProfilePic,
			},
		})
	}
	s.hub.EmitToUsers([]string{senderID, receiverID}, "friendsUpdated", map[string]any{
		"action":    "accepted",
		"requestId": requestID,
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Friend request accepted successfully.",
	})
}

func (s *Server) handleDeclineFriendRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	receiverID := middleware.UserIDFromContext(ctx)
	requestID := r.PathValue("requestId")

	if err := s.store.DeclineFriendRequest(ctx, requestID, receiverID); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Friend request not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to decline this request")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Friend request is not pending")
		}
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Friend request declined"})
}

func (s *Server) handleCancelFriendRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	senderID := middleware.UserIDFromContext(ctx)
	requestID := r.PathValue("requestId")

	if err := s.store.CancelFriendRequest(ctx, requestID, senderID); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Friend request not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to cancel this request")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Friend request is not pending")
		}
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Friend request cancelled"})
}

func (s *Server) handleRemoveFriend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	friendID := r.PathValue("friendId")
	if friendID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid friend ID")
		return
	}

	if err := s.store.RemoveFriend(ctx, userID, friendID); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to remove friend")
		return
	}
	s.invalidateUserCache(userID)
	s.invalidateUserCache(friendID)
	s.hub.EmitToUsers([]string{userID, friendID}, "friendsUpdated", map[string]any{
		"action":   "removed",
		"friendId": friendID,
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Friend removed successfully"})
}

func (s *Server) handleGetFriends(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	cacheKey := "friends:" + userID
	if cached, ok := s.cache.Get(cacheKey); ok {
		if entry, ok2 := cached.(*middleware.CachedJSON); ok2 {
			w.Header().Set("X-Cache", "HIT")
			middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
			return
		}
	}

	friends, err := s.store.GetFriends(ctx, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch friends")
		return
	}
	for i := range friends {
		if s.hub.IsUserOnline(friends[i].ID) {
			friends[i].Status = "online"
		}
	}
	entry, err := middleware.EncodeCachedJSON(friends)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to encode friends")
		return
	}
	s.cache.Set(cacheKey, entry)
	w.Header().Set("X-Cache", "MISS")
	middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
}

func (s *Server) handleGetIncomingRequests(w http.ResponseWriter, r *http.Request) {
	reqs, err := s.store.GetIncomingFriendRequests(r.Context(), middleware.UserIDFromContext(r.Context()))
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch incoming requests")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, reqs)
}

func (s *Server) handleGetOutgoingRequests(w http.ResponseWriter, r *http.Request) {
	reqs, err := s.store.GetOutgoingFriendRequests(r.Context(), middleware.UserIDFromContext(r.Context()))
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch outgoing requests")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, reqs)
}
