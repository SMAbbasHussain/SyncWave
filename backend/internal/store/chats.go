package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"syncwave/backend/internal/models"
)

// GetOrCreateChat returns an existing 1:1 chat between two users or atomically creates one.
// Uses canonical (user_a, user_b) ordering to guarantee uniqueness.
func (s *Store) GetOrCreateChat(ctx context.Context, currentUserID, participantID string) (*models.Chat, bool, error) {
	if currentUserID == participantID {
		return nil, false, ErrInvalidInput
	}
	userA, userB := canonicalPair(currentUserID, participantID)

	existing, err := s.findChatByPair(ctx, userA, userB, currentUserID)
	if err == nil {
		// Reactivate chat if it was previously soft-deactivated.
		if !existing.IsActive {
			_, _ = s.db.ExecContext(ctx, `UPDATE chats SET is_active = 1, updated_at = ? WHERE id = ?`, formatTime(time.Now().UTC()), existing.ID)
			existing.IsActive = true
		}
		return existing, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}

	if _, err := s.GetUserByID(ctx, participantID); err != nil {
		return nil, false, err
	}

	now := time.Now().UTC()
	chatID := NewID()
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO chats (id, user_a, user_b, created_by, last_activity, is_active, mute_notifications, disappearing_enabled, disappearing_duration, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, 0, 0, 0, ?, ?)
	`, chatID, userA, userB, currentUserID, formatTime(now), formatTime(now), formatTime(now))
	if err != nil {
		if isUniqueConstraintErr(err) {
			c, ferr := s.findChatByPair(ctx, userA, userB, currentUserID)
			return c, false, ferr
		}
		return nil, false, err
	}

	chat, err := s.GetChatByID(ctx, chatID, currentUserID)
	return chat, true, err
}

func (s *Store) findChatByPair(ctx context.Context, userA, userB, viewerID string) (*models.Chat, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM chats WHERE user_a = ? AND user_b = ?`, userA, userB).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.GetChatByID(ctx, id, viewerID)
}

