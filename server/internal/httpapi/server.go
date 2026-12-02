// Package httpapi maps HTTP requests onto the store, GitHub integration, and device agent runner.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/agent"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/oauth"
	"github.com/nightlume/icedot/server/internal/secret"
	"github.com/nightlume/icedot/server/internal/store"
	"github.com/nightlume/icedot/server/internal/web"
)

type Server struct {
	store     *store.Store
	files     *files.Service
	runner    *agent.Runner
	secret    *secret.Box
	log       *slog.Logger
	throttle  *loginThrottle
	events    *userEventHub
	startedAt time.Time
	// Registration is "open", "invite", or "closed".
	Registration string
	// PublicURL is how phones and devices reach the server (optional; inferred from Host if empty).
	PublicURL string
	// BinDir holds prebuilt `ice-{os}-{arch}` binaries served at /downloads/{name}.
	BinDir string
	// GitHubOAuth enables browser OAuth flow for GitHub when configured.
	GitHubOAuth *oauth.Provider
	// GoogleOAuth enables browser OAuth flow for Google Workspace (Gmail, Calendar, Drive).
	GoogleOAuth *oauth.Provider
	flows       *oauth.Flows
	mcpFlows    *mcpOAuthFlows
	approvals   *approvalHub
	httpClient  *http.Client
}

