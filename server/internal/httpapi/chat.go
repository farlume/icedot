package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/agent"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/store"
)

func (s *Server) listMessages(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	before := r.URL.Query().Get("before")
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if sessionID == "" {
		if bs, err := s.store.EnsureDefaultSession(r.Context(), b.ID); err == nil {
			sessionID = bs.ID
		}
	}
	msgs, more, err := s.store.MessagesInSession(r.Context(), b.ID, sessionID, before, limit)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if before == "" {
		if err := s.store.MarkRead(r.Context(), b.ID); err != nil {
			s.internal(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "has_more": more, "session_id": sessionID})
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var req struct {
		Text          string   `json:"text"`
		AttachmentIDs []string `json:"attachment_ids"`
		Queue         bool     `json:"queue"`
		ClientID      string   `json:"client_id"`
		SessionID     string   `json:"session_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" && len(req.AttachmentIDs) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "消息不能为空")
		return
	}
	if utf8.RuneCountInString(req.Text) > 20000 || len(req.AttachmentIDs) > 9 {
		writeError(w, http.StatusBadRequest, "invalid_request", "消息过长或附件过多")
		return
	}
	uid := currentUser(r).ID
	events, unsub, err := s.runner.SendInSession(r.Context(), uid, b, strings.TrimSpace(req.SessionID), req.Text, req.AttachmentIDs)
	for try := 0; req.Queue && errors.Is(err, agent.ErrBusy) && try < 50; try++ {
		id, qerr := s.runner.Interject(r.Context(), uid, b, req.Text, req.AttachmentIDs, truncate(req.ClientID, 64))
		if qerr == nil {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusAccepted)
			data, _ := json.Marshal(map[string]string{"queue_id": id})
			_, _ = fmt.Fprintf(w, "event: queued\ndata: %s\n\n", data)
			return
		}
		if !errors.Is(qerr, agent.ErrNotRunning) {
			err = qerr
			break
		}
		time.Sleep(100 * time.Millisecond)
		events, unsub, err = s.runner.SendInSession(r.Context(), uid, b, strings.TrimSpace(req.SessionID), req.Text, req.AttachmentIDs)
	}
	switch {
	case errors.Is(err, agent.ErrDraining):
		writeError(w, http.StatusServiceUnavailable, "restarting", err.Error())
		return
	case errors.Is(err, agent.ErrBusy):
		writeError(w, http.StatusConflict, "bot_busy", "智能体正在回复，请稍候")
		return
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusBadRequest, "invalid_request", "附件不存在")
		return
	case err != nil:
		s.internal(w, r, err)
		return
	}
	defer unsub()
	s.streamEvents(w, r, events)
}

func (s *Server) attachStream(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	events, unsub, ok := s.runner.Attach(b.ID)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer unsub()
	s.streamEvents(w, r, events)
}

func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request, events <-chan agent.Event) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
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
		case e, ok := <-events:
			if !ok {
				return
			}
			data, _ := json.Marshal(e.Data)
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Name, data); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

func (s *Server) newSession(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if s.runner.Busy(b.ID) {
		writeError(w, http.StatusConflict, "bot_busy", "智能体正在运行，请等它完成或先停止")
		return
	}
	bs, err := s.store.CreateBotSession(r.Context(), b.ID, "新对话", true)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	m := &store.Message{
		BotID:     b.ID,
		SessionID: bs.ID,
		Role:      "assistant",
		Status:    store.StatusComplete,
		Text:      "已开启新会话：从下一条消息起，智能体不再携带之前的上下文（旧会话仍可在会话列表中切换查看）。",
	}
	if err := s.store.InsertMessage(r.Context(), m); err != nil {
		s.internal(w, r, err)
		return
	}
	s.NotifyUser(currentUser(r).ID, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "session_created"})
	writeJSON(w, http.StatusOK, map[string]any{"message": m, "session": bs})
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func (s *Server) stop(w http.ResponseWriter, r *http.Request) {
	if b := s.loadBot(w, r); b != nil {
		s.runner.Stop(b.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) markRead(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	if err := s.store.MarkRead(r.Context(), b.ID); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func searchQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || utf8.RuneCountInString(q) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_request", "搜索词需为 1–100 个字符")
		return "", false
	}
	return q, true
}

func (s *Server) searchBot(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	q, ok := searchQuery(w, r)
	if !ok {
		return
	}
	msgs, err := s.store.SearchMessages(r.Context(), currentUser(r).ID, b.ID, q)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q, ok := searchQuery(w, r)
	if !ok {
		return
	}
	uid := currentUser(r).ID
	bots, err := s.store.SearchBots(r.Context(), uid, q)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, b := range bots {
		s.withBusy(b)
	}
	msgs, err := s.store.SearchMessages(r.Context(), uid, "", q)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bots": bots, "messages": msgs})
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, files.MaxUpload+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "文件不能超过 50MB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request", "缺少 file 字段")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, files.MaxUpload+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "读取文件失败")
		return
	}
	saved, err := s.files.SaveUpload(r.Context(), currentUser(r).ID, hdr.Filename, data)
	if errors.Is(err, files.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "图片不能超过 10MB，其他文件不能超过 50MB")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved.Attachment())
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	s.serveFile(w, r, currentUser(r).ID)
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, userID string) {
	f, err := s.store.File(r.Context(), userID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "文件不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	fh, err := os.Open(f.Path)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil {
		s.internal(w, r, err)
		return
	}
	ct := f.Mime
	if strings.HasPrefix(ct, "text/") || strings.HasSuffix(ct, "json") || strings.HasSuffix(ct, "xml") || strings.HasSuffix(ct, "yaml") {
		ct += "; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", files.Disposition(f))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", st.ModTime(), fh)
}
