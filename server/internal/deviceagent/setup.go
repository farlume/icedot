package deviceagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nightlume/icedot/server/internal/device"
)

// runSetup prepares an agent's workspace on this device:
//  1. Resolves / creates the target directory.
//  2. If GitHubRepo is set and the directory is not yet a git repo, clones it
//     (using a transient GIT_ASKPASS script when GitHubToken is provided so the
//     token is never persisted to .git/config or shell history).
//  3. If InitScript is set, executes it via `bash -eo pipefail` in the directory
//     with the agent's environment variables.
func (a *Agent) runSetup(req device.SetupRequest) {
	ctx, cancel := context.WithTimeout(a.root, 15*time.Minute)
	defer cancel()

	var mu sync.Mutex
	var buf []device.SetupEvent
	flush := func() {
		mu.Lock()
		if len(buf) == 0 {
			mu.Unlock()
			return
		}
		batch := buf
		buf = nil
		mu.Unlock()
		a.postSetupEvents(req.SetupID, batch)
	}
	emit := func(ev device.SetupEvent) {
		mu.Lock()
		if ev.Type == device.SetupEvLog && len(buf) > 0 && buf[len(buf)-1].Type == device.SetupEvLog {
			buf[len(buf)-1].Text += ev.Text
		} else {
			buf = append(buf, ev)
		}
		mu.Unlock()
	}
	logLine := func(format string, args ...any) {
		emit(device.SetupEvent{Type: device.SetupEvLog, Text: fmt.Sprintf(format, args...) + "\n"})
	}

	// Periodic flusher + alive heartbeat so long clone/build steps stay responsive.
	stopFlush := make(chan struct{})
	go func() {
		fl := time.NewTicker(300 * time.Millisecond)
		hb := time.NewTicker(20 * time.Second)
		defer fl.Stop()
		defer hb.Stop()
		for {
			select {
			case <-stopFlush:
				return
			case <-fl.C:
				flush()
			case <-hb.C:
				emit(device.SetupEvent{Type: device.SetupEvAlive})
				flush()
			}
		}
	}()

	finish := func(resolvedDir string, err error) {
		close(stopFlush)
		flush()
		ev := device.SetupEvent{Type: device.SetupEvDone, ResolvedDir: resolvedDir}
		if err != nil {
			ev.IsError = true
			ev.Text = err.Error()
		}
		a.postSetupEvents(req.SetupID, []device.SetupEvent{ev})
	}

	dir, err := a.resolveSetupDir(req)
	if err != nil {
		logLine("✗ 无法解析工作目录: %v", err)
		finish("", err)
		return
	}
	logLine("▸ 工作目录: %s", dir)

	// Build environment for git + init script.
	extraEnv := map[string]string{
		"ICE_AGENT_ID":  req.BotID,
		"ICE_DEVICE_ID": a.Cfg.DeviceID,
		"ICE_SERVER":    a.Cfg.Server,
		"ICE_CONFIG":    a.ConfigPath,
	}
	for k, v := range req.Env {
		extraEnv[k] = v
	}

	// Step 1: Clone GitHub repo if specified.
	if repo := strings.TrimSpace(req.GitHubRepo); repo != "" {
		repoURL := normalizeGitRepoURL(repo)
		gitMarker := filepath.Join(dir, ".git")
		if _, statErr := os.Stat(gitMarker); statErr == nil {
			logLine("▸ 仓库已存在，跳过 clone（%s）", dir)
		} else {
			if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
				logLine("✗ 创建父目录失败: %v", err)
				finish(dir, err)
				return
			}
			// Check if dir already exists and is non-empty.
			entries, _ := os.ReadDir(dir)
			if len(entries) > 0 {
				logLine("▸ 目录 %s 非空，尝试初始化并拉取仓库...", dir)
			}
			logLine("▸ 正在克隆仓库 %s ...", repo)
			branch := strings.TrimSpace(req.GitHubBranch)
			if err := validateGitCloneInputs(repoURL, branch); err != nil {
				logLine("✗ 仓库参数不合法: %v", err)
				finish(dir, err)
				return
			}
			cloneArgs := []string{"clone", "--progress"}
			if branch != "" {
				cloneArgs = append(cloneArgs, "--branch", branch, "--single-branch")
			}
			cloneArgs = append(cloneArgs, "--", repoURL, dir)

			cloneEnv := make(map[string]string, len(extraEnv)+3)
			for k, v := range extraEnv {
				cloneEnv[k] = v
			}
			cloneEnv["GIT_TERMINAL_PROMPT"] = "0"

			if tok := strings.TrimSpace(req.GitHubToken); tok != "" {
				askpass, cleanup, aerr := writeTempAskPass(tok)
				if aerr != nil {
					logLine("✗ 准备 GitHub 认证脚本失败: %v", aerr)
					finish(dir, aerr)
					return
				}
				defer cleanup()
				cloneEnv["GIT_ASKPASS"] = askpass
			}

			if err := runStreamingCmd(ctx, "", cloneEnv, emit, "git", cloneArgs...); err != nil {
				logLine("✗ git clone 失败: %v", err)
				finish(dir, fmt.Errorf("git clone 失败: %w", err))
				return
			}
			logLine("✓ 仓库克隆完成")
		}
	} else {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			logLine("✗ 创建目录失败: %v", err)
			finish(dir, err)
			return
		}
	}

	// Step 2: Run init_script if configured.
	if script := strings.TrimSpace(req.InitScript); script != "" {
		logLine("▸ 开始执行初始化脚本...")
		if err := runStreamingCmd(ctx, dir, extraEnv, emit, "bash", "-eo", "pipefail", "-c", script); err != nil {
			logLine("✗ 初始化脚本退出异常: %v", err)
			finish(dir, fmt.Errorf("初始化脚本失败: %w", err))
			return
		}
		logLine("✓ 初始化脚本执行完成")
	}

	logLine("✓ 工作区准备就绪")
	finish(dir, nil)
}

