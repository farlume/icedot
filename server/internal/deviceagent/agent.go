// Package deviceagent is the background daemon running on a user's computer (`ice daemon`):
// it keeps an outbound SSE stream open to `ice-server`, reports local coding agent
// capabilities (Claude Code, Codex, Pi), provisions agent workspaces (git clone +
// init scripts), browses directories, and executes turns for each provider.
package deviceagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/farlume/icedot/server/internal/device"
)

// Config is what `ice` keeps between runs (a 0600 JSON file).
type Config struct {
	Server         string   `json:"server"`
	Token          string   `json:"token"`
	DeviceID       string   `json:"device_id"`
	Name           string   `json:"name"`
	Dir            string   `json:"dir,omitempty"`
	PermissionMode string   `json:"permission_mode,omitempty"`
	Claude         string   `json:"claude,omitempty"`
	ClaudeArgs     []string `json:"claude_args,omitempty"`
	Codex          string   `json:"codex,omitempty"`
	CodexArgs      []string `json:"codex_args,omitempty"`
	Pi             string   `json:"pi,omitempty"`
	PiArgs         []string `json:"pi_args,omitempty"`
	Agy            string   `json:"agy,omitempty"`
	AgyArgs        []string `json:"agy_args,omitempty"`
}

// DefaultPermissionMode lets headless local agents run commands and edit files
// without blocking on an interactive terminal prompt.
const DefaultPermissionMode = "bypassPermissions"

func DefaultConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("ICE_CONFIG")); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "ice", "config.json")
}

func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	c.Server = strings.TrimRight(c.Server, "/")
	return c, nil
}

func SaveConfig(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// ErrRevoked means the server no longer recognizes this device's token.
var ErrRevoked = errors.New("设备令牌已失效：这台电脑可能已在 Ice 中被移除，请重新在 App「我的 -> 添加设备」生成配对脚本")

type Agent struct {
	Cfg        Config
	ConfigPath string
	Self       string
	Log        *slog.Logger
	HTTP       *http.Client

	root  context.Context
	mu    sync.Mutex
	turns map[string]context.CancelFunc
	bots  map[string]*sync.Mutex
	wg    sync.WaitGroup
}

func New(cfg Config, configPath, self string, log *slog.Logger) *Agent {
	return &Agent{
		Cfg:        cfg,
		ConfigPath: configPath,
		Self:       self,
		Log:        log,
		HTTP:       &http.Client{},
		turns:      map[string]context.CancelFunc{},
		bots:       map[string]*sync.Mutex{},
	}
}

const streamSilence = 50 * time.Second

// Run serves turns/setups/probes until ctx ends, reconnecting when the stream drops.
func (a *Agent) Run(ctx context.Context) error {
	a.root = ctx
	defer a.wg.Wait()
	wait := time.Second
	for {
		began := time.Now()
		err := a.listen(ctx)
		if errors.Is(err, ErrRevoked) || ctx.Err() != nil {
			return err
		}
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		a.Log.Warn("connection to server lost, retrying", "in", wait, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (a *Agent) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, a.Cfg.Server+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.Cfg.Token)
	return req, nil
}

// ReportCapabilities probes local coding agents and POSTs them to ice-server.
func (a *Agent) ReportCapabilities(ctx context.Context) {
	caps := ProbeCapabilities(ctx, a.Cfg)
	body, _ := json.Marshal(caps)
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := a.request(cctx, http.MethodPost, "/api/device/capabilities", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		a.Log.Warn("report capabilities failed", "err", err)
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		a.Log.Warn("report capabilities status", "status", resp.Status)
		return
	}
	var installed []string
	for _, p := range caps.Providers {
		if p.Installed {
			installed = append(installed, p.ID)
		}
	}
	a.Log.Info("capabilities reported", "providers", installed)
}

func (a *Agent) listen(ctx context.Context) error {
	req, err := a.request(ctx, http.MethodGet, "/api/device/stream", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrRevoked
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", resp.Status)
	}
	a.Log.Info("connected to ice-server", "server", a.Cfg.Server, "device", a.Cfg.Name)

	// Immediately probe and report capabilities in the background on every connect.
	go a.ReportCapabilities(ctx)

	var dead atomic.Bool
	watchdog := time.AfterFunc(streamSilence, func() {
		dead.Store(true)
		resp.Body.Close()
	})
	defer watchdog.Stop()

	br := bufio.NewReaderSize(resp.Body, 64*1024)
	var event, data string
	for {
		line, err := br.ReadString('\n')
		watchdog.Reset(streamSilence)
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if event != "" {
				a.dispatch(event, data)
			}
			event, data = "", ""
		} else if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(line[6:])
		} else if strings.HasPrefix(line, "data:") {
			part := strings.TrimPrefix(line[5:], " ")
			if data != "" {
				data += "\n"
			}
			data += part
		}
		if err != nil {
			if dead.Load() {
				return errors.New("stream timed out")
			}
			return err
		}
	}
}

