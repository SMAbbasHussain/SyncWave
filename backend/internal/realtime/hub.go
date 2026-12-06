package realtime

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/models"
	"syncwave/backend/internal/store"
)

const (
	writeWait          = 10 * time.Second
	pongWait           = 60 * time.Second
	pingPeriod         = 25 * time.Second
	maxMessageBytes    = 64 * 1024
	anonHistoryMaxMsgs = 50
)

var aliasAdjectives = []string{
	"Silent", "Velvet", "Cosmic", "Hidden", "Silver", "Midnight",
	"Neon", "Shadow", "Electric", "Phantom", "Echo", "Lunar",
	"Solar", "Arctic", "Ember", "Crimson",
}

var aliasNouns = []string{
	"Fox", "Owl", "Wolf", "Raven", "Falcon", "Lynx",
	"Otter", "Panda", "Tiger", "Viper", "Crane", "Sphinx",
	"Comet", "Spark", "Drift", "Wave",
}

// Envelope is the JSON wire format for all WebSocket frames.
type Envelope struct {
	Event string `json:"event"`
	Data  any    `json:"data,omitempty"`
}

type incomingFrame struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// Client represents a single active WebSocket connection belonging to an authenticated user.
type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	userID    string
	username  string
	send      chan []byte
	closeOnce sync.Once
}

// Hub coordinates all WebSocket connections, presence, typing, and anonymous room lifecycles.
type Hub struct {
	store  *store.Store
	auth   *middleware.AuthManager
	secret []byte

	mu          sync.RWMutex
	userClients map[string]map[*Client]struct{} // userID -> active clients
	allClients  map[*Client]struct{}
	anonRooms   map[string]map[*Client]struct{} // anonGroupID -> active clients
	clientAnon  map[*Client]string              // client -> current anonGroupID
	anonHistory map[string][]models.AnonymousMessage

	upgrader websocket.Upgrader

	// OnPresenceChange is invoked whenever a user transitions online <-> offline.
	OnPresenceChange func(userID string, friendIDs []string)
}

// NewHub constructs a concurrency-safe real-time WebSocket hub.
func NewHub(st *store.Store, auth *middleware.AuthManager, secret string, allowedOrigins []string) *Hub {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	return &Hub{
		store:       st,
		auth:        auth,
		secret:      []byte(secret),
		userClients: make(map[string]map[*Client]struct{}),
		allClients:  make(map[*Client]struct{}),
		anonRooms:   make(map[string]map[*Client]struct{}),
		clientAnon:  make(map[*Client]string),
		anonHistory: make(map[string][]models.AnonymousMessage),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" || allowed["*"] || allowed[origin] {
					return true
				}
				return len(origin) >= 16 && (origin[:16] == "http://localhost" || origin[:16] == "http://127.0.0.1")
			},
		},
	}
}

// ServeWS authenticates the WebSocket upgrade request via query token or Authorization header.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	rawToken := r.URL.Query().Get("token")
	if rawToken == "" {
		rawToken = r.Header.Get("Authorization")
	}
	claims, err := h.auth.VerifyToken(r.Context(), rawToken)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "Authentication failed")
		return
	}
	user, err := h.store.GetUserByID(r.Context(), claims.UserID)
	if err != nil {
		middleware.WriteError(w, http.StatusUnauthorized, "User not found")
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("websocket upgrade failed", "err", err)
		return
	}

	client := &Client{
		hub:      h,
		conn:     conn,
		userID:   user.ID,
		username: user.Username,
		send:     make(chan []byte, 128),
	}
	h.register(client)

	go client.writePump()
	go client.readPump()
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	h.allClients[c] = struct{}{}
	if h.userClients[c.userID] == nil {
		h.userClients[c.userID] = make(map[*Client]struct{})
	}
	wasOffline := len(h.userClients[c.userID]) == 0
	h.userClients[c.userID][c] = struct{}{}
	h.mu.Unlock()

	if wasOffline && h.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = h.store.UpdateUserStatus(ctx, c.userID, "online")
		h.broadcastPresence(ctx, c.userID, "online")
	}

	// Send initial connection ack with online snapshot.
	c.enqueue(Envelope{
		Event: "connected",
		Data: map[string]any{
			"userId":    c.userID,
			"timestamp": time.Now().UTC(),
		},
	})
}

