package store

import (
	"context"
	"testing"
	"time"

	"syncwave/backend/internal/models"
)

func TestStore_FriendsChatsGroupsAndAnonymous(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	alice := &models.User{Username: "alice", Email: "alice@test.local", Status: "online"}
	bob := &models.User{Username: "bob", Email: "bob@test.local", Status: "offline"}
	carol := &models.User{Username: "carol", Email: "carol@test.local", Status: "online"}
	for _, u := range []*models.User{alice, bob, carol} {
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
	}

	// Friend request + atomic accept.
	fr, err := st.SendFriendRequest(ctx, alice.ID, bob.ID)
	if err != nil {
		t.Fatalf("SendFriendRequest: %v", err)
	}
	senderID, err := st.AcceptFriendRequest(ctx, fr.ID, bob.ID)
	if err != nil || senderID != alice.ID {
		t.Fatalf("AcceptFriendRequest: sender=%s err=%v", senderID, err)
	}
	friends, err := st.GetFriends(ctx, bob.ID)
	if err != nil || len(friends) != 1 || friends[0].Status != "online" {
		t.Fatalf("expected alice with status online in bob's friends, got %#v err=%v", friends, err)
	}

	// Private chat: send messages, check single-query aggregation, reactions & IDOR protection, per-user mute, disappearing TTL.
	msg1, chat, err := st.SendMessage(ctx, alice.ID, bob.ID, "Hello Bob", nil)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if _, _, err := st.SendMessage(ctx, alice.ID, bob.ID, "Second message", nil); err != nil {
		t.Fatalf("SendMessage 2: %v", err)
	}

	convs, hasMore, err := st.GetAllConversations(ctx, bob.ID, 1, 20)
	if err != nil || hasMore || len(convs) != 1 {
		t.Fatalf("GetAllConversations: len=%d hasMore=%v err=%v", len(convs), hasMore, err)
	}
	if convs[0].UnreadCount != 2 || convs[0].LastMessage == nil || convs[0].LastMessage.Content != "Second message" {
		t.Fatalf("unexpected conversation summary: %+v", convs[0])
	}

	// Carol must NOT be able to add or remove reactions on Alice<->Bob's message (fixes IDOR!).
	if _, _, _, err := st.AddMessageReaction(ctx, msg1.ID, carol.ID, "👍"); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for non-participant reaction, got %v", err)
	}
	if _, _, reactions, err := st.AddMessageReaction(ctx, msg1.ID, bob.ID, "🔥"); err != nil || len(reactions) != 1 {
		t.Fatalf("bob reaction failed: %#v err=%v", reactions, err)
	}
	if _, _, _, err := st.RemoveMessageReaction(ctx, msg1.ID, carol.ID, "🔥"); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for non-participant removeReaction, got %v", err)
	}

	// Per-user mute: Bob mutes, Alice must remain unmuted.
	muteTrue := true
	if _, err := st.UpdateChatSettings(ctx, chat.ID, bob.ID, &muteTrue, nil, nil); err != nil {
		t.Fatalf("UpdateChatSettings: %v", err)
	}
	bobMuted, _ := st.IsChatMutedForUser(ctx, chat.ID, bob.ID)
	aliceMuted, _ := st.IsChatMutedForUser(ctx, chat.ID, alice.ID)
	if !bobMuted || aliceMuted {
		t.Fatalf("expected bobMuted=true aliceMuted=false, got %v/%v", bobMuted, aliceMuted)
	}

	// Disappearing messages TTL purge.
	disOn := true
	durMs := int64(10)
	if _, err := st.UpdateChatSettings(ctx, chat.ID, alice.ID, nil, &disOn, &durMs); err != nil {
		t.Fatalf("enable disappearing: %v", err)
	}
	if _, _, err := st.SendMessage(ctx, alice.ID, bob.ID, "ephemeral", nil); err != nil {
		t.Fatalf("send ephemeral: %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	purged, err := st.PurgeExpiredMessages(ctx)
	if err != nil || purged != 1 {
		t.Fatalf("expected 1 purged message, got %d err=%v", purged, err)
	}

	// Groups: deduplicated members, chronological messages, last-admin guard.
	grp, err := st.CreateGroup(ctx, alice.ID, "Core Team", "Devs", "", []string{alice.ID, bob.ID, bob.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if len(grp.Members) != 2 {
		t.Fatalf("expected 2 deduplicated members, got %d", len(grp.Members))
	}
	if _, err := st.LeaveGroup(ctx, grp.ID, alice.ID); err != ErrInvalidInput {
		t.Fatalf("expected ErrInvalidInput when sole admin tries to leave non-empty group, got %v", err)
	}
	if _, _, err := st.SendGroupMessage(ctx, grp.ID, alice.ID, "msg A", nil, nil); err != nil {
		t.Fatalf("SendGroupMessage A: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, _, err := st.SendGroupMessage(ctx, grp.ID, bob.ID, "msg B", nil, nil); err != nil {
		t.Fatalf("SendGroupMessage B: %v", err)
	}
	gmsgs, err := st.GetGroupMessages(ctx, grp.ID, bob.ID, 1, 50)
	if err != nil || len(gmsgs) != 2 || gmsgs[0].Content != "msg A" || gmsgs[1].Content != "msg B" {
		t.Fatalf("expected chronological [msg A, msg B], got %#v err=%v", gmsgs, err)
	}

	// Anonymous group creator-only delete + empty temporary auto-delete.
	anon, err := st.CreateAnonymousGroup(ctx, alice.ID, "Late Night", "Chat", "Random Chats", "", true)
	if err != nil {
		t.Fatalf("CreateAnonymousGroup: %v", err)
	}
	if err := st.DeleteAnonymousGroup(ctx, anon.ID, bob.ID); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden when non-creator deletes anonymous group, got %v", err)
	}
	deleted, err := st.SyncAnonymousGroupCount(ctx, anon.ID, 0, true)
	if err != nil || !deleted {
		t.Fatalf("expected empty temp anonymous group to auto-delete, deleted=%v err=%v", deleted, err)
	}
}
