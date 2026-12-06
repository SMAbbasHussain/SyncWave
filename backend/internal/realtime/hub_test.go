package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/models"
	"syncwave/backend/internal/store"
)

func dialTestWS(t *testing.T, serverURL, token string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/ws?token=" + token
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	// Consume initial connected frame.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read connected frame: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(msg, &env); err != nil || env.Event != "connected" {
		t.Fatalf("expected connected frame, got %s", string(msg))
	}
	return conn
}

func TestHub_PresenceAndAnonymousRoomLifecycle(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	alice := &models.User{Username: "alice", Email: "alice@ws.local"}
	bob := &models.User{Username: "bob", Email: "bob@ws.local"}
	_ = st.CreateUser(ctx, alice)
	_ = st.CreateUser(ctx, bob)

	fr, _ := st.SendFriendRequest(ctx, alice.ID, bob.ID)
	_, _ = st.AcceptFriendRequest(ctx, fr.ID, bob.ID)

	auth := middleware.NewAuthManager("ws-test-secret-0123456789abcdef0123", time.Hour, st)
	hub := NewHub(st, auth, "ws-test-secret-0123456789abcdef0123", []string{"*"})

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	aliceTok, _ := auth.GenerateToken(alice.ID)
	bobTok, _ := auth.GenerateToken(bob.ID)

	connA := dialTestWS(t, srv.URL, aliceTok)
	defer connA.Close()

	// Multi-device check: Alice opens 2nd tab -> still online when tab 1 closes.
	connA2 := dialTestWS(t, srv.URL, aliceTok)
	defer connA2.Close()

	if !hub.IsUserOnline(alice.ID) {
		t.Fatalf("expected alice online")
	}

	// Bob connects -> Alice should receive presenceUpdate online.
	connB := dialTestWS(t, srv.URL, bobTok)
	defer connB.Close()

	_ = connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := connA.ReadMessage()
	if err != nil {
		t.Fatalf("expected presenceUpdate for bob: %v", err)
	}
	if !strings.Contains(string(raw), `"presenceUpdate"`) || !strings.Contains(string(raw), `"online"`) {
		t.Fatalf("unexpected frame: %s", string(raw))
	}

	// Anonymous group isolation & auto-delete when last member leaves.
	anon, err := st.CreateAnonymousGroup(ctx, alice.ID, "Temp Room", "Test", "Random Chats", "", true)
	if err != nil {
		t.Fatalf("CreateAnonymousGroup: %v", err)
	}

	joinFrame, _ := json.Marshal(Envelope{Event: "joinAnonymousGroup", Data: anon.ID})
	if err := connA.WriteMessage(websocket.TextMessage, joinFrame); err != nil {
		t.Fatalf("join write: %v", err)
	}

	// Joining twice from same socket must be idempotent (count == 1, NOT 2).
	if err := connA.WriteMessage(websocket.TextMessage, joinFrame); err != nil {
		t.Fatalf("duplicate join write: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.ActiveAnonymousCount(anon.ID) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := hub.ActiveAnonymousCount(anon.ID); got != 1 {
		t.Fatalf("expected active count 1, got %d", got)
	}

	// Opaque identity must NEVER contain real userID or username.
	tok, alias := hub.AnonymousIdentity(anon.ID, alice.ID)
	if strings.Contains(tok, alice.ID) || strings.Contains(strings.ToLower(alias), "alice") {
		t.Fatalf("anonymous identity leaked real user info: tok=%s alias=%s", tok, alias)
	}

	// Leave anonymous group -> temp room becomes empty and must auto-delete from DB!
	leaveFrame, _ := json.Marshal(Envelope{Event: "leaveAnonymousGroup"})
	if err := connA.WriteMessage(websocket.TextMessage, leaveFrame); err != nil {
		t.Fatalf("leave write: %v", err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := st.GetAnonymousGroupByID(ctx, anon.ID); err == store.ErrNotFound {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, err := st.GetAnonymousGroupByID(ctx, anon.ID); err != store.ErrNotFound {
		t.Fatalf("expected temporary anonymous group to auto-delete when empty, got err=%v", err)
	}
}
