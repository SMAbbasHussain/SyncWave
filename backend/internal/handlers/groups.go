package handlers

import (
	"errors"
	"net/http"
	"strings"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/store"
)

func (s *Server) invalidateGroupCaches(memberIDs []string) {
	for _, mid := range memberIDs {
		s.cache.Delete("groups:" + mid)
	}
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	creatorID := middleware.UserIDFromContext(ctx)

	var body struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Members     []string `json:"members"`
		Photo       string   `json:"photo"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	photoURL := ""
	if strings.TrimSpace(body.Photo) != "" {
		var err error
		photoURL, err = s.media.ProcessImage(body.Photo)
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	group, err := s.store.CreateGroup(ctx, creatorID, body.Name, body.Description, photoURL, body.Members)
	if err != nil {
		if errors.Is(err, store.ErrInvalidInput) {
			middleware.WriteError(w, http.StatusBadRequest, "Group name is required (1-50 characters)")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to create group")
		return
	}

	memberIDs := make([]string, 0, len(group.Members))
	for _, m := range group.Members {
		memberIDs = append(memberIDs, m.UserID.ID)
	}
	s.invalidateGroupCaches(memberIDs)
	s.hub.EmitToUsers(memberIDs, "groupCreated", group)

	middleware.WriteJSON(w, http.StatusCreated, group)
}

func (s *Server) handleGetUserGroups(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	cacheKey := "groups:" + userID
	if cached, ok := s.cache.Get(cacheKey); ok {
		if entry, ok2 := cached.(*middleware.CachedJSON); ok2 {
			w.Header().Set("X-Cache", "HIT")
			middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
			return
		}
	}

	groups, err := s.store.GetUserGroups(ctx, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to fetch groups")
		return
	}
	entry, err := middleware.EncodeCachedJSON(groups)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to encode groups")
		return
	}
	s.cache.Set(cacheKey, entry)
	w.Header().Set("X-Cache", "MISS")
	middleware.WriteCachedJSON(w, r, http.StatusOK, entry)
}

func (s *Server) handleGetGroupDetails(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	if _, err := s.store.GetGroupMemberRole(ctx, groupID, userID); err != nil {
		if _, gerr := s.store.GetGroupDetails(ctx, groupID); errors.Is(gerr, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "Group not found")
			return
		}
		middleware.WriteError(w, http.StatusForbidden, "Not a group member")
		return
	}

	group, err := s.store.GetGroupDetails(ctx, groupID)
	if err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Group not found")
		return
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, group)
}

func (s *Server) handleGroupJoinRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		UserID string `json:"userId"`
		Status string `json:"status"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	group, err := s.store.HandleGroupJoinRequest(ctx, groupID, actorID, body.UserID, body.Status)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can handle join requests")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Join request not found")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Invalid join request update")
		}
		return
	}

	if body.Status == "approved" {
		s.cache.Delete("groups:" + body.UserID)
		s.hub.EmitToUser(body.UserID, "joinRequestApproved", group)
	}
	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleAddGroupMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		UserID string `json:"userId"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.UserID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "userId is required")
		return
	}

	group, err := s.store.AddGroupMember(ctx, groupID, actorID, body.UserID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can add members or user has blocked you")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "User or group not found")
		case errors.Is(err, store.ErrConflict):
			middleware.WriteError(w, http.StatusBadRequest, "User is already a member")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to add member")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.invalidateGroupCaches(memberIDs)
	s.hub.EmitToUser(body.UserID, "addedToGroup", group)
	s.hub.EmitToUsers(memberIDs, "groupInfoUpdated", group)

	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleRemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")
	targetID := r.PathValue("userId")

	group, err := s.store.RemoveGroupMember(ctx, groupID, actorID, targetID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can remove members")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Member not found")
		case errors.Is(err, store.ErrInvalidInput):
			middleware.WriteError(w, http.StatusBadRequest, "Cannot remove the last admin")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to remove member")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.invalidateGroupCaches(append(memberIDs, targetID))
	s.hub.EmitToUser(targetID, "removedFromGroup", map[string]any{"groupId": groupID})
	s.hub.EmitToUsers(memberIDs, "groupInfoUpdated", group)

	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleUpdateGroupMemberRole(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		UserID        string `json:"userId"`
		Role          string `json:"role"`
		TransferAdmin bool   `json:"transferAdmin"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.UserID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "userId is required")
		return
	}

	group, newRole, err := s.store.UpdateGroupMemberRole(ctx, groupID, actorID, body.UserID, body.Role, body.TransferAdmin)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can update roles")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Member not found")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Invalid role")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.invalidateGroupCaches(memberIDs)
	s.hub.EmitToUser(body.UserID, "roleUpdated", map[string]any{"groupId": groupID, "newRole": newRole})
	s.hub.EmitToUsers(memberIDs, "groupInfoUpdated", group)

	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleUpdateGroupInfo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Photo       *string `json:"photo"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	if body.Photo != nil && strings.TrimSpace(*body.Photo) != "" {
		savedURL, err := s.media.ProcessImage(*body.Photo)
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		body.Photo = &savedURL
	}

	group, err := s.store.UpdateGroupInfo(ctx, groupID, actorID, body.Name, body.Description, body.Photo)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can update group info")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Group not found")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Invalid group details")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.invalidateGroupCaches(memberIDs)
	s.hub.EmitToUsers(memberIDs, "groupInfoUpdated", group)

	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleLeaveGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	remaining, err := s.store.LeaveGroup(ctx, groupID, userID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusBadRequest, "You are not a member of this group")
		case errors.Is(err, store.ErrInvalidInput):
			middleware.WriteError(w, http.StatusBadRequest, "You are the last admin. Please promote another member to admin before leaving.")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to leave group")
		}
		return
	}

	s.invalidateGroupCaches(append(remaining, userID))
	s.hub.EmitToUsers(remaining, "memberLeft", map[string]any{"groupId": groupID, "userId": userID})
	s.hub.EmitToUser(userID, "removedFromGroup", map[string]any{"groupId": groupID})

	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Successfully left the group"})
}

func (s *Server) handlePinMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		MessageID string `json:"messageId"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.MessageID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "messageId is required")
		return
	}

	group, err := s.store.PinGroupMessage(ctx, groupID, actorID, body.MessageID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only admins can pin messages")
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrConflict):
			middleware.WriteError(w, http.StatusBadRequest, "Message is already pinned")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to pin message")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.hub.EmitToUsers(memberIDs, "messagePinned", map[string]any{
		"groupId":   groupID,
		"messageId": body.MessageID,
		"pinnedBy":  actorID,
	})
	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleUnpinMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actorID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")
	messageID := r.PathValue("messageId")

	group, err := s.store.UnpinGroupMessage(ctx, groupID, actorID, messageID)
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Only admins can unpin messages")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to unpin message")
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.hub.EmitToUsers(memberIDs, "messageUnpinned", map[string]any{
		"groupId":   groupID,
		"messageId": messageID,
	})
	middleware.WriteJSON(w, http.StatusOK, group)
}

