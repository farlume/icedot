package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nightlume/icedot/server/internal/store"
)

func TestSnapshots(t *testing.T) {
	data := t.TempDir()
	st, err := store.Open(filepath.Join(data, "ice.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, err := st.CreateUser(ctx, "alice", "Alice", "x"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(data, "secret.key"), []byte("k"), 0o600)
	_ = os.MkdirAll(filepath.Join(data, "files/ab"), 0o755)
	_ = os.WriteFile(filepath.Join(data, "files/ab/f1"), []byte("one"), 0o644)

	cfg := Config{DataDir: data, Dir: filepath.Join(data, "backups"), Keep: 2}
	first, err := Run(ctx, st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := store.Open(filepath.Join(first, "ice.db"))
	if err != nil {
		t.Fatal(err)
	}
	if u, err := cp.UserByUsername(ctx, "alice"); err != nil || u.DisplayName != "Alice" {
		t.Fatalf("user in backup: %v %v", u, err)
	}
	cp.Close()
	for _, p := range []string{"secret.key", "files/ab/f1"} {
		if _, err := os.Stat(filepath.Join(first, p)); err != nil {
			t.Fatal(err)
		}
	}

	time.Sleep(1100 * time.Millisecond)
	_ = os.WriteFile(filepath.Join(data, "files/ab/f2"), []byte("two"), 0o644)
	second, err := Run(ctx, st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(filepath.Join(first, "files/ab/f1"))
	b, _ := os.Stat(filepath.Join(second, "files/ab/f1"))
	if !os.SameFile(a, b) {
		t.Fatal("unchanged file should be hard-linked")
	}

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
