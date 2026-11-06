package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecFrontMatter(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "pdf-tools/SKILL.md"), "---\nname: pdf-tools\ndescription: \"Extract: text\"\nlicense: MIT\ncompatibility: needs python\nmetadata:\n  title: PDF 工具\n  version: \"1.0\"\n  requires:\n    bins: [qpdf]\nallowed-tools: Bash(qpdf:*) Read\n---\n# Body\n")
	write(t, filepath.Join(dir, "Bad--Name/SKILL.md"), "---\nname: bad--name\ndescription: x\n---\n")
	reg, errs := Load(dir)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "invalid name") {
		t.Fatalf("errs: %v", errs)
	}
	s := reg.Get("pdf-tools")
	if s == nil || s.Title != "PDF 工具" || s.Description != "Extract: text" || s.License != "MIT" || s.Compatibility != "needs python" || s.Body != "# Body" {
		t.Fatalf("parsed: %+v", s)
	}
	if s.Root() != "/skills/pdf-tools" || s.Source != SourceBuiltin {
		t.Fatalf("root/source: %s %s", s.Root(), s.Source)
	}
}

func TestLibraryInstall(t *testing.T) {
	builtinDir, userRoot, src := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(builtinDir, "pdf/SKILL.md"), "---\nname: pdf\ndescription: builtin\n---\n")
	reg, _ := Load(builtinDir)
	lib := NewLibrary(reg, userRoot)

	write(t, filepath.Join(src, "notes/SKILL.md"), "---\nname: notes\ndescription: 记笔记\n---\nv1")
	write(t, filepath.Join(src, "notes/scripts/run.py"), "print(1)")
	s, err := lib.Install("u1", filepath.Join(src, "notes"))
	if err != nil || s.Source != SourceUser || s.Root() != "/user-skills/notes" || strings.Join(s.Files, ",") != "scripts/run.py" {
		t.Fatalf("install: %+v %v", s, err)
	}
	if lib.For("u1").Get("notes") == nil || lib.For("u2").Get("notes") != nil {
		t.Fatal("installed skills are per user")
	}
	if len(lib.For("u2").All()) != 1 {
		t.Fatal("other users still see built-ins")
	}

	// Reinstall replaces.
	write(t, filepath.Join(src, "notes/SKILL.md"), "---\nname: notes\ndescription: 记笔记\n---\nv2")
	if s, _ := lib.Install("u1", filepath.Join(src, "notes")); s == nil || s.Body != "v2" {
		t.Fatal("reinstall should replace")
	}

	// Name clash with a built-in, links, bad names are refused.
	write(t, filepath.Join(src, "pdf/SKILL.md"), "---\nname: pdf\ndescription: fake\n---\n")
	if _, err := lib.Install("u1", filepath.Join(src, "pdf")); err == nil {
		t.Fatal("must not shadow built-in")
	}
	write(t, filepath.Join(src, "linky/SKILL.md"), "---\nname: linky\ndescription: x\n---\n")
	os.Symlink("/etc/passwd", filepath.Join(src, "linky/passwd"))
	if _, err := lib.Install("u1", filepath.Join(src, "linky")); err == nil || !strings.Contains(err.Error(), "链接") {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(userRoot, "u1", "linky")); err == nil {
		t.Fatal("failed install left files behind")
	}

	if err := lib.Remove("u1", "pdf"); err == nil {
		t.Fatal("built-ins cannot be removed")
	}
	if err := lib.Remove("u1", "notes"); err != nil || lib.For("u1").Get("notes") != nil {
		t.Fatalf("remove: %v", err)
	}
}

func TestPick(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "skills/a/SKILL.md"), "---\nname: a\ndescription: x\n---\n")
	write(t, filepath.Join(root, "skills/b-dir/SKILL.md"), "---\nname: bee\ndescription: x\n---\n")
	if _, err := Pick(root, ""); err == nil || !strings.Contains(err.Error(), "2 个技能") {
		t.Fatalf("ambiguous: %v", err)
	}
	if d, err := Pick(root, "bee"); err != nil || filepath.Base(d) != "b-dir" {
		t.Fatalf("by front-matter name: %s %v", d, err)
	}
	if d, err := Pick(filepath.Join(root, "skills/a"), ""); err != nil || filepath.Base(d) != "a" {
		t.Fatalf("single: %s %v", d, err)
	}
}

func TestParseGitHub(t *testing.T) {
	cases := map[string]GitHubSource{
		"anthropics/skills":                             {Owner: "anthropics", Repo: "skills"},
		"anthropics/skills/skills/pdf":                  {Owner: "anthropics", Repo: "skills", Path: "skills/pdf"},
		"https://github.com/o/r/tree/main/a/b":          {Owner: "o", Repo: "r", Ref: "main", Path: "a/b"},
		"https://github.com/o/r/blob/v1/x/SKILL.md":     {Owner: "o", Repo: "r", Ref: "v1", Path: "x"},
		"github.com/o/r.git":                            {Owner: "o", Repo: "r"},
		"https://github.com/o/r/tree/main/../../../etc": {Owner: "o", Repo: "r", Ref: "main", Path: "etc"},
	}
	for in, want := range cases {
		got, err := ParseGitHub(in)
		if err != nil || got != want {
			t.Errorf("%s: %+v %v", in, got, err)
		}
	}
	if _, err := ParseGitHub("not a repo"); err == nil {
		t.Error("garbage should fail")
	}
}

func TestExtractRefusesTraversalAndLinks(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	add := func(h *tar.Header, body string) {
		h.Size = int64(len(body))
		tw.WriteHeader(h)
		tw.Write([]byte(body))
	}
	add(&tar.Header{Name: "repo-main/ok.txt", Mode: 0o644, Typeflag: tar.TypeReg}, "ok")
	add(&tar.Header{Name: "../../escape.txt", Mode: 0o644, Typeflag: tar.TypeReg}, "bad")
	tw.WriteHeader(&tar.Header{Name: "repo-main/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	tw.Close()
	gz.Close()

	parent := t.TempDir()
	dir := filepath.Join(parent, "x")
	os.Mkdir(dir, 0o755)
	if err := extractTarGz(&buf, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "repo-main/ok.txt")); string(b) != "ok" {
		t.Fatal("regular file missing")
	}
	if _, err := os.Lstat(filepath.Join(dir, "repo-main/link")); err == nil {
		t.Fatal("symlink extracted")
	}
	if _, err := os.Stat(filepath.Join(parent, "escape.txt")); err == nil {
		t.Fatal("path escaped")
	}
}