func (a *Agent) dispatch(event, data string) {
	switch event {
	case device.OutTurn:
		var req device.TurnRequest
		if json.Unmarshal([]byte(data), &req) != nil || req.TurnID == "" {
			return
		}
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.runTurn(req)
		}()
	case device.OutStop:
		var p struct {
			TurnID string `json:"turn_id"`
		}
		if json.Unmarshal([]byte(data), &p) == nil {
			a.mu.Lock()
			cancel := a.turns[p.TurnID]
			a.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	case device.OutProbe:
		go a.ReportCapabilities(a.root)
	case device.OutSetup:
		var req device.SetupRequest
		if json.Unmarshal([]byte(data), &req) != nil || req.SetupID == "" {
			return
		}
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.runSetup(req)
		}()
	case device.OutListDirs:
		var req device.ListDirsRequest
		if json.Unmarshal([]byte(data), &req) != nil || req.RequestID == "" {
			return
		}
		go a.handleListDirs(req)
	case device.OutGetLogs:
		var req device.GetLogsRequest
		if json.Unmarshal([]byte(data), &req) != nil || req.RequestID == "" {
			return
		}
		go a.handleGetLogs(req)
	case device.OutGitStatus:
		var req device.GitStatusRequest
		if json.Unmarshal([]byte(data), &req) != nil || req.RequestID == "" {
			return
		}
		go a.handleGitStatus(req)
	}
}

func (a *Agent) botLock(id string) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.bots[id]
	if m == nil {
		m = &sync.Mutex{}
		a.bots[id] = m
	}
	return m
}

