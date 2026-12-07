package deviceagent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/farlume/icedot/server/internal/device"
)

// ProbeCapabilities inspects the local machine for installed coding agent CLIs
// (claude, codex, pi, agy) and dynamically queries each CLI's real selectable
// models. No guessed or hardcoded model lists are returned.
func ProbeCapabilities(ctx context.Context, cfg Config) device.Capabilities {
	host, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	providers := make([]device.ProviderCapability, 4)

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		providers[0] = probeClaude(ctx, cfg)
	}()
	go func() {
		defer wg.Done()
		providers[1] = probeCodex(ctx, cfg)
	}()
	go func() {
		defer wg.Done()
		providers[2] = probePi(ctx, cfg)
	}()
	go func() {
		defer wg.Done()
		providers[3] = probeAgy(ctx, cfg)
	}()
	wg.Wait()

	return device.Capabilities{
		Version:   device.Version,
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
		Hostname:  host,
		HomeDir:   home,
		Providers: providers,
	}
}

func lookBin(override, fallback string) string {
	if override != "" {
		if p, err := exec.LookPath(override); err == nil {
			return p
		}
		if st, err := os.Stat(override); err == nil && !st.IsDir() {
			return override
		}
		return ""
	}
	if p, err := exec.LookPath(fallback); err == nil {
		return p
	}
	// Also check common user bin locations in case launchd/systemd has a minimal PATH.
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", fallback),
		filepath.Join(home, ".npm-global", "bin", fallback),
		filepath.Join(home, ".volta", "bin", fallback),
		filepath.Join(home, ".bun", "bin", fallback),
		"/opt/homebrew/bin/" + fallback,
		"/usr/local/bin/" + fallback,
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func runQuick(ctx context.Context, timeout time.Duration, bin string, args ...string) string {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Env = augmentedEnv(nil)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	_ = cmd.Run()
	return strings.TrimSpace(out.String())
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

// probeClaude queries the local `claude` CLI directly via its stream-json
// `initialize` control_request to get the exact model picker list configured on
// this machine. Falls back to reading ~/.claude/settings.json only if the CLI
// does not respond to `initialize`.
func probeClaude(ctx context.Context, cfg Config) device.ProviderCapability {
	pc := device.ProviderCapability{
		ID:     device.ProviderClaude,
		Name:   "Claude Code",
		Models: []device.ModelInfo{},
	}
	bin := lookBin(cfg.Claude, "claude")
	if bin == "" {
		return pc
	}
	pc.Installed = true
	pc.Version = firstLine(runQuick(ctx, 5*time.Second, bin, "--version"))

	models, def := queryClaudeInitializeModels(ctx, bin)
	if len(models) == 0 {
		models, def = readClaudeLocalConfigModels()
	}
	if models == nil {
		models = []device.ModelInfo{}
	}
	pc.Models = models
	pc.DefaultModel = def
	return pc
}

func queryClaudeInitializeModels(ctx context.Context, bin string) ([]device.ModelInfo, string) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, bin, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	cmd.Env = augmentedEnv(nil)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, ""
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, ""
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, ""
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	req := `{"type":"control_request","request_id":"ice_probe","request":{"subtype":"initialize"}}` + "\n"
	if _, err := io.WriteString(stdin, req); err != nil {
		return nil, ""
	}

	br := bufio.NewReaderSize(stdout, 128*1024)
	for {
		line, rerr := br.ReadBytes('\n')
		if len(line) > 0 {
			var env struct {
				Type     string `json:"type"`
				Response struct {
					Subtype   string `json:"subtype"`
					RequestID string `json:"request_id"`
					Response  struct {
						Models []struct {
							Value         string `json:"value"`
							DisplayName   string `json:"displayName"`
							Description   string `json:"description"`
							ResolvedModel string `json:"resolvedModel"`
						} `json:"models"`
					} `json:"response"`
				} `json:"response"`
			}
			if json.Unmarshal(line, &env) == nil && env.Type == "control_response" {
				raw := env.Response.Response.Models
				out := make([]device.ModelInfo, 0, len(raw))
				seen := map[string]bool{}
				for _, m := range raw {
					id := strings.TrimSpace(m.Value)
					if id == "" || seen[id] {
						continue
					}
					seen[id] = true
					label := strings.TrimSpace(m.DisplayName)
					if label == "" {
						label = id
					}
					out = append(out, device.ModelInfo{
						ID:          id,
						Label:       label,
						Description: strings.TrimSpace(m.Description),
					})
				}
				def := ""
				if len(out) > 0 {
					def = out[0].ID
				}
				return out, def
			}
		}
		if rerr != nil {
			break
		}
	}
	return nil, ""
}

// readClaudeLocalConfigModels reads user-configured models from ~/.claude/settings.json
// and ~/.claude.json as a fallback when `claude` does not support the initialize RPC.
func readClaudeLocalConfigModels() ([]device.ModelInfo, string) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, ""
	}
	var out []device.ModelInfo
	seen := map[string]bool{}
	add := func(id, label, desc string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		if strings.TrimSpace(label) == "" {
			label = id
		}
		out = append(out, device.ModelInfo{ID: id, Label: strings.TrimSpace(label), Description: strings.TrimSpace(desc)})
	}

	def := ""
	if b, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json")); err == nil {
		var s struct {
			Model           string   `json:"model"`
			AvailableModels []string `json:"availableModels"`
			ModelPicker     *struct {
				Options []struct {
					Model       string `json:"model"`
					Label       string `json:"label"`
					Description string `json:"description"`
				} `json:"options"`
			} `json:"modelPicker"`
		}
		if json.Unmarshal(b, &s) == nil {
			if s.Model != "" {
				def = s.Model
				add(s.Model, s.Model, "settings.json 默认模型")
			}
			for _, m := range s.AvailableModels {
				add(m, m, "")
			}
			if s.ModelPicker != nil {
				for _, opt := range s.ModelPicker.Options {
					add(opt.Model, opt.Label, opt.Description)
				}
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(home, ".claude.json")); err == nil {
		var c struct {
			AdditionalModelOptionsCache []struct {
				Value       string `json:"value"`
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"additionalModelOptionsCache"`
		}
		if json.Unmarshal(b, &c) == nil {
			for _, opt := range c.AdditionalModelOptionsCache {
				add(opt.Value, opt.Label, opt.Description)
			}
		}
	}
	if def == "" && len(out) > 0 {
		def = out[0].ID
	}
	return out, def
}

// probeCodex queries the local `codex app-server` JSON-RPC `model/list` method
// to get the exact selectable models on this machine, falling back to
// ~/.codex/models_cache.json if app-server is unavailable.
func probeCodex(ctx context.Context, cfg Config) device.ProviderCapability {
	pc := device.ProviderCapability{
		ID:     device.ProviderCodex,
		Name:   "Codex",
		Models: []device.ModelInfo{},
	}
	bin := lookBin(cfg.Codex, "codex")
	if bin == "" {
		return pc
	}
	pc.Installed = true
	pc.Version = firstLine(runQuick(ctx, 5*time.Second, bin, "--version"))

	models, def := queryCodexAppServerModels(ctx, bin)
	if len(models) == 0 {
		models, def = readCodexLocalCacheModels()
	}
	if models == nil {
		models = []device.ModelInfo{}
	}
	pc.Models = models
	pc.DefaultModel = def
	return pc
}

func queryCodexAppServerModels(ctx context.Context, bin string) ([]device.ModelInfo, string) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, bin, "app-server")
	cmd.Env = augmentedEnv(nil)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, ""
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, ""
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, ""
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"ice","version":"0.1.0"}}}` + "\n"
	if _, err := io.WriteString(stdin, initReq); err != nil {
		return nil, ""
	}

	br := bufio.NewReaderSize(stdout, 128*1024)
	sentList := false
	for {
		line, rerr := br.ReadBytes('\n')
		if len(line) > 0 {
			var msg struct {
				ID     json.RawMessage `json:"id"`
				Result json.RawMessage `json:"result"`
			}
			if json.Unmarshal(line, &msg) == nil {
				idStr := strings.TrimSpace(string(msg.ID))
				if idStr == "1" && !sentList {
					sentList = true
					listReq := `{"jsonrpc":"2.0","id":2,"method":"model/list","params":{}}` + "\n"
					if _, err := io.WriteString(stdin, listReq); err != nil {
						return nil, ""
					}
				} else if idStr == "2" && len(msg.Result) > 0 {
					var res struct {
						Data   []codexModelEntry `json:"data"`
						Models []codexModelEntry `json:"models"`
					}
					if json.Unmarshal(msg.Result, &res) == nil {
						entries := res.Data
						if len(entries) == 0 {
							entries = res.Models
						}
						out := make([]device.ModelInfo, 0, len(entries))
						seen := map[string]bool{}
						def := ""
						for _, m := range entries {
							if m.Hidden {
								continue
							}
							id := strings.TrimSpace(m.ID)
							if id == "" {
								id = strings.TrimSpace(m.Model)
							}
							if id == "" || seen[id] {
								continue
							}
							seen[id] = true
							label := strings.TrimSpace(m.DisplayName)
							if label == "" {
								label = id
							}
							if m.IsDefault && def == "" {
								def = id
							}
							out = append(out, device.ModelInfo{
								ID:          id,
								Label:       label,
								Description: strings.TrimSpace(m.Description),
							})
						}
						if def == "" && len(out) > 0 {
							def = out[0].ID
						}
						return out, def
					}
					break
				}
			}
		}
		if rerr != nil {
			break
		}
	}
	return nil, ""
}

type codexModelEntry struct {
	ID          string `json:"id"`
	Model       string `json:"model"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	IsDefault   bool   `json:"isDefault"`
	Hidden      bool   `json:"hidden"`
}

func readCodexLocalCacheModels() ([]device.ModelInfo, string) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil, ""
	}
	var out []device.ModelInfo
	seen := map[string]bool{}
	def := ""

	if b, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "model") {
				if k, v, ok := strings.Cut(trimmed, "="); ok && strings.TrimSpace(k) == "model" {
					v = strings.Trim(strings.TrimSpace(v), `"'`)
					if v != "" {
						def = v
						seen[v] = true
						out = append(out, device.ModelInfo{ID: v, Label: v, Description: "config.toml 默认模型"})
					}
					break
				}
			}
		}
	}

	if b, err := os.ReadFile(filepath.Join(home, ".codex", "models_cache.json")); err == nil {
		var cache struct {
			Models []struct {
				Slug        string `json:"slug"`
				DisplayName string `json:"display_name"`
				Description string `json:"description"`
				Visibility  string `json:"visibility"`
			} `json:"models"`
		}
		if json.Unmarshal(b, &cache) == nil {
			for _, m := range cache.Models {
				if m.Visibility == "hide" || strings.TrimSpace(m.Slug) == "" {
					continue
				}
				if seen[m.Slug] {
					continue
				}
				seen[m.Slug] = true
				label := strings.TrimSpace(m.DisplayName)
				if label == "" {
					label = m.Slug
				}
				out = append(out, device.ModelInfo{
					ID:          m.Slug,
					Label:       label,
					Description: strings.TrimSpace(m.Description),
				})
			}
		}
	}
	if def == "" && len(out) > 0 {
		def = out[0].ID
	}
	return out, def
}

