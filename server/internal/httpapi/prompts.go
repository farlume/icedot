package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/store"
)

func (s *Server) listQuickPrompts(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	items, err := s.store.QuickPrompts(r.Context(), b.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompts": items})
}

func (s *Server) addQuickPrompt(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var req struct {
		Label  string `json:"label"`
		Prompt string `json:"prompt"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Label = strings.TrimSpace(req.Label)
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Prompt == "" || utf8.RuneCountInString(req.Prompt) > 1000 {
		writeError(w, http.StatusBadRequest, "invalid_request", "快捷指令内容需为 1–1000 个字符")
		return
	}
	if utf8.RuneCountInString(req.Label) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_request", "快捷指令标题不能超过 40 个字符")
		return
	}
	p, err := s.store.AddQuickPrompt(r.Context(), b.ID, req.Label, req.Prompt)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) deleteQuickPrompt(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	err := s.store.DeleteQuickPrompt(r.Context(), b.ID, r.PathValue("pid"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "快捷指令不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
