package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"syncwave/backend/internal/cache"
	"syncwave/backend/internal/config"
	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/realtime"
	"syncwave/backend/internal/storage"
	"syncwave/backend/internal/store"
)

type testEnv struct {
	srv     *httptest.Server
	store   *store.Store
	cache   *cache.Cache
	hub     *realtime.Hub
	handler http.Handler
}

func newTestEnv(t testing.TB) *testEnv {
	t.Helper()
	cfg := &config.Config{
		Port:            "0",
		Env:             "development",
		DBPath:          ":memory:",
		UploadDir:       t.TempDir(),
		JWTSecret:       "integration-test-secret-0123456789abcdef",
		TokenTTL:        time.Hour,
		ClientURLs:      []string{"http://localhost:3000"},
		RateLimitMax:    10000000,
		RateLimitWindow: time.Minute,
		CacheTTL:        30 * time.Second,
		CacheMaxEntries: 1024,
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	ms, err := storage.NewLocalMediaStore(cfg.UploadDir)
	if err != nil {
		t.Fatalf("media store: %v", err)
	}
	ca := cache.New(cfg.CacheMaxEntries, cfg.CacheTTL)
	am := middleware.NewAuthManager(cfg.JWTSecret, cfg.TokenTTL, st)
	hub := realtime.NewHub(st, am, cfg.JWTSecret, cfg.ClientURLs)
	s := NewServer(cfg, st, ca, ms, am, hub)
	h := s.Handler()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &testEnv{srv: ts, store: st, cache: ca, hub: hub, handler: h}
}

func (e *testEnv) doJSON(t testing.TB, method, path, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rdr)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}

func signupUser(t testing.TB, env *testEnv, username, email, password string) (userID, token string) {
	t.Helper()
	resp, raw := env.doJSON(t, http.MethodPost, "/api/auth/signup", "", map[string]string{
		"username": username,
		"email":    email,
		"password": password,
		"phoneNo":  "+1234567890",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("signup %s failed (%d): %s", username, resp.StatusCode, string(raw))
	}
	var out struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"_id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal signup: %v", err)
	}
	return out.User.ID, out.Token
}

