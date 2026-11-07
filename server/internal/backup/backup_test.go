package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"icedot.local/server/internal/store"
)

func TestSnapshots(t *testing.T) {
	data := t.TempDir()
	st, err := store.Open(filepath.Join(data, "icedot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, err := st.CreateUser(ctx, "alice", "Alice", "x"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(data, "secret.key"), []byte("k"), 0o600)
	os.MkdirAll(filepath.Join(data, "files/ab"), 0o755)
	os.WriteFile(filepath.Join(data, "files/ab/f1"), []byte("one"), 0o644)
	os.MkdirAll(filepath.Join(data, "workspaces/b1"), 0o755)
	os.WriteFile(filepath.Join(data, "workspaces/b1/x.txt"), []byte("ws"), 0o644)
	os.Symlink("x.txt", filepath.Join(data, "workspaces/b1/link"))

	cfg := Config{DataDir: data, Dir: filepath.Join(data, "backups"), Keep: 2, Workspaces: true}
	first, err := Run(ctx, st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The copied database opens and has the user.
	cp, err := store.Open(filepath.Join(first, "icedot.db"))
	if err != nil {
		t.Fatal(err)
	}
	if u, err := cp.UserByUsername(ctx, "alice"); err != nil || u.DisplayName != "Alice" {
		t.Fatalf("user in backup: %v %v", u, err)
	}
	cp.Close()
	for _, p := range []string{"secret.key", "files/ab/f1", "workspaces/b1/x.txt"} {
		if _, err := os.Stat(filepath.Join(first, p)); err != nil {
			t.Fatal(err)
		}
	}
	if l, _ := os.Readlink(filepath.Join(first, "workspaces/b1/link")); l != "x.txt" {
		t.Fatal("symlink not kept")
	}

	// Unchanged files are hard-linked to the previous snapshot; changed ones
	// are copied, and changing the source later does not touch backups.
	time.Sleep(1100 * time.Millisecond) // snapshot names have one-second resolution
	os.WriteFile(filepath.Join(data, "workspaces/b1/x.txt"), []byte("changed"), 0o644)
	second, err := Run(ctx, st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(filepath.Join(first, "files/ab/f1"))
	b, _ := os.Stat(filepath.Join(second, "files/ab/f1"))
	if !os.SameFile(a, b) {
		t.Fatal("unchanged file should be hard-linked")
	}
	if got, _ := os.ReadFile(filepath.Join(first, "workspaces/b1/x.txt")); string(got) != "ws" {
		t.Fatalf("older snapshot changed: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(second, "workspaces/b1/x.txt")); string(got) != "changed" {
		t.Fatalf("new snapshot: %q", got)
	}

	// Only Keep snapshots stay.
	time.Sleep(1100 * time.Millisecond)
	if _, err := Run(ctx, st, cfg); err != nil {
		t.Fatal(err)
	}
	snaps, _ := List(cfg.Dir)
	if len(snaps) != 2 || snaps[0].Path != second {
		t.Fatalf("snapshots: %+v", snaps)
	}
	if !Inside(cfg.Dir, data) || Inside("/elsewhere", data) {
		t.Fatal("Inside")
	}
}
