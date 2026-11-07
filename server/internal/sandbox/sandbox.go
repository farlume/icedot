// Package sandbox runs bot commands in throwaway Docker containers.
//
// Each bot has a persistent workspace directory on the host, bind-mounted at
// /workspace. The skills directory is mounted read-only at /skills so skill
// scripts can be run as-is. Containers run as an unprivileged user with a
// read-only root filesystem, and are limited in CPU, memory, process count
// and wall time.
//
// Network: in "public" mode containers join an internal Docker network with
// no route out; an egress proxy container (egress.py, same image) is their
// only exit and refuses non-public destinations, so commands can use the
// internet but not the host, the LAN or cloud metadata. "none" gives
// containers no network at all.
package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Config struct {
	Image     string // e.g. icedot-sandbox:1
	Docker    string // docker binary; default "docker"
	Root      string // host dir holding one workspace per bot
	SkillsDir string // host dir mounted read-only at /skills; may be empty
	// UserSkillsRoot holds <userID>/<skill>/ folders; a user's folder is
	// mounted read-only at /user-skills. May be empty.
	UserSkillsRoot string
	Network        string        // NetworkPublic or NetworkNone
	AllowHosts     string        // optional comma-separated domain allow list for the proxy
	AllowCIDRs     string        // extra ranges the proxy treats as public (fake-IP DNS setups)
	Timeout        time.Duration // default and max per command
	Memory         string        // e.g. "1g"
	CPUs           string        // e.g. "1"
	// Runtime, when set, is the Docker runtime commands run under, e.g.
	// "runsc" (gVisor) for a kernel boundary between bot code and the host.
	Runtime string
}

const (
	NetworkNone   = "none"
	NetworkPublic = "public"

	netName    = "icedot-sandbox" // internal network shared by sandbox containers
	egressName = "icedot-egress"
	egressURL  = "http://icedot-egress:3128"
)

type Docker struct {
	cfg Config
}

const (
	maxOutput = 12 << 10 // bytes of stdout+stderr returned to the model
)

// New checks that Docker answers and the image exists.
func New(ctx context.Context, cfg Config) (*Docker, error) {
	if cfg.Docker == "" {
		cfg.Docker = "docker"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 120 * time.Second
	}
	if cfg.Memory == "" {
		cfg.Memory = "1g"
	}
	if cfg.CPUs == "" {
		cfg.CPUs = "1"
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return nil, err
	}
	cfg.Root = root
	if cfg.SkillsDir != "" {
		if cfg.SkillsDir, err = filepath.Abs(cfg.SkillsDir); err != nil {
			return nil, err
		}
	}
	if cfg.UserSkillsRoot != "" {
		if cfg.UserSkillsRoot, err = filepath.Abs(cfg.UserSkillsRoot); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, cfg.Docker, "image", "inspect", "--format", "{{.Id}}", cfg.Image).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("sandbox image %s unavailable: %v: %s", cfg.Image, err, strings.TrimSpace(string(out)))
	}
	if cfg.Runtime != "" {
		out, err := exec.CommandContext(ctx, cfg.Docker, "info", "--format", "{{json .Runtimes}}").Output()
		var rts map[string]json.RawMessage
		if err != nil || json.Unmarshal(out, &rts) != nil {
			return nil, fmt.Errorf("cannot list Docker runtimes: %v", err)
		}
		if _, ok := rts[cfg.Runtime]; !ok {
			names := make([]string, 0, len(rts))
			for k := range rts {
				names = append(names, k)
			}
			sort.Strings(names)
			return nil, fmt.Errorf("Docker runtime %q is not installed (available: %s)", cfg.Runtime, strings.Join(names, ", "))
		}
	}
	if cfg.Network != NetworkPublic {
		cfg.Network = NetworkNone
	}
	d := &Docker{cfg: cfg}
	if cfg.Network == NetworkPublic {
		if err := d.startEgress(ctx); err != nil {
			return nil, fmt.Errorf("sandbox network: %w", err)
		}
	}
	return d, nil
}

// Network reports the network mode commands run with.
func (d *Docker) Network() string { return d.cfg.Network }

