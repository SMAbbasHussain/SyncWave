package handlers

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"syncwave/backend/internal/cache"
	"syncwave/backend/internal/config"
	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/realtime"
	"syncwave/backend/internal/storage"
	"syncwave/backend/internal/store"
)

// Server wires together all stores, caches, WebSocket hub, media storage, and HTTP handlers.
type Server struct {
	cfg     *config.Config
	store   *store.Store
	cache   *cache.Cache
	media   *storage.LocalMediaStore
	auth    *middleware.AuthManager
	hub     *realtime.Hub
	limiter *middleware.RateLimiter
	client  *http.Client
}

// NewServer constructs a fully wired SyncWave HTTP + WebSocket server.
func NewServer(cfg *config.Config, st *store.Store, ca *cache.Cache, ms *storage.LocalMediaStore, auth *middleware.AuthManager, hub *realtime.Hub) *Server {
	s := &Server{
		cfg:     cfg,
		store:   st,
		cache:   ca,
		media:   ms,
		auth:    auth,
		hub:     hub,
		limiter: middleware.NewRateLimiter(cfg.RateLimitMax, cfg.RateLimitWindow),
		client:  &http.Client{Timeout: 45 * time.Second},
	}
	hub.OnPresenceChange = func(userID string, friendIDs []string) {
		ca.Delete("user:" + userID)
		for _, fid := range friendIDs {
			ca.Delete("friends:" + fid)
			ca.DeletePrefix("convs:" + fid + ":")
		}
	}
	return s
}

