package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nightlume/icedot/server/internal/deviceagent"
)

const daemonUsage = `用法: ice daemon <子命令>
  ice daemon run       在前台运行设备守护进程
  ice daemon install   安装并启动开机自启后台服务（macOS launchd / Linux systemd / nohup）
  ice daemon start     启动后台守护进程
  ice daemon stop      停止后台守护进程
  ice daemon restart   重启后台守护进程
  ice daemon status    查看后台守护进程状态
  ice daemon logs      查看守护进程日志（默认最近 100 行）
`

func cmdDaemon(args []string) error {
	if len(args) == 0 {
		fmt.Print(daemonUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "run":
		return daemonRun(rest)
	case "install":
		return daemonInstall(rest)
	case "start":
		return daemonStart(rest)
	case "stop":
		return daemonStop(rest)
	case "restart":
		_ = daemonStop(rest)
		time.Sleep(300 * time.Millisecond)
		return daemonStart(rest)
	case "status":
		return daemonStatus(rest)
	case "logs":
		return daemonLogs(rest)
	case "help", "-h", "--help":
		fmt.Print(daemonUsage)
		return nil
	default:
		return fmt.Errorf("未知子命令: daemon %s\n%s", sub, daemonUsage)
	}
}

func daemonDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "ice")
}

func daemonLogPath() string { return filepath.Join(daemonDir(), "daemon.log") }
func daemonPIDPath() string { return filepath.Join(daemonDir(), "daemon.pid") }

func daemonRun(args []string) error {
	fs := flag.NewFlagSet("daemon run", flag.ExitOnError)
	cfgPath := configFlag(fs)
	_ = fs.Parse(args)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	absCfg, err := filepath.Abs(*cfgPath)
	if err != nil {
		return err
	}
	self := resolveSelfBinary()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	mode := firstNonEmpty(cfg.PermissionMode, deviceagent.DefaultPermissionMode)
	log.Info("ice daemon starting", "name", cfg.Name, "device_id", cfg.DeviceID, "server", cfg.Server, "permission_mode", mode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = deviceagent.New(cfg, absCfg, self, log).Run(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func macPlistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "dev.ice.daemon.plist")
}

func linuxUnitPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user", "ice-daemon.service")
}

func hasSystemdUser() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	return exec.Command("systemctl", "--user", "show-environment").Run() == nil
}

func daemonInstall(args []string) error {
	fs := flag.NewFlagSet("daemon install", flag.ExitOnError)
	cfgPath := configFlag(fs)
	_ = fs.Parse(args)
	if _, err := loadConfig(*cfgPath); err != nil {
		return err
	}
	absCfg, _ := filepath.Abs(*cfgPath)
	self := resolveSelfBinary()
	if self == "" {
		return errors.New("无法定位 ice 可执行文件路径")
	}
	_ = os.MkdirAll(daemonDir(), 0o700)

	switch {
	case runtime.GOOS == "darwin":
		plist := macPlistPath()
		_ = os.MkdirAll(filepath.Dir(plist), 0o755)
		logFile := daemonLogPath()
		content := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>dev.ice.daemon</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>run</string>
    <string>--config</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, self, absCfg, logFile, logFile)
		if err := os.WriteFile(plist, []byte(content), 0o644); err != nil {
			return err
		}
		uid := strconv.Itoa(os.Getuid())
		_ = exec.Command("launchctl", "bootout", "gui/"+uid, plist).Run()
		if err := exec.Command("launchctl", "bootstrap", "gui/"+uid, plist).Run(); err != nil {
			// Fallback to legacy launchctl load or nohup if not inside a GUI session (e.g. SSH).
			if err2 := exec.Command("launchctl", "load", "-w", plist).Run(); err2 != nil {
				return startNohup(self, absCfg)
			}
		}
		fmt.Printf("✓ 已安装并启动 macOS LaunchAgent (%s)\n", plist)
		return nil

	case hasSystemdUser():
		unit := linuxUnitPath()
		_ = os.MkdirAll(filepath.Dir(unit), 0o755)
		content := fmt.Sprintf(`[Unit]
Description=Ice Device Daemon
After=network-online.target

[Service]
Type=simple
ExecStart=%s daemon run --config %s
Restart=always
RestartSec=3

[Install]
WantedBy=default.target
`, self, absCfg)
		if err := os.WriteFile(unit, []byte(content), 0o644); err != nil {
			return err
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		if err := exec.Command("systemctl", "--user", "enable", "--now", "ice-daemon.service").Run(); err != nil {
			return startNohup(self, absCfg)
		}
		fmt.Printf("✓ 已安装并启动 systemd 用户服务 (%s)\n", unit)
		return nil

	default:
		return startNohup(self, absCfg)
	}
}