func probePi(ctx context.Context, cfg Config) device.ProviderCapability {
	pc := device.ProviderCapability{
		ID:     device.ProviderPi,
		Name:   "Pi",
		Models: []device.ModelInfo{},
	}
	bin := lookBin(cfg.Pi, "pi")
	if bin == "" {
		return pc
	}
	pc.Installed = true
	pc.Version = firstLine(runQuick(ctx, 5*time.Second, bin, "--version"))
	if raw := runQuick(ctx, 10*time.Second, bin, "--list-models"); raw != "" {
		if parsed := device.ParsePiModels(raw); len(parsed) > 0 {
			pc.Models = parsed
			pc.DefaultModel = parsed[0].ID
		}
	}
	return pc
}

// probeAgy queries the local `agy` (Antigravity CLI) for its version and the
// account's selectable models (`agy models` prints `<id>\t<label>` lines).
func probeAgy(ctx context.Context, cfg Config) device.ProviderCapability {
	pc := device.ProviderCapability{
		ID:     device.ProviderAgy,
		Name:   "Antigravity",
		Models: []device.ModelInfo{},
	}
	bin := lookBin(cfg.Agy, "agy")
	if bin == "" {
		return pc
	}
	pc.Installed = true
	pc.Version = firstLine(runQuick(ctx, 5*time.Second, bin, "--version"))
	if raw := runQuick(ctx, 25*time.Second, bin, "models"); raw != "" {
		if parsed := device.ParseAgyModels(raw); len(parsed) > 0 {
			pc.Models = parsed
			pc.DefaultModel = parsed[0].ID
		}
	}
	return pc
}