func New(st *store.Store, fs *files.Service, r *agent.Runner, box *secret.Box, log *slog.Logger) *Server {
	return &Server{
		store:      st,
		files:      fs,
		approvals:  newApprovalHub(),
		runner:     r,
		secret:     box,
		log:        log,
		throttle:   newLoginThrottle(),
		events:     newUserEventHub(),
		startedAt:  time.Now(),
		flows:      oauth.NewFlows(),
		mcpFlows:   newMCPOAuthFlows(),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Auth & profile
	mux.HandleFunc("GET /api/auth/options", s.authOptions)
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.auth(s.logout))
	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("GET /api/version", s.versionInfo)
	mux.HandleFunc("GET /api/events", s.auth(s.userEvents))
	mux.HandleFunc("GET /api/notifications", s.auth(s.notifications))

	// Agents (canonical /api/bots kept for client parity + /api/agents aliases)
	mux.HandleFunc("GET /api/bots", s.auth(s.listBots))
	mux.HandleFunc("POST /api/bots", s.auth(s.createBot))
	mux.HandleFunc("GET /api/bots/{id}", s.auth(s.getBot))
	mux.HandleFunc("PATCH /api/bots/{id}", s.auth(s.updateBot))
	mux.HandleFunc("DELETE /api/bots/{id}", s.auth(s.deleteBot))
	mux.HandleFunc("GET /api/bots/{id}/env", s.auth(s.getBotEnv))
	mux.HandleFunc("GET /api/bots/{id}/git-status", s.auth(s.botGitStatus))
	mux.HandleFunc("GET /api/bots/{id}/memories", s.auth(s.listMemories))
	mux.HandleFunc("POST /api/bots/{id}/memories", s.auth(s.addMemory))
	mux.HandleFunc("DELETE /api/bots/{id}/memories/{mid}", s.auth(s.deleteMemory))
	mux.HandleFunc("GET /api/bots/{id}/prompts", s.auth(s.listQuickPrompts))
	mux.HandleFunc("POST /api/bots/{id}/prompts", s.auth(s.addQuickPrompt))
	mux.HandleFunc("DELETE /api/bots/{id}/prompts/{pid}", s.auth(s.deleteQuickPrompt))
	mux.HandleFunc("POST /api/bots/{id}/approvals", s.auth(s.requestApproval))
	mux.HandleFunc("GET /api/approvals/pending", s.auth(s.listPendingApprovals))
	mux.HandleFunc("POST /api/approvals/{aid}/decision", s.auth(s.decideApproval))
	mux.HandleFunc("POST /api/bots/{id}/setup", s.auth(s.runBotSetup))
	mux.HandleFunc("GET /api/bots/{id}/setup/stream", s.auth(s.streamBotSetup))

	// Per-agent multi-session (threads)
	mux.HandleFunc("GET /api/bots/{id}/sessions", s.auth(s.listSessions))
	mux.HandleFunc("POST /api/bots/{id}/sessions", s.auth(s.createSession))
	mux.HandleFunc("PATCH /api/bots/{id}/sessions/{sid}", s.auth(s.updateSession))
	mux.HandleFunc("DELETE /api/bots/{id}/sessions/{sid}", s.auth(s.deleteSession))

	// Chat & search
	mux.HandleFunc("GET /api/bots/{id}/messages", s.auth(s.listMessages))
	mux.HandleFunc("POST /api/bots/{id}/messages", s.auth(s.sendMessage))
	mux.HandleFunc("GET /api/bots/{id}/stream", s.auth(s.attachStream))
	mux.HandleFunc("POST /api/bots/{id}/stop", s.auth(s.stop))
	mux.HandleFunc("POST /api/bots/{id}/new_session", s.auth(s.newSession))
	mux.HandleFunc("POST /api/bots/{id}/read", s.auth(s.markRead))
	mux.HandleFunc("GET /api/bots/{id}/search", s.auth(s.searchBot))
	mux.HandleFunc("GET /api/search", s.auth(s.search))

	// Scheduled tasks (per-agent and global)
	mux.HandleFunc("GET /api/schedules", s.auth(s.listAllSchedules))
	mux.HandleFunc("DELETE /api/schedules/{id}", s.auth(s.cancelScheduleByID))
	mux.HandleFunc("GET /api/bots/{id}/tasks", s.auth(s.listTasks))
	mux.HandleFunc("POST /api/bots/{id}/tasks", s.auth(s.createTask))
	mux.HandleFunc("DELETE /api/bots/{id}/tasks/{task}", s.auth(s.cancelTask))

	// GitHub & Connectors
	mux.HandleFunc("GET /api/connectors", s.auth(s.listConnectors))
	mux.HandleFunc("POST /api/connectors", s.auth(s.createConnector))
	mux.HandleFunc("POST /api/connectors/oauth/start", s.auth(s.startConnectorOAuth))
	mux.HandleFunc("PUT /api/connectors/{id}", s.auth(s.updateConnector))
	mux.HandleFunc("POST /api/connectors/{id}/test", s.auth(s.testConnector))
	mux.HandleFunc("POST /api/connectors/{id}/call", s.auth(s.callConnector))
	mux.HandleFunc("DELETE /api/connectors/{id}", s.auth(s.deleteConnector))
	mux.HandleFunc("GET /api/github/status", s.auth(s.githubStatus))
	mux.HandleFunc("POST /api/github/oauth", s.auth(s.githubStartOAuth))
	mux.HandleFunc("PUT /api/github/token", s.auth(s.githubSaveToken))
	mux.HandleFunc("DELETE /api/github", s.auth(s.githubDisconnect))
	mux.HandleFunc("GET /api/github/repos", s.auth(s.githubRepos))
	mux.HandleFunc("GET /api/oauth/callback", s.oauthCallback)

	// Files
	mux.HandleFunc("POST /api/uploads", s.auth(s.upload))
	mux.HandleFunc("GET /api/files/{id}", s.auth(s.file))

	// Device management (user auth, works for both App sessions and `ice` CLI device tokens)
	mux.HandleFunc("GET /api/devices", s.auth(s.listDevices))
	mux.HandleFunc("POST /api/pairings", s.auth(s.createPairing))
	mux.HandleFunc("GET /api/pairings/{id}", s.auth(s.getPairing))
	mux.HandleFunc("PATCH /api/devices/{id}", s.auth(s.updateDevice))
	mux.HandleFunc("DELETE /api/devices/{id}", s.auth(s.deleteDevice))
	mux.HandleFunc("POST /api/devices/{id}/probe", s.auth(s.probeDevice))
	mux.HandleFunc("GET /api/devices/{id}/dirs", s.auth(s.listDeviceDirs))
	mux.HandleFunc("GET /api/devices/{id}/logs", s.auth(s.deviceLogs))

	// Public pairing enrollment & self-hosted `ice` binary distribution
	mux.HandleFunc("POST /api/devices/enroll", s.enrollDevice)
	mux.HandleFunc("GET /install.sh", s.installScript)
	mux.HandleFunc("GET /install.ps1", s.installScriptPS1)
	mux.HandleFunc("GET /downloads/{name}", s.downloadBinary)

	// Device daemon protocol (dev_ token auth)
	mux.HandleFunc("POST /api/mcp/google", s.deviceAuth(s.googleMCP))
	mux.HandleFunc("GET /api/device/stream", s.deviceAuth(s.deviceStream))
	mux.HandleFunc("POST /api/device/capabilities", s.deviceAuth(s.deviceCapabilities))
	mux.HandleFunc("POST /api/device/turns/{turn}/events", s.deviceAuth(s.deviceEvents))
	mux.HandleFunc("POST /api/device/turns/{turn}/files", s.deviceAuth(s.deviceSendFile))
	mux.HandleFunc("POST /api/device/setups/{setup}/events", s.deviceAuth(s.deviceSetupEvents))
	mux.HandleFunc("POST /api/device/rpc/{req}", s.deviceAuth(s.deviceRPCReply))
	mux.HandleFunc("GET /api/device/files/{id}", s.deviceAuth(s.deviceFile))

	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
	})
	mux.Handle("/", web.Handler())
	return s.recoverer(s.logRequests(mux))
}

