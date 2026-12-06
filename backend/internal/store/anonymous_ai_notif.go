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

// CreateAnonymousGroup persists a new anonymous room.
func (s *Store) CreateAnonymousGroup(ctx context.Context, creatorID, name, description, category, photo string, isTemporary bool) (*models.AnonymousGroup, error) {
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(category)
	if name == "" || len(name) > 100 || !models.ValidAnonymousCategories[category] {
		return nil, ErrInvalidInput
	}
	description = strings.TrimSpace(description)
	if len(description) > 500 {
		description = description[:500]
	}

	now := time.Now().UTC()
	g := &models.AnonymousGroup{
		ID:                 NewID(),
		Name:               name,
		Description:        description,
		Category:           category,
		Photo:              strings.TrimSpace(photo),
		ActiveMembersCount: 0,
		IsTemporary:        isTemporary,
		CreatedBy:          creatorID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	tempInt := 0
	if isTemporary {
		tempInt = 1
	}
	var cb any
	if creatorID != "" {
		cb = creatorID
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO anonymous_groups (id, name, description, category, photo, active_members_count, is_temporary, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?, ?)
	`, g.ID, g.Name, g.Description, g.Category, g.Photo, tempInt, cb, formatTime(now), formatTime(now))
	if err != nil {
		return nil, err
	}
	return g, nil
}

// ListAnonymousGroups returns all active anonymous groups ordered by newest first.
func (s *Store) ListAnonymousGroups(ctx context.Context) ([]models.AnonymousGroup, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, category, photo, active_members_count, is_temporary, created_by, created_at, updated_at
		FROM anonymous_groups
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.AnonymousGroup, 0)
	for rows.Next() {
		var g models.AnonymousGroup
		var isTemp int
		var createdBy sql.NullString
		var createdAt, updatedAt string
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.Category, &g.Photo, &g.ActiveMembersCount, &isTemp, &createdBy, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		g.IsTemporary = isTemp == 1
		g.CreatedBy = createdBy.String
		g.CreatedAt = parseTime(createdAt)
		g.UpdatedAt = parseTime(updatedAt)
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetAnonymousGroupByID fetches a single anonymous group.
func (s *Store) GetAnonymousGroupByID(ctx context.Context, groupID string) (*models.AnonymousGroup, error) {
	var g models.AnonymousGroup
	var isTemp int
	var createdBy sql.NullString
	var createdAt, updatedAt string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, category, photo, active_members_count, is_temporary, created_by, created_at, updated_at
		FROM anonymous_groups WHERE id = ?
	`, groupID).Scan(&g.ID, &g.Name, &g.Description, &g.Category, &g.Photo, &g.ActiveMembersCount, &isTemp, &createdBy, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.IsTemporary = isTemp == 1
	g.CreatedBy = createdBy.String
	g.CreatedAt = parseTime(createdAt)
	g.UpdatedAt = parseTime(updatedAt)
	return &g, nil
}

// DeleteAnonymousGroup deletes an anonymous group only if actorID is its creator (fixes unauthorized deletion bug).
func (s *Store) DeleteAnonymousGroup(ctx context.Context, groupID, actorID string) error {
	g, err := s.GetAnonymousGroupByID(ctx, groupID)
	if err != nil {
		return err
	}
	if g.CreatedBy != "" && g.CreatedBy != actorID {
		return ErrForbidden
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM anonymous_groups WHERE id = ?`, groupID)
	return err
}

// SyncAnonymousGroupCount updates the authoritative active member count and deletes the group
// if it is temporary and now empty. Returns deleted=true if removed.
func (s *Store) SyncAnonymousGroupCount(ctx context.Context, groupID string, activeCount int, allowDeleteEmpty bool) (deleted bool, err error) {
	if activeCount < 0 {
		activeCount = 0
	}
	g, err := s.GetAnonymousGroupByID(ctx, groupID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return true, nil
		}
		return false, err
	}
	if allowDeleteEmpty && activeCount == 0 && g.IsTemporary {
		_, err = s.db.ExecContext(ctx, `DELETE FROM anonymous_groups WHERE id = ?`, groupID)
		return err == nil, err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE anonymous_groups SET active_members_count = ?, updated_at = ? WHERE id = ?
	`, activeCount, formatTime(time.Now().UTC()), groupID)
	return false, err
}

// --- AI Conversations ---

func (s *Store) GetAIConversation(ctx context.Context, userID string) (*models.AIConversation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, role, content, created_at
		FROM ai_messages
		WHERE user_id = ?
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	conv := &models.AIConversation{
		UserID:   userID,
		Title:    "New AI Chat",
		Messages: make([]models.AIMessage, 0),
	}
	for rows.Next() {
		var m models.AIMessage
		var ts string
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &ts); err != nil {
			return nil, err
		}
		m.Timestamp = parseTime(ts)
		conv.LastUpdated = m.Timestamp
		conv.Messages = append(conv.Messages, m)
	}
	return conv, rows.Err()
}

func (s *Store) AppendAIMessage(ctx context.Context, userID, role, content string) (*models.AIMessage, error) {
	content = strings.TrimSpace(content)
	if content == "" || (role != "user" && role != "assistant" && role != "system") {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	m := &models.AIMessage{
		ID:        NewID(),
		Role:      role,
		Content:   content,
		Timestamp: now,
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ai_messages (id, user_id, role, content, created_at) VALUES (?, ?, ?, ?, ?)
	`, m.ID, userID, m.Role, m.Content, formatTime(now))
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) ClearAIConversation(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM ai_messages WHERE user_id = ?`, userID)
	return err
}

// --- Push Subscriptions ---

func (s *Store) SavePushSubscription(ctx context.Context, userID, endpoint string, rawJSON []byte) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return ErrInvalidInput
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO push_subscriptions (user_id, endpoint, subscription_json, created_at)
		VALUES (?, ?, ?, ?)
	`, userID, endpoint, string(rawJSON), formatTime(time.Now().UTC()))
	return err
}

func (s *Store) RemovePushSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?`, userID, strings.TrimSpace(endpoint))
	return err
}

func (s *Store) GetUserPushSubscriptions(ctx context.Context, userID string) ([]models.PushSubscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT endpoint, subscription_json FROM push_subscriptions WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.PushSubscription, 0)
	for rows.Next() {
		var ps models.PushSubscription
		if err := rows.Scan(&ps.Endpoint, &ps.RawJSON); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(ps.RawJSON), &ps)
		out = append(out, ps)
	}
	return out, rows.Err()
}