// augmentedEnv returns os.Environ() with ~/.local/bin, /opt/homebrew/bin, and
// /usr/local/bin ensured in PATH, plus any extra key=value overrides.
func augmentedEnv(extra map[string]string) []string {
	envMap := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	home, _ := os.UserHomeDir()
	pathParts := []string{}
	if p := envMap["PATH"]; p != "" {
		pathParts = append(pathParts, p)
	}
	for _, dir := range []string{
		filepath.Join(home, ".local", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		filepath.Join(home, ".npm-global", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".volta", "bin"),
	} {
		if dir != "" && !strings.Contains(envMap["PATH"], dir) {
			pathParts = append(pathParts, dir)
		}
	}
	envMap["PATH"] = strings.Join(pathParts, string(os.PathListSeparator))
	for k, v := range extra {
		if k != "" {
			envMap[k] = v
		}
	}
	out := make([]string, 0, len(envMap))
	for k, v := range envMap {
		out = append(out, k+"="+v)
	}
	return out
}

// lineParser abstracts the JSONL output parsers of Claude, Codex, Pi and agy.
type lineParser interface {
	Line(line []byte) []device.Event
	IsDone() bool
}

type claudeLineParser struct{ *device.Parser }

func (p claudeLineParser) IsDone() bool { return p.Done }

type codexLineParser struct{ *device.CodexParser }

func (p codexLineParser) IsDone() bool { return p.Done }

type piLineParser struct{ *device.PiParser }

func (p piLineParser) IsDone() bool { return p.Done }

type agyLineParser struct{ *device.AgyParser }

func (p agyLineParser) IsDone() bool { return p.Done }
