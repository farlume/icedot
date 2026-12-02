package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/ids"
	"github.com/nightlume/icedot/server/internal/store"
)

type deviceKey struct{}

func currentDevice(r *http.Request) *store.Device {
	return r.Context().Value(deviceKey{}).(*store.Device)
}

func (s *Server) deviceAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" || tok == r.Header.Get("Authorization") || !strings.HasPrefix(tok, "dev_") {
			writeError(w, http.StatusUnauthorized, "unauthorized", "需要设备令牌")
			return
		}
		d, err := s.store.DeviceByToken(r.Context(), tok)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "设备令牌无效，这台电脑可能已被移除")
			return
		}
		if err != nil {
			s.internal(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), deviceKey{}, d)))
	}
}

func (s *Server) hub() *device.Hub { return s.runner.Devices() }

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	ds, err := s.store.Devices(r.Context(), currentUser(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, d := range ds {
		d.Online = s.hub() != nil && s.hub().Online(d.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"devices":            ds,
		"latest_cli_version": device.Version,
	})
}

// createPairing generates a short-lived single-use pairing token and a one-line
// shell command that installs `ice`, enrolls the computer, and starts the daemon.
func (s *Server) createPairing(w http.ResponseWriter, r *http.Request) {
	key := "pairing:" + currentUser(r).ID
	if !s.throttle.allowN(key, 20) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "生成配对码过于频繁，请稍后再试")
		return
	}
	s.throttle.fail(key)
	pt, rawTok, err := s.store.CreatePairingToken(r.Context(), currentUser(r).ID, 15*time.Minute)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	base := s.baseURL(r)
	installCmd := fmt.Sprintf("curl -fsSL %s/install.sh | sh -s -- --token %s", base, rawTok)
	installCmdWin := fmt.Sprintf("irm %s/install.ps1?token=%s | iex", base, rawTok)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":              pt.ID,
		"token":           rawTok,
		"install_cmd":     installCmd,
		"install_cmd_win": installCmdWin,
		"expires_at":      pt.ExpiresAt,
	})
}

