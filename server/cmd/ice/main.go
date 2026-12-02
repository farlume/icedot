// ice is the unified CLI and background daemon for Ice.
//
// Once installed via the one-line pairing script from the Ice mobile app, `ice`
// keeps this machine online for remote coding agents (Claude Code, Codex, Pi)
// AND lets you (or any local agent) operate all of your Ice platform features:
// agents, chat sessions, schedules, files, devices, and GitHub repos.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/deviceagent"
)

const version = device.Version

const rootUsage = `ice — Ice 统一命令行与设备守护进程

设备配对与守护进程：
  ice enroll --server <URL> --token <pair_xxx> [--name <名称>] [--dir <默认目录>]
  ice daemon <run|install|start|stop|restart|status|logs>
  ice update [--force]           从服务器拉取最新版 ice 并原子替换、重启守护进程
  ice whoami

平台能力（复用当前设备令牌，支持 --json 输出）：
  ice device <list|probe|rename|remove>
  ice agent  <list|show|create|update|delete|setup>
  ice chat   <send|history|attach|stop|new-session>
  ice schedule <list|create|delete>
  ice file   <send|upload|download>
  ice github <status|repos>

内部命令：
  ice mcp --turn <turn_id>       供 Claude Code / Codex 调用的 send_file MCP 服务
  ice version                    查看版本号
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(rootUsage)
		return
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "enroll":
		err = cmdEnroll(rest)
	case "daemon":
		err = cmdDaemon(rest)
	case "run":
		err = daemonRun(rest)
	case "whoami":
		err = cmdWhoami(rest)
	case "device", "devices":
		err = cmdDevice(rest)
	case "agent", "agents", "bot", "bots":
		err = cmdAgent(rest)
	case "chat":
		err = cmdChat(rest)
	case "schedule", "schedules", "task", "tasks":
		err = cmdSchedule(rest)
	case "file", "files":
		err = cmdFile(rest)
	case "github", "gh":
		err = cmdGitHub(rest)
	case "connector", "connectors":
		err = cmdConnector(rest)
	case "memory", "memories":
		err = cmdMemory(rest)
	case "update", "upgrade":
		err = cmdUpdate(rest)
	case "mcp":
		err = cmdMCP(rest)
	case "version", "-v", "--version":
		fmt.Printf("ice %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	case "help", "-h", "--help":
		fmt.Print(rootUsage)
		return
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n%s", cmd, rootUsage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ice:", err)
		os.Exit(1)
	}
}

func configFlag(fs *flag.FlagSet) *string {
	return fs.String("config", deviceagent.DefaultConfigPath(), "配置文件路径")
}

func loadConfig(path string) (deviceagent.Config, error) {
	cfg, err := deviceagent.LoadConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("未找到配置 %s，请先在 Ice App「我的 → 添加设备」获取配对脚本并运行", path)
	}
	if err == nil && (cfg.Server == "" || cfg.Token == "") {
		err = fmt.Errorf("配置文件 %s 不完整，请重新运行 ice enroll", path)
	}
	return cfg, err
}

// apiCall executes a JSON HTTP request against cfg.Server.
func apiCall(method, rawURL, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("连不上服务器：%w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return errors.New(e.Error.Message)
		}
		return fmt.Errorf("服务器返回 %s", resp.Status)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func cmdEnroll(args []string) error {
	fs := flag.NewFlagSet("enroll", flag.ExitOnError)
	cfgPath := configFlag(fs)
	server := fs.String("server", "", "Ice 服务器地址")
	token := fs.String("token", "", "一次性配对令牌 (pair_xxx)")
	host, _ := os.Hostname()
	name := fs.String("name", strings.TrimSuffix(host, ".local"), "设备显示名称")
	dir := fs.String("dir", "", "默认工作目录")
	perm := fs.String("permission-mode", deviceagent.DefaultPermissionMode, "权限模式 (bypassPermissions / acceptEdits)")
	_ = fs.Parse(args)

	srv := strings.TrimRight(strings.TrimSpace(*server), "/")
	tok := strings.TrimSpace(*token)
	if srv == "" || tok == "" {
		return errors.New("用法: ice enroll --server <URL> --token <pair_xxx> [--name <名称>]")
	}
	if !strings.HasPrefix(srv, "http://") && !strings.HasPrefix(srv, "https://") {
		srv = "https://" + srv
	}
	home, _ := os.UserHomeDir()
	caps := deviceagent.ProbeCapabilities(context.Background(), deviceagent.Config{})

	var res struct {
		Device struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"device"`
		Token string `json:"token"`
	}
	payload := map[string]any{
		"token":        tok,
		"name":         strings.TrimSpace(*name),
		"platform":     runtime.GOOS + "/" + runtime.GOARCH,
		"hostname":     host,
		"home_dir":     home,
		"capabilities": caps,
	}
	if err := apiCall(http.MethodPost, srv+"/api/devices/enroll", "", payload, &res); err != nil {
		return err
	}
	cfg := deviceagent.Config{
		Server:         srv,
		Token:          res.Token,
		DeviceID:       res.Device.ID,
		Name:           res.Device.Name,
		Dir:            strings.TrimSpace(*dir),
		PermissionMode: strings.TrimSpace(*perm),
	}
	if err := deviceagent.SaveConfig(*cfgPath, cfg); err != nil {
		return err
	}

	var found []string
	for _, p := range caps.Providers {
		if p.Installed {
			found = append(found, fmt.Sprintf("%s (%s)", p.Name, firstNonEmpty(p.Version, "installed")))
		}
	}
	fmt.Printf("✓ 设备「%s」(%s) 配对成功！\n", cfg.Name, cfg.DeviceID)
	fmt.Printf("  配置文件: %s\n", *cfgPath)
	if len(found) > 0 {
		fmt.Printf("  已检测到本地 Agent: %s\n", strings.Join(found, ", "))
	} else {
		fmt.Println("  提示: 暂未在 PATH 中检测到 claude / codex / pi，安装后运行 ice device probe 即可刷新。")
	}
	return nil
}