func (h *Hub) unregister(c *Client) {
	h.LeaveAnonymousGroupClient(c)

	h.mu.Lock()
	delete(h.allClients, c)
	nowOffline := false
	if set, ok := h.userClients[c.userID]; ok {
		delete(set, c)
		if len(set) == 0 {
			delete(h.userClients, c.userID)
			nowOffline = true
		}
	}
	h.mu.Unlock()

	c.close()

	if nowOffline && h.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = h.store.UpdateUserStatus(ctx, c.userID, "offline")
		h.broadcastPresence(ctx, c.userID, "offline")
	}
}

func (h *Hub) broadcastPresence(ctx context.Context, userID, status string) {
	friendIDs, err := h.store.GetFriendIDs(ctx, userID)
	if err != nil {
		return
	}
	payload := map[string]any{
		"userId":   userID,
		"status":   status,
		"lastSeen": time.Now().UTC(),
	}
	for _, fid := range friendIDs {
		h.EmitToUser(fid, "presenceUpdate", payload)
	}
	if h.OnPresenceChange != nil {
		h.OnPresenceChange(userID, friendIDs)
	}
}

// IsUserOnline returns true if userID currently holds at least one active WebSocket connection.
func (h *Hub) IsUserOnline(userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.userClients[userID]) > 0
}

// ConnectedCount returns the total number of active WebSocket clients.
func (h *Hub) ConnectedCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.allClients)
}

// EmitToUser delivers an event to all active connections for userID.
func (h *Hub) EmitToUser(userID, event string, data any) {
	frame, err := json.Marshal(Envelope{Event: event, Data: data})
	if err != nil {
		return
	}
	h.mu.RLock()
	clients := make([]*Client, 0, len(h.userClients[userID]))
	for c := range h.userClients[userID] {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		c.enqueueRaw(frame)
	}
}

// EmitToUsers delivers an event to every specified user ID (deduplicated).
func (h *Hub) EmitToUsers(userIDs []string, event string, data any) {
	frame, err := json.Marshal(Envelope{Event: event, Data: data})
	if err != nil {
		return
	}
	seen := make(map[string]struct{}, len(userIDs))
	var targets []*Client

	h.mu.RLock()
	for _, uid := range userIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		for c := range h.userClients[uid] {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.enqueueRaw(frame)
	}
}

// BroadcastAll delivers an event to every connected client.
func (h *Hub) BroadcastAll(event string, data any) {
	frame, err := json.Marshal(Envelope{Event: event, Data: data})
	if err != nil {
		return
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.allClients))
	for c := range h.allClients {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.enqueueRaw(frame)
	}
}

// EmitToAnonymousGroup delivers an event strictly to members inside groupID (fixes global broadcast leak!).
func (h *Hub) EmitToAnonymousGroup(groupID, event string, data any) {
	frame, err := json.Marshal(Envelope{Event: event, Data: data})
	if err != nil {
		return
	}
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.anonRooms[groupID]))
	for c := range h.anonRooms[groupID] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		c.enqueueRaw(frame)
	}
}

// AnonymousIdentity derives a privacy-preserving per-room opaque token and display alias.
// The real userID is never transmitted to other anonymous group participants.
func (h *Hub) AnonymousIdentity(groupID, userID string) (senderToken, senderAlias string) {
	mac := hmac.New(sha256.New, h.secret)
	mac.Write([]byte("anon:" + groupID + ":" + userID))
	sum := mac.Sum(nil)
	senderToken = hex.EncodeToString(sum[:12])

	adjIdx := int(binary.BigEndian.Uint16(sum[12:14])) % len(aliasAdjectives)
	nounIdx := int(binary.BigEndian.Uint16(sum[14:16])) % len(aliasNouns)
	num := int(binary.BigEndian.Uint16(sum[16:18]))%90 + 10
	senderAlias = fmt.Sprintf("%s %s #%d", aliasAdjectives[adjIdx], aliasNouns[nounIdx], num)
	return senderToken, senderAlias
}

// AppendAnonymousMessage records an ephemeral message in memory and broadcasts ONLY to the room.
func (h *Hub) AppendAnonymousMessage(msg models.AnonymousMessage) {
	h.mu.Lock()
	hist := append(h.anonHistory[msg.GroupID], msg)
	if len(hist) > anonHistoryMaxMsgs {
		hist = hist[len(hist)-anonHistoryMaxMsgs:]
	}
	h.anonHistory[msg.GroupID] = hist
	h.mu.Unlock()

	h.EmitToAnonymousGroup(msg.GroupID, "newAnonymousGroupMessage", msg)
}

// GetAnonymousHistory returns the recent in-memory messages for an anonymous room.
func (h *Hub) GetAnonymousHistory(groupID string) []models.AnonymousMessage {
	h.mu.RLock()
	defer h.mu.RUnlock()
	src := h.anonHistory[groupID]
	out := make([]models.AnonymousMessage, len(src))
	copy(out, src)
	return out
}

