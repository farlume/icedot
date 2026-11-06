package skills

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// UserMount is where a user's installed skills appear inside the sandbox.
const UserMount = "/user-skills"

// Limits on what an installed skill may contain.
const (
	maxInstallFiles = 300
	maxInstallFile  = 5 << 20
	maxInstallTotal = 20 << 20
)

// Library combines the server's built-in skills with skills each user has
// installed (through a bot). Installed skills live under
// <userRoot>/<userID>/<name>/ and are visible to all of that user's bots.
type Library struct {
	builtin  *Registry
	userRoot string

	mu    sync.Mutex
	users map[string]*Registry // merged view per user, built lazily
}

// NewLibrary wraps the built-in registry; userRoot may be empty to disable
// installing.
func NewLibrary(builtin *Registry, userRoot string) *Library {
	if builtin == nil {
		builtin = Empty()
	}
	return &Library{builtin: builtin, userRoot: userRoot, users: map[string]*Registry{}}
}

// Builtin returns the server's own skills.
func (l *Library) Builtin() *Registry { return l.builtin }

// CanInstall reports whether users may install skills.
func (l *Library) CanInstall() bool { return l.userRoot != "" }

// UserDir is the host folder holding a user's installed skills ("" if none).
func (l *Library) UserDir(userID string) string {
	if l.userRoot == "" || userID == "" || strings.ContainsAny(userID, `/\.`) {
		return ""
	}
	return filepath.Join(l.userRoot, userID)
}

// For returns every skill a user can use: built-in ones plus their own.
func (l *Library) For(userID string) *Registry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.users[userID]; r != nil {
		return r
	}
	merged := &Registry{byName: map[string]*Skill{}}
	for _, s := range l.builtin.list {
		merged.byName[s.Name] = s
		merged.list = append(merged.list, s)
	}
	if dir := l.UserDir(userID); dir != "" {
		own, _ := load(dir, SourceUser, UserMount) // broken installs are skipped
		for _, s := range own.list {
			if merged.byName[s.Name] == nil {
				merged.byName[s.Name] = s
				merged.list = append(merged.list, s)
			}
		}
	}
	sort.Slice(merged.list, func(i, j int) bool { return merged.list[i].Name < merged.list[j].Name })
	l.users[userID] = merged
	return merged
}