func cmdWhoami(args []string) error {
	fs := flag.NewFlagSet("whoami", flag.ExitOnError)
	cfgPath := configFlag(fs)
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	_ = fs.Parse(args)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	var out map[string]any
	if err := apiCall(http.MethodGet, cfg.Server+"/api/me", cfg.Token, nil, &out); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(out)
	}
	fmt.Printf("用户:   %v (%v)\n", out["display_name"], out["username"])
	fmt.Printf("服务器: %s\n", cfg.Server)
	fmt.Printf("设备:   %s (%s)\n", cfg.Name, cfg.DeviceID)
	if dev, ok := out["device"].(map[string]any); ok {
		online := "离线"
		if b, _ := dev["online"].(bool); b {
			online = "在线"
		}
		fmt.Printf("状态:   %s\n", online)
	}
	return nil
}

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	cfgPath := configFlag(fs)
	turn := fs.String("turn", firstNonEmpty(os.Getenv("ICE_TURN_ID"), os.Getenv("ICE_CURRENT_TURN_ID")), "turn id")
	_ = fs.Parse(args)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	return deviceagent.ServeMCP(cfg, *turn, os.Stdin, os.Stdout)
}

// cmdUpdate downloads the latest `ice` binary for this platform from the configured
// server, atomically replaces the running executable (safe on Apple Silicon codesign),
// and restarts the background daemon.
func cmdUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	cfgPath := configFlag(fs)
	force := fs.Bool("force", false, "即使版本号一致也强制重新下载替换")
	noRestart := fs.Bool("no-restart", false, "替换后不重启后台守护进程")
	_ = fs.Parse(args)

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	var ver struct {
		ServerVersion    string `json:"server_version"`
		LatestCLIVersion string `json:"latest_cli_version"`
	}
	if err := apiCall(http.MethodGet, cfg.Server+"/api/version", "", nil, &ver); err == nil && ver.LatestCLIVersion != "" {
		if !*force && ver.LatestCLIVersion == version {
			fmt.Printf("✓ 当前已是最新版本 ice %s\n", version)
			return nil
		}
		fmt.Printf("▸ 发现版本 %s（当前 %s），开始下载...\n", ver.LatestCLIVersion, version)
	} else {
		fmt.Printf("▸ 正在从 %s 拉取最新 ice 二进制...\n", cfg.Server)
	}

	self := resolveSelfBinary()
	if self == "" {
		return errors.New("无法定位当前 ice 可执行文件路径")
	}
	binName := fmt.Sprintf("ice-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	dlURL := cfg.Server + "/downloads/" + binName

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载 %s 失败：服务器返回 %s", binName, resp.Status)
	}

	// Write to a sibling temp file and atomically rename (never overwrite in-place on macOS arm64).
	tmpFile, err := os.CreateTemp(filepath.Dir(self), ".ice-update-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() { _ = os.Remove(tmpPath) }
	n, copyErr := io.Copy(tmpFile, resp.Body)
	closeErr := tmpFile.Close()
	if copyErr != nil {
		cleanupTmp()
		return fmt.Errorf("写入新版本失败：%w", copyErr)
	}
	if closeErr != nil {
		cleanupTmp()
		return closeErr
	}
	if n < 1024*64 {
		cleanupTmp()
		return fmt.Errorf("下载的文件过小 (%d 字节)，已中止替换", n)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			cleanupTmp()
			return err
		}
	}

	if runtime.GOOS == "windows" {
		// On Windows a running exe cannot be unlinked, but can be renamed aside.
		oldPath := self + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(self, oldPath); err != nil {
			cleanupTmp()
			return fmt.Errorf("备份旧版本失败：%w", err)
		}
		if err := os.Rename(tmpPath, self); err != nil {
			_ = os.Rename(oldPath, self)
			cleanupTmp()
			return fmt.Errorf("替换新版本失败：%w", err)
		}
	} else {
		if err := os.Rename(tmpPath, self); err != nil {
			cleanupTmp()
			return fmt.Errorf("原子替换失败：%w", err)
		}
	}

	out, _ := exec.Command(self, "version").CombinedOutput()
	fmt.Printf("✓ 已更新到 %s (%s)\n", strings.TrimSpace(string(out)), self)

	if !*noRestart {
		fmt.Println("▸ 正在重启后台守护进程...")
		cmd := exec.Command(self, "daemon", "restart", "--config", *cfgPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "⚠️ 重启守护进程失败（请手动运行 ice daemon restart）：%v\n", err)
		}
	}
	return nil
}

// streamSSE reads an SSE response stream and invokes onEvent for each event.
func streamSSE(ctx context.Context, method, rawURL, token string, body io.Reader, contentType string, onEvent func(name, data string)) error {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("连不上服务器：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return errors.New(e.Error.Message)
		}
		return fmt.Errorf("服务器返回 %s", resp.Status)
	}
	br := bufio.NewReaderSize(resp.Body, 64*1024)
	var ev, data string
	for {
		line, rerr := br.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if ev != "" {
				onEvent(ev, data)
			}
			ev, data = "", ""
		} else if strings.HasPrefix(line, "event:") {
			ev = strings.TrimSpace(line[6:])
		} else if strings.HasPrefix(line, "data:") {
			part := strings.TrimPrefix(line[5:], " ")
			if data != "" {
				data += "\n"
			}
			data += part
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				if ev != "" {
					onEvent(ev, data)
				}
				return nil
			}
			return rerr
		}
	}
}

// resolveSelfBinary returns the absolute path to the running `ice` executable.
func resolveSelfBinary() string {
	self, err := os.Executable()
	if err != nil {
		if p, lerr := exec.LookPath("ice"); lerr == nil {
			return p
		}
		return ""
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		return real
	}
	return self
}
