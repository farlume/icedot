package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestInvites(t *testing.T) {
	st := openTest(t)
	ctx := context.Background()
	inv, err := st.CreateInvite(ctx, 2, time.Hour, "n")
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Code) != 8 || NormalizeInvite(inv.Display()) != inv.Code {
		t.Fatalf("code %q display %q", inv.Code, inv.Display())
	}
	if _, err := st.CreateUserWithInvite(ctx, "u1", "", "h", inv.Code); err != nil {
		t.Fatal(err)
	}
	// A taken username does not use up the code.
	if _, err := st.CreateUserWithInvite(ctx, "u1", "", "h", inv.Code); !errors.Is(err, ErrConflict) {
		t.Fatalf("dup: %v", err)
	}
	if _, err := st.CreateUserWithInvite(ctx, "u2", "", "h", inv.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUserWithInvite(ctx, "u3", "", "h", inv.Code); !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("exhausted: %v", err)
	}
	old, _ := st.CreateInvite(ctx, 5, time.Nanosecond, "")
	time.Sleep(2 * time.Millisecond)
	if _, err := st.CreateUserWithInvite(ctx, "u4", "", "h", old.Code); !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("expired: %v", err)
	}
	rv, _ := st.CreateInvite(ctx, 5, 0, "")
	if err := st.RevokeInvite(ctx, rv.Display()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUserWithInvite(ctx, "u5", "", "h", rv.Code); !errors.Is(err, ErrInvalidInvite) {
		t.Fatalf("revoked: %v", err)
	}
	list, _ := st.Invites(ctx)
	if len(list) != 3 {
		t.Fatalf("list: %d", len(list))
	}
}
