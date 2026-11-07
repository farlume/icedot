// Package backup takes periodic snapshots of the data directory: the
// database (copied consistently while the server runs), the secret key that
// decrypts stored credentials, uploaded and delivered files, user-installed
// skills and, optionally, the bots' workspaces.
//
// Each snapshot is a dated directory. Files that did not change since the
// previous snapshot are hard-linked to it (like rsync --link-dest), so keeping
// several snapshots costs little more than one when they share a filesystem.
package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"icedot.local/server/internal/store"
)

type Config struct {
	DataDir    string
	Dir        string // where snapshots go; best on another disk
	Keep       int    // snapshots to keep (oldest are removed)
	Workspaces bool   // also copy data/workspaces
}

const layout = "20060102-150405"

// Snapshot is one finished backup.
type Snapshot struct {
	Path string
	At   time.Time
}

// List returns finished snapshots, oldest first.
func List(dir string) ([]Snapshot, error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		t, err := time.ParseInLocation(layout, e.Name(), time.Local)
		if err != nil {
			continue
		}
		out = append(out, Snapshot{Path: filepath.Join(dir, e.Name()), At: t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

// Run takes one snapshot and prunes old ones. It returns the snapshot's path.
func Run(ctx context.Context, st *store.Store, cfg Config) (string, error) {
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return "", err
	}
	prev := ""
	if snaps, err := List(cfg.Dir); err == nil && len(snaps) > 0 {
		prev = snaps[len(snaps)-1].Path
	}
	name := time.Now().Format(layout)
	final := filepath.Join(cfg.Dir, name)
	if _, err := os.Stat(final); err == nil {
		return "", fmt.Errorf("%s already exists", final)
	}
	tmp := final + ".partial"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", err
	}
	fail := func(err error) (string, error) {
		os.RemoveAll(tmp)
		return "", err
	}
	if err := st.BackupTo(ctx, filepath.Join(tmp, "icedot.db")); err != nil {
		return fail(fmt.Errorf("database: %w", err))
	}
	if err := copyFile(filepath.Join(cfg.DataDir, "secret.key"), filepath.Join(tmp, "secret.key")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(fmt.Errorf("secret.key: %w", err))
	}
	dirs := []string{"files", "skills"}
	if cfg.Workspaces {
		dirs = append(dirs, "workspaces")
	}
	for _, d := range dirs {
		var link string
		if prev != "" {
			link = filepath.Join(prev, d)
		}
		if err := copyTree(ctx, filepath.Join(cfg.DataDir, d), filepath.Join(tmp, d), link); err != nil {
			return fail(fmt.Errorf("%s: %w", d, err))
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		return fail(err)
	}
	if cfg.Keep > 0 {
		if snaps, err := List(cfg.Dir); err == nil {
			for len(snaps) > cfg.Keep {
				os.RemoveAll(snaps[0].Path)
				snaps = snaps[1:]
			}
		}
	}
	return final, nil
}

// Loop takes a snapshot whenever the latest one is older than every, until
// ctx is done. report receives each result.
func Loop(ctx context.Context, st *store.Store, cfg Config, every time.Duration, report func(path string, err error)) {
	for {
		due := time.Now().Add(time.Minute) // let the server settle after a start
		if snaps, _ := List(cfg.Dir); len(snaps) > 0 {
			if next := snaps[len(snaps)-1].At.Add(every); next.After(due) {
				due = next
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(due)):
		}
		path, err := Run(ctx, st, cfg)
		report(path, err)
		if err != nil {
			// Retry in an hour instead of hammering a full disk.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	}
}

// copyTree copies src into dst. A regular file whose size and modification
// time match the same path under link is hard-linked to it instead of copied.
// Symlinks are recreated as symlinks; other special files are skipped.
// A missing src is not an error.
func copyTree(ctx context.Context, src, dst, link string) error {
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) { // removed while walking
				return nil
			}
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(out, 0o700)
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return nil
			}
			return os.Symlink(target, out)
		case !d.Type().IsRegular():
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if link != "" {
			if old, err := os.Lstat(filepath.Join(link, rel)); err == nil && old.Mode().IsRegular() &&
				old.Size() == info.Size() && old.ModTime().Equal(info.ModTime()) {
				if os.Link(filepath.Join(link, rel), out) == nil {
					return nil
				}
			}
		}
		if err := copyFile(p, out); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		return os.Chtimes(out, info.ModTime(), info.ModTime())
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Inside reports whether dir lies inside base (so snapshots there do not
// survive losing the disk).
func Inside(dir, base string) bool {
	d, err1 := filepath.Abs(dir)
	b, err2 := filepath.Abs(base)
	if err1 != nil || err2 != nil {
		return false
	}
	return d == b || strings.HasPrefix(d, b+string(filepath.Separator))
}