func (a *Agent) runTurn(req device.TurnRequest) {
	ctx, cancel := context.WithCancel(a.root)
	a.mu.Lock()
	a.turns[req.TurnID] = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		delete(a.turns, req.TurnID)
		a.mu.Unlock()
	}()

	lock := a.botLock(req.BotID)
	lock.Lock()
	defer lock.Unlock()

	send := newSender(a, req.TurnID, cancel)
	defer send.close()

	dir, err := a.resolveDir(req.Dir)
	if err != nil {
		send.send(device.Event{Type: device.EvResult, IsError: true, Text: err.Error()})
		return
	}

	prompt, inbox := a.prepareFiles(ctx, req)
	if inbox != "" {
		defer os.RemoveAll(inbox)
	}

	provider := req.Provider
	if provider == "" {
		provider = device.ProviderClaude
	}
	permMode := req.PermissionMode
	if permMode == "" {
		permMode = a.Cfg.PermissionMode
	}
	if permMode == "" {
		permMode = DefaultPermissionMode
	}

	// Build injected environment for the coding agent subprocess.
	extraEnv := map[string]string{
		"ICE_AGENT_ID":       req.BotID,
		"ICE_CURRENT_BOT_ID": req.BotID,
		"ICE_TURN_ID":        req.TurnID,
		"ICE_CURRENT_TURN_ID": req.TurnID,
		"ICE_DEVICE_ID":      a.Cfg.DeviceID,
		"ICE_SERVER":         a.Cfg.Server,
		"ICE_CONFIG":         a.ConfigPath,
	}
	for k, v := range req.Env {
		extraEnv[k] = v
	}

	var (
		bin    string
		args   []string
		stdin  io.Reader
		parser lineParser
	)

	switch provider {
	case device.ProviderCodex:
		bin = lookBin(a.Cfg.Codex, "codex")
		if bin == "" {
			send.send(device.Event{Type: device.EvResult, IsError: true, Text: "本机未找到 codex 命令，请先安装 OpenAI Codex CLI 并确保它在 PATH 中"})
			return
		}
		codexExtra := append(device.CodexMCPArgs(a.Self, a.ConfigPath, req.TurnID), device.CodexRemoteMCPArgs(a.resolveMCPServers(req.MCPServers))...)
		codexExtra = append(codexExtra, a.Cfg.CodexArgs...)
		args = device.CodexArgs(req, permMode, codexExtra)
		fullPrompt := prompt
		if req.SessionID == "" && strings.TrimSpace(req.System) != "" {
			fullPrompt = "# System Instructions\n" + req.System + "\n\n# User Request\n" + prompt
		}
		stdin = strings.NewReader(fullPrompt)
		parser = codexLineParser{device.NewCodexParser()}

	case device.ProviderPi:
		bin = lookBin(a.Cfg.Pi, "pi")
		if bin == "" {
			send.send(device.Event{Type: device.EvResult, IsError: true, Text: "本机未找到 pi 命令，请先安装 Pi Coding Agent 并确保它在 PATH 中"})
			return
		}
		sessionFile := req.SessionID
		if sessionFile == "" {
			sessDir := filepath.Join(filepath.Dir(a.ConfigPath), "sessions")
			_ = os.MkdirAll(sessDir, 0o700)
			sessionFile = filepath.Join(sessDir, req.BotID+"-"+req.TurnID+".jsonl")
		}
		piReq := req
		piReq.Prompt = prompt
		args = device.PiArgs(piReq, sessionFile, a.Cfg.PiArgs)
		parser = piLineParser{device.NewPiParser(sessionFile)}

	case device.ProviderAgy:
		bin = lookBin(a.Cfg.Agy, "agy")
		if bin == "" {
			send.send(device.Event{Type: device.EvResult, IsError: true, Text: "本机未找到 agy 命令，请先安装 Antigravity CLI 并确保它在 PATH 中"})
			return
		}
		agyReq := req
		agyReq.Prompt = prompt
		// agy has no --append-system-prompt; prepend instructions on the first
		// turn of a conversation, the same way the Codex path does.
		if req.SessionID == "" && strings.TrimSpace(req.System) != "" {
			agyReq.Prompt = "# System Instructions\n" + req.System + "\n\n# User Request\n" + prompt
		}
		var agyDirs []string
		if inbox != "" {
			agyDirs = []string{inbox}
		}
		args = device.AgyArgs(agyReq, permMode, agyDirs, a.Cfg.AgyArgs)
		parser = agyLineParser{device.NewAgyParser()}

	default: // Claude Code
		bin = lookBin(a.Cfg.Claude, "claude")
		if bin == "" {
			send.send(device.Event{Type: device.EvResult, IsError: true, Text: "本机未找到 claude 命令，请先安装 Claude Code 并确保它在 PATH 中"})
			return
		}
		var addDirs []string
		if inbox != "" {
			addDirs = []string{inbox}
		}
		mcpConfig := a.writeMCPConfig(req.TurnID, a.resolveMCPServers(req.MCPServers))
		if mcpConfig != "" {
			defer os.Remove(mcpConfig)
		}
		args = device.ClaudeArgs(req, permMode, mcpConfig, addDirs, a.Cfg.ClaudeArgs)
		stdin = strings.NewReader(prompt)
		parser = claudeLineParser{device.NewParser()}
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = augmentedEnv(extraEnv)
	cmd.Stdin = stdin
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		send.send(device.Event{Type: device.EvResult, IsError: true, Text: err.Error()})
		return
	}
	var stderr tailBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		send.send(device.Event{Type: device.EvResult, IsError: true, Text: fmt.Sprintf("启动 %s 失败：%v", provider, err)})
		return
	}
	a.Log.Info("turn started", "turn", req.TurnID, "bot", req.BotID, "provider", provider, "model", req.Model, "dir", dir)

	stopHB := make(chan struct{})
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				send.send(device.Event{Type: device.EvAlive})
			case <-stopHB:
				return
			}
		}
	}()

	br := bufio.NewReaderSize(stdout, 64*1024)
	for {
		line, rerr := br.ReadBytes('\n')
		if len(line) > 0 {
			for _, ev := range parser.Line(line) {
				send.send(ev)
			}
		}
		if rerr != nil {
			break
		}
	}
	close(stopHB)
	werr := cmd.Wait()
	if ctx.Err() != nil {
		a.Log.Info("turn cancelled", "turn", req.TurnID)
		return
	}
	if !parser.IsDone() {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" && werr != nil {
			msg = werr.Error()
		}
		if msg == "" {
			msg = provider + " 意外退出，没有返回结果"
		}
		send.send(device.Event{Type: device.EvResult, IsError: true, Text: msg})
	}
	a.Log.Info("turn finished", "turn", req.TurnID, "provider", provider, "err", werr)
}