func (a *Agent) resolveSetupDir(req device.SetupRequest) (string, error) {
	dir := strings.TrimSpace(req.Dir)
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	if dir == "" {
		base := a.Cfg.Dir
		if base == "" {
			base = filepath.Join(home, "ice-workspaces")
		}
		name := req.BotID
		if repo := strings.TrimSpace(req.GitHubRepo); repo != "" {
			parts := strings.Split(strings.TrimSuffix(repo, ".git"), "/")
			if last := parts[len(parts)-1]; last != "" {
				name = last
			}
		}
		dir = filepath.Join(base, name)
	}
	if dir == "~" {
		dir = home
	} else if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(home, dir[2:])
	}
	return filepath.Abs(dir)
}

func validateGitCloneInputs(repoURL, branch string) error {
	if repoURL == "" || strings.HasPrefix(repoURL, "-") || strings.ContainsAny(repoURL, "\r\n\x00") {
		return fmt.Errorf("invalid repository URL")
	}
	if branch != "" && (strings.HasPrefix(branch, "-") || strings.ContainsAny(branch, "\r\n\x00")) {
		return fmt.Errorf("invalid branch name")
	}
	return nil
}

func normalizeGitRepoURL(repo string) string {
	repo = strings.TrimSpace(repo)
	if strings.HasPrefix(repo, "http://") || strings.HasPrefix(repo, "https://") || strings.HasPrefix(repo, "git@") || strings.HasPrefix(repo, "ssh://") {
		return repo
	}
	repo = strings.TrimPrefix(repo, "github.com/")
	repo = strings.TrimSuffix(repo, "/")
	if !strings.HasSuffix(repo, ".git") {
		repo += ".git"
	}
	return "https://github.com/" + repo
}

// writeTempAskPass writes a mode-0700 transient GIT_ASKPASS script that echoes
// x-access-token for Username prompts and the GitHub token for Password prompts.
func writeTempAskPass(token string) (path string, cleanup func(), err error) {
	f, err := os.CreateTemp("", "ice-askpass-*.sh")
	if err != nil {
		return "", nil, err
	}
	// Safely single-quote token for POSIX sh.
	escaped := "'" + strings.ReplaceAll(token, "'", "'\"'\"'") + "'"
	script := "#!/bin/sh\ncase \"$1\" in\n*Username*) printf '%s\\n' 'x-access-token' ;;\n*) printf '%s\\n' " + escaped + " ;;\nesac\n"
	if _, err := f.WriteString(script); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", nil, err
	}
	if err := f.Chmod(0o700); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", nil, err
	}
	return f.Name(), func() { _ = os.Remove(f.Name()) }, nil
}

func runStreamingCmd(ctx context.Context, dir string, extraEnv map[string]string, emit func(device.SetupEvent), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = augmentedEnv(extraEnv)
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return err
	}
	doneRead := make(chan struct{})
	go func() {
		defer close(doneRead)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 4096), 256*1024)
		for sc.Scan() {
			emit(device.SetupEvent{Type: device.SetupEvLog, Text: sc.Text() + "\n"})
		}
	}()
	waitErr := cmd.Wait()
	pw.Close()
	<-doneRead
	pr.Close()
	return waitErr
}