// ClearAnonymousHistory wipes the ephemeral message buffer for a room.
func (h *Hub) ClearAnonymousHistory(groupID string) {
	h.mu.Lock()
	delete(h.anonHistory, groupID)
	h.mu.Unlock()
}

// JoinAnonymousGroupClient places a client into an anonymous group room idempotently.
func (h *Hub) JoinAnonymousGroupClient(c *Client, groupID string) {
	if groupID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Ensure group actually exists before joining.
	if h.store != nil {
		if _, err := h.store.GetAnonymousGroupByID(ctx, groupID); err != nil {
			c.enqueue(Envelope{Event: "error", Data: map[string]string{"message": "Anonymous group not found"}})
			return
		}
	}

	// Leave any previously joined anonymous group first to prevent count drift!
	h.mu.RLock()
	prevGroup := h.clientAnon[c]
	h.mu.RUnlock()
	if prevGroup == groupID {
		return // Idempotent: already in this room
	}
	if prevGroup != "" {
		h.LeaveAnonymousGroupClient(c)
	}

	h.mu.Lock()
	if h.anonRooms[groupID] == nil {
		h.anonRooms[groupID] = make(map[*Client]struct{})
	}
	h.anonRooms[groupID][c] = struct{}{}
	h.clientAnon[c] = groupID
	uniqueUsers := h.uniqueRoomUserCountLocked(groupID)
	h.mu.Unlock()

	if h.store != nil {
		_, _ = h.store.SyncAnonymousGroupCount(ctx, groupID, uniqueUsers, false)
	}

	token, alias := h.AnonymousIdentity(groupID, c.userID)
	c.enqueue(Envelope{
		Event: "anonymousIdentity",
		Data: map[string]any{
			"groupId":     groupID,
			"senderToken": token,
			"senderAlias": alias,
			"history":     h.GetAnonymousHistory(groupID),
		},
	})
	h.EmitToAnonymousGroup(groupID, "userJoined", map[string]any{
		"groupId":            groupID,
		"senderAlias":        alias,
		"activeMembersCount": uniqueUsers,
	})
	h.BroadcastAll("anonymousGroupUpdated", map[string]any{
		"groupId":            groupID,
		"activeMembersCount": uniqueUsers,
	})
}

// LeaveAnonymousGroupClient removes a client from its current anonymous room and auto-deletes empty temp rooms.
func (h *Hub) LeaveAnonymousGroupClient(c *Client) (groupID string, deleted bool) {
	h.mu.Lock()
	groupID, ok := h.clientAnon[c]
	if !ok || groupID == "" {
		h.mu.Unlock()
		return "", false
	}
	delete(h.clientAnon, c)
	if room, exists := h.anonRooms[groupID]; exists {
		delete(room, c)
		if len(room) == 0 {
			delete(h.anonRooms, groupID)
		}
	}
	uniqueUsers := h.uniqueRoomUserCountLocked(groupID)
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if h.store != nil {
		deleted, _ = h.store.SyncAnonymousGroupCount(ctx, groupID, uniqueUsers, true)
	}
	if deleted {
		h.ClearAnonymousHistory(groupID)
		h.BroadcastAll("groupDeleted", map[string]any{"groupId": groupID})
		return groupID, true
	}

	_, alias := h.AnonymousIdentity(groupID, c.userID)
	h.EmitToAnonymousGroup(groupID, "userLeft", map[string]any{
		"groupId":            groupID,
		"senderAlias":        alias,
		"activeMembersCount": uniqueUsers,
	})
	h.BroadcastAll("anonymousGroupUpdated", map[string]any{
		"groupId":            groupID,
		"activeMembersCount": uniqueUsers,
	})
	return groupID, false
}

// LeaveAnonymousGroupByUser removes ALL connections of userID from groupID (called by REST POST /:id/leave).
func (h *Hub) LeaveAnonymousGroupByUser(ctx context.Context, groupID, userID string) (deleted bool, activeCount int, err error) {
	h.mu.Lock()
	var toRemove []*Client
	if room, ok := h.anonRooms[groupID]; ok {
		for c := range room {
			if c.userID == userID {
				toRemove = append(toRemove, c)
			}
		}
		for _, c := range toRemove {
			delete(room, c)
			delete(h.clientAnon, c)
		}
		if len(room) == 0 {
			delete(h.anonRooms, groupID)
		}
	}
	activeCount = h.uniqueRoomUserCountLocked(groupID)
	h.mu.Unlock()

	if h.store != nil {
		deleted, err = h.store.SyncAnonymousGroupCount(ctx, groupID, activeCount, true)
		if err != nil {
			return false, activeCount, err
		}
	}
	if deleted {
		h.ClearAnonymousHistory(groupID)
		h.BroadcastAll("groupDeleted", map[string]any{"groupId": groupID})
		return true, 0, nil
	}

	_, alias := h.AnonymousIdentity(groupID, userID)
	h.EmitToAnonymousGroup(groupID, "userLeft", map[string]any{
		"groupId":            groupID,
		"senderAlias":        alias,
		"activeMembersCount": activeCount,
	})
	h.BroadcastAll("anonymousGroupUpdated", map[string]any{
		"groupId":            groupID,
		"activeMembersCount": activeCount,
	})
	return false, activeCount, nil
}

