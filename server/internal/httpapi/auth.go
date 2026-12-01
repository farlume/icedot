package httpapi

import (
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"ice.local/server/internal/store"
)

var reUsername = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

type authResponse struct {
	Token string      `json:"token"`
	User  *store.User `json:"user"`
}

// Registration modes.
const (
	RegisterInvite = "invite"
	RegisterOpen   = "open"
	RegisterClosed = "closed"
)

func (s *Server) registration() string {
	switch s.Registration {
	case RegisterOpen, RegisterClosed:
		return s.Registration
	}
	return RegisterInvite
}

// authOptions tells the login screen how sign-up works: {registration}.
func (s *Server) authOptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"registration": s.registration()})
}

// clientIP is the caller's address; behind a reverse proxy on the same
// machine (Lucky), the first X-Forwarded-For entry.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if f := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); f != "" {
			return f
		}
	}
	return host
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		InviteCode  string `json:"invite_code"`
	}
	if !decode(w, r, &req) {
		return
	}
	mode := s.registration()
	if mode == RegisterClosed {
		writeError(w, http.StatusForbidden, "registration_closed", "暂不开放注册")
		return
	}
	invite := ""
	throttleKey := "register:" + clientIP(r)
	if mode == RegisterInvite {
		invite = store.NormalizeInvite(req.InviteCode)
		if invite == "" {
			writeError(w, http.StatusBadRequest, "invite_required", "需要邀请码才能注册")
			return
		}
		if !s.throttle.allow(throttleKey) {
			writeError(w, http.StatusTooManyRequests, "too_many_attempts", "尝试次数过多，请稍后再试")
			return
		}
	}
	req.Username = strings.TrimSpace(req.Username)
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if !reUsername.MatchString(req.Username) {
		writeError(w, http.StatusBadRequest, "invalid_request", "用户名需为 3–32 位字母、数字或 _ . -")
		return
	}
	if len(req.Password) < 6 || len(req.Password) > 72 {
		writeError(w, http.StatusBadRequest, "invalid_request", "密码长度需为 6–72 位")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if utf8.RuneCountInString(req.DisplayName) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "昵称不能超过 40 个字符")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	u, err := s.store.CreateUserWithInvite(r.Context(), req.Username, req.DisplayName, string(hash), invite)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "username_taken", "用户名已被占用")
		return
	}
	if errors.Is(err, store.ErrInvalidInvite) {
		s.throttle.fail(throttleKey)
		writeError(w, http.StatusBadRequest, "invalid_invite", "邀请码无效、已用完或已过期")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	tok, err := s.store.CreateSession(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, authResponse{Token: tok, User: u})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Username))
	if !s.throttle.allow(key) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "尝试次数过多，请稍后再试")
		return
	}
	u, err := s.store.UserByUsername(r.Context(), key)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, r, err)
		return
	}
	if u == nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		s.throttle.fail(key)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		return
	}
	s.throttle.reset(key)
	tok, err := s.store.CreateSession(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authResponse{Token: tok, User: u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSession(r.Context(), r.Context().Value(ctxKey{}).(authInfo).token); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if d := currentAuthDevice(r); d != nil {
		d.Online = s.hub() != nil && s.hub().Online(d.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":           u.ID,
			"username":     u.Username,
			"display_name": u.DisplayName,
			"created_at":   u.CreatedAt,
			"device":       d,
		})
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// loginThrottle blocks a username after repeated failures (brute-force guard).
type loginThrottle struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

const (
	throttleWindow = 10 * time.Minute
	throttleMax    = 5
)

func newLoginThrottle() *loginThrottle { return &loginThrottle{fails: map[string][]time.Time{}} }

func (t *loginThrottle) recent(key string) []time.Time {
	cutoff := time.Now().Add(-throttleWindow)
	ts := t.fails[key]
	i := 0
	for i < len(ts) && ts[i].Before(cutoff) {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(t.fails, key)
	} else {
		t.fails[key] = ts
	}
	return ts
}

func (t *loginThrottle) allow(key string) bool {
	return t.allowN(key, throttleMax)
}

func (t *loginThrottle) allowN(key string, limit int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.recent(key)) < limit
}

func (t *loginThrottle) fail(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fails[key] = append(t.recent(key), time.Now())
}

func (t *loginThrottle) reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.fails, key)
}