func (a *Agent) postSetupEvents(setupID string, events []device.SetupEvent) {
	body, _ := json.Marshal(device.SetupEventBatch{Events: events})
	for try := 0; try < 4; try++ {
		if try > 0 {
			time.Sleep(time.Duration(try) * time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		req, err := a.request(ctx, http.MethodPost, "/api/device/setups/"+url.PathEscape(setupID)+"/events", bytes.NewReader(body))
		if err != nil {
			cancel()
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := a.HTTP.Do(req)
		if err != nil {
			cancel()
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		cancel()
		if resp.StatusCode/100 == 2 || resp.StatusCode < 500 {
			return
		}
	}
}

// replyRPC posts a JSON RPC reply back to ice-server.
func (a *Agent) replyRPC(reqID string, payload any) {
	body, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(a.root, 15*time.Second)
	defer cancel()
	hreq, err := a.request(ctx, http.MethodPost, "/api/device/rpc/"+url.PathEscape(reqID), bytes.NewReader(body))
	if err != nil {
		return
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := a.HTTP.Do(hreq)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

// handleListDirs lists subdirectories on this machine and posts the RPC reply.
func (a *Agent) handleListDirs(req device.ListDirsRequest) {
	a.replyRPC(req.RequestID, listLocalDirs(req.Path))
}

// handleGetLogs tails recent daemon log lines and posts the RPC reply.
func (a *Agent) handleGetLogs(req device.GetLogsRequest) {
	n := req.Lines
	if n <= 0 || n > 300 {
		n = 50
	}
	logPath := filepath.Join(filepath.Dir(a.ConfigPath), "daemon.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		// Fallback to journalctl on Linux systemd if daemon.log does not exist.
		ctx, cancel := context.WithTimeout(a.root, 5*time.Second)
		defer cancel()
		out, jerr := exec.CommandContext(ctx, "journalctl", "--user", "-u", "ice-daemon.service", "-n", fmt.Sprintf("%d", n), "--no-pager").CombinedOutput()
		if jerr == nil && len(bytes.TrimSpace(out)) > 0 {
			lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
			a.replyRPC(req.RequestID, device.GetLogsResponse{Path: "journalctl:ice-daemon.service", Lines: lines})
			return
		}
		a.replyRPC(req.RequestID, device.GetLogsResponse{Path: logPath, Lines: []string{}, Error: fmt.Sprintf("读取日志失败：%v", err)})
		return
	}
	text := strings.TrimRight(string(data), "\r\n")
	var lines []string
	if text != "" {
		lines = strings.Split(text, "\n")
		if len(lines) > n {
			lines = lines[len(lines)-n:]
		}
	} else {
		lines = []string{}
	}
	a.replyRPC(req.RequestID, device.GetLogsResponse{Path: logPath, Lines: lines})
}

// handleGitStatus inspects git branch and working tree changes for a directory.
func (a *Agent) handleGitStatus(req device.GitStatusRequest) {
	dir, err := a.resolveDir(req.Dir)
	if err != nil {
		a.replyRPC(req.RequestID, device.GitStatusResponse{Dir: req.Dir, Error: err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(a.root, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain=v2", "--branch")
	cmd.Dir = dir
	cmd.Env = augmentedEnv(nil)
	out, gerr := cmd.CombinedOutput()
	if gerr != nil {
		// Check if it's simply not a git repository.
		msg := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(msg), "not a git repository") {
			a.replyRPC(req.RequestID, device.GitStatusResponse{Dir: dir, IsGit: false})
			return
		}
		a.replyRPC(req.RequestID, device.GitStatusResponse{Dir: dir, IsGit: false, Error: msg})
		return
	}
	resp := parseGitStatusPorcelainV2(dir, string(out))
	// Also grab concise short status for UI display.
	scmd := exec.CommandContext(ctx, "git", "status", "-s", "--untracked-files=normal")
	scmd.Dir = dir
	scmd.Env = augmentedEnv(nil)
	if sout, serr := scmd.Output(); serr == nil {
		s := strings.TrimRight(string(sout), "\r\n")
		if len(s) > 4000 {
			s = s[:4000] + "\n…"
		}
		resp.ShortStatus = s
	}
	a.replyRPC(req.RequestID, resp)
}

func parseGitStatusPorcelainV2(dir, output string) device.GitStatusResponse {
	resp := device.GitStatusResponse{Dir: dir, IsGit: true}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			resp.Branch = strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
		case strings.HasPrefix(line, "# branch.ab "):
			fields := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
			for _, f := range fields {
				var n int
				if strings.HasPrefix(f, "+") {
					_, _ = fmt.Sscanf(f[1:], "%d", &n)
					resp.Ahead = n
				} else if strings.HasPrefix(f, "-") {
					_, _ = fmt.Sscanf(f[1:], "%d", &n)
					resp.Behind = n
				}
			}
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "), strings.HasPrefix(line, "u "):
			fields := strings.Fields(line)
			if len(fields) >= 2 && len(fields[1]) == 2 {
				xy := fields[1]
				if xy[0] != '.' {
					resp.Staged++
				}
				if xy[1] != '.' {
					resp.Modified++
				}
			}
		case strings.HasPrefix(line, "? "):
			resp.Untracked++
		}
	}
	return resp
}

func listLocalDirs(rawPath string) device.ListDirsResponse {
	home, _ := os.UserHomeDir()
	p := strings.TrimSpace(rawPath)
	if p == "" || p == "~" {
		p = home
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, p[2:])
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return device.ListDirsResponse{Path: p, Error: err.Error()}
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return device.ListDirsResponse{Path: abs, Error: err.Error()}
	}
	var dirs []device.DirEntry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(abs, name)
		_, gitErr := os.Stat(filepath.Join(full, ".git"))
		dirs = append(dirs, device.DirEntry{
			Name:  name,
			Path:  full,
			IsGit: gitErr == nil,
		})
	}
	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].IsGit != dirs[j].IsGit {
			return dirs[i].IsGit
		}
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	parent := filepath.Dir(abs)
	if parent == abs {
		parent = ""
	}
	return device.ListDirsResponse{
		Path:   abs,
		Parent: parent,
		Dirs:   dirs,
	}
}
