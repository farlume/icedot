// Package skills loads instruction packages ("skills") in the open Agent
// Skills format (https://agentskills.io/specification).
//
// Each skill is a folder holding a SKILL.md whose YAML front matter gives at
// least a name (equal to the folder name) and a description:
//
//	---
//	name: travel-planner
//	description: 规划多日行程……什么时候该用这个技能
//	metadata:
//	  title: 旅行规划   # icedot's display name (optional)
//	---
//	# 正文：具体步骤、格式要求……
//
// Only the name and description go into the system prompt; the model pulls the
// body with load_skill when a task matches, and may read other text files in
// the folder (templates, references) with read_skill_file. This keeps many
// skills cheap until one is actually needed.
package skills

import (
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

	"gopkg.in/yaml.v3"

	"icedot.local/server/internal/mcp"
)

// Skill is one loaded skill.
type Skill struct {
	Name          string `json:"name"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Source        string `json:"source"` // "builtin" or "user" (installed by the user's bots)
	License       string `json:"license,omitempty"`
	Compatibility string `json:"compatibility,omitempty"`
	// AllowedTools lists the tools the skill relies on (spec field
	// "allowed-tools", space separated). A skill whose tools this server does
	// not offer is hidden from bots.
	AllowedTools []string `json:"allowed_tools,omitempty"`
	// Connector is the skill's .mcp.json: remote MCP servers whose tools the
	// bot gets once it loads the skill, and the credentials they need.
	Connector *mcp.Config `json:"connector,omitempty"`
	Body      string      `json:"-"`
	Files     []string    `json:"-"` // other text files, slash-separated, relative to the skill folder
	dir       string
	mount     string // where the skills root appears in the sandbox, e.g. /skills
}

const (
	SourceBuiltin = "builtin"
	SourceUser    = "user"
)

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
	// Spec: 1-64 chars, a-z 0-9 and single hyphens, no leading/trailing hyphen.
	reName      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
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
	return load(dir, SourceBuiltin, "/skills")
}

func load(dir, source, mount string) (reg *Registry, errs []error) {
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
		if err == nil {
			s.Source, s.mount = source, mount
		}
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
	s := &Skill{
		Name: meta.Name, Description: strings.TrimSpace(meta.Description),
		License: meta.License, Compatibility: meta.Compatibility, AllowedTools: strings.Fields(meta.AllowedTools),
		Body: strings.TrimSpace(body), dir: dir,
	}
	if t, ok := meta.Metadata["title"].(string); ok {
		s.Title = strings.TrimSpace(t)
	}
	if s.Title == "" {
		s.Title = meta.Title // pre-spec icedot skills put it at the top level
	}
	if s.Name == "" {
		s.Name = filepath.Base(dir)
	}
	if err := checkMeta(s); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".mcp.json")); err == nil {
		if s.Connector, err = mcp.Parse(b); err != nil {
			return nil, err
		}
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

// frontMatter is the SKILL.md header (Agent Skills spec fields plus the
// legacy top-level "title").
type frontMatter struct {
	Name          string         `yaml:"name"`
	Description   string         `yaml:"description"`
	License       string         `yaml:"license"`
	Compatibility string         `yaml:"compatibility"`
	AllowedTools  string         `yaml:"allowed-tools"`
	Metadata      map[string]any `yaml:"metadata"`
	Title         string         `yaml:"title"`
}

// parseFrontMatter splits SKILL.md into its YAML header and Markdown body.
func parseFrontMatter(src string) (frontMatter, string, error) {
	var fm frontMatter
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "\ufeff")
	if !strings.HasPrefix(src, "---\n") {
		return fm, "", errors.New("SKILL.md must start with a --- front matter block")
	}
	rest := "\n" + src[4:] // so an empty header ("---\n---") is found too
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return fm, "", errors.New("unterminated front matter")
	}
	head, body := rest[:end], rest[end+4:]
	if err := yaml.Unmarshal([]byte(head), &fm); err != nil {
		return fm, "", fmt.Errorf("front matter: %w", err)
	}
	// Drop the rest of the closing "---" line.
	if i := strings.IndexByte(body, '\n'); i >= 0 && strings.TrimSpace(body[:i]) == "" {
		body = body[i+1:]
	} else if strings.TrimSpace(body) == "" {
		body = ""
	}
	return fm, body, nil
}

// checkMeta applies the spec's limits on name, description and compatibility.
func checkMeta(s *Skill) error {
	if len(s.Name) > 64 || !reName.MatchString(s.Name) {
		return fmt.Errorf("invalid name %q (1-64 lowercase letters, digits and single hyphens)", s.Name)
	}
	if s.Description == "" {
		return errors.New("description is required")
	}
	if n := utf8.RuneCountInString(s.Description); n > 1024 {
		return fmt.Errorf("description is %d characters (max 1024)", n)
	}
	if n := utf8.RuneCountInString(s.Compatibility); n > 500 {
		return fmt.Errorf("compatibility is %d characters (max 500)", n)
	}
	return nil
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

// Folder is the skill's directory name under its skills root.
func (s *Skill) Folder() string { return filepath.Base(s.dir) }

// Root is where the skill's folder appears inside the sandbox, e.g. /skills/pdf.
func (s *Skill) Root() string {
	m := s.mount
	if m == "" {
		m = "/skills"
	}
	return m + "/" + s.Folder()
}

// Dir is the skill's folder on the host.
func (s *Skill) Dir() string { return s.dir }
