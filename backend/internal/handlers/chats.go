package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/store"
)

func parsePagination(r *http.Request, defaultLimit int) (page, limit int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = defaultLimit
	}
	return page, limit
}

func (s *Server) handleInitializeChat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID := middleware.UserIDFromContext(ctx)

	var body struct {
		ParticipantID string `json:"participantId"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.ParticipantID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Participant ID is required")
		return
	}
	if currentUserID == body.ParticipantID {
		middleware.WriteError(w, http.StatusBadRequest, "Cannot create chat with yourself")
		return
	}

	aBlockedB, bBlockedA, err := s.store.IsBlockedEitherWay(ctx, currentUserID, body.ParticipantID)
	if err == nil {
		if aBlockedB {
			middleware.WriteError(w, http.StatusForbidden, "Cannot start chat. You have blocked this user.")
			return
		}
		if bBlockedA {
			middleware.WriteError(w, http.StatusForbidden, "You are blocked by this user")
			return
		}
	}

	friends, err := s.store.AreFriends(ctx, currentUserID, body.ParticipantID)
	if err != nil || !friends {
		middleware.WriteError(w, http.StatusForbidden, "You must be friends with this user to initialize a chat.")
		return
	}

	chat, created, err := s.store.GetOrCreateChat(ctx, currentUserID, body.ParticipantID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "User not found")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to initialize chat")
		return
	}

	s.cache.DeletePrefix("convs:" + currentUserID + ":")
	s.cache.DeletePrefix("convs:" + body.ParticipantID + ":")

	if created {
		s.hub.EmitToUsers([]string{currentUserID, body.ParticipantID}, "chatInitialized", chat)
		middleware.WriteJSON(w, http.StatusCreated, map[string]any{
			"message": "Chat initialized successfully",
			"chat":    chat,
		})
		return
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Chat already exists",
		"chat":    chat,
	})
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	senderID := middleware.UserIDFromContext(ctx)

	var body struct {
		ReceiverID  string   `json:"receiverId"`
		Content     string   `json:"content"`
		Attachments []string `json:"attachments"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	content := strings.TrimSpace(body.Content)
	if content == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Message content is required")
		return
	}
	if len(content) > 2000 {
		middleware.WriteError(w, http.StatusBadRequest, "Message cannot exceed 2000 characters")
		return
	}
	if body.ReceiverID == "" || body.ReceiverID == senderID {
		middleware.WriteError(w, http.StatusBadRequest, "Valid receiverId is required")
		return
	}

	if _, err := s.store.GetUserByID(ctx, body.ReceiverID); err != nil {
		middleware.WriteError(w, http.StatusNotFound, "User not found")
		return
	}

	aBlockedB, bBlockedA, err := s.store.IsBlockedEitherWay(ctx, senderID, body.ReceiverID)
	if err == nil {
		if aBlockedB {
			middleware.WriteError(w, http.StatusForbidden, "Cannot send message. You have blocked this user.")
			return
		}
		if bBlockedA {
			middleware.WriteError(w, http.StatusForbidden, "This user is not accepting messages.")
			return
		}
	}

	friends, err := s.store.AreFriends(ctx, senderID, body.ReceiverID)
	if err != nil || !friends {
		middleware.WriteError(w, http.StatusForbidden, "You must be friends with this user to send them a message.")
		return
	}

	msg, chat, err := s.store.SendMessage(ctx, senderID, body.ReceiverID, content, body.Attachments)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to send message")
		return
	}

	s.cache.DeletePrefix("convs:" + senderID + ":")
	s.cache.DeletePrefix("convs:" + body.ReceiverID + ":")

	// Broadcast to both participants (handles multi-tab sync for sender AND live delivery for receiver).
	s.hub.EmitToUsers([]string{senderID, body.ReceiverID}, "newMessage", msg)

	// Send foreground notification ONLY if receiver hasn't muted this chat.
	muted, _ := s.store.IsChatMutedForUser(ctx, chat.ID, body.ReceiverID)
	if !muted && msg.SenderID != nil {
		preview := content
		if len(preview) > 100 {
			preview = preview[:100] + "..."
		}
		s.hub.EmitToUser(body.ReceiverID, "notification", map[string]any{
			"type":      "private",
			"title":     msg.SenderID.Username,
			"body":      preview,
			"sender":    msg.SenderID,
			"chatId":    chat.ID,
			"messageId": msg.ID,
		})
	}

	middleware.WriteJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleGetAllConversations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	page, limit := parsePagination(r, 20)

	cacheKey := fmt.Sprintf("convs:%s:%d:%d", userID, page, limit)
	if cached, ok := s.cache.Get(cacheKey); ok {
		if entry, ok2 := cached.(*middleware.CachedJSON); ok2 {
			w.Header().Set("X-Cache", "HIT")
			middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
			return
		}
	}

	convs, hasMore, err := s.store.GetAllConversations(ctx, userID, page, limit)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch conversations")
		return
	}
	for i := range convs {
		if s.hub.IsUserOnline(convs[i].User.ID) {
			convs[i].User.Status = "online"
		}
	}

	resp := map[string]any{
		"conversations": convs,
		"pagination": map[string]any{
			"page":    page,
			"limit":   limit,
			"hasMore": hasMore,
		},
	}
	entry, err := middleware.EncodeCachedJSON(resp)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to encode conversations")
		return
	}
	s.cache.Set(cacheKey, entry)
	w.Header().Set("X-Cache", "MISS")
	middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
}

