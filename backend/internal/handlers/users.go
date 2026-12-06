package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/models"
	"syncwave/backend/internal/store"
)

func formatUserPayload(u *models.User, online bool) map[string]any {
	status := u.Status
	if online && status == "offline" {
		status = "online"
	}
	return map[string]any{
		"_id":        u.ID,
		"username":   u.Username,
		"email":      u.Email,
		"profilePic": u.ProfilePic,
		"bio":        u.Bio,
		"phoneNo":    u.PhoneNo,
		"status":     status,
		"lastSeen":   u.LastSeen,
		"createdAt":  u.CreatedAt,
		"updatedAt":  u.UpdatedAt,
	}
}

func (s *Server) handleGetCurrentUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	cacheKey := "user:" + userID
	if cached, ok := s.cache.Get(cacheKey); ok {
		if entry, ok2 := cached.(*middleware.CachedJSON); ok2 {
			w.Header().Set("X-Cache", "HIT")
			middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
			return
		}
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "User not found")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to load user profile")
		return
	}

	resp := map[string]any{
		"success": true,
		"user":    formatUserPayload(user, s.hub.IsUserOnline(userID)),
	}
	entry, err := middleware.EncodeCachedJSON(resp)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to encode profile")
		return
	}
	s.cache.Set(cacheKey, entry)
	w.Header().Set("X-Cache", "MISS")
	middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
}

func (s *Server) handleGetBlockedUsers(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	blocked, err := s.store.GetBlockedUsers(r.Context(), userID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch blocked users")
		return
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, blocked)
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		Username   *string `json:"username"`
		Bio        *string `json:"bio"`
		ProfilePic *string `json:"profilePic"`
		PhoneNo    *string `json:"phoneNo"`
		Status     *string `json:"status"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	if body.Username != nil {
		trimmed := strings.TrimSpace(*body.Username)
		if len(trimmed) < 3 || len(trimmed) > 30 {
			middleware.WriteError(w, http.StatusBadRequest, "Username must be between 3 and 30 characters")
			return
		}
	}
	if body.Bio != nil && len(*body.Bio) > 200 {
		trimmed := (*body.Bio)[:200]
		body.Bio = &trimmed
	}
	if body.PhoneNo != nil && strings.TrimSpace(*body.PhoneNo) != "" && !phoneRegex.MatchString(strings.TrimSpace(*body.PhoneNo)) {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid phone number")
		return
	}

	if body.ProfilePic != nil && strings.TrimSpace(*body.ProfilePic) != "" {
		savedURL, err := s.media.ProcessImage(*body.ProfilePic)
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		body.ProfilePic = &savedURL
	}

	updated, err := s.store.UpdateUserProfile(ctx, userID, body.Username, body.Bio, body.ProfilePic, body.PhoneNo, body.Status)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			middleware.WriteError(w, http.StatusBadRequest, "Username already taken")
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "User not found")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to update profile")
		return
	}

	s.invalidateUserCache(userID)
	s.cache.DeletePrefix("convs:")
	s.cache.DeletePrefix("friends:")
	s.cache.DeletePrefix("groups:")

	if body.Status != nil {
		if friendIDs, err := s.store.GetFriendIDs(ctx, userID); err == nil {
			s.hub.EmitToUsers(friendIDs, "presenceUpdate", map[string]any{
				"userId":   userID,
				"status":   updated.Status,
				"lastSeen": time.Now().UTC(),
			})
		}
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"user":    formatUserPayload(updated, false),
	})
}

func (s *Server) handleBlockUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID := middleware.UserIDFromContext(ctx)
	targetID := r.PathValue("userId")

	if targetID == "" || targetID == currentUserID {
		middleware.WriteError(w, http.StatusBadRequest, "Cannot block yourself")
		return
	}

	if err := s.store.BlockUser(ctx, currentUserID, targetID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "User not found")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to block user")
		return
	}

	s.invalidateUserCache(currentUserID)
	s.invalidateUserCache(targetID)

	s.hub.EmitToUsers([]string{currentUserID, targetID}, "friendsUpdated", map[string]any{
		"action": "blocked",
		"userId": targetID,
	})

	user, _ := s.store.GetUserByID(ctx, currentUserID)
	var userPayload any
	if user != nil {
		userPayload = formatUserPayload(user, s.hub.IsUserOnline(currentUserID))
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "User blocked and removed from friends successfully",
		"user":    userPayload,
	})
}

func (s *Server) handleUnblockUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID := middleware.UserIDFromContext(ctx)
	targetID := r.PathValue("userId")
	if targetID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "User ID is required")
		return
	}

	if err := s.store.UnblockUser(ctx, currentUserID, targetID); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to unblock user")
		return
	}
	s.invalidateUserCache(currentUserID)
	s.invalidateUserCache(targetID)

	user, _ := s.store.GetUserByID(ctx, currentUserID)
	var userPayload any
	if user != nil {
		userPayload = formatUserPayload(user, s.hub.IsUserOnline(currentUserID))
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "User unblocked successfully",
		"user":    userPayload,
	})
}

func (s *Server) handleSearchUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID := middleware.UserIDFromContext(ctx)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Search query is required")
		return
	}

	users, err := s.store.SearchUsers(ctx, currentUserID, q, 15)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to search users")
		return
	}
	for i := range users {
		if s.hub.IsUserOnline(users[i].ID) {
			users[i].Status = "online"
		}
	}
	middleware.WriteJSON(w, http.StatusOK, users)
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	if err := s.store.UpdateUserStatus(ctx, userID, "online"); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to update status")
		return
	}
	s.cache.Delete("user:" + userID)
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Status updated",
	})
}