// startEgress creates the internal network and (re)starts the proxy on it.
func (d *Docker) startEgress(ctx context.Context) error {
	docker := func(args ...string) error {
		out, err := exec.CommandContext(ctx, d.cfg.Docker, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("docker %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	if docker("network", "inspect", netName) != nil {
		if err := docker("network", "create", "--internal", netName); err != nil {
			return err
		}
	}
	exec.CommandContext(ctx, d.cfg.Docker, "rm", "-f", egressName).Run()
	if err := docker("run", "-d", "--name", egressName, "--restart", "unless-stopped",
		"--user", "1000:1000", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", "256", "--memory", "256m",
		"-e", "ALLOW_HOSTS="+d.cfg.AllowHosts, "-e", "ALLOW_CIDRS="+d.cfg.AllowCIDRs,
		d.cfg.Image, "python", "/opt/icedot/egress.py"); err != nil {
		return err
	}
	if err := docker("network", "connect", netName, egressName); err != nil {
		return err
	}
	// Wait until the proxy accepts connections, so the first command works.
	probe := `import socket; socket.create_connection(("127.0.0.1", 3128), 1)`
	for i := 0; i < 50; i++ {
		if exec.CommandContext(ctx, d.cfg.Docker, "exec", egressName, "python", "-c", probe).Run() == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("egress proxy did not start")
}

// Workspace returns (and creates) the host directory of a bot's workspace.
func (d *Docker) Workspace(botID string) (string, error) {
	if botID == "" || strings.ContainsAny(botID, `/\.`) {
		return "", errors.New("bad bot id")
	}
	dir := filepath.Join(d.cfg.Root, botID)
	// World-writable so the container's uid 1000 can write regardless of the host uid.
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "", err
	}
	os.Chmod(dir, 0o777)
	return dir, nil
}

// RemoveWorkspace deletes a bot's workspace (when the bot is deleted).
func (d *Docker) RemoveWorkspace(botID string) error {
	if botID == "" || strings.ContainsAny(botID, `/\.`) {
		return errors.New("bad bot id")
	}
	return os.RemoveAll(filepath.Join(d.cfg.Root, botID))
}

// containerArgs are the isolation, network and mount flags every sandbox
// container gets.
func (d *Docker) containerArgs(userID, ws string) []string {
	var args []string
	if d.cfg.Runtime != "" {
		args = append(args, "--runtime", d.cfg.Runtime)
	}
	args = append(args,
		"--user", "1000:1000",
		"--read-only", "--tmpfs", "/tmp:rw,size=256m", "--tmpfs", "/home/bot:rw,size=256m,uid=1000,gid=1000",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", "256", "--memory", d.cfg.Memory, "--cpus", d.cfg.CPUs,
		"-e", "HOME=/home/bot",
		"-v", ws+":/workspace:rw", "-w", "/workspace",
	)
	if d.cfg.Network == NetworkPublic {
		args = append(args, "--network", netName)
		for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
			args = append(args, "-e", k+"="+egressURL)
		}
		args = append(args, "-e", "NO_PROXY=localhost,127.0.0.1", "-e", "no_proxy=localhost,127.0.0.1")
	} else {
		args = append(args, "--network", "none")
	}
	if d.cfg.SkillsDir != "" {
		if _, err := os.Stat(d.cfg.SkillsDir); err == nil {
			args = append(args, "-v", d.cfg.SkillsDir+":/skills:ro")
		}
	}
	if d.cfg.UserSkillsRoot != "" && userID != "" && !strings.ContainsAny(userID, `/\.`) {
		if dir := filepath.Join(d.cfg.UserSkillsRoot, userID); isDir(dir) {
			args = append(args, "-v", dir+":/user-skills:ro")
		}
	}
	return args
}

// Result of one command.
type Result struct {
	ExitCode int
	Output   string // combined stdout+stderr, truncated
	TimedOut bool
	Duration time.Duration
}

// Run executes a shell command in the bot's workspace.
func (d *Docker) Run(ctx context.Context, userID, botID, command string, timeout time.Duration) (*Result, error) {
	ws, err := d.Workspace(botID)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 || timeout > d.cfg.Timeout {
		timeout = d.cfg.Timeout
	}
	name := "icedot-" + randHex(6)
	args := append([]string{"run", "--rm", "-i", "--name", name}, d.containerArgs(userID, ws)...)
	args = append(args, d.cfg.Image, "bash", "-lc", command)

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, d.cfg.Docker, args...)
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.Stdin = strings.NewReader("")
	start := time.Now()
	err = cmd.Run()
	res := &Result{Output: out.String(), Duration: time.Since(start)}
	if runCtx.Err() != nil {
		// Killing the docker client does not stop the container; do it explicitly.
		kctx, kcancel := context.WithTimeout(context.Background(), 10*time.Second)
		exec.CommandContext(kctx, d.cfg.Docker, "rm", "-f", name).Run()
		kcancel()
		if ctx.Err() != nil {
			return nil, ctx.Err() // the turn was cancelled
		}
		res.TimedOut, res.ExitCode = true, -1
		return res, nil
	}
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
		if res.ExitCode == 125 { // docker itself failed to start the container
			return nil, fmt.Errorf("sandbox: %s", strings.TrimSpace(res.Output))
		}
	case err != nil:
		return nil, err
	}
	return res, nil
}

