package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/ids"
	"github.com/nightlume/icedot/server/internal/store"
)

// listSessions returns all conversation threads for an agent, ensuring at least one exists.
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	sessions, err := s.store.BotSessions(r.Context(), b.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if refreshed, err := s.store.Bot(r.Context(), currentUser(r).ID, b.ID); err == nil {
		b = refreshed
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions":          sessions,
		"active_session_id": b.ActiveSessionID,
	})
}

// createSession creates a fresh thread under an agent and optionally activates it (default true).
func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if s.runner.Busy(b.ID) {
		writeError(w, http.StatusConflict, "bot_busy", "智能体正在运行，请等它完成或先停止")
		return
	}
	var req struct {
		Title    string `json:"title"`
		Activate *bool  `json:"activate"`
	}
	// Body is optional; ignore EOF.
	if r.Body != nil && r.ContentLength != 0 {
		if !decode(w, r, &req) {
			return
		}
	}
	req.Title = strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(req.Title) > 60 {
		writeError(w, http.StatusBadRequest, "invalid_request", "会话标题不能超过 60 个字符")
		return
	}
	activate := true
	if req.Activate != nil {
		activate = *req.Activate
	}
	bs, err := s.store.CreateBotSession(r.Context(), b.ID, req.Title, activate)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.NotifyUser(currentUser(r).ID, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "session_created"})
	writeJSON(w, http.StatusCreated, bs)
}

// updateSession renames or activates an existing session thread.
func (s *Server) updateSession(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var req struct {
		Title    *string `json:"title"`
		Activate bool    `json:"activate"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Activate && s.runner.Busy(b.ID) {
		writeError(w, http.StatusConflict, "bot_busy", "智能体正在运行，请等它完成或先停止后再切换会话")
		return
	}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || utf8.RuneCountInString(t) > 60 {
			writeError(w, http.StatusBadRequest, "invalid_request", "会话标题需为 1–60 个字符")
			return
		}
		req.Title = &t
	}
	bs, err := s.store.UpdateBotSession(r.Context(), b.ID, r.PathValue("sid"), req.Title, req.Activate)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.NotifyUser(currentUser(r).ID, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "session_updated"})
	writeJSON(w, http.StatusOK, bs)
}

// deleteSession removes a session thread and its messages.
func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if s.runner.Busy(b.ID) {
		writeError(w, http.StatusConflict, "bot_busy", "智能体正在运行，请先停止后再删除会话")
		return
	}
	activeID, err := s.store.DeleteBotSession(r.Context(), b.ID, r.PathValue("sid"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.NotifyUser(currentUser(r).ID, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "session_deleted"})
	writeJSON(w, http.StatusOK, map[string]any{"active_session_id": activeID})
}

// botGitStatus queries the agent's bound device for git status in its working directory.
func (s *Server) botGitStatus(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if b.DeviceID == "" {
		writeError(w, http.StatusConflict, "device_offline", "该智能体尚未绑定设备")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	res, err := s.hub().GitStatus(ctx, b.DeviceID, ids.New("rpc"), b.DeviceDir)
	if err != nil {
		writeError(w, http.StatusConflict, "device_offline", "设备不在线或获取状态超时")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