func (s *Server) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID := middleware.UserIDFromContext(ctx)
	otherUserID := r.PathValue("userId")
	page, limit := parsePagination(r, 50)

	msgs, err := s.store.GetConversationMessages(ctx, currentUserID, otherUserID, page, limit)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to load conversation")
		return
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, msgs)
}

func (s *Server) handleGetChatMessages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")
	page, limit := parsePagination(r, 50)

	chat, err := s.store.GetChatByID(ctx, chatID, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Chat not found or access denied")
		return
	}
	ok, _ := s.store.IsChatParticipant(ctx, chatID, userID)
	if !ok {
		middleware.WriteError(w, http.StatusForbidden, "Access denied")
		return
	}

	msgs, hasMore, err := s.store.GetChatMessages(ctx, chatID, userID, page, limit)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch messages")
		return
	}

	middleware.WriteJSONWithETag(w, r, http.StatusOK, map[string]any{
		"messages":     msgs,
		"chatSettings": chat.Settings,
		"pagination": map[string]any{
			"page":    page,
			"limit":   limit,
			"hasMore": hasMore,
		},
	})
}

func (s *Server) handleGetChatByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")

	chat, err := s.store.GetChatByID(ctx, chatID, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Chat not found")
		return
	}
	ok, _ := s.store.IsChatParticipant(ctx, chatID, userID)
	if !ok {
		middleware.WriteError(w, http.StatusForbidden, "Access denied")
		return
	}

	var other any
	for _, p := range chat.Participants {
		if p.ID != userID {
			if s.hub.IsUserOnline(p.ID) {
				p.Status = "online"
			}
			other = p
			break
		}
	}

	middleware.WriteJSONWithETag(w, r, http.StatusOK, map[string]any{
		"chatId":           chat.ID,
		"otherParticipant": other,
		"settings":         chat.Settings,
		"lastActivity":     chat.LastActivity,
		"createdAt":        chat.CreatedAt,
		"isActive":         chat.IsActive,
	})
}

func (s *Server) handleGetOtherParticipant(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")

	other, err := s.store.GetChatOtherParticipant(ctx, chatID, userID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Chat not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Access denied. Not a participant in this chat.")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Server error")
		}
		return
	}
	if s.hub.IsUserOnline(other.ID) {
		other.Status = "online"
	}
	muted, _ := s.store.IsChatMutedForUser(ctx, chatID, userID)
	blocked, _ := s.store.HasBlocked(ctx, userID, other.ID)

	middleware.WriteJSONWithETag(w, r, http.StatusOK, map[string]any{
		"_id":        other.ID,
		"username":   other.Username,
		"profilePic": other.ProfilePic,
		"status":     other.Status,
		"email":      other.Email,
		"phoneNo":    other.PhoneNo,
		"bio":        other.Bio,
		"lastSeen":   other.LastSeen,
		"isMuted":    muted,
		"isBlocked":  blocked,
	})
}

func (s *Server) handleMarkMessagesAsRead(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	receiverID := middleware.UserIDFromContext(ctx)
	senderID := r.PathValue("senderId")

	count, err := s.store.MarkMessagesAsRead(ctx, senderID, receiverID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to mark messages as read")
		return
	}
	s.cache.DeletePrefix("convs:" + receiverID + ":")

	if count > 0 {
		s.hub.EmitToUser(senderID, "messagesRead", map[string]any{
			"receiverId": receiverID,
			"timestamp":  time.Now().UTC(),
			"count":      count,
		})
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Messages marked as read",
		"count":   count,
	})
}

