package store

import (
	"context"
	"testing"
	"time"

	"syncwave/backend/internal/models"
)

func TestStore_UsersAuthBlockAndSafeSearch(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	alice := &models.User{Username: "AliceDev", Email: "Alice@Example.com", PasswordHash: "hash1"}
	bob := &models.User{Username: "bob_builder", Email: "bob@example.com", PasswordHash: "hash2"}
	charlie := &models.User{Username: "charlie%wild", Email: "charlie@example.com", PasswordHash: "hash3"}

	for _, u := range []*models.User{alice, bob, charlie} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser(%s): %v", u.Username, err)
		}
	}

	// Case-insensitive lookup and conflict prevention.
	got, err := st.GetUserByEmail(ctx, "ALICE@EXAMPLE.COM")
	if err != nil || got.ID != alice.ID {
		t.Fatalf("expected case-insensitive email hit, got %v err=%v", got, err)
	}
	if err := st.CreateUser(ctx, &models.User{Username: "alicedev", Email: "other@example.com"}); err != ErrConflict {
		t.Fatalf("expected ErrConflict for duplicate case-insensitive username, got %v", err)
	}

	// Search by username AND email, plus safe % escaping (must NOT match all users!).
	res, err := st.SearchUsers(ctx, alice.ID, "bob_b", 10)
	if err != nil || len(res) != 1 || res[0].ID != bob.ID {
		t.Fatalf("expected bob from username search, got %#v err=%v", res, err)
	}
	wildRes, err := st.SearchUsers(ctx, alice.ID, "%", 10)
	if err != nil || len(wildRes) != 1 || wildRes[0].ID != charlie.ID {
		t.Fatalf("expected literal %% search to only match charlie%%wild, got %#v err=%v", wildRes, err)
	}

	// Block bob -> must exclude bob from search and show in blocked list.
	if err := st.BlockUser(ctx, alice.ID, bob.ID); err != nil {
		t.Fatalf("BlockUser: %v", err)
	}
	blocked, err := st.GetBlockedUsers(ctx, alice.ID)
	if err != nil || len(blocked) != 1 || blocked[0].ID != bob.ID {
		t.Fatalf("expected bob in blocked list, got %#v err=%v", blocked, err)
	}
	afterBlock, err := st.SearchUsers(ctx, alice.ID, "bob", 10)
	if err != nil || len(afterBlock) != 0 {
		t.Fatalf("expected blocked bob excluded from search, got %#v", afterBlock)
	}

	// Login attempts lockout at 5th attempt.
	for i := 1; i <= MaxLoginAttempts; i++ {
		la, err := st.RecordFailedLogin(ctx, alice.Email, "127.0.0.1", "test")
		if err != nil {
			t.Fatalf("RecordFailedLogin(%d): %v", i, err)
		}
		if i < MaxLoginAttempts && la.LockUntil != nil {
			t.Fatalf("unexpected early lock at attempt %d", i)
		}
		if i == MaxLoginAttempts && (la.LockUntil == nil || la.LockUntil.Before(time.Now().UTC())) {
			t.Fatalf("expected lock after %d attempts", MaxLoginAttempts)
		}
	}
	if err := st.ResetLoginAttempts(ctx, alice.Email); err != nil {
		t.Fatalf("ResetLoginAttempts: %v", err)
	}
	if _, err := st.GetLoginAttempt(ctx, alice.Email); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after reset, got %v", err)
	}
}