// Handler returns the complete middleware-wrapped HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	prot := func(h http.HandlerFunc) http.Handler {
		return s.auth.RequireAuth(h)
	}

	// Health & config
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/auth/config", s.handleAuthConfig)

	// WebSocket endpoint
	mux.HandleFunc("GET /ws", s.hub.ServeWS)

	// Local static uploads with aggressive browser caching (content-addressed filenames)
	mux.HandleFunc("GET /uploads/{filename}", s.handleServeUpload)

	// Auth routes
	mux.HandleFunc("POST /api/auth/signup", s.handleSignup)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/verify-recaptcha", s.handleVerifyRecaptcha)
	mux.Handle("GET /api/auth/logout", prot(s.handleLogout))
	mux.Handle("POST /api/auth/logout", prot(s.handleLogout))
	mux.HandleFunc("GET /api/auth/google", s.handleGoogleStart)
	mux.HandleFunc("GET /api/auth/google/callback", s.handleGoogleCallback)

	// User routes
	mux.Handle("GET /api/users/me", prot(s.handleGetCurrentUser))
	mux.Handle("GET /api/users", prot(s.handleGetCurrentUser))
	mux.Handle("GET /api/users/blocked", prot(s.handleGetBlockedUsers))
	mux.Handle("PUT /api/users/profile", prot(s.handleUpdateProfile))
	mux.Handle("POST /api/users/block/{userId}", prot(s.handleBlockUser))
	mux.Handle("POST /api/users/unblock/{userId}", prot(s.handleUnblockUser))
	mux.Handle("GET /api/users/search", prot(s.handleSearchUsers))
	mux.Handle("PATCH /api/users/heartbeat", prot(s.handleHeartbeat))

	// Friend routes
	mux.Handle("GET /api/friends", prot(s.handleGetFriends))
	mux.Handle("POST /api/friends/requests", prot(s.handleSendFriendRequest))
	mux.Handle("POST /api/friends/requests/{requestId}/accept", prot(s.handleAcceptFriendRequest))
	mux.Handle("POST /api/friends/requests/{requestId}/decline", prot(s.handleDeclineFriendRequest))
	mux.Handle("DELETE /api/friends/requests/{requestId}", prot(s.handleCancelFriendRequest))
	mux.Handle("GET /api/friends/requests/incoming", prot(s.handleGetIncomingRequests))
	mux.Handle("GET /api/friends/requests/outgoing", prot(s.handleGetOutgoingRequests))
	mux.Handle("DELETE /api/friends/{friendId}", prot(s.handleRemoveFriend))

	// Private chat routes
	mux.Handle("GET /api/chat/messages/allconversations", prot(s.handleGetAllConversations))
	mux.Handle("POST /api/chat/initialize", prot(s.handleInitializeChat))
	mux.Handle("POST /api/chat/messages", prot(s.handleSendMessage))
	mux.Handle("GET /api/chat/messages/conversations/{userId}", prot(s.handleGetConversation))
	mux.Handle("PUT /api/chat/messages/{senderId}/read", prot(s.handleMarkMessagesAsRead))
	mux.Handle("DELETE /api/chat/{a}/{b}", prot(s.handleChatDeleteDispatch))
	mux.Handle("POST /api/chat/messages/{messageId}/reactions", prot(s.handleAddReaction))
	mux.Handle("DELETE /api/chat/messages/{messageId}/reactions", prot(s.handleRemoveReaction))
	mux.Handle("GET /api/chat/{chatId}/other-participant", prot(s.handleGetOtherParticipant))
	mux.Handle("GET /api/chat/{chatId}/messages", prot(s.handleGetChatMessages))
	mux.Handle("PUT /api/chat/{chatId}/activity", prot(s.handleUpdateChatActivity))
	mux.Handle("PUT /api/chat/{chatId}/settings", prot(s.handleUpdateChatSettings))
	mux.Handle("DELETE /api/chat/{chatId}", prot(s.handleDeactivateChat))
	mux.Handle("GET /api/chat/{chatId}", prot(s.handleGetChatByID))

	// Group routes
	mux.Handle("POST /api/groups", prot(s.handleCreateGroup))
	mux.Handle("GET /api/groups", prot(s.handleGetUserGroups))
	mux.Handle("GET /api/groups/{groupId}", prot(s.handleGetGroupDetails))
	mux.Handle("PUT /api/groups/{groupId}", prot(s.handleUpdateGroupInfo))
	mux.Handle("POST /api/groups/{groupId}/join-requests", prot(s.handleGroupJoinRequest))
	mux.Handle("POST /api/groups/{groupId}/members", prot(s.handleAddGroupMember))
	mux.Handle("DELETE /api/groups/{groupId}/members/{userId}", prot(s.handleRemoveGroupMember))
	mux.Handle("PUT /api/groups/{groupId}/members/role", prot(s.handleUpdateGroupMemberRole))
	mux.Handle("POST /api/groups/{groupId}/leave", prot(s.handleLeaveGroup))
	mux.Handle("POST /api/groups/{groupId}/pin", prot(s.handlePinMessage))
	mux.Handle("DELETE /api/groups/{groupId}/pin/{messageId}", prot(s.handleUnpinMessage))
	mux.Handle("PUT /api/groups/{groupId}/mute", prot(s.handleToggleGroupMute))
	mux.Handle("DELETE /api/groups/{groupId}/messages", prot(s.handleClearGroupMessages))

	// Group message routes
	mux.Handle("POST /api/group-messages", prot(s.handleSendGroupMessage))
	mux.Handle("GET /api/group-messages/{groupId}", prot(s.handleGetGroupMessages))
	mux.Handle("POST /api/group-messages/{groupId}/read", prot(s.handleMarkGroupMessagesRead))
	mux.Handle("DELETE /api/group-messages/{messageId}", prot(s.handleDeleteGroupMessage))
	mux.Handle("POST /api/group-messages/{messageId}/reactions", prot(s.handleAddGroupMessageReaction))
	mux.Handle("DELETE /api/group-messages/{messageId}/reactions", prot(s.handleRemoveGroupMessageReaction))

	// Anonymous group routes
	mux.Handle("GET /api/anonymous-groups", prot(s.handleListAnonymousGroups))
	mux.Handle("POST /api/anonymous-groups", prot(s.handleCreateAnonymousGroup))
	mux.Handle("POST /api/anonymous-groups/message", prot(s.handleSendAnonymousMessage))
	mux.Handle("POST /api/anonymous-groups/{id}/leave", prot(s.handleLeaveAnonymousGroup))
	mux.Handle("DELETE /api/anonymous-groups/{id}/messages", prot(s.handleClearAnonymousMessages))
	mux.Handle("GET /api/anonymous-groups/{id}", prot(s.handleGetAnonymousGroupByID))
	mux.Handle("DELETE /api/anonymous-groups/{id}", prot(s.handleDeleteAnonymousGroup))

	// AI chat routes
	mux.Handle("GET /api/ai/conversation", prot(s.handleGetAIConversation))
	mux.Handle("POST /api/ai/conversation/save", prot(s.handleSaveAIMessage))
	mux.Handle("DELETE /api/ai/conversation", prot(s.handleClearAIConversation))
	mux.Handle("POST /api/ai/complete", prot(s.handleAICompletion))
	mux.Handle("POST /api/ai/complete/stream", prot(s.handleAIStreamCompletion))

	// Push notification routes
	mux.HandleFunc("GET /api/notifications/vapid-public-key", s.handleGetVAPIDPublicKey)
	mux.Handle("POST /api/notifications/subscribe", prot(s.handleSubscribePush))
	mux.Handle("POST /api/notifications/unsubscribe", prot(s.handleUnsubscribePush))

	// Catch-all JSON 404 for unknown /api paths
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteError(w, http.StatusNotFound, "Not Found")
	})

	// Optional single-binary local SPA serving when STATIC_DIR is configured
	if s.cfg.StaticDir != "" {
		mux.HandleFunc("/", s.handleSPAFallback)
	}

	// Wrap middleware stack (outermost executes first)
	var h http.Handler = mux
	h = stripTrailingSlash(h)
	h = middleware.Gzip(h)
	h = s.limiter.Middleware(h)
	h = middleware.CORS(s.cfg.ClientURLs)(h)
	h = middleware.SecurityHeaders(h)
	h = middleware.Recover(h)
	return h
}