func (s *Server) handleToggleGroupMute(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		Scope string `json:"scope"` // "" or "self" for personal notification mute; "group" for admin posting mute
	}
	_ = middleware.DecodeJSON(r, &body)

	group, isMuted, err := s.store.ToggleGroupMute(ctx, groupID, userID, body.Scope)
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to mute this group")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to toggle mute")
		return
	}

	s.cache.Delete("groups:" + userID)
	if body.Scope == "group" {
		memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
		s.invalidateGroupCaches(memberIDs)
		s.hub.EmitToUsers(memberIDs, "groupMuteToggled", map[string]any{
			"groupId": groupID,
			"isMuted": isMuted,
		})
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"group":   group,
		"isMuted": isMuted,
	})
}

func (s *Server) handleClearGroupMessages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	if err := s.store.ClearGroupMessagesForUser(ctx, groupID, userID); err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Not a member of this group")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to clear messages")
		return
	}
	s.cache.Delete("groups:" + userID)
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Group chat cleared"})
}

// --- Group Messages ---

func (s *Server) handleSendGroupMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	senderID := middleware.UserIDFromContext(ctx)

	var body struct {
		GroupID     string   `json:"groupId"`
		Content     string   `json:"content"`
		Attachments []string `json:"attachments"`
		Mentions    []string `json:"mentions"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || body.GroupID == "" {
		middleware.WriteError(w, http.StatusBadRequest, "groupId and content are required")
		return
	}

	msg, group, err := s.store.SendGroupMessage(ctx, body.GroupID, senderID, body.Content, body.Attachments, body.Mentions)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			middleware.WriteError(w, http.StatusBadRequest, "Message content is required (1-2000 characters)")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to post in this group")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to send group message")
		}
		return
	}

	memberIDs := make([]string, 0, len(group.Members))
	mentionSet := make(map[string]bool, len(body.Mentions))
	for _, mid := range body.Mentions {
		mentionSet[mid] = true
	}
	for _, m := range group.Members {
		memberIDs = append(memberIDs, m.UserID.ID)
	}
	s.invalidateGroupCaches(memberIDs)

	// Broadcast live message to all members.
	s.hub.EmitToUsers(memberIDs, "newGroupMessage", msg)

	// Respect per-member mute settings for foreground notifications!
	preview := msg.Content
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	senderName := "Someone"
	if msg.SenderID != nil {
		senderName = msg.SenderID.Username
	}
	for _, m := range group.Members {
		uid := m.UserID.ID
		if uid == senderID || m.Muted {
			continue
		}
		if mentionSet[uid] {
			s.hub.EmitToUser(uid, "notification", map[string]any{
				"type":      "mention",
				"title":     "You were mentioned in " + group.Name,
				"body":      senderName + ": " + preview,
				"sender":    msg.SenderID,
				"groupId":   group.ID,
				"messageId": msg.ID,
			})
		} else {
			s.hub.EmitToUser(uid, "notification", map[string]any{
				"type":      "group",
				"title":     group.Name,
				"body":      senderName + ": " + preview,
				"sender":    msg.SenderID,
				"groupId":   group.ID,
				"messageId": msg.ID,
			})
		}
	}

	middleware.WriteJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleGetGroupMessages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")
	page, limit := parsePagination(r, 50)

	msgs, err := s.store.GetGroupMessages(ctx, groupID, userID, page, limit)
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Not a member of this group")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to load group messages")
		return
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, msgs)
}

func (s *Server) handleMarkGroupMessagesRead(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("groupId")

	var body struct {
		MessageIDs []string `json:"messageIds"`
	}
	_ = middleware.DecodeJSON(r, &body)

	if err := s.store.MarkGroupMessagesRead(ctx, groupID, userID, body.MessageIDs); err != nil {
		if errors.Is(err, store.ErrForbidden) {
			middleware.WriteError(w, http.StatusForbidden, "Not a member of this group")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to mark messages as read")
		return
	}
	s.cache.Delete("groups:" + userID)
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) handleDeleteGroupMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	messageID := r.PathValue("messageId")

	var body struct {
		DeleteForEveryone bool `json:"deleteForEveryone"`
	}
	_ = middleware.DecodeJSON(r, &body)

	groupID, deletedForAll, err := s.store.DeleteGroupMessage(ctx, messageID, userID, body.DeleteForEveryone)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not authorized to delete this message")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Failed to delete message")
		}
		return
	}

	if deletedForAll {
		memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
		s.invalidateGroupCaches(memberIDs)
		s.hub.EmitToUsers(memberIDs, "messageDeleted", map[string]any{
			"messageId": messageID,
			"groupId":   groupID,
		})
	} else {
		s.cache.Delete("groups:" + userID)
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success":           true,
		"deletedForEveryone": deletedForAll,
	})
}

func (s *Server) handleAddGroupMessageReaction(w http.ResponseWriter, r *http.Request) {
	s.handleToggleGroupReaction(w, r, true)
}

func (s *Server) handleRemoveGroupMessageReaction(w http.ResponseWriter, r *http.Request) {
	s.handleToggleGroupReaction(w, r, false)
}

func (s *Server) handleToggleGroupReaction(w http.ResponseWriter, r *http.Request, add bool) {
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
	if emoji == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Emoji is required")
		return
	}

	groupID, reactions, err := s.store.ToggleGroupMessageReaction(ctx, messageID, userID, emoji, add)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Message not found")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Not a group member")
		default:
			middleware.WriteError(w, http.StatusBadRequest, "Invalid reaction")
		}
		return
	}

	memberIDs, _ := s.store.GetGroupMemberIDs(ctx, groupID)
	s.hub.EmitToUsers(memberIDs, "messageReactionUpdated", map[string]any{
		"groupId":   groupID,
		"messageId": messageID,
		"reactions": reactions,
	})
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"reactions": reactions})
}
