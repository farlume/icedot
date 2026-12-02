package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/nightlume/icedot/server/internal/device"
)

type userEvent struct {
	Name string
	Data any
}

type userEventHub struct {
	mu   sync.Mutex
	subs map[string]map[chan userEvent]struct{}
}

func newUserEventHub() *userEventHub {
	return &userEventHub{subs: map[string]map[chan userEvent]struct{}{}}
}

func (h *userEventHub) subscribe(userID string) (<-chan userEvent, func()) {
	ch := make(chan userEvent, 64)
	h.mu.Lock()
	if h.subs[userID] == nil {
		h.subs[userID] = map[chan userEvent]struct{}{}
	}
	h.subs[userID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if m := h.subs[userID]; m != nil {
			delete(m, ch)
			if len(m) == 0 {
				delete(h.subs, userID)
			}
		}
		h.mu.Unlock()
	}
}

func (h *userEventHub) publish(userID string, ev userEvent) {
	if h == nil || userID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[userID] {
		select {
		case ch <- ev:
		default:
		}
	}
}

// NotifyUser pushes a real-time SSE event to all open App/CLI clients of userID.
func (s *Server) NotifyUser(userID, event string, data any) {
	if s.events != nil {
		s.events.publish(userID, userEvent{Name: event, Data: data})
	}
}

// userEvents streams real-time device & agent status updates to authenticated clients.
func (s *Server) userEvents(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	ch, unsub := s.events.subscribe(uid)
	defer unsub()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": connected\n\n")
	_ = rc.Flush()

	ping := time.NewTicker(20 * time.Second)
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
		case ev := <-ch:
			data, _ := json.Marshal(ev.Data)
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Name, data); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

func (s *Server) versionInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"server_version":     device.Version,
		"latest_cli_version": device.Version,
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	dbStatus := "ok"
	code := http.StatusOK
	if err := s.store.Ping(r.Context()); err != nil {
		dbStatus = "error"
		code = http.StatusServiceUnavailable
	}
	online := 0
	if s.hub() != nil {
		online = s.hub().OnlineCount()
	}
	writeJSON(w, code, map[string]any{
		"status":         dbStatus,
		"db":             dbStatus,
		"version":        device.Version,
		"online_devices": online,
		"uptime_seconds": int64(time.Since(s.startedAt).Seconds()),
	})
}