func stripTrailingSlash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) > 1 && strings.HasSuffix(r.URL.Path, "/") {
			r2 := r.Clone(r.Context())
			r2.URL.Path = strings.TrimRight(r.URL.Path, "/")
			next.ServeHTTP(w, r2)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	if err := s.store.Ping(r.Context()); err != nil {
		dbStatus = "error"
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"status":     "OK",
		"engine":     "go",
		"db":         dbStatus,
		"wsClients":  s.hub.ConnectedCount(),
		"cache":      s.cache.Stats(),
		"timestamp":  time.Now().UTC(),
	})
}

func (s *Server) handleServeUpload(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("filename"))
	if name == "" || name == "." || strings.Contains(name, "..") {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid filename")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; sandbox")
	http.ServeFile(w, r, filepath.Join(s.media.Dir(), name))
}

func (s *Server) handleSPAFallback(w http.ResponseWriter, r *http.Request) {
	cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if cleanPath == "." || cleanPath == "" {
		cleanPath = "index.html"
	}
	fullPath := filepath.Join(s.cfg.StaticDir, cleanPath)
	// Ensure resolved path stays within StaticDir.
	absBase, err1 := filepath.Abs(s.cfg.StaticDir)
	absTarget, err2 := filepath.Abs(fullPath)
	if err1 != nil || err2 != nil || !strings.HasPrefix(absTarget, absBase) {
		http.NotFound(w, r)
		return
	}
	if info, err := os.Stat(absTarget); err == nil && !info.IsDir() {
		if strings.HasPrefix(r.URL.Path, "/static/") || strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFile(w, r, absTarget)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(absBase, "index.html"))
}

func (s *Server) invalidateUserCache(userID string) {
	s.cache.Delete("user:" + userID)
	s.cache.Delete("friends:" + userID)
	s.cache.DeletePrefix("convs:" + userID + ":")
	s.cache.Delete("groups:" + userID)
}