// WriteFile writes a file into the workspace (creating parent dirs).
func (d *Docker) WriteFile(botID, rel string, data []byte) (string, error) {
	p, rel, err := d.resolve(botID, rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
		return "", err
	}
	return rel, os.WriteFile(p, data, 0o666)
}

// ReadFile reads a workspace file of at most max bytes.
func (d *Docker) ReadFile(botID, rel string, max int64) ([]byte, string, error) {
	p, rel, err := d.resolve(botID, rel)
	if err != nil {
		return nil, "", err
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, "", fmt.Errorf("文件不存在：%s", rel)
	}
	if !fi.Mode().IsRegular() {
		return nil, "", fmt.Errorf("不是普通文件：%s", rel) // also refuses symlinks planted by commands
	}
	if fi.Size() > max {
		return nil, "", fmt.Errorf("文件过大（%.1f MB，上限 %d MB）", float64(fi.Size())/(1<<20), max>>20)
	}
	data, err := os.ReadFile(p)
	return data, rel, err
}

// List returns workspace files (relative paths) with sizes, at most limit.
func (d *Docker) List(botID string, limit int) ([]string, error) {
	ws, err := d.Workspace(botID)
	if err != nil {
		return nil, err
	}
	var out []string
	err = filepath.WalkDir(ws, func(p string, e fs.DirEntry, err error) error {
		if err != nil || p == ws {
			return nil
		}
		if strings.HasPrefix(e.Name(), ".") {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() {
			rel, _ := filepath.Rel(ws, p)
			info, _ := e.Info()
			out = append(out, fmt.Sprintf("%s (%d B)", filepath.ToSlash(rel), info.Size()))
		}
		if len(out) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// resolve maps a workspace-relative path (or one starting with /workspace/)
// to a host path, refusing anything that escapes the workspace — including
// through symlinks a command may have created.
func (d *Docker) resolve(botID, rel string) (string, string, error) {
	ws, err := d.Workspace(botID)
	if err != nil {
		return "", "", err
	}
	rel = strings.TrimSpace(rel)
	rel = strings.TrimPrefix(rel, "/workspace")
	clean := strings.TrimPrefix(path.Clean("/"+rel), "/")
	if clean == "" || clean == "." {
		return "", "", errors.New("路径不能为空")
	}
	p := filepath.Join(ws, filepath.FromSlash(clean))
	// Walk the existing prefix and refuse symlinks anywhere along it.
	cur := ws
	for _, part := range strings.Split(clean, "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			break // the rest does not exist yet
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", "", fmt.Errorf("路径包含符号链接：%s", clean)
		}
	}
	return p, clean, nil
}

// limitedBuffer keeps the first maxCapture bytes of output; String returns
// the head and the tail (errors tend to be at the end).
type limitedBuffer struct {
	buf     bytes.Buffer
	dropped int
}

const maxCapture = 1 << 20

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxCapture - b.buf.Len(); room >= len(p) {
		b.buf.Write(p)
	} else {
		if room > 0 {
			b.buf.Write(p[:room])
		}
		b.dropped += len(p) - max(room, 0)
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	data := b.buf.Bytes()
	if len(data) <= maxOutput && b.dropped == 0 {
		return strings.ToValidUTF8(string(data), "")
	}
	head, tail := maxOutput/3, maxOutput*2/3
	if len(data) < head+tail {
		head, tail = len(data), 0
	}
	omitted := len(data) - head - tail + b.dropped
	out := strings.ToValidUTF8(string(data[:head]), "")
	out += fmt.Sprintf("\n…（中间省略 %d 字节输出）…\n", omitted)
	if tail > 0 {
		out += strings.ToValidUTF8(string(data[len(data)-tail:]), "")
	}
	return out
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// HostPath maps a workspace directory to its host path (for installing a
// skill a bot wrote in its workspace).
func (d *Docker) HostPath(botID, rel string) (string, error) {
	p, rel, err := d.resolve(botID, rel)
	if err != nil {
		return "", err
	}
	if !isDir(p) {
		return "", fmt.Errorf("工作区里没有目录 %s", rel)
	}
	return p, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