// Install validates the skill folder at src and copies it into the user's
// library, replacing an earlier install of the same name. src is untrusted
// (a bot's workspace or a download): symlinks, oversized trees and names
// that clash with built-in skills are refused.
func (l *Library) Install(userID, src string) (*Skill, error) {
	dir := l.UserDir(userID)
	if dir == "" {
		return nil, errors.New("这个服务器没有开启安装技能")
	}
	probe, err := loadOne(src)
	if err != nil {
		return nil, fmt.Errorf("不是有效的技能：%w", err)
	}
	if l.builtin.Get(probe.Name) != nil {
		return nil, fmt.Errorf("技能名 %q 与内置技能重名，请换一个名字", probe.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(dir, ".install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := copyTree(src, tmp); err != nil {
		return nil, err
	}
	final := filepath.Join(dir, probe.Name)
	old := final + ".old"
	os.RemoveAll(old)
	if _, err := os.Stat(final); err == nil {
		if err := os.Rename(final, old); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Rename(old, final)
		return nil, err
	}
	os.RemoveAll(old)
	l.forget(userID)
	if s := l.For(userID).Get(probe.Name); s != nil && s.Source == SourceUser {
		return s, nil
	}
	return nil, errors.New("安装后没能加载这个技能")
}

// Staged is a validated copy of a skill waiting for the user's approval.
type Staged struct {
	ID       string
	Skill    *Skill
	Replaces bool // the user already has a skill of this name
}

// stageDir holds staged copies; hidden, so load() never picks them up.
func (l *Library) stageDir(userID, id string) string {
	return filepath.Join(l.UserDir(userID), ".staged", id)
}

// Stage validates the skill folder at src (untrusted: a bot's workspace) and
// keeps a copy until Commit or Discard, so what the user approves is exactly
// what gets installed even if the workspace changes meanwhile.
func (l *Library) Stage(userID, id, src string) (*Staged, error) {
	if l.UserDir(userID) == "" {
		return nil, errors.New("这个服务器没有开启安装技能")
	}
	if strings.ContainsAny(id, `/\.`) || id == "" {
		return nil, errors.New("bad staging id")
	}
	probe, err := loadOne(src)
	if err != nil {
		return nil, fmt.Errorf("不是有效的技能：%w", err)
	}
	if l.builtin.Get(probe.Name) != nil {
		return nil, fmt.Errorf("技能名 %q 与内置技能重名，请换一个名字", probe.Name)
	}
	dst := filepath.Join(l.stageDir(userID, id), probe.Name)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	if err := copyTree(src, dst); err != nil {
		os.RemoveAll(l.stageDir(userID, id))
		return nil, err
	}
	staged, err := loadOne(dst)
	if err != nil {
		os.RemoveAll(l.stageDir(userID, id))
		return nil, err
	}
	staged.Source, staged.mount = SourceUser, UserMount
	existing := l.For(userID).Get(staged.Name)
	return &Staged{ID: id, Skill: staged, Replaces: existing != nil && existing.Source == SourceUser}, nil
}

// Commit installs a staged skill.
func (l *Library) Commit(userID, id string) (*Skill, error) {
	dir := l.stageDir(userID, id)
	defer os.RemoveAll(dir)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		return nil, errors.New("待安装的技能已不存在，请让 bot 重新提交")
	}
	return l.Install(userID, filepath.Join(dir, entries[0].Name()))
}

// Discard drops a staged skill.
func (l *Library) Discard(userID, id string) {
	if !strings.ContainsAny(id, `/\.`) && id != "" {
		os.RemoveAll(l.stageDir(userID, id))
	}
}

// Remove deletes one of the user's installed skills.
func (l *Library) Remove(userID, name string) error {
	dir := l.UserDir(userID)
	s := l.For(userID).Get(name)
	switch {
	case s == nil:
		return ErrNotFound
	case s.Source != SourceUser || dir == "":
		return errors.New("内置技能不能删除")
	}
	if err := os.RemoveAll(s.dir); err != nil {
		return err
	}
	l.forget(userID)
	return nil
}

func (l *Library) forget(userID string) {
	l.mu.Lock()
	delete(l.users, userID)
	l.mu.Unlock()
}

// copyTree copies regular files and directories from src to dst, refusing
// links and enforcing the install limits. Hidden entries (.git …) are skipped.
func copyTree(src, dst string) error {
	var files int
	var total int64
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && rel != ".mcp.json" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case !d.Type().IsRegular():
			return fmt.Errorf("技能里不能有链接或特殊文件：%s", filepath.ToSlash(rel))
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		total += info.Size()
		switch {
		case files > maxInstallFiles:
			return fmt.Errorf("文件太多（上限 %d 个）", maxInstallFiles)
		case info.Size() > maxInstallFile:
			return fmt.Errorf("文件过大：%s（上限 5MB）", filepath.ToSlash(rel))
		case total > maxInstallTotal:
			return errors.New("技能总大小超过 20MB")
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		mode := os.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// Find lists skill folders (those with a SKILL.md) under root, nearest first.
func Find(root string) []string {
	var out []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || strings.Count(rel, string(filepath.Separator)) > 5) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "SKILL.md" && d.Type().IsRegular() {
			out = append(out, filepath.Dir(p))
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		di, dj := strings.Count(out[i], string(filepath.Separator)), strings.Count(out[j], string(filepath.Separator))
		if di != dj {
			return di < dj
		}
		return out[i] < out[j]
	})
	return out
}

// Pick chooses the skill folder to install from a downloaded tree: the one
// named want (by folder or front-matter name), or the only one there is.
func Pick(root, want string) (string, error) {
	dirs := Find(root)
	if len(dirs) == 0 {
		return "", errors.New("这里没有找到 SKILL.md")
	}
	if want == "" {
		if len(dirs) == 1 {
			return dirs[0], nil
		}
		return "", fmt.Errorf("这里有 %d 个技能，请用 skill 参数指定要装哪个：%s", len(dirs), strings.Join(names(dirs), ", "))
	}
	for _, d := range dirs {
		if filepath.Base(d) == want {
			return d, nil
		}
		if raw, err := os.ReadFile(filepath.Join(d, "SKILL.md")); err == nil {
			if fm, _, err := parseFrontMatter(string(raw)); err == nil && fm.Name == want {
				return d, nil
			}
		}
	}
	return "", fmt.Errorf("没有找到名为 %q 的技能（有：%s）", want, strings.Join(names(dirs), ", "))
}

func names(dirs []string) []string {
	out := make([]string, 0, len(dirs))
	for i, d := range dirs {
		if i == 40 {
			out = append(out, "…")
			break
		}
		out = append(out, filepath.Base(d))
	}
	return out
}
