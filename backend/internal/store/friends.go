package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"syncwave/backend/internal/models"
)

// AreFriends returns true if userA and userB are mutual friends.
func (s *Store) AreFriends(ctx context.Context, userA, userB string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM friendships WHERE user_id = ? AND friend_id = ?`, userA, userB).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SendFriendRequest creates a pending friend request after verifying blocks, existing friendship, and duplicates.
func (s *Store) SendFriendRequest(ctx context.Context, senderID, receiverID string) (*models.FriendRequest, error) {
	if senderID == receiverID {
		return nil, ErrInvalidInput
	}
	sender, err := s.GetUserByID(ctx, senderID)
	if err != nil {
		return nil, err
	}
	receiver, err := s.GetUserByID(ctx, receiverID)
	if err != nil {
		return nil, err
	}

	aBlockedB, bBlockedA, err := s.IsBlockedEitherWay(ctx, senderID, receiverID)
	if err != nil {
		return nil, err
	}
	if aBlockedB || bBlockedA {
		return nil, ErrForbidden
	}

	alreadyFriends, err := s.AreFriends(ctx, senderID, receiverID)
	if err != nil {
		return nil, err
	}
	if alreadyFriends {
		return nil, ErrConflict
	}

	var existingID string
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM friend_requests
		WHERE status = 'pending'
		  AND ((sender_id = ? AND receiver_id = ?) OR (sender_id = ? AND receiver_id = ?))
		LIMIT 1
	`, senderID, receiverID, receiverID, senderID).Scan(&existingID)
	if err == nil {
		return nil, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	now := time.Now().UTC()
	req := &models.FriendRequest{
		ID:         NewID(),
		SenderID:   senderID,
		ReceiverID: receiverID,
		Sender: &models.PublicUser{
			ID:         sender.ID,
			Username:   sender.Username,
			ProfilePic: sender.ProfilePic,
			Status:     sender.Status,
		},
		Receiver: &models.PublicUser{
			ID:         receiver.ID,
			Username:   receiver.Username,
			ProfilePic: receiver.ProfilePic,
			Status:     receiver.Status,
		},
		Status:    "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO friend_requests (id, sender_id, receiver_id, status, created_at, updated_at)
		VALUES (?, ?, ?, 'pending', ?, ?)
	`, req.ID, senderID, receiverID, formatTime(now), formatTime(now))
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return req, nil
}

// AcceptFriendRequest atomically validates, creates mutual friendship, and deletes the pending request.
func (s *Store) AcceptFriendRequest(ctx context.Context, requestID, receiverID string) (senderID string, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var sID, rID, status string
	err = tx.QueryRowContext(ctx, `SELECT sender_id, receiver_id, status FROM friend_requests WHERE id = ?`, requestID).Scan(&sID, &rID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if rID != receiverID {
		return "", ErrForbidden
	}
	if status != "pending" {
		return "", ErrInvalidInput
	}

	var blockCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM user_blocks
		WHERE (blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?)
	`, sID, rID, rID, sID).Scan(&blockCount); err != nil {
		return "", err
	}
	if blockCount > 0 {
		return "", ErrForbidden
	}

	now := formatTime(time.Now().UTC())
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO friendships (user_id, friend_id, created_at) VALUES (?, ?, ?)`, sID, rID, now); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO friendships (user_id, friend_id, created_at) VALUES (?, ?, ?)`, rID, sID, now); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM friend_requests WHERE id = ?`, requestID); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return sID, nil
}

// DeclineFriendRequest validates receiver ownership and removes the pending request.
func (s *Store) DeclineFriendRequest(ctx context.Context, requestID, receiverID string) error {
	var rID, status string
	err := s.db.QueryRowContext(ctx, `SELECT receiver_id, status FROM friend_requests WHERE id = ?`, requestID).Scan(&rID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if rID != receiverID {
		return ErrForbidden
	}
	if status != "pending" {
		return ErrInvalidInput
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM friend_requests WHERE id = ?`, requestID)
	return err
}

