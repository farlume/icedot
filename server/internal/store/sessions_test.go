package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestBotSessionsAndLegacyMigration(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	u, err := st.CreateUserWithInvite(ctx, "alice", "Alice", "hash", "")
	if err != nil {
		t.Fatal(err)
	}
	dev, _, err := st.CreateDevice(ctx, u.ID, "Mac", "darwin/arm64", "mac.local", "/Users/alice")
	if err != nil {
		t.Fatal(err)
	}
	bot, err := st.CreateBot(ctx, u.ID, BotInput{
		Name: "Coder", Shape: "round", Color: "#3B6FE0", DeviceID: dev.ID, Provider: "claude",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate legacy message with empty session_id.
	if err := st.SetDeviceSession(ctx, bot.ID, "claude-legacy-sess"); err != nil {
		t.Fatal(err)
	}
	legacyMsg := &Message{BotID: bot.ID, Role: "user", Text: "legacy hello", Status: StatusComplete}
	if err := st.InsertMessage(ctx, legacyMsg); err != nil {
		t.Fatal(err)
	}

	// EnsureDefaultSession migrates legacy message and legacy provider session.
	def, err := st.EnsureDefaultSession(ctx, bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	if def.DeviceSession != "claude-legacy-sess" {
		t.Fatalf("expected legacy device session preserved, got %q", def.DeviceSession)
	}
	if def.MessageCount != 1 {
		t.Fatalf("expected 1 migrated message, got %d", def.MessageCount)
	}

	// Create a second session and verify message isolation.
	s2, err := st.CreateBotSession(ctx, bot.ID, "重构分支", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertMessage(ctx, &Message{BotID: bot.ID, SessionID: s2.ID, Role: "user", Text: "thread 2", Status: StatusComplete}); err != nil {
		t.Fatal(err)
	}
	m1, _, err := st.MessagesInSession(ctx, bot.ID, def.ID, "", 20)
	if err != nil || len(m1) != 1 || m1[0].Text != "legacy hello" {
		t.Fatalf("session 1 mismatch: %+v, err=%v", m1, err)
	}
	m2, _, err := st.MessagesInSession(ctx, bot.ID, s2.ID, "", 20)
	if err != nil || len(m2) != 1 || m2[0].Text != "thread 2" {
		t.Fatalf("session 2 mismatch: %+v, err=%v", m2, err)
	}

	// Delete active session s2 -> falls back cleanly to def.
	nextActive, err := st.DeleteBotSession(ctx, bot.ID, s2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if nextActive != def.ID {
		t.Fatalf("expected fallback active session %s, got %s", def.ID, nextActive)
	}

	// Verify cleanup helpers run without error.
	if _, err := st.CleanupExpiredPairings(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CleanupOrphanedFiles(ctx, time.Hour); err != nil {
		t.Fatal(err)
	}
}
