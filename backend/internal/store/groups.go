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

// CreateGroup creates a group with the creator as admin and deduplicated validated members.
func (s *Store) CreateGroup(ctx context.Context, creatorID, name, description, photo string, memberIDs []string) (*models.Group, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 50 {
		return nil, ErrInvalidInput
	}
	description = strings.TrimSpace(description)
	if len(description) > 200 {
		description = description[:200]
	}
	if strings.TrimSpace(photo) == "" {
		photo = models.DefaultProfilePic
	}

	// Deduplicate member IDs and exclude creator (added explicitly as admin).
	uniqueMembers := make([]string, 0, len(memberIDs))
	seen := map[string]bool{creatorID: true}
	for _, id := range memberIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if _, err := s.GetUserByID(ctx, id); err != nil {
			continue // Ignore nonexistent member IDs safely
		}
		seen[id] = true
		uniqueMembers = append(uniqueMembers, id)
	}

	now := time.Now().UTC()
	nowStr := formatTime(now)
	groupID := NewID()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO groups (id, name, description, photo, created_by, last_activity, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)
	`, groupID, name, description, photo, creatorID, nowStr, nowStr, nowStr); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO group_members (group_id, user_id, role, joined_at, muted) VALUES (?, ?, 'admin', ?, 0)
	`, groupID, creatorID, nowStr); err != nil {
		return nil, err
	}
	for _, mid := range uniqueMembers {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO group_members (group_id, user_id, role, joined_at, muted) VALUES (?, ?, 'member', ?, 0)
		`, groupID, mid, nowStr); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// GetGroupDetails loads a group with members, creator, pinned messages, and join requests.
func (s *Store) GetGroupDetails(ctx context.Context, groupID string) (*models.Group, error) {
	var g models.Group
	var creatorID, creatorName, creatorPic, lastAct, createdAt, updatedAt string
	var onlyAdmins, inviteOnly, allowInvites, isMuted, isActive int

	err := s.db.QueryRowContext(ctx, `
		SELECT g.id, g.name, g.description, g.photo, g.created_by, u.username, u.profile_pic,
		       g.only_admins_can_post, g.invite_only, g.allow_member_invites, g.is_muted,
		       g.last_activity, g.is_active, g.created_at, g.updated_at
		FROM groups g
		JOIN users u ON u.id = g.created_by
		WHERE g.id = ?
	`, groupID).Scan(
		&g.ID, &g.Name, &g.Description, &g.Photo, &creatorID, &creatorName, &creatorPic,
		&onlyAdmins, &inviteOnly, &allowInvites, &isMuted,
		&lastAct, &isActive, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	g.CreatedBy = &models.PublicUser{ID: creatorID, Username: creatorName, ProfilePic: creatorPic}
	g.Permissions = models.GroupPermissions{
		OnlyAdminsCanPost: onlyAdmins == 1,
		InviteOnly:        inviteOnly == 1,
		AllowMemberInvite: allowInvites == 1,
		IsMuted:           isMuted == 1,
	}
	g.LastActivity = parseTime(lastAct)
	g.IsActive = isActive == 1
	g.CreatedAt = parseTime(createdAt)
	g.UpdatedAt = parseTime(updatedAt)

	// Load members.
	mrows, err := s.db.QueryContext(ctx, `
		SELECT gm.user_id, u.username, u.email, u.profile_pic, u.status, gm.role, gm.joined_at, gm.muted
		FROM group_members gm
		JOIN users u ON u.id = gm.user_id
		WHERE gm.group_id = ?
		ORDER BY CASE gm.role WHEN 'admin' THEN 0 WHEN 'moderator' THEN 1 ELSE 2 END, gm.joined_at ASC
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer mrows.Close()

	g.Members = make([]models.GroupMember, 0)
	for mrows.Next() {
		var gm models.GroupMember
		var joinedAt string
		var muted int
		if err := mrows.Scan(&gm.UserID.ID, &gm.UserID.Username, &gm.UserID.Email, &gm.UserID.ProfilePic, &gm.UserID.Status, &gm.Role, &joinedAt, &muted); err != nil {
			return nil, err
		}
		gm.JoinedAt = parseTime(joinedAt)
		gm.Muted = muted == 1
		g.Members = append(g.Members, gm)
	}
	if err := mrows.Err(); err != nil {
		return nil, err
	}

	// Load pinned messages.
	prows, err := s.db.QueryContext(ctx, `
		SELECT pm.message_id, pm.pinned_by, pu.username, pu.profile_pic, pm.pinned_at,
		       gm.content, gm.sender_id, su.username, su.profile_pic, gm.created_at
		FROM group_pinned_messages pm
		JOIN users pu ON pu.id = pm.pinned_by
		JOIN group_messages gm ON gm.id = pm.message_id
		JOIN users su ON su.id = gm.sender_id
		WHERE pm.group_id = ? AND gm.is_deleted = 0
		ORDER BY pm.pinned_at DESC
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer prows.Close()

	g.PinnedMessages = make([]models.PinnedMessage, 0)
	for prows.Next() {
		var pm models.PinnedMessage
		var pinnedByID, pinnedByName, pinnedByPic, pinnedAt string
		var content, senderID, senderName, senderPic, msgCreated string
		if err := prows.Scan(&pm.MessageID, &pinnedByID, &pinnedByName, &pinnedByPic, &pinnedAt,
			&content, &senderID, &senderName, &senderPic, &msgCreated); err != nil {
			return nil, err
		}
		pm.PinnedBy = &models.PublicUser{ID: pinnedByID, Username: pinnedByName, ProfilePic: pinnedByPic}
		pm.PinnedAt = parseTime(pinnedAt)
		ts := parseTime(msgCreated)
		pm.Message = &models.GroupMessage{
			ID:        pm.MessageID,
			GroupID:   groupID,
			SenderID:  &models.PublicUser{ID: senderID, Username: senderName, ProfilePic: senderPic},
			Content:   content,
			CreatedAt: ts,
			UpdatedAt: ts,
		}
		g.PinnedMessages = append(g.PinnedMessages, pm)
	}
	if err := prows.Err(); err != nil {
		return nil, err
	}

	// Load join requests.
	jrows, err := s.db.QueryContext(ctx, `SELECT user_id, status, requested_at FROM group_join_requests WHERE group_id = ? ORDER BY requested_at DESC`, groupID)
	if err != nil {
		return nil, err
	}
	defer jrows.Close()

	g.JoinRequests = make([]models.JoinRequest, 0)
	for jrows.Next() {
		var jr models.JoinRequest
		var reqAt string
		if err := jrows.Scan(&jr.UserID, &jr.Status, &reqAt); err != nil {
			return nil, err
		}
		jr.RequestedAt = parseTime(reqAt)
		g.JoinRequests = append(g.JoinRequests, jr)
	}
	return &g, jrows.Err()
}

// GetUserGroups loads all active groups for userID with lastMessage and unreadCount aggregated cleanly.
func (s *Store) GetUserGroups(ctx context.Context, userID string) ([]models.Group, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			g.id, g.name, g.description, g.photo, g.created_by, cu.username, cu.profile_pic,
			g.only_admins_can_post, g.invite_only, g.allow_member_invites, g.is_muted,
			g.last_activity, g.is_active, g.created_at, g.updated_at,
			(
				SELECT COUNT(*) FROM group_messages gm
				WHERE gm.group_id = g.id
				  AND gm.is_deleted = 0
				  AND gm.sender_id != ?
				  AND NOT EXISTS (SELECT 1 FROM group_message_deletions d WHERE d.message_id = gm.id AND d.user_id = ?)
				  AND NOT EXISTS (SELECT 1 FROM group_message_reads r WHERE r.message_id = gm.id AND r.user_id = ?)
			) AS unread_count,
			lm.id, lm.sender_id, lm.content, lm.created_at, su.username, su.profile_pic
		FROM groups g
		JOIN group_members mym ON mym.group_id = g.id AND mym.user_id = ?
		JOIN users cu ON cu.id = g.created_by
		LEFT JOIN group_messages lm ON lm.id = (
			SELECT gm2.id FROM group_messages gm2
			WHERE gm2.group_id = g.id
			  AND gm2.is_deleted = 0
			  AND NOT EXISTS (SELECT 1 FROM group_message_deletions d2 WHERE d2.message_id = gm2.id AND d2.user_id = ?)
			ORDER BY gm2.created_at DESC, gm2.rowid DESC
			LIMIT 1
		)
		LEFT JOIN users su ON su.id = lm.sender_id
		WHERE g.is_active = 1
		ORDER BY g.last_activity DESC
	`, userID, userID, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]models.Group, 0)
	groupIDs := make([]string, 0)
	for rows.Next() {
		var g models.Group
		var cID, cName, cPic, lastAct, createdAt, updatedAt string
		var onlyAdmins, inviteOnly, allowInvites, isMuted, isActive int
		var lmID, lmSender, lmContent, lmCreated, suName, suPic sql.NullString

		if err := rows.Scan(
			&g.ID, &g.Name, &g.Description, &g.Photo, &cID, &cName, &cPic,
			&onlyAdmins, &inviteOnly, &allowInvites, &isMuted,
			&lastAct, &isActive, &createdAt, &updatedAt,
			&g.UnreadCount,
			&lmID, &lmSender, &lmContent, &lmCreated, &suName, &suPic,
		); err != nil {
			return nil, err
		}
		g.CreatedBy = &models.PublicUser{ID: cID, Username: cName, ProfilePic: cPic}
		g.Permissions = models.GroupPermissions{
			OnlyAdminsCanPost: onlyAdmins == 1,
			InviteOnly:        inviteOnly == 1,
			AllowMemberInvite: allowInvites == 1,
			IsMuted:           isMuted == 1,
		}
		g.LastActivity = parseTime(lastAct)
		g.IsActive = isActive == 1
		g.CreatedAt = parseTime(createdAt)
		g.UpdatedAt = parseTime(updatedAt)
		g.Members = []models.GroupMember{}
		g.PinnedMessages = []models.PinnedMessage{}
		g.JoinRequests = []models.JoinRequest{}

		if lmID.Valid && lmID.String != "" {
			ts := parseTime(lmCreated.String)
			g.LastMessage = &models.GroupMessage{
				ID:          lmID.String,
				GroupID:     g.ID,
				RawSenderID: lmSender.String,
				SenderID:    &models.PublicUser{ID: lmSender.String, Username: suName.String, ProfilePic: suPic.String},
				Content:     lmContent.String,
				Attachments: []string{},
				Reactions:   []models.Reaction{},
				ReadBy:      []models.ReadReceipt{},
				Mentions:    []models.PublicUser{},
				CreatedAt:   ts,
				UpdatedAt:   ts,
			}
		}
		groups = append(groups, g)
		groupIDs = append(groupIDs, g.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Single batch query to populate members across all returned groups.
	if len(groupIDs) > 0 {
		placeholders := strings.Repeat("?,", len(groupIDs))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]any, len(groupIDs))
		for i, id := range groupIDs {
			args[i] = id
		}
		mrows, err := s.db.QueryContext(ctx, `
			SELECT gm.group_id, gm.user_id, u.username, u.profile_pic, u.status, gm.role, gm.joined_at, gm.muted
			FROM group_members gm
			JOIN users u ON u.id = gm.user_id
			WHERE gm.group_id IN (`+placeholders+`)
			ORDER BY gm.joined_at ASC
		`, args...)
		if err != nil {
			return nil, err
		}
		defer mrows.Close()

		byGroup := make(map[string][]models.GroupMember, len(groupIDs))
		for mrows.Next() {
			var gid, joinedAt string
			var gm models.GroupMember
			var muted int
			if err := mrows.Scan(&gid, &gm.UserID.ID, &gm.UserID.Username, &gm.UserID.ProfilePic, &gm.UserID.Status, &gm.Role, &joinedAt, &muted); err != nil {
				return nil, err
			}
			gm.JoinedAt = parseTime(joinedAt)
			gm.Muted = muted == 1
			byGroup[gid] = append(byGroup[gid], gm)
		}
		for i := range groups {
			if ms, ok := byGroup[groups[i].ID]; ok {
				groups[i].Members = ms
			}
		}
	}

	return groups, nil
}

