// Package httpapi maps HTTP requests onto the store and agent runner.
// Contract: docs/api.md.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/files"
	"icedot.local/server/internal/oauth"
	"icedot.local/server/internal/store"
)

type Server struct {
	store    *store.Store
	files    *files.Service
	runner   *agent.Runner
	log      *slog.Logger
	throttle *loginThrottle
	// Registration is "invite" (the zero value: an invite code is required),
	// "open" or "closed".
	Registration string
	// PublicURL is how browsers reach the server; OAuth providers redirect
	// to PublicURL + /api/oauth/callback.
	PublicURL string
	flows     *oauth.Flows
}

func New(st *store.Store, fs *files.Service, r *agent.Runner, log *slog.Logger) *Server {
	return &Server{store: st, files: fs, runner: r, log: log, throttle: newLoginThrottle(), flows: oauth.NewFlows()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/auth/options", s.authOptions)
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.auth(s.logout))
	mux.HandleFunc("GET /api/me", s.auth(s.me))
	mux.HandleFunc("GET /api/usage", s.auth(s.usage))
	mux.HandleFunc("GET /api/notifications", s.auth(s.notifications))

	mux.HandleFunc("GET /api/bots", s.auth(s.listBots))
	mux.HandleFunc("POST /api/bots", s.auth(s.createBot))
	mux.HandleFunc("GET /api/bots/{id}", s.auth(s.getBot))
	mux.HandleFunc("PATCH /api/bots/{id}", s.auth(s.updateBot))
	mux.HandleFunc("DELETE /api/bots/{id}", s.auth(s.deleteBot))

	mux.HandleFunc("GET /api/bots/{id}/messages", s.auth(s.listMessages))
	mux.HandleFunc("POST /api/bots/{id}/messages", s.auth(s.sendMessage))
	mux.HandleFunc("GET /api/bots/{id}/stream", s.auth(s.attachStream))
	mux.HandleFunc("POST /api/bots/{id}/stop", s.auth(s.stop))
	mux.HandleFunc("POST /api/bots/{id}/read", s.auth(s.markRead))
	mux.HandleFunc("GET /api/bots/{id}/search", s.auth(s.searchBot))
	mux.HandleFunc("GET /api/bots/{id}/tasks", s.auth(s.listTasks))
	mux.HandleFunc("DELETE /api/bots/{id}/tasks/{task}", s.auth(s.cancelTask))
	mux.HandleFunc("GET /api/search", s.auth(s.search))

	mux.HandleFunc("GET /api/skills", s.auth(s.listSkills))
	mux.HandleFunc("DELETE /api/skills/{name}", s.auth(s.deleteSkill))
	mux.HandleFunc("PUT /api/skills/{name}/connection", s.auth(s.connectSkill))
	mux.HandleFunc("DELETE /api/skills/{name}/connection", s.auth(s.disconnectSkill))
	mux.HandleFunc("POST /api/skills/{name}/oauth", s.auth(s.startOAuth))
	mux.HandleFunc("GET /api/oauth/callback", s.oauthCallback)
	mux.HandleFunc("POST /api/approvals/{id}", s.auth(s.resolveApproval))

	mux.HandleFunc("POST /api/uploads", s.auth(s.upload))
	mux.HandleFunc("GET /api/files/{id}", s.auth(s.file))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
	})
	return s.recoverer(s.logRequests(mux))
}

type ctxKey struct{}

type authInfo struct {
	user  *store.User
	token string
}

func currentUser(r *http.Request) *store.User { return r.Context().Value(ctxKey{}).(authInfo).user }

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" || tok == r.Header.Get("Authorization") {
			tok = r.URL.Query().Get("access_token")
			if tok != "" && !strings.HasPrefix(r.URL.Path, "/api/files/") {
				tok = "" // query tokens are only for image loaders
			}
		}
		if tok == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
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
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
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
