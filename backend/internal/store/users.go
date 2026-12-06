package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"syncwave/backend/internal/models"
)

const (
	MaxLoginAttempts = 5
	LoginLockTime    = 30 * time.Minute
)

// CreateUser inserts a new user record with normalized email and defaults.
func (s *Store) CreateUser(ctx context.Context, u *models.User) error {
	now := time.Now().UTC()
	if u.ID == "" {
		u.ID = NewID()
	}
	u.Username = strings.TrimSpace(u.Username)
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	if u.ProfilePic == "" {
		u.ProfilePic = models.DefaultProfilePic
	}
	if u.Status == "" {
		u.Status = "offline"
	}
	u.LastSeen = now
	u.CreatedAt = now
	u.UpdatedAt = now

	var googleID any
	if strings.TrimSpace(u.GoogleID) != "" {
		googleID = strings.TrimSpace(u.GoogleID)
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, google_id, username, email, password_hash, profile_pic, bio, phone_no, status, last_seen, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, u.ID, googleID, u.Username, u.Email, u.PasswordHash, u.ProfilePic, u.Bio, u.PhoneNo, u.Status,
		formatTime(u.LastSeen), formatTime(u.CreatedAt), formatTime(u.UpdatedAt))
	if err != nil {
		if isUniqueConstraintErr(err) {
			return ErrConflict
		}
		return err
	}
	return nil
}

func scanUser(row interface{ Scan(...any) error }) (*models.User, error) {
	var u models.User
	var googleID sql.NullString
	var lastSeen, createdAt, updatedAt string
	if err := row.Scan(
		&u.ID, &googleID, &u.Username, &u.Email, &u.PasswordHash,
		&u.ProfilePic, &u.Bio, &u.PhoneNo, &u.Status,
		&lastSeen, &createdAt, &updatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.GoogleID = googleID.String
	u.LastSeen = parseTime(lastSeen)
	u.CreatedAt = parseTime(createdAt)
	u.UpdatedAt = parseTime(updatedAt)
	if u.ProfilePic == "" {
		u.ProfilePic = models.DefaultProfilePic
	}
	return &u, nil
}

const userSelectCols = `id, google_id, username, email, password_hash, profile_pic, bio, phone_no, status, last_seen, created_at, updated_at`

func (s *Store) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE id = ?`, id))
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE email = ? COLLATE NOCASE`, strings.ToLower(strings.TrimSpace(email))))
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE username = ? COLLATE NOCASE`, strings.TrimSpace(username)))
}

func (s *Store) GetUserByGoogleID(ctx context.Context, googleID string) (*models.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE google_id = ?`, googleID))
}

