package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b-skill/SKILL.md"), "---\nname: b-skill\ntitle: 乙\ndescription: >\n  第一行\n  第二行\n---\n# 正文\n做事")
	write(t, filepath.Join(dir, "b-skill/ref/tpl.md"), "模板")
	write(t, filepath.Join(dir, "b-skill/logo.png"), "\x89PNG")
	write(t, filepath.Join(dir, "a/SKILL.md"), "---\ndescription: \"带引号: 冒号\"\n---\nbody")
	write(t, filepath.Join(dir, "broken/SKILL.md"), "no front matter")
	write(t, filepath.Join(dir, "nodesc/SKILL.md"), "---\nname: nodesc\n---\n")

	reg, errs := Load(dir)
	if len(errs) != 2 {
		t.Fatalf("want 2 errors (broken, nodesc), got %v", errs)
	}
	if got := Names(reg.All()); strings.Join(got, ",") != "a,b-skill" {
		t.Fatalf("names: %v", got)
	}
	a := reg.Get("a")
	if a.Title != "a" || a.Description != "带引号: 冒号" || a.Body != "body" {
		t.Fatalf("a: %+v", a)
	}
	b := reg.Get("b-skill")
	if b.Description != "第一行 第二行" || b.Body != "# 正文\n做事" {
		t.Fatalf("b: %q %q", b.Description, b.Body)
	}
	if strings.Join(b.Files, ",") != "ref/tpl.md" {
		t.Fatalf("files should list text files only: %v", b.Files)
	}
	if s, err := b.ReadFile("ref/tpl.md"); err != nil || s != "模板" {
		t.Fatalf("read: %q %v", s, err)
	}
	for _, bad := range []string{"../a/SKILL.md", "SKILL.md", "logo.png", "/etc/passwd"} {
		if _, err := b.ReadFile(bad); err == nil {
			t.Fatalf("%s should not be readable", bad)
		}
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "x/SKILL.md"), "---\ndescription: x\n---\n")
	write(t, filepath.Join(dir, "y/SKILL.md"), "---\ndescription: y\n---\n")
	reg, _ := Load(dir)
	if len(reg.Resolve(nil)) != 2 {
		t.Fatal("nil means all")
	}
	only := []string{"y", "gone"}
	if got := Names(reg.Resolve(&only)); len(got) != 1 || got[0] != "y" {
		t.Fatalf("explicit list drops unknown names: %v", got)
	}
	none := []string{}
	if len(reg.Resolve(&none)) != 0 {
		t.Fatal("empty list means none")
	}
}

func TestMissingDir(t *testing.T) {
	reg, errs := Load(filepath.Join(t.TempDir(), "nope"))
	if len(errs) != 0 || len(reg.All()) != 0 {
		t.Fatal("missing dir should be an empty registry")
	}
}