// getPairing lets the App poll whether the user has run the install script yet.
func (s *Server) getPairing(w http.ResponseWriter, r *http.Request) {
	pt, err := s.store.PairingToken(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "配对码不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	status := "pending"
	if pt.UsedAt != nil {
		status = "enrolled"
	} else if time.Now().After(pt.ExpiresAt) {
		status = "expired"
	}
	var dev *store.Device
	if pt.DeviceID != "" {
		if d, err := s.store.Device(r.Context(), currentUser(r).ID, pt.DeviceID); err == nil {
			d.Online = s.hub() != nil && s.hub().Online(d.ID)
			dev = d
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         pt.ID,
		"status":     status,
		"device_id":  pt.DeviceID,
		"device":     dev,
		"expires_at": pt.ExpiresAt,
	})
}

// enrollDevice is called by `ice enroll --server ... --token pair_...` (no password needed).
func (s *Server) enrollDevice(w http.ResponseWriter, r *http.Request) {
	throttleKey := "enroll:" + clientIP(r)
	if !s.throttle.allowN(throttleKey, 10) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "配对失败次数过多，请稍后再试")
		return
	}
	var req struct {
		Token        string               `json:"token"`
		Name         string               `json:"name"`
		Platform     string               `json:"platform"`
		Hostname     string               `json:"hostname"`
		HomeDir      string               `json:"home_dir"`
		Capabilities *device.Capabilities `json:"capabilities,omitempty"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	req.Name = strings.TrimSpace(req.Name)
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "缺少配对令牌 token")
		return
	}
	if req.Name == "" {
		req.Name = strings.TrimSuffix(strings.TrimSpace(req.Hostname), ".local")
	}
	if req.Name == "" {
		req.Name = "My Computer"
	}
	if utf8.RuneCountInString(req.Name) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "设备名称不能超过 40 个字符")
		return
	}
	d, devTok, err := s.store.EnrollWithPairingToken(r.Context(), req.Token, req.Name, req.Platform, req.Hostname, req.HomeDir)
	switch {
	case errors.Is(err, store.ErrPairingExpired):
		s.throttle.fail(throttleKey)
		writeError(w, http.StatusBadRequest, "invalid_pairing", "配对令牌无效、已使用或已过期，请在 App 重新生成")
		return
	case err != nil:
		s.internal(w, r, err)
		return
	}
	s.throttle.reset(throttleKey)
	if req.Capabilities != nil {
		if capsRaw, mErr := json.Marshal(req.Capabilities); mErr == nil {
			_ = s.store.UpdateDeviceCapabilities(r.Context(), d.ID, req.Platform, req.Hostname, req.HomeDir, capsRaw)
			d.Capabilities = capsRaw
		}
	}
	s.NotifyUser(d.UserID, "device_enrolled", map[string]any{"device_id": d.ID, "name": d.Name})
	writeJSON(w, http.StatusCreated, map[string]any{
		"device": d,
		"token":  devTok,
	})
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       *string `json:"name"`
		CLIEnabled *bool   `json:"cli_enabled"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || utf8.RuneCountInString(n) > 40 {
			writeError(w, http.StatusBadRequest, "invalid_request", "设备名称需为 1–40 个字符")
			return
		}
		req.Name = &n
	}
	d, err := s.store.UpdateDevice(r.Context(), currentUser(r).ID, r.PathValue("id"), store.DevicePatch{
		Name:       req.Name,
		CLIEnabled: req.CLIEnabled,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "设备不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	d.Online = s.hub() != nil && s.hub().Online(d.ID)
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeleteDevice(r.Context(), currentUser(r).ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "设备不存在")
	case err != nil:
		s.internal(w, r, err)
	default:
		if s.hub() != nil {
			s.hub().Disconnect(id)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) probeDevice(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.Device(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "设备不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if s.hub() == nil || s.hub().Probe(d.ID) != nil {
		writeError(w, http.StatusConflict, "device_offline", "设备不在线，无法刷新能力列表")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) listDeviceDirs(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.Device(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "设备不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	path := r.URL.Query().Get("path")
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := s.hub().ListDirs(ctx, d.ID, ids.New("rpc"), path)
	if err != nil {
		writeError(w, http.StatusConflict, "device_offline", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) deviceLogs(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.Device(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "设备不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 || lines > 300 {
		lines = 50
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := s.hub().GetLogs(ctx, d.ID, ids.New("rpc"), lines)
	if err != nil {
		writeError(w, http.StatusConflict, "device_offline", "设备不在线或拉取日志超时")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- Device daemon protocol endpoints ---

func (s *Server) deviceStream(w http.ResponseWriter, r *http.Request) {
	d := currentDevice(r)
	out, unregister := s.hub().Connect(d.ID)
	defer unregister()
	_ = s.store.TouchDevice(r.Context(), d.ID)
	s.NotifyUser(d.UserID, "device_status", map[string]any{"device_id": d.ID, "online": true})
	s.log.Info("device connected", "device", d.ID, "name", d.Name)
	defer func() {
		_ = s.store.TouchDevice(context.WithoutCancel(r.Context()), d.ID)
		s.NotifyUser(d.UserID, "device_status", map[string]any{"device_id": d.ID, "online": false})
		s.log.Info("device disconnected", "device", d.ID)
	}()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": connected\n\n")
	_ = rc.Flush()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			_ = rc.Flush()
		case o, ok := <-out:
			if !ok {
				return
			}
			data, _ := json.Marshal(o.Data)
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", o.Name, data); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

func (s *Server) deviceCapabilities(w http.ResponseWriter, r *http.Request) {
	var caps device.Capabilities
	if !decode(w, r, &caps) {
		return
	}
	raw, _ := json.Marshal(caps)
	d := currentDevice(r)
	if err := s.store.UpdateDeviceCapabilities(r.Context(), d.ID, caps.Platform, caps.Hostname, caps.HomeDir, raw); err != nil {
		s.internal(w, r, err)
		return
	}
	s.NotifyUser(d.UserID, "device_capabilities", map[string]any{"device_id": d.ID})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceEvents(w http.ResponseWriter, r *http.Request) {
	var batch device.EventBatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&batch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求格式错误")
		return
	}
	evs := batch.Events[:0]
	for _, e := range batch.Events {
		if e.Type != device.EvFile {
			evs = append(evs, e)
		}
	}
	if s.hub().Deliver(currentDevice(r).ID, r.PathValue("turn"), evs) != nil {
		writeError(w, http.StatusGone, "turn_over", "这一轮已经结束")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceSendFile(w http.ResponseWriter, r *http.Request) {
	d := currentDevice(r)
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, files.MaxDeliverable))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "文件不能超过 100MB")
		return
	}
	f, err := s.files.SaveFromDevice(r.Context(), d.UserID, r.URL.Query().Get("name"), data)
	switch {
	case errors.Is(err, files.ErrUnsupported):
		writeError(w, http.StatusUnsupportedMediaType, "unsupported", "不支持发送这种类型的文件")
		return
	case errors.Is(err, files.ErrBadName):
		writeError(w, http.StatusBadRequest, "invalid_request", "文件名无效")
		return
	case err != nil:
		s.internal(w, r, err)
		return
	}
	ev := device.Event{Type: device.EvFile, FileID: f.ID}
	if s.hub().Deliver(d.ID, r.PathValue("turn"), []device.Event{ev}) != nil {
		writeError(w, http.StatusGone, "turn_over", "这一轮已经结束")
		return
	}
	writeJSON(w, http.StatusCreated, f.Attachment())
}

func (s *Server) deviceSetupEvents(w http.ResponseWriter, r *http.Request) {
	var batch device.SetupEventBatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&batch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求格式错误")
		return
	}
	if s.hub().DeliverSetup(currentDevice(r).ID, r.PathValue("setup"), batch.Events) != nil {
		writeError(w, http.StatusGone, "setup_over", "初始化任务已结束")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceRPCReply(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "读取响应失败")
		return
	}
	if !s.hub().ResolveRPC(currentDevice(r).ID, r.PathValue("req"), json.RawMessage(body)) {
		writeError(w, http.StatusGone, "rpc_expired", "请求已超时或设备不匹配")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deviceFile(w http.ResponseWriter, r *http.Request) {
	s.serveFile(w, r, currentDevice(r).UserID)
}

// --- Self-hosted one-line install script & binary downloads ---

var reBinaryName = regexp.MustCompile(`^ice-(darwin|linux)-(amd64|arm64)$|^ice-windows-(amd64|arm64)\.exe$`)

func (s *Server) downloadBinary(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !reBinaryName.MatchString(name) {
		writeError(w, http.StatusNotFound, "not_found", "不支持的目标平台")
		return
	}
	if s.BinDir == "" {
		writeError(w, http.StatusNotFound, "not_found", "服务器未配置二进制分发目录 (ICE_BIN_DIR)")
		return
	}
	p := filepath.Join(s.BinDir, name)
	if _, err := os.Stat(p); err != nil {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("未找到 %s，请先在服务端执行 scripts/build-ice.sh 构建客户端二进制", name))
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	http.ServeFile(w, r, p)
}

// shellSingleQuote wraps s in POSIX single quotes so shell expansions like $() or backticks never run.
func shellSingleQuote(s string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return -1
		}
		return r
	}, s)
	return "'" + strings.ReplaceAll(clean, "'", `'\''`) + "'"
}

// psSingleQuote escapes s for a PowerShell single-quoted literal (stripping control chars and doubling ').
func psSingleQuote(s string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return -1
		}
		return r
	}, s)
	return strings.ReplaceAll(clean, "'", "''")
}

func (s *Server) installScript(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	if base == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "无法确定服务端地址，请配置 PUBLIC_URL")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, installScriptTemplate, shellSingleQuote(base))
}