func (s *Store) SetUserGoogleID(ctx context.Context, userID, googleID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET google_id = ?, updated_at = ? WHERE id = ?`, googleID, formatTime(time.Now().UTC()), userID)
	return err
}

// UpdateUserProfile updates editable profile fields cleanly.
func (s *Store) UpdateUserProfile(ctx context.Context, userID string, username, bio, profilePic, phoneNo, status *string) (*models.User, error) {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if username != nil {
		trimmed := strings.TrimSpace(*username)
		if trimmed != "" {
			u.Username = trimmed
		}
	}
	if bio != nil {
		u.Bio = strings.TrimSpace(*bio)
	}
	if profilePic != nil && strings.TrimSpace(*profilePic) != "" {
		u.ProfilePic = strings.TrimSpace(*profilePic)
	}
	if phoneNo != nil {
		u.PhoneNo = strings.TrimSpace(*phoneNo)
	}
	if status != nil {
		st := strings.TrimSpace(*status)
		if st == "online" || st == "offline" || st == "away" {
			u.Status = st
		}
	}
	u.UpdatedAt = time.Now().UTC()

	_, err = s.db.ExecContext(ctx, `
		UPDATE users
		SET username = ?, bio = ?, profile_pic = ?, phone_no = ?, status = ?, updated_at = ?
		WHERE id = ?
	`, u.Username, u.Bio, u.ProfilePic, u.PhoneNo, u.Status, formatTime(u.UpdatedAt), userID)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return u, nil
}

// UpdateUserStatus updates presence status and lastSeen timestamp.
func (s *Store) UpdateUserStatus(ctx context.Context, userID, status string) error {
	now := formatTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, `UPDATE users SET status = ?, last_seen = ?, updated_at = ? WHERE id = ?`, status, now, now, userID)
	return err
}

// GetLoginAttempt fetches login attempt lockout metadata for an email.
func (s *Store) GetLoginAttempt(ctx context.Context, email string) (*models.LoginAttempt, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var la models.LoginAttempt
	var lockUntil sql.NullString
	var updatedAt string
	err := s.db.QueryRowContext(ctx, `
		SELECT email, failed_attempts, lock_until, ip_address, user_agent, updated_at
		FROM login_attempts WHERE email = ? COLLATE NOCASE
	`, email).Scan(&la.Email, &la.FailedAttempts, &lockUntil, &la.IPAddress, &la.UserAgent, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lockUntil.Valid && lockUntil.String != "" {
		t := parseTime(lockUntil.String)
		la.LockUntil = &t
	}
	la.UpdatedAt = parseTime(updatedAt)
	return &la, nil
}

// RecordFailedLogin increments failed attempts and locks the account at threshold.
func (s *Store) RecordFailedLogin(ctx context.Context, email, ip, ua string) (*models.LoginAttempt, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	now := time.Now().UTC()

	existing, err := s.GetLoginAttempt(ctx, email)
	attempts := 1
	if err == nil && existing != nil {
		// If an old lock has already expired, restart counter cleanly.
		if existing.LockUntil != nil && existing.LockUntil.Before(now) {
			attempts = 1
		} else {
			attempts = existing.FailedAttempts + 1
		}
	}

	var lockUntil *time.Time
	var lockVal any
	if attempts >= MaxLoginAttempts {
		lu := now.Add(LoginLockTime)
		lockUntil = &lu
		lockVal = formatTime(lu)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO login_attempts (email, failed_attempts, lock_until, ip_address, user_agent, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(email) DO UPDATE SET
			failed_attempts = excluded.failed_attempts,
			lock_until = excluded.lock_until,
			ip_address = excluded.ip_address,
			user_agent = excluded.user_agent,
			updated_at = excluded.updated_at
	`, email, attempts, lockVal, ip, ua, formatTime(now))
	if err != nil {
		return nil, err
	}
	return &models.LoginAttempt{
		Email:          email,
		FailedAttempts: attempts,
		LockUntil:      lockUntil,
		IPAddress:      ip,
		UserAgent:      ua,
		UpdatedAt:      now,
	}, nil
}

// ResetLoginAttempts clears failed attempts and any lock after successful login.
func (s *Store) ResetLoginAttempts(ctx context.Context, email string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM login_attempts WHERE email = ? COLLATE NOCASE`, strings.ToLower(strings.TrimSpace(email)))
	return err
}

// RevokeToken persists a hashed JWT to the denylist until its natural expiration.
func (s *Store) RevokeToken(ctx context.Context, tokenHash string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO revoked_tokens (token_hash, expires_at) VALUES (?, ?)
	`, tokenHash, formatTime(expiresAt))
	return err
}

// IsTokenRevoked reports whether a token hash is currently revoked.
func (s *Store) IsTokenRevoked(ctx context.Context, tokenHash string) (bool, error) {
	var exp string
	err := s.db.QueryRowContext(ctx, `SELECT expires_at FROM revoked_tokens WHERE token_hash = ?`, tokenHash).Scan(&exp)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// PruneExpiredRevokedTokens cleans up revoked token rows past their expiry.
func (s *Store) PruneExpiredRevokedTokens(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM revoked_tokens WHERE expires_at < ?`, formatTime(time.Now().UTC()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ListActiveRevokedTokens returns all non-expired revoked token hashes for fast startup hydration.
func (s *Store) ListActiveRevokedTokens(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT token_hash, expires_at FROM revoked_tokens WHERE expires_at >= ?`, formatTime(time.Now().UTC()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]time.Time)
	for rows.Next() {
		var h, exp string
		if err := rows.Scan(&h, &exp); err != nil {
			return nil, err
		}
		out[h] = parseTime(exp)
	}
	return out, rows.Err()
}