func (a *Agent) resolveMCPServers(in []device.MCPServerConfig) []device.MCPServerConfig {
	if len(in) == 0 {
		return nil
	}
	out := make([]device.MCPServerConfig, 0, len(in))
	for _, s := range in {
		if strings.HasPrefix(s.URL, "__ICE_SERVER__") {
			hdrs := map[string]string{"Authorization": "Bearer " + a.Cfg.Token}
			for k, v := range s.Headers {
				hdrs[k] = v
			}
			out = append(out, device.MCPServerConfig{
				Name:    s.Name,
				URL:     strings.TrimRight(a.Cfg.Server, "/") + strings.TrimPrefix(s.URL, "__ICE_SERVER__"),
				Headers: hdrs,
			})
		} else {
			out = append(out, s)
		}
	}
	return out
}

func (a *Agent) writeMCPConfig(turnID string, remote []device.MCPServerConfig) string {
	servers := map[string]any{}
	if a.Self != "" {
		servers["ice"] = map[string]any{
			"command": a.Self,
			"args":    []string{"mcp", "--config", a.ConfigPath, "--turn", turnID},
		}
	}
	for _, s := range remote {
		name := strings.TrimSpace(s.Name)
		if name == "" || name == "ice" || strings.TrimSpace(s.URL) == "" {
			continue
		}
		entry := map[string]any{
			"type": "http",
			"url":  s.URL,
		}
		if len(s.Headers) > 0 {
			entry["headers"] = s.Headers
		}
		servers[name] = entry
	}
	if len(servers) == 0 {
		return ""
	}
	cfg := map[string]any{"mcpServers": servers}
	b, _ := json.Marshal(cfg)
	f, err := os.CreateTemp("", "ice-mcp-*.json")
	if err != nil {
		return ""
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(f.Name())
		return ""
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return ""
	}
	return f.Name()
}

func (a *Agent) resolveDir(raw string) (string, error) {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		dir = a.Cfg.Dir
	}
	home, _ := os.UserHomeDir()
	if dir == "" {
		dir = home
	}
	if dir == "~" {
		dir = home
	} else if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(home, dir[2:])
	}
	st, err := os.Stat(dir)
	if err != nil {
		// If directory does not exist yet, auto-create it for smooth UX.
		if os.IsNotExist(err) {
			if mkErr := os.MkdirAll(dir, 0o755); mkErr == nil {
				return dir, nil
			}
		}
		return "", fmt.Errorf("找不到目录 %s：%v", dir, err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s 不是目录", dir)
	}
	return dir, nil
}