// ActiveAnonymousCount returns the live number of unique users in groupID.
func (h *Hub) ActiveAnonymousCount(groupID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.uniqueRoomUserCountLocked(groupID)
}

func (h *Hub) uniqueRoomUserCountLocked(groupID string) int {
	room := h.anonRooms[groupID]
	if len(room) == 0 {
		return 0
	}
	users := make(map[string]struct{}, len(room))
	for c := range room {
		users[c.userID] = struct{}{}
	}
	return len(users)
}

func (c *Client) enqueue(env Envelope) {
	data, err := json.Marshal(env)
	if err != nil {
		return
	}
	c.enqueueRaw(data)
}

func (c *Client) enqueueRaw(data []byte) {
	defer func() {
		// Guard against send on closed channel during shutdown race.
		_ = recover()
	}()
	select {
	case c.send <- data:
	default:
		// Slow client buffer full; drop frame rather than stalling hub broadcasts.
	}
}

func (c *Client) close() {
	c.closeOnce.Do(func() {
		close(c.send)
		_ = c.conn.Close()
	})
}

func (c *Client) readPump() {
	defer c.hub.unregister(c)

	c.conn.SetReadLimit(maxMessageBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		var frame incomingFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			continue
		}
		c.handleEvent(frame.Event, frame.Data)
	}
}

func (c *Client) handleEvent(event string, raw json.RawMessage) {
	switch event {
	case "ping":
		c.enqueue(Envelope{Event: "pong", Data: map[string]any{"timestamp": time.Now().UTC()}})

	case "joinAnonymousGroup":
		var groupID string
		if err := json.Unmarshal(raw, &groupID); err != nil {
			var obj struct {
				GroupID string `json:"groupId"`
			}
			if err2 := json.Unmarshal(raw, &obj); err2 == nil {
				groupID = obj.GroupID
			}
		}
		if groupID != "" {
			c.hub.JoinAnonymousGroupClient(c, groupID)
		}

	case "leaveAnonymousGroup":
		c.hub.LeaveAnonymousGroupClient(c)

	case "typing":
		var payload struct {
			ChatType string `json:"chatType"`
			ChatID   string `json:"chatId"`
			TargetID string `json:"targetId"`
			GroupID  string `json:"groupId"`
			IsTyping bool   `json:"isTyping"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return
		}
		switch payload.ChatType {
		case "private":
			if payload.TargetID != "" && payload.TargetID != c.userID {
				c.hub.EmitToUser(payload.TargetID, "typing", map[string]any{
					"chatType": "private",
					"chatId":   payload.ChatID,
					"userId":   c.userID,
					"username": c.username,
					"isTyping": payload.IsTyping,
				})
			}
		case "group":
			if payload.GroupID != "" && c.hub.store != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				if _, err := c.hub.store.GetGroupMemberRole(ctx, payload.GroupID, c.userID); err == nil {
					memberIDs, _ := c.hub.store.GetGroupMemberIDs(ctx, payload.GroupID)
					recipients := make([]string, 0, len(memberIDs))
					for _, mid := range memberIDs {
						if mid != c.userID {
							recipients = append(recipients, mid)
						}
					}
					c.hub.EmitToUsers(recipients, "typing", map[string]any{
						"chatType": "group",
						"groupId":  payload.GroupID,
						"userId":   c.userID,
						"username": c.username,
						"isTyping": payload.IsTyping,
					})
				}
			}
		case "anonymousGroup":
			if payload.GroupID != "" {
				_, alias := c.hub.AnonymousIdentity(payload.GroupID, c.userID)
				c.hub.EmitToAnonymousGroup(payload.GroupID, "typing", map[string]any{
					"chatType":    "anonymousGroup",
					"groupId":     payload.GroupID,
					"senderAlias": alias,
					"isTyping":    payload.IsTyping,
				})
			}
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
