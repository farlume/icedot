package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Needs Docker and the icedot-sandbox image; skipped otherwise.
func newTest(t *testing.T) *Docker {
	t.Helper()
	img := os.Getenv("SANDBOX_IMAGE")
	if img == "" {
		img = "icedot-sandbox:1"
	}
	skills := t.TempDir()
	os.MkdirAll(filepath.Join(skills, "demo"), 0o755)
	os.WriteFile(filepath.Join(skills, "demo", "hello.py"), []byte("print('hello from skill')"), 0o644)
	d, err := New(context.Background(), Config{Image: img, Root: t.TempDir(), SkillsDir: skills, Timeout: 20 * time.Second})
	if err != nil {
		t.Skip("sandbox unavailable: ", err)
	}
	return d
}

func TestRunAndIsolation(t *testing.T) {
	d := newTest(t)
	ctx := context.Background()

	if _, err := d.WriteFile("b1", "in/a.txt", []byte("你好")); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, "", "b1", "cat in/a.txt && python /skills/demo/hello.py && id -u && echo out > made.txt", 0)
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("run: %+v %v", res, err)
	}
	for _, want := range []string{"你好", "hello from skill", "1000"} {
		if !strings.Contains(res.Output, want) {
			t.Fatalf("output missing %q: %s", want, res.Output)
		}
	}
	if b, _, err := d.ReadFile("b1", "/workspace/made.txt"); err != nil || strings.TrimSpace(string(b)) != "out" {
		t.Fatalf("file written in container not visible: %q %v", b, err)
	}

	// Skills are read-only, the root fs is read-only, and there is no network.
	res, _ = d.Run(ctx, "", "b1", "touch /skills/demo/x 2>&1; touch /etc/x 2>&1; python -c \"import urllib.request; urllib.request.urlopen('http://1.1.1.1', timeout=3)\" 2>&1 | tail -1", 0)
	if strings.Count(res.Output, "Read-only file system") < 2 || !strings.Contains(strings.ToLower(res.Output), "error") {
		t.Fatalf("isolation: %s", res.Output)
	}

	// Workspaces are per bot.
	res, _ = d.Run(ctx, "", "b2", "ls", 0)
	if strings.Contains(res.Output, "made.txt") {
		t.Fatal("workspace leaked across bots")
	}

	// Non-zero exit codes come back as results, not errors.
	res, err = d.Run(ctx, "", "b1", "exit 3", 0)
	if err != nil || res.ExitCode != 3 {
		t.Fatalf("exit code: %+v %v", res, err)
	}
}

func TestTimeoutKillsContainer(t *testing.T) {
	d := newTest(t)
	res, err := d.Run(context.Background(), "", "b1", "sleep 30", 2*time.Second)
	if err != nil || !res.TimedOut {
		t.Fatalf("want timeout: %+v %v", res, err)
	}
}

func TestPathsStayInWorkspace(t *testing.T) {
	d := newTest(t)
	if _, rel, _ := d.resolve("b1", "../../etc/passwd"); rel != "etc/passwd" {
		t.Fatalf("traversal must be clamped, got %q", rel)
	}
	ws, _ := d.Workspace("b1")
	os.Symlink("/etc", filepath.Join(ws, "link"))
	if _, _, err := d.ReadFile("b1", "link/passwd"); err == nil {
		t.Fatal("symlink escape must be refused")
	}
	if _, err := d.Workspace("../x"); err == nil {
		t.Fatal("bad bot id accepted")
	}
}

func TestOutputKeepsHeadAndTail(t *testing.T) {
	var b limitedBuffer
	b.Write([]byte("HEAD" + strings.Repeat("x", 3*maxOutput) + "TAIL"))
	s := b.String()
	if !strings.HasPrefix(s, "HEAD") || !strings.HasSuffix(s, "TAIL") || len(s) > maxOutput+200 {
		t.Fatalf("bad truncation (%d bytes)", len(s))
	}
}