func startNohup(self, absCfg string) error {
	_ = stopNohup()
	_ = os.MkdirAll(daemonDir(), 0o700)
	logFile, err := os.OpenFile(daemonLogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	cmd := exec.Command(self, "daemon", "run", "--config", absCfg)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	detachDaemonCmd(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = os.WriteFile(daemonPIDPath(), []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o600)
	fmt.Printf("✓ 已在后台启动 ice daemon (PID %d，日志: %s)\n", cmd.Process.Pid, daemonLogPath())
	return nil
}

func stopNohup() error {
	b, err := os.ReadFile(daemonPIDPath())
	if err != nil {
		return nil
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err == nil && pid > 0 {
		stopProcess(pid)
	}
	_ = os.Remove(daemonPIDPath())
	return nil
}

func daemonStart(args []string) error {
	fs := flag.NewFlagSet("daemon start", flag.ExitOnError)
	cfgPath := configFlag(fs)
	_ = fs.Parse(args)
	absCfg, _ := filepath.Abs(*cfgPath)
	self := resolveSelfBinary()
	switch {
	case runtime.GOOS == "darwin":
		if _, err := os.Stat(macPlistPath()); err == nil {
			uid := strconv.Itoa(os.Getuid())
			if exec.Command("launchctl", "bootstrap", "gui/"+uid, macPlistPath()).Run() == nil {
				fmt.Println("✓ 已启动 ice daemon")
				return nil
			}
		}
		return daemonInstall(args)
	case hasSystemdUser():
		if _, err := os.Stat(linuxUnitPath()); err == nil {
			if exec.Command("systemctl", "--user", "start", "ice-daemon.service").Run() == nil {
				fmt.Println("✓ 已启动 ice daemon")
				return nil
			}
		}
		return daemonInstall(args)
	default:
		return startNohup(self, absCfg)
	}
}

func daemonStop(args []string) error {
	switch {
	case runtime.GOOS == "darwin":
		if _, err := os.Stat(macPlistPath()); err == nil {
			uid := strconv.Itoa(os.Getuid())
			_ = exec.Command("launchctl", "bootout", "gui/"+uid, macPlistPath()).Run()
		}
	case hasSystemdUser():
		_ = exec.Command("systemctl", "--user", "stop", "ice-daemon.service").Run()
	}
	_ = stopNohup()
	fmt.Println("✓ 已停止 ice daemon")
	return nil
}

func daemonStatus(args []string) error {
	fs := flag.NewFlagSet("daemon status", flag.ExitOnError)
	cfgPath := configFlag(fs)
	_ = fs.Parse(args)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	fmt.Printf("设备:   %s (%s)\n服务器: %s\n日志:   %s\n", cfg.Name, cfg.DeviceID, cfg.Server, daemonLogPath())

	// Check local process state.
	runningLocal := false
	if b, err := os.ReadFile(daemonPIDPath()); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && processAlive(pid) {
			fmt.Printf("进程:   运行中 (PID %d)\n", pid)
			runningLocal = true
		}
	}
	if !runningLocal && runtime.GOOS == "darwin" {
		if out, err := exec.Command("launchctl", "list", "dev.ice.daemon").CombinedOutput(); err == nil && strings.Contains(string(out), "PID") {
			fmt.Println("进程:   运行中 (launchd)")
			runningLocal = true
		}
	}
	if !runningLocal && hasSystemdUser() {
		if out, err := exec.Command("systemctl", "--user", "is-active", "ice-daemon.service").CombinedOutput(); err == nil && strings.TrimSpace(string(out)) == "active" {
			fmt.Println("进程:   运行中 (systemd)")
			runningLocal = true
		}
	}
	if !runningLocal {
		fmt.Println("进程:   未检测到本地守护进程（可运行 ice daemon start）")
	}

	// Also query server-side online status.
	var me map[string]any
	if err := apiCall("GET", cfg.Server+"/api/me", cfg.Token, nil, &me); err == nil {
		if dev, ok := me["device"].(map[string]any); ok {
			if on, _ := dev["online"].(bool); on {
				fmt.Println("连接:   在线 ✓")
			} else {
				fmt.Println("连接:   离线")
			}
		}
	}
	return nil
}

func daemonLogs(args []string) error {
	fs := flag.NewFlagSet("daemon logs", flag.ExitOnError)
	lines := fs.Int("n", 100, "显示最后 N 行")
	_ = fs.Parse(args)
	p := daemonLogPath()
	f, err := os.Open(p)
	if err != nil {
		if hasSystemdUser() {
			cmd := exec.Command("journalctl", "--user", "-u", "ice-daemon.service", "-n", strconv.Itoa(*lines), "--no-pager")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		}
		return fmt.Errorf("未找到日志文件 %s", p)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > *lines {
		all = all[len(all)-*lines:]
	}
	for _, l := range all {
		fmt.Println(l)
	}
	return nil
}