// CancelFriendRequest validates sender ownership and removes the pending request.
func (s *Store) CancelFriendRequest(ctx context.Context, requestID, senderID string) error {
	var sID, status string
	err := s.db.QueryRowContext(ctx, `SELECT sender_id, status FROM friend_requests WHERE id = ?`, requestID).Scan(&sID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if sID != senderID {
		return ErrForbidden
	}
	if status != "pending" {
		return ErrInvalidInput
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM friend_requests WHERE id = ?`, requestID)
	return err
}

// RemoveFriend removes the mutual friendship atomically.
func (s *Store) RemoveFriend(ctx context.Context, userID, friendID string) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM friendships
		WHERE (user_id = ? AND friend_id = ?) OR (user_id = ? AND friend_id = ?)
	`, userID, friendID, friendID, userID)
	return err
}

// GetFriends returns a user's friends with live status and lastSeen included.
func (s *Store) GetFriends(ctx context.Context, userID string) ([]models.PublicUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.profile_pic, u.status, u.last_seen
		FROM friendships f
		JOIN users u ON u.id = f.friend_id
		WHERE f.user_id = ?
		ORDER BY CASE u.status WHEN 'online' THEN 0 WHEN 'away' THEN 1 ELSE 2 END, u.username ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	friends := make([]models.PublicUser, 0)
	for rows.Next() {
		var pu models.PublicUser
		var lastSeenStr string
		if err := rows.Scan(&pu.ID, &pu.Username, &pu.ProfilePic, &pu.Status, &lastSeenStr); err != nil {
			return nil, err
		}
		ls := parseTime(lastSeenStr)
		pu.LastSeen = &ls
		friends = append(friends, pu)
	}
	return friends, rows.Err()
}

// GetFriendIDs returns all friend user IDs for fast presence fan-out.
func (s *Store) GetFriendIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT friend_id FROM friendships WHERE user_id = ?`, userID)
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

// GetIncomingFriendRequests returns pending requests received by userID.
func (s *Store) GetIncomingFriendRequests(ctx context.Context, userID string) ([]models.FriendRequest, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT fr.id, fr.sender_id, fr.receiver_id, fr.status, fr.created_at, fr.updated_at,
		       u.id, u.username, u.profile_pic, u.status
		FROM friend_requests fr
		JOIN users u ON u.id = fr.sender_id
		WHERE fr.receiver_id = ? AND fr.status = 'pending'
		ORDER BY fr.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.FriendRequest, 0)
	for rows.Next() {
		var req models.FriendRequest
		var sender models.PublicUser
		var createdAt, updatedAt string
		if err := rows.Scan(
			&req.ID, &req.SenderID, &req.ReceiverID, &req.Status, &createdAt, &updatedAt,
			&sender.ID, &sender.Username, &sender.ProfilePic, &sender.Status,
		); err != nil {
			return nil, err
		}
		req.Sender = &sender
		req.CreatedAt = parseTime(createdAt)
		req.UpdatedAt = parseTime(updatedAt)
		out = append(out, req)
	}
	return out, rows.Err()
}

// GetOutgoingFriendRequests returns pending requests sent by userID.
func (s *Store) GetOutgoingFriendRequests(ctx context.Context, userID string) ([]models.FriendRequest, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT fr.id, fr.sender_id, fr.receiver_id, fr.status, fr.created_at, fr.updated_at,
		       u.id, u.username, u.profile_pic, u.status
		FROM friend_requests fr
		JOIN users u ON u.id = fr.receiver_id
		WHERE fr.sender_id = ? AND fr.status = 'pending'
		ORDER BY fr.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.FriendRequest, 0)
	for rows.Next() {
		var req models.FriendRequest
		var recv models.PublicUser
		var createdAt, updatedAt string
		if err := rows.Scan(
			&req.ID, &req.SenderID, &req.ReceiverID, &req.Status, &createdAt, &updatedAt,
			&recv.ID, &recv.Username, &recv.ProfilePic, &recv.Status,
		); err != nil {
			return nil, err
		}
		req.Receiver = &recv
		req.CreatedAt = parseTime(createdAt)
		req.UpdatedAt = parseTime(updatedAt)
		out = append(out, req)
	}
	return out, rows.Err()
}