// GetGroupMemberRole returns a user's role in groupID, or ErrNotFound if not a member.
func (s *Store) GetGroupMemberRole(ctx context.Context, groupID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, `SELECT role FROM group_members WHERE group_id = ? AND user_id = ?`, groupID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}

func isAdminRole(role string) bool {
	return role == "admin" || role == "moderator"
}

// GetGroupMemberIDs returns all member user IDs for WebSocket/push delivery.
func (s *Store) GetGroupMemberIDs(ctx context.Context, groupID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM group_members WHERE group_id = ?`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// AddGroupMember adds targetUserID to groupID after validating admin rights and user existence.
func (s *Store) AddGroupMember(ctx context.Context, groupID, actorID, targetUserID string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil {
		return nil, ErrForbidden
	}
	if !isAdminRole(role) {
		return nil, ErrForbidden
	}
	if _, err := s.GetUserByID(ctx, targetUserID); err != nil {
		return nil, err
	}
	if _, err := s.GetGroupMemberRole(ctx, groupID, targetUserID); err == nil {
		return nil, ErrConflict
	}
	// Do not add if target blocked actor.
	if blocked, err := s.HasBlocked(ctx, targetUserID, actorID); err == nil && blocked {
		return nil, ErrForbidden
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO group_members (group_id, user_id, role, joined_at, muted) VALUES (?, ?, 'member', ?, 0)
	`, groupID, targetUserID, formatTime(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// RemoveGroupMember removes targetUserID while preventing removal of the sole remaining admin.
func (s *Store) RemoveGroupMember(ctx context.Context, groupID, actorID, targetUserID string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(role) {
		return nil, ErrForbidden
	}
	targetRole, err := s.GetGroupMemberRole(ctx, groupID, targetUserID)
	if err != nil {
		return nil, ErrNotFound
	}
	if targetRole == "admin" {
		var adminCount int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_members WHERE group_id = ? AND role = 'admin'`, groupID).Scan(&adminCount); err != nil {
			return nil, err
		}
		if adminCount <= 1 {
			return nil, ErrInvalidInput
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM group_members WHERE group_id = ? AND user_id = ?`, groupID, targetUserID); err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// UpdateGroupMemberRole updates targetUserID's role (defaults to "admin" for backward compat).
// If transferAdmin is true and actor is promoting another member to admin, actor is demoted to member atomically.
func (s *Store) UpdateGroupMemberRole(ctx context.Context, groupID, actorID, targetUserID, newRole string, transferAdmin bool) (*models.Group, string, error) {
	actorRole, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(actorRole) {
		return nil, "", ErrForbidden
	}
	if _, err := s.GetGroupMemberRole(ctx, groupID, targetUserID); err != nil {
		return nil, "", ErrNotFound
	}
	if newRole == "" {
		newRole = "admin"
	}
	if newRole != "admin" && newRole != "moderator" && newRole != "member" {
		return nil, "", ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE group_members SET role = ? WHERE group_id = ? AND user_id = ?`, newRole, groupID, targetUserID); err != nil {
		return nil, "", err
	}
	if transferAdmin && newRole == "admin" && actorID != targetUserID {
		if _, err := tx.ExecContext(ctx, `UPDATE group_members SET role = 'member' WHERE group_id = ? AND user_id = ?`, groupID, actorID); err != nil {
			return nil, "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}

	g, err := s.GetGroupDetails(ctx, groupID)
	return g, newRole, err
}

// UpdateGroupInfo updates group name, description (including clearing to empty!), and photo.
func (s *Store) UpdateGroupInfo(ctx context.Context, groupID, actorID string, name, description, photo *string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(role) {
		return nil, ErrForbidden
	}
	g, err := s.GetGroupDetails(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" || len(trimmed) > 50 {
			return nil, ErrInvalidInput
		}
		g.Name = trimmed
	}
	if description != nil {
		desc := strings.TrimSpace(*description)
		if len(desc) > 200 {
			desc = desc[:200]
		}
		g.Description = desc
	}
	if photo != nil && strings.TrimSpace(*photo) != "" {
		g.Photo = strings.TrimSpace(*photo)
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE groups SET name = ?, description = ?, photo = ?, updated_at = ? WHERE id = ?
	`, g.Name, g.Description, g.Photo, formatTime(time.Now().UTC()), groupID)
	if err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// LeaveGroup removes userID from groupID unless they are the sole admin of a multi-member group.
func (s *Store) LeaveGroup(ctx context.Context, groupID, userID string) (remainingMemberIDs []string, err error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, userID)
	if err != nil {
		return nil, ErrNotFound
	}
	var totalMembers, adminCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), SUM(CASE WHEN role = 'admin' THEN 1 ELSE 0 END) FROM group_members WHERE group_id = ?`, groupID).Scan(&totalMembers, &adminCount); err != nil {
		return nil, err
	}
	if role == "admin" && adminCount <= 1 && totalMembers > 1 {
		return nil, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE group_id = ? AND user_id = ?`, groupID, userID); err != nil {
		return nil, err
	}
	if totalMembers-1 <= 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET is_active = 0, updated_at = ? WHERE id = ?`, formatTime(time.Now().UTC()), groupID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return s.GetGroupMemberIDs(ctx, groupID)
}

// ToggleGroupMute toggles per-user notification mute for any member (or group-wide posting mute when scope == "group" by an admin).
func (s *Store) ToggleGroupMute(ctx context.Context, groupID, userID, scope string) (*models.Group, bool, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, userID)
	if err != nil {
		return nil, false, ErrForbidden
	}

	if scope == "group" {
		if !isAdminRole(role) {
			return nil, false, ErrForbidden
		}
		var current int
		if err := s.db.QueryRowContext(ctx, `SELECT is_muted FROM groups WHERE id = ?`, groupID).Scan(&current); err != nil {
			return nil, false, err
		}
		nextVal := 1 - current
		if _, err := s.db.ExecContext(ctx, `UPDATE groups SET is_muted = ?, updated_at = ? WHERE id = ?`, nextVal, formatTime(time.Now().UTC()), groupID); err != nil {
			return nil, false, err
		}
		g, err := s.GetGroupDetails(ctx, groupID)
		return g, nextVal == 1, err
	}

	// Default: per-member notification mute toggle (works for any group member!).
	var current int
	if err := s.db.QueryRowContext(ctx, `SELECT muted FROM group_members WHERE group_id = ? AND user_id = ?`, groupID, userID).Scan(&current); err != nil {
		return nil, false, err
	}
	nextVal := 1 - current
	if _, err := s.db.ExecContext(ctx, `UPDATE group_members SET muted = ? WHERE group_id = ? AND user_id = ?`, nextVal, groupID, userID); err != nil {
		return nil, false, err
	}
	g, err := s.GetGroupDetails(ctx, groupID)
	return g, nextVal == 1, err
}

// HandleGroupJoinRequest approves or rejects a pending join request.
func (s *Store) HandleGroupJoinRequest(ctx context.Context, groupID, actorID, targetUserID, status string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(role) {
		return nil, ErrForbidden
	}
	if status != "approved" && status != "rejected" {
		return nil, ErrInvalidInput
	}
	var currentStatus string
	err = s.db.QueryRowContext(ctx, `SELECT status FROM group_join_requests WHERE group_id = ? AND user_id = ?`, groupID, targetUserID).Scan(&currentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if currentStatus != "pending" {
		return nil, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE group_join_requests SET status = ? WHERE group_id = ? AND user_id = ?`, status, groupID, targetUserID); err != nil {
		return nil, err
	}
	if status == "approved" {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO group_members (group_id, user_id, role, joined_at, muted) VALUES (?, ?, 'member', ?, 0)`, groupID, targetUserID, formatTime(time.Now().UTC())); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// PinGroupMessage pins a group message (admin only).
func (s *Store) PinGroupMessage(ctx context.Context, groupID, actorID, messageID string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(role) {
		return nil, ErrForbidden
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM group_messages WHERE id = ? AND group_id = ? AND is_deleted = 0`, messageID, groupID).Scan(&exists); err != nil {
		return nil, ErrNotFound
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO group_pinned_messages (group_id, message_id, pinned_by, pinned_at) VALUES (?, ?, ?, ?)
	`, groupID, messageID, actorID, formatTime(time.Now().UTC()))
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// UnpinGroupMessage removes a pinned message (admin only).
func (s *Store) UnpinGroupMessage(ctx context.Context, groupID, actorID, messageID string) (*models.Group, error) {
	role, err := s.GetGroupMemberRole(ctx, groupID, actorID)
	if err != nil || !isAdminRole(role) {
		return nil, ErrForbidden
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM group_pinned_messages WHERE group_id = ? AND message_id = ?`, groupID, messageID); err != nil {
		return nil, err
	}
	return s.GetGroupDetails(ctx, groupID)
}

