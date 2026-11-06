// Package skills loads instruction packages ("skills") from a directory.
//
// Each skill is a folder holding a SKILL.md whose front matter gives at least
// a name and a description:
//
//	---
//	name: travel-planner
//	title: 旅行规划
//	description: 规划多日行程……什么时候该用这个技能
//	---
//	# 正文：具体步骤、格式要求……
//
// Only the name and description go into the system prompt; the model pulls the
// body with load_skill when a task matches, and may read other text files in
// the folder (templates, references) with read_skill_file. This keeps many
// skills cheap until one is actually needed.
package skills

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Skill is one loaded skill.
type Skill struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Body        string   `json:"-"`
	Files       []string `json:"-"` // other text files, slash-separated, relative to the skill folder
	dir         string
}

// Registry is an immutable set of skills, sorted by name.
type Registry struct {
	list   []*Skill
	byName map[string]*Skill
}

const (
	maxSkillFile = 256 << 10
	maxFiles     = 50
)

var (
	reName      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	ErrNotFound = errors.New("skill not found")
	textExts    = map[string]bool{".md": true, ".txt": true, ".csv": true, ".json": true, ".yaml": true, ".yml": true,
		".html": true, ".xml": true, ".py": true, ".js": true, ".ts": true, ".go": true, ".sql": true, ".sh": true, ".toml": true}
)

// Empty returns a registry with no skills.
func Empty() *Registry { return &Registry{byName: map[string]*Skill{}} }

// Load reads every <dir>/<name>/SKILL.md. A missing dir yields an empty
// registry; a broken skill is reported in errs and skipped, so one bad file
// does not take the others down.
func Load(dir string) (reg *Registry, errs []error) {
	reg = Empty()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return reg, nil
	}
	if err != nil {
		return reg, []error{err}
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		s, err := loadOne(filepath.Join(dir, e.Name()))
		if err != nil {
			errs = append(errs, fmt.Errorf("skill %s: %w", e.Name(), err))
			continue
		}
		if reg.byName[s.Name] != nil {
			errs = append(errs, fmt.Errorf("skill %s: duplicate name %q", e.Name(), s.Name))
			continue
		}
		reg.byName[s.Name] = s
		reg.list = append(reg.list, s)
	}
	sort.Slice(reg.list, func(i, j int) bool { return reg.list[i].Name < reg.list[j].Name })
	return reg, errs
}

func loadOne(dir string) (*Skill, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return nil, err
	}
	meta, body, err := parseFrontMatter(string(raw))
	if err != nil {
		return nil, err
	}
	s := &Skill{Name: meta["name"], Title: meta["title"], Description: meta["description"], Body: strings.TrimSpace(body), dir: dir}
	if s.Name == "" {
		s.Name = filepath.Base(dir)
	}
	if !reName.MatchString(s.Name) {
		return nil, fmt.Errorf("invalid name %q (lowercase letters, digits and dashes)", s.Name)
	}
	if s.Description == "" {
		return nil, errors.New("description is required")
	}
	if s.Title == "" {
		s.Title = s.Name
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if rel == "SKILL.md" || strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() || !textExts[strings.ToLower(path.Ext(rel))] {
			return nil
		}
		if len(s.Files) < maxFiles {
			s.Files = append(s.Files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(s.Files)
	return s, nil
}

// parseFrontMatter reads a leading "---" block of "key: value" lines. Values
// may be quoted; a value of ">" or "|" folds the following indented lines.
func parseFrontMatter(src string) (map[string]string, string, error) {
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "\ufeff")
	if !strings.HasPrefix(src, "---\n") {
		return nil, "", errors.New("SKILL.md must start with a --- front matter block")
	}
	rest := src[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, "", errors.New("unterminated front matter")
	}
	head, body := rest[:end], rest[end+4:]
	body = strings.TrimPrefix(body, "\n")
	meta := map[string]string{}
	var foldKey string
	sc := bufio.NewScanner(strings.NewReader(head))
	for sc.Scan() {
		line := sc.Text()
		if foldKey != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			meta[foldKey] = strings.TrimSpace(meta[foldKey] + " " + strings.TrimSpace(line))
			continue
		}
		foldKey = ""
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if v == ">" || v == "|" || v == ">-" || v == "|-" {
			foldKey, v = k, ""
		}
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		meta[k] = v
	}
	return meta, body, nil
}

// All returns every skill, sorted by name.
func (r *Registry) All() []*Skill { return r.list }

// Get returns a skill by name, or nil.
func (r *Registry) Get(name string) *Skill { return r.byName[name] }

// Resolve maps a bot's stored setting to the skills it may use: nil means
// "every skill" (the default, which also picks up skills added later), an
// explicit list keeps only names that still exist.
func (r *Registry) Resolve(enabled *[]string) []*Skill {
	if enabled == nil {
		return r.list
	}
	out := []*Skill{}
	for _, n := range *enabled {
		if s := r.byName[n]; s != nil {
			out = append(out, s)
		}
	}
	return out
}

// Names returns the names of skills.
func Names(list []*Skill) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return out
}

// ReadFile returns a text file from the skill folder. rel must be one of
// s.Files, which rules out traversal and binaries.
func (s *Skill) ReadFile(rel string) (string, error) {
	rel = strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(rel)), "/")
	found := false
	for _, f := range s.Files {
		if f == rel {
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("文件不存在：%s（可用：%s）", rel, strings.Join(s.Files, ", "))
	}
	b, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", errors.New("不是 UTF-8 文本文件")
	}
	if len(b) > maxSkillFile {
		// Cut on a rune boundary and say so, so the model doesn't assume it saw everything.
		return strings.ToValidUTF8(string(b[:maxSkillFile]), "") + "\n…（文件过长，已截断）", nil
	}
	return string(b), nil
}

// Folder is the skill's directory name under the skills root (where its
// scripts appear inside the sandbox: /skills/<Folder>).
func (s *Skill) Folder() string { return filepath.Base(s.dir) }