func (s *Server) handleChatDeleteDispatch(w http.ResponseWriter, r *http.Request) {
	a := r.PathValue("a")
	b := r.PathValue("b")
	if a == "messages" && b != "" {
		s.deleteMessageByID(w, r, b)
		return
	}
	if b == "messages" && a != "" {
		s.clearChatMessagesByID(w, r, a)
		return
	}
	middleware.WriteError(w, http.StatusNotFound, "Not Found")
}

func (s *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	s.deleteMessageByID(w, r, r.PathValue("messageId"))
}

func (s *Server) deleteMessageByID(w http.ResponseWriter, r *http.Request, messageID string) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	chatID, otherUserID, err := s.store.DeleteMessage(ctx, messageID, userID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "You can only delete messages you have sent.")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to delete message")
		}
		return
	}

	s.cache.DeletePrefix("convs:" + userID + ":")
	s.cache.DeletePrefix("convs:" + otherUserID + ":")

	// Emit directly to both users by ID (fixes missing deletion events on newly-created chats!).
	s.hub.EmitToUsers([]string{userID, otherUserID}, "messageDeleted", map[string]any{
		"messageId": messageID,
		"chatId":    chatID,
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Message deleted successfully for all users.",
	})
}

func (s *Server) handleClearChatMessages(w http.ResponseWriter, r *http.Request) {
	s.clearChatMessagesByID(w, r, r.PathValue("chatId"))
}

func (s *Server) clearChatMessagesByID(w http.ResponseWriter, r *http.Request, chatID string) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	if err := s.store.ClearChatForUser(ctx, chatID, userID); err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Access denied")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to clear chat")
		return
	}
	s.cache.DeletePrefix("convs:" + userID + ":")
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Chat cleared successfully"})
}

func (s *Server) handleAddReaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	messageID := r.PathValue("messageId")

	var body struct {
		Emoji string `json:"emoji"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || strings.TrimSpace(body.Emoji) == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Emoji is required")
		return
	}

	chatID, otherUserID, reactions, err := s.store.AddMessageReaction(ctx, messageID, userID, body.Emoji)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Access denied")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Invalid reaction")
		}
		return
	}

	s.hub.EmitToUsers([]string{userID, otherUserID}, "messageReactionUpdated", map[string]any{
		"chatId":    chatID,
		"messageId": messageID,
		"reactions": reactions,
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message":   "Reaction added",
		"reactions": reactions,
	})
}

func (s *Server) handleRemoveReaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	messageID := r.PathValue("messageId")

	var body struct {
		Emoji string `json:"emoji"`
	}
	_ = middleware.DecodeJSON(r, &body)
	emoji := strings.TrimSpace(body.Emoji)
	if emoji == "" {
		emoji = strings.TrimSpace(r.URL.Query().Get("emoji"))
	}

	chatID, otherUserID, reactions, err := s.store.RemoveMessageReaction(ctx, messageID, userID, emoji)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Access denied")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to remove reaction")
		}
		return
	}

	s.hub.EmitToUsers([]string{userID, otherUserID}, "messageReactionUpdated", map[string]any{
		"chatId":    chatID,
		"messageId": messageID,
		"reactions": reactions,
	})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message":   "Reaction removed",
		"reactions": reactions,
	})
}

func (s *Server) handleUpdateChatActivity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")

	ts, err := s.store.UpdateChatActivity(ctx, chatID, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Chat not found or access denied")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message":      "Chat activity updated",
		"lastActivity": ts,
	})
}

func (s *Server) handleUpdateChatSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")

	var body struct {
		MuteNotifications    *bool `json:"muteNotifications"`
		DisappearingMessages *struct {
			Enabled  *bool  `json:"enabled"`
			Duration *int64 `json:"duration"`
		} `json:"disappearingMessages"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	var disEnabled *bool
	var disDuration *int64
	if body.DisappearingMessages != nil {
		disEnabled = body.DisappearingMessages.Enabled
		disDuration = body.DisappearingMessages.Duration
	}

	settings, err := s.store.UpdateChatSettings(ctx, chatID, userID, body.MuteNotifications, disEnabled, disDuration)
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Access denied")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to update chat settings")
		return
	}
	s.cache.DeletePrefix("convs:" + userID + ":")

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message":  "Chat settings updated",
		"settings": settings,
	})
}

func (s *Server) handleDeactivateChat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	chatID := r.PathValue("chatId")

	if err := s.store.DeactivateChat(ctx, chatID, userID); err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Chat not found or access denied")
		return
	}
	s.cache.DeletePrefix("convs:")
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Chat deactivated successfully"})
}