func (s *Server) installScriptPS1(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	if base == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "无法确定服务端地址，请配置 PUBLIC_URL")
		return
	}
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, installScriptPS1Template, psSingleQuote(base), psSingleQuote(tok))
}

const installScriptPS1Template = `# Ice CLI & Daemon Windows PowerShell Installer
$ErrorActionPreference = 'Stop'
$Server = '%s'
$Token  = '%s'

$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'Arm64') { 'arm64' } else { 'amd64' }
$BinDir = Join-Path $env:LOCALAPPDATA 'Ice\bin'
$BinPath = Join-Path $BinDir 'ice.exe'
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

$DownloadUrl = "$Server/downloads/ice-windows-$Arch.exe"
Write-Host "▸ 正在下载 ice (windows/$Arch)..."
$TmpPath = "$BinPath.tmp.$PID"
Invoke-WebRequest -Uri $DownloadUrl -OutFile $TmpPath -UseBasicParsing
Move-Item -Force $TmpPath $BinPath
Write-Host "✓ 已安装 ice 到 $BinPath"

$UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if ($UserPath -notlike "*$BinDir*") {
    $NewPath = if ([string]::IsNullOrEmpty($UserPath)) { $BinDir } else { "$UserPath;$BinDir" }
    [Environment]::SetEnvironmentVariable('Path', $NewPath, 'User')
    $env:Path = "$BinDir;$env:Path"
}

if (-not [string]::IsNullOrEmpty($Token)) {
    Write-Host "▸ 正在绑定设备到 $Server ..."
    & $BinPath enroll --server $Server --token $Token
    Write-Host "▸ 正在启动后台守护进程..."
    & $BinPath daemon install
    Write-Host ""
    Write-Host "✓ 设备已上线！现在可以在 Ice App 里看到这台电脑并创建智能体了。"
    Write-Host "  常用命令: ice whoami | ice agent list | ice daemon status | ice update"
} else {
    Write-Host "✓ ice CLI 安装完成。请运行: ice enroll --server $Server --token <PAIR_TOKEN>"
}
`