// GetChatByID loads a chat with its two participants and per-user mute setting.
func (s *Store) GetChatByID(ctx context.Context, chatID, viewerID string) (*models.Chat, error) {
	var c models.Chat
	var userA, userB, lastAct, createdAt, updatedAt string
	var isActive, muteGlobal, disEnabled int
	var muteUser sql.NullInt64

	err := s.db.QueryRowContext(ctx, `
		SELECT c.id, c.user_a, c.user_b, c.created_by, c.last_activity, c.is_active,
		       c.mute_notifications, c.disappearing_enabled, c.disappearing_duration,
		       c.created_at, c.updated_at, cus.muted
		FROM chats c
		LEFT JOIN chat_user_settings cus ON cus.chat_id = c.id AND cus.user_id = ?
		WHERE c.id = ?
	`, viewerID, chatID).Scan(
		&c.ID, &userA, &userB, &c.CreatedBy, &lastAct, &isActive,
		&muteGlobal, &disEnabled, &c.Settings.DisappearingMessages.Duration,
		&createdAt, &updatedAt, &muteUser,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	c.LastActivity = parseTime(lastAct)
	c.IsActive = isActive == 1
	c.Settings.DisappearingMessages.Enabled = disEnabled == 1
	if muteUser.Valid {
		c.Settings.MuteNotifications = muteUser.Int64 == 1
	} else {
		c.Settings.MuteNotifications = muteGlobal == 1
	}
	c.CreatedAt = parseTime(createdAt)
	c.UpdatedAt = parseTime(updatedAt)

	participants, err := s.getPublicUsersByIDs(ctx, []string{userA, userB})
	if err != nil {
		return nil, err
	}
	c.Participants = participants
	return &c, nil
}

// IsChatMutedForUser checks whether receiverID muted notifications for chatID.
func (s *Store) IsChatMutedForUser(ctx context.Context, chatID, userID string) (bool, error) {
	var muted sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT muted FROM chat_user_settings WHERE chat_id = ? AND user_id = ?`, chatID, userID).Scan(&muted)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return muted.Valid && muted.Int64 == 1, nil
}

// IsChatParticipant returns true if userID is either user_a or user_b of chatID.
func (s *Store) IsChatParticipant(ctx context.Context, chatID, userID string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM chats WHERE id = ? AND (user_a = ? OR user_b = ?)
	`, chatID, userID, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// GetChatOtherParticipant returns full profile details for the other chat participant.
func (s *Store) GetChatOtherParticipant(ctx context.Context, chatID, currentUserID string) (*models.PublicUser, error) {
	var userA, userB string
	err := s.db.QueryRowContext(ctx, `SELECT user_a, user_b FROM chats WHERE id = ?`, chatID).Scan(&userA, &userB)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var otherID string
	if userA == currentUserID {
		otherID = userB
	} else if userB == currentUserID {
		otherID = userA
	} else {
		return nil, ErrForbidden
	}

	u, err := s.GetUserByID(ctx, otherID)
	if err != nil {
		return nil, err
	}
	ls := u.LastSeen
	return &models.PublicUser{
		ID:         u.ID,
		Username:   u.Username,
		Email:      u.Email,
		ProfilePic: u.ProfilePic,
		Status:     u.Status,
		PhoneNo:    u.PhoneNo,
		Bio:        u.Bio,
		LastSeen:   &ls,
	}, nil
}

// SendMessage persists a private message, updates chat lastActivity, and returns the populated message.
func (s *Store) SendMessage(ctx context.Context, senderID, receiverID, content string, attachments []string) (*models.Message, *models.Chat, error) {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 2000 {
		return nil, nil, ErrInvalidInput
	}
	chat, _, err := s.GetOrCreateChat(ctx, senderID, receiverID)
	if err != nil {
		return nil, nil, err
	}

	if attachments == nil {
		attachments = []string{}
	}
	attBytes, _ := json.Marshal(attachments)

	now := time.Now().UTC()
	var expiresAt *time.Time
	var expVal any
	if chat.Settings.DisappearingMessages.Enabled && chat.Settings.DisappearingMessages.Duration > 0 {
		exp := now.Add(time.Duration(chat.Settings.DisappearingMessages.Duration) * time.Millisecond)
		expiresAt = &exp
		expVal = formatTime(exp)
	}

	msgID := NewID()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO messages (id, chat_id, sender_id, receiver_id, content, attachments_json, is_read, is_deleted, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)
	`, msgID, chat.ID, senderID, receiverID, content, string(attBytes), expVal, formatTime(now), formatTime(now)); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chats SET last_activity = ?, is_active = 1, updated_at = ? WHERE id = ?`, formatTime(now), formatTime(now), chat.ID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	senderUser, _ := s.GetUserByID(ctx, senderID)
	recvUser, _ := s.GetUserByID(ctx, receiverID)
	msg := &models.Message{
		ID:          msgID,
		ChatID:      chat.ID,
		RawSenderID: senderID,
		RawRecvID:   receiverID,
		Content:     content,
		Attachments: attachments,
		Reactions:   []models.Reaction{},
		ExpiresAt:   expiresAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if senderUser != nil {
		msg.SenderID = &models.PublicUser{ID: senderUser.ID, Username: senderUser.Username, ProfilePic: senderUser.ProfilePic}
	}
	if recvUser != nil {
		msg.ReceiverID = &models.PublicUser{ID: recvUser.ID, Username: recvUser.Username, ProfilePic: recvUser.ProfilePic}
	}
	chat.LastActivity = now
	return msg, chat, nil
}

// GetAllConversations returns a user's active chats with lastMessage and unreadCount
// computed in a SINGLE SQL query (eliminating the legacy 2N query storm).
func (s *Store) GetAllConversations(ctx context.Context, currentUserID string, page, limit int) ([]models.ConversationSummary, bool, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit
	nowStr := formatTime(time.Now().UTC())

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			c.id,
			c.last_activity,
			c.is_active,
			COALESCE(cus.muted, c.mute_notifications) AS is_muted,
			c.disappearing_enabled,
			c.disappearing_duration,
			ou.id, ou.username, ou.profile_pic, ou.status, ou.last_seen,
			(
				SELECT COUNT(*) FROM messages m
				WHERE m.chat_id = c.id
				  AND m.receiver_id = ?
				  AND m.is_read = 0
				  AND m.is_deleted = 0
				  AND (m.expires_at IS NULL OR m.expires_at > ?)
				  AND NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = m.id AND md.user_id = ?)
			) AS unread_count,
			lm.id, lm.sender_id, lm.receiver_id, lm.content, lm.attachments_json, lm.is_read, lm.created_at,
			su.username, su.profile_pic
		FROM chats c
		JOIN users ou ON ou.id = CASE WHEN c.user_a = ? THEN c.user_b ELSE c.user_a END
		LEFT JOIN chat_user_settings cus ON cus.chat_id = c.id AND cus.user_id = ?
		LEFT JOIN messages lm ON lm.id = (
			SELECT m2.id FROM messages m2
			WHERE m2.chat_id = c.id
			  AND m2.is_deleted = 0
			  AND (m2.expires_at IS NULL OR m2.expires_at > ?)
			  AND NOT EXISTS (SELECT 1 FROM message_deletions md2 WHERE md2.message_id = m2.id AND md2.user_id = ?)
			ORDER BY m2.created_at DESC, m2.rowid DESC
			LIMIT 1
		)
		LEFT JOIN users su ON su.id = lm.sender_id
		WHERE (c.user_a = ? OR c.user_b = ?)
		  AND c.is_active = 1
		ORDER BY c.last_activity DESC
		LIMIT ? OFFSET ?
	`, currentUserID, nowStr, currentUserID,
		currentUserID, currentUserID,
		nowStr, currentUserID,
		currentUserID, currentUserID,
		limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	out := make([]models.ConversationSummary, 0)
	for rows.Next() {
		var conv models.ConversationSummary
		var lastAct, otherLastSeen string
		var isActive, isMuted, disEnabled int
		var lmID, lmSender, lmRecv, lmContent, lmAtt, lmCreated, suName, suPic sql.NullString
		var lmRead sql.NullInt64

		if err := rows.Scan(
			&conv.ChatID, &lastAct, &isActive, &isMuted, &disEnabled, &conv.Settings.DisappearingMessages.Duration,
			&conv.User.ID, &conv.User.Username, &conv.User.ProfilePic, &conv.User.Status, &otherLastSeen,
			&conv.UnreadCount,
			&lmID, &lmSender, &lmRecv, &lmContent, &lmAtt, &lmRead, &lmCreated,
			&suName, &suPic,
		); err != nil {
			return nil, false, err
		}
		conv.LastActivity = parseTime(lastAct)
		conv.IsActive = isActive == 1
		conv.Settings.MuteNotifications = isMuted == 1
		conv.Settings.DisappearingMessages.Enabled = disEnabled == 1
		ls := parseTime(otherLastSeen)
		conv.User.LastSeen = &ls

		if lmID.Valid && lmID.String != "" {
			var atts []string
			_ = json.Unmarshal([]byte(lmAtt.String), &atts)
			if atts == nil {
				atts = []string{}
			}
			ts := parseTime(lmCreated.String)
			conv.LastMessage = &models.Message{
				ID:          lmID.String,
				ChatID:      conv.ChatID,
				RawSenderID: lmSender.String,
				RawRecvID:   lmRecv.String,
				SenderID: &models.PublicUser{
					ID:         lmSender.String,
					Username:   suName.String,
					ProfilePic: suPic.String,
				},
				Content:     lmContent.String,
				Attachments: atts,
				IsRead:      lmRead.Valid && lmRead.Int64 == 1,
				Reactions:   []models.Reaction{},
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}
		}
		out = append(out, conv)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := false
	if len(out) > limit {
		hasMore = true
		out = out[:limit]
	}
	return out, hasMore, nil
}

// GetChatMessages loads paginated non-deleted, non-expired messages for a chat in chronological order.
func (s *Store) GetChatMessages(ctx context.Context, chatID, viewerID string, page, limit int) ([]models.Message, bool, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset := (page - 1) * limit
	nowStr := formatTime(time.Now().UTC())

	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.chat_id, m.sender_id, m.receiver_id, m.content, m.attachments_json,
		       m.is_read, m.read_at, m.expires_at, m.created_at, m.updated_at,
		       su.username, su.profile_pic,
		       ru.username, ru.profile_pic
		FROM messages m
		JOIN users su ON su.id = m.sender_id
		JOIN users ru ON ru.id = m.receiver_id
		WHERE m.chat_id = ?
		  AND m.is_deleted = 0
		  AND (m.expires_at IS NULL OR m.expires_at > ?)
		  AND NOT EXISTS (SELECT 1 FROM message_deletions md WHERE md.message_id = m.id AND md.user_id = ?)
		ORDER BY m.created_at DESC, m.rowid DESC
		LIMIT ? OFFSET ?
	`, chatID, nowStr, viewerID, limit+1, offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	msgs := make([]models.Message, 0)
	msgIDs := make([]string, 0)
	for rows.Next() {
		var m models.Message
		var attJSON, createdAt, updatedAt string
		var readAt, expiresAt sql.NullString
		var isRead int
		var sName, sPic, rName, rPic string
		if err := rows.Scan(
			&m.ID, &m.ChatID, &m.RawSenderID, &m.RawRecvID, &m.Content, &attJSON,
			&isRead, &readAt, &expiresAt, &createdAt, &updatedAt,
			&sName, &sPic, &rName, &rPic,
		); err != nil {
			return nil, false, err
		}
		_ = json.Unmarshal([]byte(attJSON), &m.Attachments)
		if m.Attachments == nil {
			m.Attachments = []string{}
		}
		m.IsRead = isRead == 1
		if readAt.Valid && readAt.String != "" {
			t := parseTime(readAt.String)
			m.ReadAt = &t
		}
		if expiresAt.Valid && expiresAt.String != "" {
			t := parseTime(expiresAt.String)
			m.ExpiresAt = &t
		}
		m.CreatedAt = parseTime(createdAt)
		m.UpdatedAt = parseTime(updatedAt)
		m.SenderID = &models.PublicUser{ID: m.RawSenderID, Username: sName, ProfilePic: sPic}
		m.ReceiverID = &models.PublicUser{ID: m.RawRecvID, Username: rName, ProfilePic: rPic}
		m.Reactions = []models.Reaction{}
		msgs = append(msgs, m)
		msgIDs = append(msgIDs, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := false
	if len(msgs) > limit {
		hasMore = true
		msgs = msgs[:limit]
		msgIDs = msgIDs[:limit]
	}

	// Batch-load reactions for fetched messages.
	if len(msgIDs) > 0 {
		rmap, err := s.getMessageReactionsBatch(ctx, msgIDs)
		if err != nil {
			return nil, false, err
		}
		for i := range msgs {
			if rs, ok := rmap[msgs[i].ID]; ok {
				msgs[i].Reactions = rs
			}
		}
	}

	// Reverse into chronological (oldest -> newest) order.
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, hasMore, nil
}

// GetConversationMessages loads private messages between currentUserID and otherUserID.
func (s *Store) GetConversationMessages(ctx context.Context, currentUserID, otherUserID string, page, limit int) ([]models.Message, error) {
	userA, userB := canonicalPair(currentUserID, otherUserID)
	var chatID string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM chats WHERE user_a = ? AND user_b = ?`, userA, userB).Scan(&chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return []models.Message{}, nil
	}
	if err != nil {
		return nil, err
	}
	msgs, _, err := s.GetChatMessages(ctx, chatID, currentUserID, page, limit)
	return msgs, err
}

// MarkMessagesAsRead marks unread messages from senderID to receiverID as read.
func (s *Store) MarkMessagesAsRead(ctx context.Context, senderID, receiverID string) (int64, error) {
	now := formatTime(time.Now().UTC())
	res, err := s.db.ExecContext(ctx, `
		UPDATE messages
		SET is_read = 1, read_at = ?, updated_at = ?
		WHERE sender_id = ? AND receiver_id = ? AND is_read = 0 AND is_deleted = 0
	`, now, now, senderID, receiverID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteMessage permanently removes a private message only if requested by its sender.
func (s *Store) DeleteMessage(ctx context.Context, messageID, requesterID string) (chatID, otherUserID string, err error) {
	var senderID, recvID string
	err = s.db.QueryRowContext(ctx, `SELECT chat_id, sender_id, receiver_id FROM messages WHERE id = ?`, messageID).Scan(&chatID, &senderID, &recvID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	if senderID != requesterID {
		return "", "", ErrForbidden
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE id = ?`, messageID); err != nil {
		return "", "", err
	}
	return chatID, recvID, nil
}

// ClearChatForUser hides all existing messages in chatID for userID without affecting the other user.
func (s *Store) ClearChatForUser(ctx context.Context, chatID, userID string) error {
	ok, err := s.IsChatParticipant(ctx, chatID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO message_deletions (message_id, user_id)
		SELECT id, ? FROM messages WHERE chat_id = ?
	`, userID, chatID)
	return err
}

// AddMessageReaction adds an emoji reaction after validating chat participation.
func (s *Store) AddMessageReaction(ctx context.Context, messageID, userID, emoji string) (chatID, otherUserID string, reactions []models.Reaction, err error) {
	emoji = strings.TrimSpace(emoji)
	if emoji == "" || len(emoji) > 32 {
		return "", "", nil, ErrInvalidInput
	}
	var senderID, recvID string
	err = s.db.QueryRowContext(ctx, `SELECT chat_id, sender_id, receiver_id FROM messages WHERE id = ? AND is_deleted = 0`, messageID).Scan(&chatID, &senderID, &recvID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if userID != senderID && userID != recvID {
		return "", "", nil, ErrForbidden
	}
	if userID == senderID {
		otherUserID = recvID
	} else {
		otherUserID = senderID
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO message_reactions (message_id, user_id, emoji, created_at)
		VALUES (?, ?, ?, ?)
	`, messageID, userID, emoji, formatTime(time.Now().UTC())); err != nil {
		return "", "", nil, err
	}
	reactions, err = s.getMessageReactions(ctx, messageID)
	return chatID, otherUserID, reactions, err
}

// RemoveMessageReaction removes an emoji reaction ONLY if userID is a participant in that message's chat (fixes IDOR).
func (s *Store) RemoveMessageReaction(ctx context.Context, messageID, userID, emoji string) (chatID, otherUserID string, reactions []models.Reaction, err error) {
	var senderID, recvID string
	err = s.db.QueryRowContext(ctx, `SELECT chat_id, sender_id, receiver_id FROM messages WHERE id = ? AND is_deleted = 0`, messageID).Scan(&chatID, &senderID, &recvID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if userID != senderID && userID != recvID {
		return "", "", nil, ErrForbidden
	}
	if userID == senderID {
		otherUserID = recvID
	} else {
		otherUserID = senderID
	}

	if strings.TrimSpace(emoji) == "" {
		_, err = s.db.ExecContext(ctx, `DELETE FROM message_reactions WHERE message_id = ? AND user_id = ?`, messageID, userID)
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM message_reactions WHERE message_id = ? AND user_id = ? AND emoji = ?`, messageID, userID, strings.TrimSpace(emoji))
	}
	if err != nil {
		return "", "", nil, err
	}
	reactions, err = s.getMessageReactions(ctx, messageID)
	return chatID, otherUserID, reactions, err
}

// UpdateChatSettings updates per-user mute notifications and optional disappearing message settings.
func (s *Store) UpdateChatSettings(ctx context.Context, chatID, userID string, mute *bool, disEnabled *bool, disDuration *int64) (*models.ChatSettings, error) {
	ok, err := s.IsChatParticipant(ctx, chatID, userID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}

	if mute != nil {
		m := 0
		if *mute {
			m = 1
		}
		if _, err := s.db.ExecContext(ctx, `
			INSERT INTO chat_user_settings (chat_id, user_id, muted) VALUES (?, ?, ?)
			ON CONFLICT(chat_id, user_id) DO UPDATE SET muted = excluded.muted
		`, chatID, userID, m); err != nil {
			return nil, err
		}
	}
	if disEnabled != nil || disDuration != nil {
		chat, err := s.GetChatByID(ctx, chatID, userID)
		if err != nil {
			return nil, err
		}
		en := chat.Settings.DisappearingMessages.Enabled
		dur := chat.Settings.DisappearingMessages.Duration
		if disEnabled != nil {
			en = *disEnabled
		}
		if disDuration != nil && *disDuration >= 0 {
			dur = *disDuration
		}
		enInt := 0
		if en {
			enInt = 1
		}
		if _, err := s.db.ExecContext(ctx, `
			UPDATE chats SET disappearing_enabled = ?, disappearing_duration = ?, updated_at = ? WHERE id = ?
		`, enInt, dur, formatTime(time.Now().UTC()), chatID); err != nil {
			return nil, err
		}
	}

	updated, err := s.GetChatByID(ctx, chatID, userID)
	if err != nil {
		return nil, err
	}
	return &updated.Settings, nil
}

// UpdateChatActivity bumps lastActivity on a private chat.
func (s *Store) UpdateChatActivity(ctx context.Context, chatID, userID string) (time.Time, error) {
	ok, err := s.IsChatParticipant(ctx, chatID, userID)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, ErrForbidden
	}
	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx, `UPDATE chats SET last_activity = ?, updated_at = ? WHERE id = ?`, formatTime(now), formatTime(now), chatID)
	return now, err
}

// DeactivateChat soft-deactivates a private chat for its participants.
func (s *Store) DeactivateChat(ctx context.Context, chatID, userID string) error {
	ok, err := s.IsChatParticipant(ctx, chatID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	_, err = s.db.ExecContext(ctx, `UPDATE chats SET is_active = 0, updated_at = ? WHERE id = ?`, formatTime(time.Now().UTC()), chatID)
	return err
}

// PurgeExpiredMessages permanently deletes disappearing messages past expires_at.
func (s *Store) PurgeExpiredMessages(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE expires_at IS NOT NULL AND expires_at <= ?`, formatTime(time.Now().UTC()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) getMessageReactions(ctx context.Context, messageID string) ([]models.Reaction, error) {
	rmap, err := s.getMessageReactionsBatch(ctx, []string{messageID})
	if err != nil {
		return nil, err
	}
	if rs, ok := rmap[messageID]; ok {
		return rs, nil
	}
	return []models.Reaction{}, nil
}

func (s *Store) getMessageReactionsBatch(ctx context.Context, msgIDs []string) (map[string][]models.Reaction, error) {
	out := make(map[string][]models.Reaction, len(msgIDs))
	if len(msgIDs) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(msgIDs))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(msgIDs))
	for i, id := range msgIDs {
		args[i] = id
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT mr.message_id, mr.user_id, mr.emoji, mr.created_at, u.username, u.profile_pic
		FROM message_reactions mr
		JOIN users u ON u.id = mr.user_id
		WHERE mr.message_id IN (`+placeholders+`)
		ORDER BY mr.created_at ASC
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var msgID, uid, emoji, createdAt, uname, upic string
		if err := rows.Scan(&msgID, &uid, &emoji, &createdAt, &uname, &upic); err != nil {
			return nil, err
		}
		out[msgID] = append(out[msgID], models.Reaction{
			UserID:    uid,
			User:      &models.PublicUser{ID: uid, Username: uname, ProfilePic: upic},
			Emoji:     emoji,
			CreatedAt: parseTime(createdAt),
		})
	}
	return out, rows.Err()
}

func (s *Store) getPublicUsersByIDs(ctx context.Context, ids []string) ([]models.PublicUser, error) {
	if len(ids) == 0 {
		return []models.PublicUser{}, nil
	}
	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, profile_pic, status FROM users WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := make(map[string]models.PublicUser, len(ids))
	for rows.Next() {
		var pu models.PublicUser
		if err := rows.Scan(&pu.ID, &pu.Username, &pu.ProfilePic, &pu.Status); err != nil {
			return nil, err
		}
		byID[pu.ID] = pu
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]models.PublicUser, 0, len(ids))
	for _, id := range ids {
		if pu, ok := byID[id]; ok {
			out = append(out, pu)
		}
	}
	return out, nil
}