// BlockUser atomically blocks targetUserID, removes mutual friendship, and deletes any pending friend requests.
func (s *Store) BlockUser(ctx context.Context, blockerID, targetUserID string) error {
	if blockerID == targetUserID {
		return ErrInvalidInput
	}
	if _, err := s.GetUserByID(ctx, targetUserID); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	now := formatTime(time.Now().UTC())
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO user_blocks (blocker_id, blocked_id, created_at) VALUES (?, ?, ?)
	`, blockerID, targetUserID, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM friendships
		WHERE (user_id = ? AND friend_id = ?) OR (user_id = ? AND friend_id = ?)
	`, blockerID, targetUserID, targetUserID, blockerID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM friend_requests
		WHERE (sender_id = ? AND receiver_id = ?) OR (sender_id = ? AND receiver_id = ?)
	`, blockerID, targetUserID, targetUserID, blockerID); err != nil {
		return err
	}

	return tx.Commit()
}

// UnblockUser removes a block relationship.
func (s *Store) UnblockUser(ctx context.Context, blockerID, targetUserID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_blocks WHERE blocker_id = ? AND blocked_id = ?`, blockerID, targetUserID)
	return err
}

// HasBlocked returns true if blockerID has blocked targetID.
func (s *Store) HasBlocked(ctx context.Context, blockerID, targetID string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM user_blocks WHERE blocker_id = ? AND blocked_id = ?`, blockerID, targetID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// IsBlockedEitherWay returns (aBlockedB, bBlockedA, err).
func (s *Store) IsBlockedEitherWay(ctx context.Context, a, b string) (bool, bool, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT blocker_id, blocked_id FROM user_blocks
		WHERE (blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?)
	`, a, b, b, a)
	if err != nil {
		return false, false, err
	}
	defer rows.Close()

	var aBlockedB, bBlockedA bool
	for rows.Next() {
		var blocker, blocked string
		if err := rows.Scan(&blocker, &blocked); err != nil {
			return false, false, err
		}
		if blocker == a && blocked == b {
			aBlockedB = true
		}
		if blocker == b && blocked == a {
			bBlockedA = true
		}
	}
	return aBlockedB, bBlockedA, rows.Err()
}

// GetBlockedUsers returns the list of users blocked by userID.
func (s *Store) GetBlockedUsers(ctx context.Context, userID string) ([]models.PublicUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.profile_pic
		FROM user_blocks b
		JOIN users u ON u.id = b.blocked_id
		WHERE b.blocker_id = ?
		ORDER BY b.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.PublicUser, 0)
	for rows.Next() {
		var pu models.PublicUser
		if err := rows.Scan(&pu.ID, &pu.Username, &pu.ProfilePic); err != nil {
			return nil, err
		}
		out = append(out, pu)
	}
	return out, rows.Err()
}

// SearchUsers safely searches both username and email using escaped LIKE patterns
// (immune to ReDoS), excluding the requester and users blocked in either direction.
func (s *Store) SearchUsers(ctx context.Context, currentUserID, query string, limit int) ([]models.PublicUser, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []models.PublicUser{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	pattern := "%" + escaped + "%"

	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.email, u.profile_pic, u.status
		FROM users u
		WHERE u.id != ?
		  AND (u.username LIKE ? ESCAPE '\' OR u.email LIKE ? ESCAPE '\')
		  AND NOT EXISTS (
		      SELECT 1 FROM user_blocks b
		      WHERE (b.blocker_id = ? AND b.blocked_id = u.id)
		         OR (b.blocker_id = u.id AND b.blocked_id = ?)
		  )
		ORDER BY
		  CASE WHEN LOWER(u.username) = LOWER(?) THEN 0
		       WHEN LOWER(u.username) LIKE LOWER(?) ESCAPE '\' THEN 1
		       ELSE 2 END,
		  u.username ASC
		LIMIT ?
	`, currentUserID, pattern, pattern, currentUserID, currentUserID, q, escaped+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.PublicUser, 0)
	for rows.Next() {
		var pu models.PublicUser
		if err := rows.Scan(&pu.ID, &pu.Username, &pu.Email, &pu.ProfilePic, &pu.Status); err != nil {
			return nil, err
		}
		out = append(out, pu)
	}
	return out, rows.Err()
}