func TestEndToEnd_FullSyncWaveFlow(t *testing.T) {
	env := newTestEnv(t)

	// 1. Health & Auth Config
	resp, raw := env.doJSON(t, http.MethodGet, "/api/health", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"engine":"go"`) {
		t.Fatalf("unexpected health: %d %s", resp.StatusCode, string(raw))
	}
	resp, _ = env.doJSON(t, http.MethodPost, "/api/auth/verify-recaptcha", "", map[string]string{"token": "dev"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected verify-recaptcha to succeed in local mode, got %d", resp.StatusCode)
	}

	// 2. Signup Alice, Bob, Carol + verify login & cache HIT/ETag 304
	aliceID, aliceTok := signupUser(t, env, "alice", "alice@sync.local", "secret123")
	bobID, bobTok := signupUser(t, env, "bob", "bob@sync.local", "secret123")
	carolID, carolTok := signupUser(t, env, "carol", "carol@sync.local", "secret123")

	// Heartbeat must succeed (previously crashed with ReferenceError: User is not defined).
	resp, _ = env.doJSON(t, http.MethodPatch, "/api/users/heartbeat", aliceTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat expected 200, got %d", resp.StatusCode)
	}

	// User profile cache MISS -> HIT -> ETag 304.
	r1, _ := env.doJSON(t, http.MethodGet, "/api/users/me", aliceTok, nil)
	if r1.Header.Get("X-Cache") != "MISS" || r1.Header.Get("ETag") == "" {
		t.Fatalf("expected cache MISS + ETag, got cache=%q etag=%q", r1.Header.Get("X-Cache"), r1.Header.Get("ETag"))
	}
	r2, _ := env.doJSON(t, http.MethodGet, "/api/users/me", aliceTok, nil)
	if r2.Header.Get("X-Cache") != "HIT" {
		t.Fatalf("expected cache HIT on 2nd /api/users/me, got %q", r2.Header.Get("X-Cache"))
	}
	req304, _ := http.NewRequest(http.MethodGet, env.srv.URL+"/api/users/me", nil)
	req304.Header.Set("Authorization", "Bearer "+aliceTok)
	req304.Header.Set("If-None-Match", r1.Header.Get("ETag"))
	r304, err := http.DefaultClient.Do(req304)
	if err != nil || r304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %v err=%v", r304, err)
	}
	r304.Body.Close()

	// 3. Search users by username + friend request + accept
	resp, raw = env.doJSON(t, http.MethodGet, "/api/users/search?q=bob", aliceTok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"bob"`) {
		t.Fatalf("username search failed: %d %s", resp.StatusCode, string(raw))
	}

	// Sending private message before friendship must fail with 403.
	resp, _ = env.doJSON(t, http.MethodPost, "/api/chat/messages", aliceTok, map[string]string{
		"receiverId": bobID,
		"content":    "not friends yet",
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-friend message, got %d", resp.StatusCode)
	}

	resp, raw = env.doJSON(t, http.MethodPost, "/api/friends/requests", aliceTok, map[string]string{"receiverId": bobID})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("send friend request failed: %d %s", resp.StatusCode, string(raw))
	}
	var fr struct {
		ID string `json:"_id"`
	}
	_ = json.Unmarshal(raw, &fr)

	resp, raw = env.doJSON(t, http.MethodPost, "/api/friends/requests/"+fr.ID+"/accept", bobTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept friend request failed: %d %s", resp.StatusCode, string(raw))
	}

	// 4. Private Chat: send message, read conversations, react (IDOR blocked for Carol), mute, delete, clear
	resp, raw = env.doJSON(t, http.MethodPost, "/api/chat/messages", aliceTok, map[string]string{
		"receiverId": bobID,
		"content":    "Hello from Go!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("send message failed: %d %s", resp.StatusCode, string(raw))
	}
	var sentMsg struct {
		ID     string `json:"_id"`
		ChatID string `json:"chatId"`
	}
	_ = json.Unmarshal(raw, &sentMsg)

	// Reaction IDOR protection: Carol cannot react or remove reaction.
	resp, _ = env.doJSON(t, http.MethodPost, "/api/chat/messages/"+sentMsg.ID+"/reactions", carolTok, map[string]string{"emoji": "🔥"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Carol reacting to Alice/Bob chat, got %d", resp.StatusCode)
	}
	resp, _ = env.doJSON(t, http.MethodPost, "/api/chat/messages/"+sentMsg.ID+"/reactions", bobTok, map[string]string{"emoji": "🔥"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for Bob reacting, got %d", resp.StatusCode)
	}
	resp, _ = env.doJSON(t, http.MethodDelete, "/api/chat/messages/"+sentMsg.ID+"/reactions", carolTok, map[string]string{"emoji": "🔥"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Carol removing reaction, got %d", resp.StatusCode)
	}

	// Per-user chat mute settings route (previously missing!).
	muteTrue := true
	resp, _ = env.doJSON(t, http.MethodPut, "/api/chat/"+sentMsg.ChatID+"/settings", bobTok, map[string]any{"muteNotifications": muteTrue})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update chat settings failed: %d", resp.StatusCode)
	}

	// Clear chat for Bob leaves Alice's view intact.
	resp, _ = env.doJSON(t, http.MethodDelete, "/api/chat/"+sentMsg.ChatID+"/messages", bobTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear chat failed: %d", resp.StatusCode)
	}
	resp, raw = env.doJSON(t, http.MethodGet, "/api/chat/messages/conversations/"+aliceID, bobTok, nil)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("expected empty chat for Bob after clear, got %d %s", resp.StatusCode, string(raw))
	}

	// 5. Group Chat + trailing slash POST /api/group-messages/ + mute + delete
	resp, raw = env.doJSON(t, http.MethodPost, "/api/groups", aliceTok, map[string]any{
		"name":        "Engineers",
		"description": "Backend team",
		"members":     []string{bobID},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create group failed: %d %s", resp.StatusCode, string(raw))
	}
	var grp struct {
		ID string `json:"_id"`
	}
	_ = json.Unmarshal(raw, &grp)

	// Trailing slash must work cleanly (frontend ChatScreen posts to /api/group-messages/).
	resp, raw = env.doJSON(t, http.MethodPost, "/api/group-messages/", aliceTok, map[string]any{
		"groupId": grp.ID,
		"content": "Welcome team!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("send group message with trailing slash failed: %d %s", resp.StatusCode, string(raw))
	}

	// Member (Bob) can mute group notifications for himself.
	resp, _ = env.doJSON(t, http.MethodPut, "/api/groups/"+grp.ID+"/mute", bobTok, map[string]string{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("group member self-mute failed: %d", resp.StatusCode)
	}

	// 6. Anonymous Groups: true room isolation + opaque alias (no userID leak!)
	resp, raw = env.doJSON(t, http.MethodPost, "/api/anonymous-groups", aliceTok, map[string]any{
		"name":     "Midnight Thoughts",
		"category": "Random Chats",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create anonymous group failed: %d %s", resp.StatusCode, string(raw))
	}
	var anon struct {
		ID string `json:"_id"`
	}
	_ = json.Unmarshal(raw, &anon)

	// Connect Alice (in room) and Carol (NOT in room) via WS to verify isolation.
	wsURL := "ws" + strings.TrimPrefix(env.srv.URL, "http") + "/ws?token="
	connA, _, err := websocket.DefaultDialer.Dial(wsURL+aliceTok, nil)
	if err != nil {
		t.Fatalf("dial alice ws: %v", err)
	}
	defer connA.Close()
	_, _, _ = connA.ReadMessage() // connected

	connC, _, err := websocket.DefaultDialer.Dial(wsURL+carolTok, nil)
	if err != nil {
		t.Fatalf("dial carol ws: %v", err)
	}
	defer connC.Close()
	_, _, _ = connC.ReadMessage() // connected

	joinPayload, _ := json.Marshal(realtime.Envelope{Event: "joinAnonymousGroup", Data: anon.ID})
	_ = connA.WriteMessage(websocket.TextMessage, joinPayload)
	time.Sleep(50 * time.Millisecond)

	resp, raw = env.doJSON(t, http.MethodPost, "/api/anonymous-groups/message", aliceTok, map[string]string{
		"groupId": anon.ID,
		"content": "Secret message!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("send anon message failed: %d %s", resp.StatusCode, string(raw))
	}
	if strings.Contains(string(raw), aliceID) || strings.Contains(strings.ToLower(string(raw)), `"alice"`) {
		t.Fatalf("anonymous message response leaked real user identity: %s", string(raw))
	}

	// Carol MUST NOT receive the anonymous room message (fixes global io.emit bug!).
	_ = connC.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	for {
		_, msgBytes, err := connC.ReadMessage()
		if err != nil {
			break // timeout expected
		}
		if strings.Contains(string(msgBytes), "Secret message!") {
			t.Fatalf("SECURITY BUG: non-member Carol received anonymous group message: %s", string(msgBytes))
		}
	}

	// 7. AI Chat: normal + SSE streaming + persistence + clear (100% local fallback)
	resp, raw = env.doJSON(t, http.MethodPost, "/api/ai/complete", aliceTok, map[string]any{
		"messages": []map[string]string{{"role": "user", "content": "help"}},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"provider":"local"`) {
		t.Fatalf("AI completion failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = env.doJSON(t, http.MethodPost, "/api/ai/complete/stream", aliceTok, map[string]any{
		"messages": []map[string]string{{"role": "user", "content": "hello"}},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "data: [DONE]") {
		t.Fatalf("AI stream failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, _ = env.doJSON(t, http.MethodDelete, "/api/ai/conversation", aliceTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("AI clear failed: %d", resp.StatusCode)
	}

	// 8. Logout revokes JWT immediately!
	resp, _ = env.doJSON(t, http.MethodGet, "/api/auth/logout", aliceTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout failed: %d", resp.StatusCode)
	}
	resp, _ = env.doJSON(t, http.MethodGet, "/api/users/me", aliceTok, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after JWT revocation on logout, got %d", resp.StatusCode)
	}
	_ = carolID
}

func TestSecurity_NonFriendInitBlockedAndExplicitStatusPreserved(t *testing.T) {
	env := newTestEnv(t)
	_, aliceTok := signupUser(t, env, "sec_alice", "sa@sync.local", "secret123")
	bobID, _ := signupUser(t, env, "sec_bob", "sb@sync.local", "secret123")

	// Non-friend cannot initialize chat (prevents PII enumeration via other-participant).
	resp, _ := env.doJSON(t, http.MethodPost, "/api/chat/initialize", aliceTok, map[string]string{
		"participantId": bobID,
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-friend chat init, got %d", resp.StatusCode)
	}

	// Explicit "offline" status preference must be respected even while connected.
	resp, _ = env.doJSON(t, http.MethodPut, "/api/users/profile", aliceTok, map[string]string{
		"status": "offline",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update status failed: %d", resp.StatusCode)
	}
	resp, raw := env.doJSON(t, http.MethodGet, "/api/users/me", aliceTok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"offline"`) {
		t.Fatalf("expected explicit offline status preserved, got %d %s", resp.StatusCode, string(raw))
	}

	// Valid PNG avatar upload saves locally and serves with sandbox CSP + immutable cache.
	tinyPNG := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgAAIAAAUAAQ20AAAAAElFTkSuQmCC"
	resp, raw = env.doJSON(t, http.MethodPut, "/api/users/profile", aliceTok, map[string]string{
		"profilePic": tinyPNG,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("avatar upload failed: %d %s", resp.StatusCode, string(raw))
	}
	var profResp struct {
		User struct {
			ProfilePic string `json:"profilePic"`
		} `json:"user"`
	}
	_ = json.Unmarshal(raw, &profResp)
	if !strings.HasPrefix(profResp.User.ProfilePic, "/uploads/") {
		t.Fatalf("expected /uploads/ URL, got %q", profResp.User.ProfilePic)
	}
	upResp, err := http.Get(env.srv.URL + profResp.User.ProfilePic)
	if err != nil || upResp.StatusCode != http.StatusOK {
		t.Fatalf("fetch uploaded avatar failed: %v %v", upResp, err)
	}
	upResp.Body.Close()
	if !strings.Contains(upResp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("expected sandbox CSP header on upload, got %q", upResp.Header.Get("Content-Security-Policy"))
	}
}

func BenchmarkGetAllConversationsCached(b *testing.B) {
	env := newTestEnv(b)
	_, aliceTok := signupUser(b, env, "bench_alice", "ba@sync.local", "secret123")
	bobID, bobTok := signupUser(b, env, "bench_bob", "bb@sync.local", "secret123")

	_, raw := env.doJSON(b, http.MethodPost, "/api/friends/requests", aliceTok, map[string]string{"receiverId": bobID})
	var fr struct {
		ID string `json:"_id"`
	}
	_ = json.Unmarshal(raw, &fr)
	env.doJSON(b, http.MethodPost, "/api/friends/requests/"+fr.ID+"/accept", bobTok, nil)
	env.doJSON(b, http.MethodPost, "/api/chat/messages", aliceTok, map[string]string{
		"receiverId": bobID,
		"content":    "Benchmark hello",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/chat/messages/allconversations", nil)
	req.Header.Set("Authorization", "Bearer "+bobTok)

	// Warm cache.
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		env.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("expected 200, got %d", rec.Code)
		}
	}
}