type ctxKey struct{}

type authInfo struct {
	user   *store.User
	token  string
	device *store.Device // non-nil when authenticated via `dev_` token (e.g. `ice` CLI)
}

func currentUser(r *http.Request) *store.User { return r.Context().Value(ctxKey{}).(authInfo).user }

func currentAuthDevice(r *http.Request) *store.Device {
	if v, ok := r.Context().Value(ctxKey{}).(authInfo); ok {
		return v.device
	}
	return nil
}

// auth accepts both normal user session tokens and `dev_` device tokens (when cli_enabled is true),
// allowing the `ice` CLI on an enrolled machine to operate all platform features seamlessly.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" || tok == r.Header.Get("Authorization") {
			tok = r.URL.Query().Get("access_token")
			if tok != "" && !strings.HasPrefix(r.URL.Path, "/api/files/") {
				tok = ""
			}
		}
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
			return
		}
		if strings.HasPrefix(tok, "dev_") {
			d, err := s.store.DeviceByToken(r.Context(), tok)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					writeError(w, http.StatusUnauthorized, "unauthorized", "设备令牌无效或已被移除")
					return
				}
				s.internal(w, r, err)
				return
			}
			if !d.CLIEnabled {
				writeError(w, http.StatusForbidden, "cli_disabled", "该设备的命令行（ice CLI）权限已在 App 中关闭")
				return
			}
			u, err := s.store.UserByID(r.Context(), d.UserID)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					writeError(w, http.StatusUnauthorized, "unauthorized", "用户不存在")
					return
				}
				s.internal(w, r, err)
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, authInfo{user: u, token: tok, device: d})))
			return
		}
		u, err := s.store.UserByToken(r.Context(), tok)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "unauthorized", "登录已失效")
				return
			}
			s.internal(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, authInfo{user: u, token: tok})))
	}
}

// isTrustedProxy reports whether remoteAddr is loopback or a private network
// (such as a local reverse proxy or Docker Compose bridge network).
func isTrustedProxy(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

// sanitizeHost validates an HTTP Host header value and rejects control chars,
// whitespace, path separators, or shell metacharacters.
func sanitizeHost(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" || len(h) > 255 {
		return ""
	}
	// If multiple X-Forwarded-Host values were chained, take the first.
	if i := strings.IndexByte(h, ','); i >= 0 {
		h = strings.TrimSpace(h[:i])
	}
	if strings.ContainsAny(h, " \t\r\n/\\@?#'\"`$;|&<>()") {
		return ""
	}
	u, err := url.Parse("http://" + h)
	if err != nil || u.Host == "" || u.Host != h || u.User != nil {
		return ""
	}
	return h
}

// baseURL returns the externally reachable URL of this server for install scripts and OAuth callbacks.
func (s *Server) baseURL(r *http.Request) string {
	if s.PublicURL != "" {
		return strings.TrimRight(s.PublicURL, "/")
	}
	trusted := isTrustedProxy(r.RemoteAddr)
	scheme := "http"
	if r.TLS != nil || (trusted && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")) {
		scheme = "https"
	}
	host := ""
	if trusted {
		host = sanitizeHost(r.Header.Get("X-Forwarded-Host"))
	}
	if host == "" {
		host = sanitizeHost(r.Host)
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error", "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "服务器内部错误")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求格式错误")
		return false
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		s.log.Info("http", "method", r.Method, "path", r.URL.Path, "status", sw.status, "dur", time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("panic", "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "internal", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
