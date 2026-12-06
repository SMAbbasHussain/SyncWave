package models

import "time"

const DefaultProfilePic = "/PFP2.png"

// User represents a registered SyncWave user.
type User struct {
	ID           string    `json:"_id"`
	GoogleID     string    `json:"googleId,omitempty"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	ProfilePic   string    `json:"profilePic"`
	Bio          string    `json:"bio"`
	PhoneNo      string    `json:"phoneNo"`
	Status       string    `json:"status"`
	LastSeen     time.Time `json:"lastSeen"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// PublicUser is a compact user summary embedded in messages, chats, groups, and friend lists.
type PublicUser struct {
	ID         string     `json:"_id"`
	Username   string     `json:"username"`
	Email      string     `json:"email,omitempty"`
	ProfilePic string     `json:"profilePic"`
	Status     string     `json:"status,omitempty"`
	PhoneNo    string     `json:"phoneNo,omitempty"`
	Bio        string     `json:"bio,omitempty"`
	LastSeen   *time.Time `json:"lastSeen,omitempty"`
}

// LoginAttempt tracks failed logins and lockout deadlines per normalized email.
type LoginAttempt struct {
	Email          string     `json:"email"`
	FailedAttempts int        `json:"failedAttempts"`
	LockUntil      *time.Time `json:"lockUntil,omitempty"`
	IPAddress      string     `json:"ipAddress,omitempty"`
	UserAgent      string     `json:"userAgent,omitempty"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// FriendRequest represents a pending/resolved friend invitation.
type FriendRequest struct {
	ID         string      `json:"_id"`
	SenderID   string      `json:"-"`
	ReceiverID string      `json:"-"`
	Sender     *PublicUser `json:"sender,omitempty"`
	Receiver   *PublicUser `json:"receiver,omitempty"`
	Status     string      `json:"status"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// DisappearingSettings controls optional message expiration in a private chat.
type DisappearingSettings struct {
	Enabled  bool  `json:"enabled"`
	Duration int64 `json:"duration"` // milliseconds
}

// ChatSettings stores private chat preferences.
type ChatSettings struct {
	MuteNotifications    bool                 `json:"muteNotifications"`
	DisappearingMessages DisappearingSettings `json:"disappearingMessages"`
}

// Chat represents a 1:1 private conversation between two users.
type Chat struct {
	ID           string       `json:"_id"`
	Participants []PublicUser `json:"participants"`
	CreatedBy    string       `json:"createdBy"`
	LastActivity time.Time    `json:"lastActivity"`
	IsActive     bool         `json:"isActive"`
	Settings     ChatSettings `json:"settings"`
	CreatedAt    time.Time    `json:"createdAt"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// Reaction represents an emoji reaction on a message.
type Reaction struct {
	UserID    string      `json:"userId"`
	User      *PublicUser `json:"user,omitempty"`
	Emoji     string      `json:"emoji"`
	CreatedAt time.Time   `json:"createdAt"`
}

// Message represents a private chat message.
type Message struct {
	ID          string      `json:"_id"`
	ChatID      string      `json:"chatId"`
	SenderID    *PublicUser `json:"senderId"`
	ReceiverID  *PublicUser `json:"receiverId,omitempty"`
	RawSenderID string      `json:"-"`
	RawRecvID   string      `json:"-"`
	Content     string      `json:"content"`
	Attachments []string    `json:"attachments"`
	IsRead      bool        `json:"isRead"`
	ReadAt      *time.Time  `json:"readAt,omitempty"`
	IsDeleted   bool        `json:"isDeleted"`
	Reactions   []Reaction  `json:"reactions"`
	ExpiresAt   *time.Time  `json:"expiresAt,omitempty"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

// ConversationSummary represents an entry returned by /api/chat/messages/allconversations.
type ConversationSummary struct {
	ChatID       string       `json:"chatId"`
	User         PublicUser   `json:"user"`
	LastMessage  *Message     `json:"lastMessage"`
	UnreadCount  int          `json:"unreadCount"`
	LastActivity time.Time    `json:"lastActivity"`
	Settings     ChatSettings `json:"settings"`
	IsActive     bool         `json:"isActive"`
}

// GroupMember represents a member's role and mute preference in a group.
type GroupMember struct {
	UserID   PublicUser `json:"userId"`
	Role     string     `json:"role"`
	JoinedAt time.Time  `json:"joinedAt"`
	Muted    bool       `json:"muted"`
}

// GroupPermissions stores group posting and mute flags.
type GroupPermissions struct {
	OnlyAdminsCanPost bool `json:"onlyAdminsCanPost"`
	InviteOnly        bool `json:"inviteOnly"`
	AllowMemberInvite bool `json:"allowMemberInvites"`
	IsMuted           bool `json:"isMuted"`
}

// PinnedMessage represents a pinned message reference in a group.
type PinnedMessage struct {
	MessageID string        `json:"messageId"`
	Message   *GroupMessage `json:"message,omitempty"`
	PinnedBy  *PublicUser   `json:"pinnedBy,omitempty"`
	PinnedAt  time.Time     `json:"pinnedAt"`
}

// JoinRequest represents a pending join request for an invite-only group.
type JoinRequest struct {
	UserID      string    `json:"userId"`
	Status      string    `json:"status"`
	RequestedAt time.Time `json:"requestedAt"`
}

// Group represents a multi-user group chat.
type Group struct {
	ID             string           `json:"_id"`
	Name           string           `json:"name"`
	Description    string           `json:"description"`
	Photo          string           `json:"photo"`
	CreatedBy      *PublicUser      `json:"createdBy"`
	Members        []GroupMember    `json:"members"`
	Permissions    GroupPermissions `json:"permissions"`
	PinnedMessages []PinnedMessage  `json:"pinnedMessages"`
	JoinRequests   []JoinRequest    `json:"joinRequests"`
	LastActivity   time.Time        `json:"lastActivity"`
	IsActive       bool             `json:"isActive"`
	LastMessage    *GroupMessage    `json:"lastMessage,omitempty"`
	UnreadCount    int              `json:"unreadCount"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

// ReadReceipt tracks who read a group message.
type ReadReceipt struct {
	UserID string    `json:"userId"`
	ReadAt time.Time `json:"readAt"`
}

// GroupMessage represents a message posted in a group.
type GroupMessage struct {
	ID          string        `json:"_id"`
	GroupID     string        `json:"groupId"`
	SenderID    *PublicUser   `json:"senderId"`
	RawSenderID string        `json:"-"`
	Content     string        `json:"content"`
	Attachments []string      `json:"attachments"`
	IsDeleted   bool          `json:"isDeleted"`
	Reactions   []Reaction    `json:"reactions"`
	ReadBy      []ReadReceipt `json:"readBy"`
	Mentions    []PublicUser  `json:"mentions"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
}

// AnonymousGroup represents a room for anonymous topic chat.
type AnonymousGroup struct {
	ID                 string    `json:"_id"`
	Name               string    `json:"name"`
	Description        string    `json:"description"`
	Category           string    `json:"category"`
	Photo              string    `json:"photo"`
	ActiveMembersCount int       `json:"activeMembersCount"`
	IsTemporary        bool      `json:"isTemporary"`
	CreatedBy          string    `json:"-"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// AnonymousMessage represents a privacy-preserving anonymous room message.
// It intentionally never exposes the real User ID to other participants.
type AnonymousMessage struct {
	ID          string    `json:"_id"`
	GroupID     string    `json:"groupId"`
	SenderAlias string    `json:"senderAlias"`
	SenderToken string    `json:"senderToken"` // deterministic HMAC per (group, user) for client-side "isMine" matching only
	Content     string    `json:"content"`
	Timestamp   time.Time `json:"timestamp"`
}

// AIMessage represents a single turn in an AI assistant conversation.
type AIMessage struct {
	ID        string    `json:"_id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// AIConversation holds a user's persisted AI assistant history.
type AIConversation struct {
	UserID      string      `json:"userId"`
	Title       string      `json:"title"`
	Messages    []AIMessage `json:"messages"`
	LastUpdated time.Time   `json:"lastUpdated"`
}

// PushSubscription stores a browser Web Push subscription JSON.
type PushSubscription struct {
	Endpoint string            `json:"endpoint"`
	Keys     map[string]string `json:"keys,omitempty"`
	RawJSON  string            `json:"-"`
}

// ValidAnonymousCategories lists the allowed categories for anonymous groups.
var ValidAnonymousCategories = map[string]bool{
	"Confessions & Secrets": true,
	"Emotional Support":     true,
	"Random Chats":          true,
	"Deep Conversations":    true,
	"Taboo Topics":          true,
	"Unpopular Opinions":    true,
	"Dark Humor & Memes":    true,
	"Story Sharing":         true,
	"Voice Without Face":    true,
	"Adulting Struggles":    true,
	"Other":                 true,
}