func (a *Agent) prepareFiles(ctx context.Context, req device.TurnRequest) (prompt, inbox string) {
	if len(req.Files) == 0 {
		return req.Prompt, ""
	}
	inbox, err := os.MkdirTemp("", "ice-inbox-*")
	if err != nil {
		return req.Prompt, ""
	}
	var notes []string
	for i, f := range req.Files {
		name := filepath.Base(f.Name)
		if name == "." || name == ".." || name == string(filepath.Separator) || name == "" {
			name = fmt.Sprintf("file-%d", i+1)
		}
		path := filepath.Join(inbox, name)
		if _, err := os.Stat(path); err == nil {
			path = filepath.Join(inbox, fmt.Sprintf("%d-%s", i+1, name))
		}
		if err := a.download(ctx, f.ID, path); err != nil {
			a.Log.Warn("download failed", "file", f.Name, "err", err)
			notes = append(notes, fmt.Sprintf("- %s（下载失败）", f.Name))
			continue
		}
		notes = append(notes, "- "+path)
	}
	return req.Prompt + "\n\n［用户随消息发来的文件，已保存在这台电脑上］\n" + strings.Join(notes, "\n"), inbox
}

func (a *Agent) download(ctx context.Context, id, path string) error {
	req, err := a.request(ctx, http.MethodGet, "/api/device/files/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", resp.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

type tailBuffer struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 2000 {
		t.b = t.b[len(t.b)-2000:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(bytes.ToValidUTF8(t.b, nil))
}

type sender struct {
	a      *Agent
	turnID string
	ch     chan device.Event
	dead   chan struct{}
	done   chan struct{}
	stop   context.CancelFunc
	postFn func([]device.Event) bool
}

func newSender(a *Agent, turnID string, stop context.CancelFunc) *sender {
	s := &sender{a: a, turnID: turnID, ch: make(chan device.Event, 512), dead: make(chan struct{}), done: make(chan struct{}), stop: stop}
	s.postFn = s.post
	go s.loop()
	return s
}

func (s *sender) send(ev device.Event) {
	select {
	case s.ch <- ev:
	case <-s.dead:
	}
}

func (s *sender) close() {
	close(s.ch)
	<-s.done
}

const (
	batchWait  = 25 * time.Millisecond
	batchBytes = 256 << 10
)

func (s *sender) loop() {
	defer close(s.done)
	for {
		ev, ok := <-s.ch
		if !ok {
			return
		}
		batch := []device.Event{ev}
		size := len(ev.Text) + len(ev.Input)
		// Only coalesce text deltas; flush control/lifecycle events immediately.
		if ev.Type == device.EvText {
			timer := time.NewTimer(batchWait)
		collect:
			for size < batchBytes && len(batch) < 200 {
				select {
				case ev, more := <-s.ch:
					if !more {
						ok = false
						break collect
					}
					size += len(ev.Text) + len(ev.Input)
					if last := &batch[len(batch)-1]; ev.Type == device.EvText && last.Type == device.EvText {
						last.Text += ev.Text
					} else {
						batch = append(batch, ev)
					}
					if ev.Type != device.EvText {
						break collect
					}
				case <-timer.C:
					break collect
				}
			}
			timer.Stop()
		}
		if !s.postFn(batch) {
			close(s.dead)
			s.stop()
			for range s.ch {
			}
			return
		}
		if !ok {
			return
		}
	}
}

func (s *sender) post(batch []device.Event) bool {
	body, _ := json.Marshal(device.EventBatch{Events: batch})
	for try := 0; try < 6; try++ {
		if try > 0 {
			time.Sleep(time.Duration(try) * time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		req, err := s.a.request(ctx, http.MethodPost, "/api/device/turns/"+url.PathEscape(s.turnID)+"/events", bytes.NewReader(body))
		if err != nil {
			cancel()
			return false
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.a.HTTP.Do(req)
		if err != nil {
			cancel()
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		cancel()
		switch {
		case resp.StatusCode/100 == 2:
			return true
		case resp.StatusCode >= 500:
			continue
		default:
			return false
		}
	}
	return false
}
