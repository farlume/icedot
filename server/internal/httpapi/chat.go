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

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/files"
	"icedot.local/server/internal/store"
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
	msgs, more, err := s.store.Messages(r.Context(), b.ID, before, limit)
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
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "has_more": more})
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var req struct {
		Text          string   `json:"text"`
		AttachmentIDs []string `json:"attachment_ids"`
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
		writeError(w, http.StatusBadRequest, "invalid_request", "消息过长或图片过多")
		return
	}
	events, unsub, err := s.runner.Send(r.Context(), currentUser(r).ID, b, req.Text, req.AttachmentIDs)
	switch {
	case errors.Is(err, agent.ErrDraining):
		writeError(w, http.StatusServiceUnavailable, "restarting", err.Error())
	case errors.Is(err, agent.ErrQuota):
		writeError(w, http.StatusTooManyRequests, "quota_exceeded", err.Error())
	case errors.Is(err, agent.ErrBusy):
		writeError(w, http.StatusConflict, "bot_busy", "Bot 正在回复，请稍候")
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

// attachStream re-joins the bot's running turn: the turn's events so far are
// replayed, then it continues live. 204 when no turn is running.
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

// streamEvents writes turn events as SSE until the turn ends or the client
// goes away. Disconnecting does not cancel the turn.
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
	r.Body = http.MaxBytesReader(w, r.Body, files.MaxSize+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "图片不能超过 10MB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request", "缺少 file 字段")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, files.MaxSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "读取文件失败")
		return
	}
	if len(data) > files.MaxSize {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "图片不能超过 10MB")
		return
	}
	saved, err := s.files.Save(r.Context(), currentUser(r).ID, hdr.Filename, data)
	if errors.Is(err, files.ErrUnsupported) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "只支持 PNG、JPEG、WebP、GIF 图片")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved.Attachment())
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	f, err := s.store.File(r.Context(), currentUser(r).ID, r.PathValue("id"))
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