const installScriptTemplate = `#!/bin/sh
set -eu

SERVER=%s
TOKEN=""
NAME=""
WORK_DIR=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --token) TOKEN="$2"; shift 2 ;;
    --server) SERVER="$2"; shift 2 ;;
    --name) NAME="$2"; shift 2 ;;
    --dir) WORK_DIR="$2"; shift 2 ;;
    *) shift ;;
  esac
done

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

case "$OS" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $OS" >&2; exit 1 ;;
esac

BIN_DIR="$HOME/.local/bin"
BIN_PATH="$BIN_DIR/ice"
mkdir -p "$BIN_DIR"

DOWNLOAD_URL="${SERVER}/downloads/ice-${OS}-${ARCH}"
echo "▸ 正在下载 ice (${OS}/${ARCH})..."
TMP_BIN="${BIN_PATH}.tmp.$$"
if ! curl -fsSL "$DOWNLOAD_URL" -o "$TMP_BIN"; then
  rm -f "$TMP_BIN"
  echo "✗ 下载失败: $DOWNLOAD_URL" >&2
  echo "  请确认服务器已构建 dist/ice-${OS}-${ARCH}，或手动编译 cmd/ice。" >&2
  exit 1
fi
chmod +x "$TMP_BIN"
mv -f "$TMP_BIN" "$BIN_PATH"
echo "✓ 已安装 ice 到 $BIN_PATH"

# Ensure ~/.local/bin is in PATH for interactive shells
PATH_LINE='export PATH="$HOME/.local/bin:$PATH"'
for RC in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.profile"; do
  if [ -f "$RC" ]; then
    if ! grep -F '.local/bin' "$RC" >/dev/null 2>&1; then
      printf '\n# Ice CLI\n%%s\n' "$PATH_LINE" >> "$RC"
    fi
  fi
done
export PATH="$BIN_DIR:$PATH"

if [ -n "$TOKEN" ]; then
  echo "▸ 正在绑定设备到 $SERVER ..."
  if [ -n "$NAME" ]; then
    "$BIN_PATH" enroll --server "$SERVER" --token "$TOKEN" --name "$NAME" ${WORK_DIR:+--dir "$WORK_DIR"}
  else
    "$BIN_PATH" enroll --server "$SERVER" --token "$TOKEN" ${WORK_DIR:+--dir "$WORK_DIR"}
  fi
  echo "▸ 正在启动后台守护进程..."
  "$BIN_PATH" daemon install
  echo ""
  echo "✓ 设备已上线！现在可以在 Ice App 里看到这台设备并创建智能体了。"
  echo "  常用命令："
  echo "    ice whoami                 # 查看当前账号与设备"
  echo "    ice agent list             # 查看所有智能体"
  echo "    ice chat send <name> \"...\" # 给智能体发消息"
  echo "    ice schedule list          # 查看定时任务"
  echo "    ice daemon status          # 查看后台服务状态"
  echo "  （若新终端找不到 ice，请执行: export PATH=\"\$HOME/.local/bin:\$PATH\"）"
else
  echo "✓ ice CLI 安装完成。可使用 ice enroll --server $SERVER --token <PAIR_TOKEN> 绑定设备。"
fi
`
