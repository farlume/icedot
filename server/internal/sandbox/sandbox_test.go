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
		img = "icedot-sandbox:3"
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
	if b, _, err := d.ReadFile("b1", "/workspace/made.txt", 1<<20); err != nil || strings.TrimSpace(string(b)) != "out" {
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
	if _, _, err := d.ReadFile("b1", "link/passwd", 1<<20); err == nil {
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

// Public mode: the internet is reachable through the egress proxy; private,
// link-local and host addresses are refused, and going around the proxy has
// no route. Needs internet access (github.com); skipped otherwise.
func TestPublicNetwork(t *testing.T) {
	img := os.Getenv("SANDBOX_IMAGE")
	if img == "" {
		img = "icedot-sandbox:3"
	}
	d, err := New(context.Background(), Config{Image: img, Root: t.TempDir(), Timeout: 60 * time.Second, Network: NetworkPublic,
		AllowCIDRs: os.Getenv("SANDBOX_ALLOW_CIDRS")})
	if err != nil {
		t.Skip("sandbox unavailable: ", err)
	}
	ctx := context.Background()
	code := func(args string) string {
		t.Helper()
		res, err := d.Run(ctx, "", "net", "curl -s -o /dev/null -m 20 -w '%{http_code}' "+args+"; echo \" exit=$?\"", 0)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(res.Output)
	}
	if got := code("https://github.com/"); !strings.HasPrefix(got, "200") && !strings.HasPrefix(got, "301") {
		if strings.Contains(got, "502") || got == "000 exit=56" {
			t.Skip("public internet not reachable through the proxy (no internet, or fake-IP DNS without SANDBOX_ALLOW_CIDRS): ", got)
		}
		t.Fatalf("public https: %s", got)
	}
	// Plain HTTP refusals come back as the proxy's 403; refused HTTPS
	// tunnels make curl fail with exit 56.
	for _, url := range []string{
		"http://169.254.169.254/latest/meta-data/", // cloud metadata
		"http://10.0.0.1/",
		"http://192.168.1.1/",
		"http://host.docker.internal/", // the Docker host (private address)
		"http://host.docker.internal:8080/",
		"https://github.com:22/", // only 80/443
	} {
		if got := code(url); !strings.HasPrefix(got, "403") && got != "000 exit=56" {
			t.Errorf("%s should be refused by the proxy, got %s", url, got)
		}
	}
	// 127.0.0.1 bypasses the proxy and is the container's own loopback.
	if got := code("http://127.0.0.1:8080/"); !strings.HasPrefix(got, "000") {
		t.Errorf("loopback: %s", got)
	}
	if got := code("--noproxy '*' https://1.1.1.1/"); !strings.HasPrefix(got, "000") {
		t.Errorf("bypassing the proxy must fail, got %s", got)
	}
	res, err := d.Run(ctx, "", "net", "git ls-remote https://github.com/anthropics/skills HEAD | cut -c1-7", 0)
	if err != nil || res.ExitCode != 0 || len(strings.TrimSpace(res.Output)) != 7 {
		t.Errorf("git through proxy: %+v %v", res, err)
	}
}

// The image's dev tools work under the real restrictions (read-only root,
// tmpfs home, egress proxy), and npm/pnpm/uv installs land in the workspace.
func TestDevTools(t *testing.T) {
	img := os.Getenv("SANDBOX_IMAGE")
	if img == "" {
		img = "icedot-sandbox:3"
	}
	root := t.TempDir()
	d, err := New(context.Background(), Config{Image: img, Root: root, Timeout: 300 * time.Second, Network: NetworkPublic,
		AllowCIDRs: os.Getenv("SANDBOX_ALLOW_CIDRS")})
	if err != nil {
		t.Skip("sandbox unavailable: ", err)
	}
	ctx := context.Background()
	run := func(cmd string) string {
		t.Helper()
		res, err := d.Run(ctx, "", "dev", cmd, 280*time.Second)
		if err != nil || res.ExitCode != 0 {
			t.Fatalf("%s: exit %d %v\n%s", cmd, res.ExitCode, err, res.Output)
		}
		return res.Output
	}
	run("node -e 'console.log(1+1)' && npm -v && pnpm -v && yarn -v && uv --version && rg --version && fd --version && sqlite3 --version && pandoc --version | head -1 && ffmpeg -version | head -1 && magick -version | head -1 || convert -version | head -1")
	run("printf 'int main(){return 0;}' > a.c && gcc a.c -o a && ./a && rm a a.c")
	// Playwright: headless Chromium from Python and Node, Chinese text renders.
	run(`python -c "
from playwright.sync_api import sync_playwright
with sync_playwright() as p:
    b = p.chromium.launch(); pg = b.new_page()
    pg.set_content('<h1>你好 playwright</h1>'); pg.screenshot(path='shot.png')
    assert pg.inner_text('h1') == '你好 playwright'; b.close()
" && test -s shot.png`)
	run(`node -e "require('playwright').chromium.launch().then(async b => { const p = await b.newPage(); await p.setContent('<b>ok</b>'); console.log(await p.innerText('b')); await b.close() })"`)
	if out := run("curl -s -o /dev/null -w '%{http_code}' -m 20 $NPM_CONFIG_REGISTRY || true"); !strings.HasPrefix(out, "200") {
		t.Skip("npm registry not reachable: ", out)
	}
	run("npm install -g cowsay >/dev/null 2>&1 && cowsay hi")
	run("mkdir -p p && cd p && pnpm init >/dev/null && pnpm add is-odd >/dev/null && node -e \"console.log(require('is-odd')(3))\"")
	for _, p := range []string{".npm-global/bin/cowsay", "p/node_modules/is-odd"} {
		if _, err := os.Stat(filepath.Join(root, "dev", p)); err != nil {
			t.Errorf("%s not in workspace: %v", p, err)
		}
	}
	if out := run("curl -s -o /dev/null -w '%{http_code}' -m 20 https://pypi.org/simple/ || true"); !strings.HasPrefix(out, "200") {
		t.Skip("pypi not reachable: ", out)
	}
	run("pip install -q tqdm && tqdm --version && uv pip install -q --target /workspace/.pydeps rich && python -c 'import rich, tqdm'")
}

// A configured runtime must exist; commands then run under it.
func TestRuntime(t *testing.T) {
	d := newTest(t) // skips without Docker
	ctx := context.Background()
	if _, err := New(ctx, Config{Image: d.cfg.Image, Root: t.TempDir(), Runtime: "no-such-runtime"}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("missing runtime: %v", err)
	}
	r, err := New(ctx, Config{Image: d.cfg.Image, Root: t.TempDir(), Runtime: "runc", Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Run(ctx, "", "b1", "echo ok", 0)
	if err != nil || strings.TrimSpace(res.Output) != "ok" {
		t.Fatalf("run: %+v %v", res, err)
	}
}

func TestJobs(t *testing.T) {
	d := newTest(t)
	ctx := context.Background()
	if err := d.StartJob(ctx, "", "b1", "job_ok", "for i in 1 2 3; do echo line$i; done; sleep 1; echo end", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := d.StartJob(ctx, "", "b1", "job_slow", "sleep 300", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := d.StartJob(ctx, "", "b1", "job_stop", "sleep 300", time.Minute); err != nil {
		t.Fatal(err)
	}
	if st, err := d.JobState(ctx, "b1", "job_stop"); err != nil || !st.Running {
		t.Fatalf("should be running: %+v %v", st, err)
	}
	if err := d.StopJob(ctx, "job_stop"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		ok, _ := d.JobState(ctx, "b1", "job_ok")
		slow, _ := d.JobState(ctx, "b1", "job_slow")
		if ok.Exited && slow.Exited {
			if ok.ExitCode != 0 || slow.ExitCode != 124 {
				t.Fatalf("exit codes: ok=%d slow=%d", ok.ExitCode, slow.ExitCode)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("jobs did not finish: %+v %+v", ok, slow)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if st, _ := d.JobState(ctx, "b1", "job_stop"); st.Running || st.Exited {
		t.Fatalf("stopped job: %+v", st)
	}
	log, _ := d.JobLog("b1", "job_ok", 1<<10)
	if !strings.Contains(log, "line2") || !strings.Contains(log, "end") {
		t.Fatalf("log: %q", log)
	}
	if tail, _ := d.JobLog("b1", "job_ok", 8); !strings.HasPrefix(tail, "…") || !strings.Contains(tail, "end") {
		t.Fatalf("tail: %q", tail)
	}
	if err := d.StartJob(ctx, "", "b1", "../x", "true", time.Minute); err == nil {
		t.Fatal("bad id accepted")
	}
}