// SendGroupMessage persists a message in a group after validating membership and posting permissions.
func (s *Store) SendGroupMessage(ctx context.Context, groupID, senderID, content string, attachments, mentionIDs []string) (*models.GroupMessage, *models.Group, error) {
	content = strings.TrimSpace(content)
	if content == "" || len(content) > 2000 {
		return nil, nil, ErrInvalidInput
	}
	role, err := s.GetGroupMemberRole(ctx, groupID, senderID)
	if err != nil {
		return nil, nil, ErrForbidden
	}
	group, err := s.GetGroupDetails(ctx, groupID)
	if err != nil {
		return nil, nil, err
	}
	if (group.Permissions.OnlyAdminsCanPost || group.Permissions.IsMuted) && !isAdminRole(role) {
		return nil, nil, ErrForbidden
	}

	if attachments == nil {
		attachments = []string{}
	}
	if mentionIDs == nil {
		mentionIDs = []string{}
	}
	attBytes, _ := json.Marshal(attachments)
	menBytes, _ := json.Marshal(mentionIDs)

	now := time.Now().UTC()
	nowStr := formatTime(now)
	msgID := NewID()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO group_messages (id, group_id, sender_id, content, attachments_json, mentions_json, is_deleted, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)
	`, msgID, groupID, senderID, content, string(attBytes), string(menBytes), nowStr, nowStr); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE groups SET last_activity = ?, updated_at = ? WHERE id = ?`, nowStr, nowStr, groupID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	sender, _ := s.GetUserByID(ctx, senderID)
	mentions, _ := s.getPublicUsersByIDs(ctx, mentionIDs)
	msg := &models.GroupMessage{
		ID:          msgID,
		GroupID:     groupID,
		RawSenderID: senderID,
		Content:     content,
		Attachments: attachments,
		Reactions:   []models.Reaction{},
		ReadBy:      []models.ReadReceipt{},
		Mentions:    mentions,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if sender != nil {
		msg.SenderID = &models.PublicUser{ID: sender.ID, Username: sender.Username, ProfilePic: sender.ProfilePic}
	}
	group.LastActivity = now
	return msg, group, nil
}

// GetGroupMessages fetches paginated group messages in chronological order (fixing legacy reverse order bug).
func (s *Store) GetGroupMessages(ctx context.Context, groupID, viewerID string, page, limit int) ([]models.GroupMessage, error) {
	if _, err := s.GetGroupMemberRole(ctx, groupID, viewerID); err != nil {
		return nil, ErrForbidden
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset := (page - 1) * limit

	rows, err := s.db.QueryContext(ctx, `
		SELECT gm.id, gm.group_id, gm.sender_id, gm.content, gm.attachments_json, gm.mentions_json,
		       gm.created_at, gm.updated_at, u.username, u.profile_pic
		FROM group_messages gm
		JOIN users u ON u.id = gm.sender_id
		WHERE gm.group_id = ?
		  AND gm.is_deleted = 0
		  AND NOT EXISTS (SELECT 1 FROM group_message_deletions d WHERE d.message_id = gm.id AND d.user_id = ?)
		ORDER BY gm.created_at DESC, gm.rowid DESC
		LIMIT ? OFFSET ?
	`, groupID, viewerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	msgs := make([]models.GroupMessage, 0)
	msgIDs := make([]string, 0)
	for rows.Next() {
		var m models.GroupMessage
		var attJSON, menJSON, createdAt, updatedAt, uname, upic string
		if err := rows.Scan(&m.ID, &m.GroupID, &m.RawSenderID, &m.Content, &attJSON, &menJSON, &createdAt, &updatedAt, &uname, &upic); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(attJSON), &m.Attachments)
		if m.Attachments == nil {
			m.Attachments = []string{}
		}
		var menIDs []string
		_ = json.Unmarshal([]byte(menJSON), &menIDs)
		if len(menIDs) > 0 {
			m.Mentions, _ = s.getPublicUsersByIDs(ctx, menIDs)
		} else {
			m.Mentions = []models.PublicUser{}
		}
		m.SenderID = &models.PublicUser{ID: m.RawSenderID, Username: uname, ProfilePic: upic}
		m.Reactions = []models.Reaction{}
		m.ReadBy = []models.ReadReceipt{}
		m.CreatedAt = parseTime(createdAt)
		m.UpdatedAt = parseTime(updatedAt)
		msgs = append(msgs, m)
		msgIDs = append(msgIDs, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Batch load reactions.
	if len(msgIDs) > 0 {
		placeholders := strings.Repeat("?,", len(msgIDs))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]any, len(msgIDs))
		for i, id := range msgIDs {
			args[i] = id
		}
		rrows, err := s.db.QueryContext(ctx, `
			SELECT r.message_id, r.user_id, r.emoji, r.created_at, u.username, u.profile_pic
			FROM group_message_reactions r
			JOIN users u ON u.id = r.user_id
			WHERE r.message_id IN (`+placeholders+`)
			ORDER BY r.created_at ASC
		`, args...)
		if err == nil {
			defer rrows.Close()
			rmap := make(map[string][]models.Reaction)
			for rrows.Next() {
				var mid, uid, emoji, cat, un, up string
				if err := rrows.Scan(&mid, &uid, &emoji, &cat, &un, &up); err == nil {
					rmap[mid] = append(rmap[mid], models.Reaction{
						UserID:    uid,
						User:      &models.PublicUser{ID: uid, Username: un, ProfilePic: up},
						Emoji:     emoji,
						CreatedAt: parseTime(cat),
					})
				}
			}
			for i := range msgs {
				if rs, ok := rmap[msgs[i].ID]; ok {
					msgs[i].Reactions = rs
				}
			}
		}
	}

	// Reverse into chronological order.
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs, nil
}

// MarkGroupMessagesRead records read receipts for the specified message IDs (or all unread messages when messageIds is empty).
func (s *Store) MarkGroupMessagesRead(ctx context.Context, groupID, userID string, messageIDs []string) error {
	if _, err := s.GetGroupMemberRole(ctx, groupID, userID); err != nil {
		return ErrForbidden
	}
	nowStr := formatTime(time.Now().UTC())
	if len(messageIDs) == 0 {
		_, err := s.db.ExecContext(ctx, `
			INSERT OR IGNORE INTO group_message_reads (message_id, user_id, read_at)
			SELECT id, ?, ? FROM group_messages WHERE group_id = ? AND is_deleted = 0
		`, userID, nowStr, groupID)
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, mid := range messageIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO group_message_reads (message_id, user_id, read_at)
			SELECT id, ?, ? FROM group_messages WHERE id = ? AND group_id = ?
		`, userID, nowStr, mid, groupID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteGroupMessage deletes a group message. Senders can unsend for everyone; admins can delete any message for everyone.
func (s *Store) DeleteGroupMessage(ctx context.Context, messageID, actorID string, deleteForEveryone bool) (groupID string, actuallyDeletedForEveryone bool, err error) {
	var senderID string
	err = s.db.QueryRowContext(ctx, `SELECT group_id, sender_id FROM group_messages WHERE id = ?`, messageID).Scan(&groupID, &senderID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}
	role, rerr := s.GetGroupMemberRole(ctx, groupID, actorID)
	isOwner := senderID == actorID
	isAdmin := rerr == nil && isAdminRole(role)
	if !isOwner && !isAdmin {
		return "", false, ErrForbidden
	}

	if deleteForEveryone || isOwner {
		if _, err := s.db.ExecContext(ctx, `UPDATE group_messages SET is_deleted = 1, updated_at = ? WHERE id = ?`, formatTime(time.Now().UTC()), messageID); err != nil {
			return "", false, err
		}
		return groupID, true, nil
	}

	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO group_message_deletions (message_id, user_id) VALUES (?, ?)`, messageID, actorID); err != nil {
		return "", false, err
	}
	return groupID, false, nil
}

// ClearGroupMessagesForUser hides all existing messages in groupID for userID.
func (s *Store) ClearGroupMessagesForUser(ctx context.Context, groupID, userID string) error {
	if _, err := s.GetGroupMemberRole(ctx, groupID, userID); err != nil {
		return ErrForbidden
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO group_message_deletions (message_id, user_id)
		SELECT id, ? FROM group_messages WHERE group_id = ?
	`, userID, groupID)
	return err
}

// ToggleGroupMessageReaction adds or removes a reaction on a group message (members only).
func (s *Store) ToggleGroupMessageReaction(ctx context.Context, messageID, userID, emoji string, add bool) (string, []models.Reaction, error) {
	emoji = strings.TrimSpace(emoji)
	if emoji == "" || len(emoji) > 32 {
		return "", nil, ErrInvalidInput
	}
	var groupID string
	err := s.db.QueryRowContext(ctx, `SELECT group_id FROM group_messages WHERE id = ? AND is_deleted = 0`, messageID).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	if _, err := s.GetGroupMemberRole(ctx, groupID, userID); err != nil {
		return "", nil, ErrForbidden
	}

	if add {
		_, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO group_message_reactions (message_id, user_id, emoji, created_at) VALUES (?, ?, ?, ?)`, messageID, userID, emoji, formatTime(time.Now().UTC()))
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM group_message_reactions WHERE message_id = ? AND user_id = ? AND emoji = ?`, messageID, userID, emoji)
	}
	if err != nil {
		return "", nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT r.user_id, r.emoji, r.created_at, u.username, u.profile_pic
		FROM group_message_reactions r
		JOIN users u ON u.id = r.user_id
		WHERE r.message_id = ?
		ORDER BY r.created_at ASC
	`, messageID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()

	out := make([]models.Reaction, 0)
	for rows.Next() {
		var uid, em, cat, un, up string
		if err := rows.Scan(&uid, &em, &cat, &un, &up); err != nil {
			return "", nil, err
		}
		out = append(out, models.Reaction{
			UserID:    uid,
			User:      &models.PublicUser{ID: uid, Username: un, ProfilePic: up},
			Emoji:     em,
			CreatedAt: parseTime(cat),
		})
	}
	return groupID, out, rows.Err()
}
