package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"icedot.local/server/internal/store"
)

var (
	Shapes  = []string{"round", "cloud", "square", "spark", "flower", "bean", "puff", "drop", "pill", "tri", "gem", "star", "hex"}
	reColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

func (s *Server) withBusy(b *store.Bot) *store.Bot {
	b.Busy = s.runner.Busy(b.ID)
	return b
}

// loadBot resolves {id} for the current user, writing 404 on miss.
func (s *Server) loadBot(w http.ResponseWriter, r *http.Request) *store.Bot {
	b, err := s.store.Bot(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Bot 不存在")
		return nil
	}
	if err != nil {
		s.internal(w, r, err)
		return nil
	}
	return s.withBusy(b)
}

func (s *Server) listBots(w http.ResponseWriter, r *http.Request) {
	bots, err := s.store.Bots(r.Context(), currentUser(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, b := range bots {
		s.withBusy(b)
	}
	writeJSON(w, http.StatusOK, map[string]any{"bots": bots})
}

type botBody struct {
	Name         *string `json:"name"`
	Shape        *string `json:"shape"`
	Color        *string `json:"color"`
	Instructions *string `json:"instructions"`
}

// validate trims and checks the provided fields; create requires name/shape/color.
func (b *botBody) validate(create bool) string {
	if b.Name != nil {
		n := strings.TrimSpace(*b.Name)
		b.Name = &n
		if n == "" || utf8.RuneCountInString(n) > 40 {
			return "名字需为 1–40 个字符"
		}
	} else if create {
		return "名字不能为空"
	}
	if b.Shape != nil {
		if !slices.Contains(Shapes, *b.Shape) {
			return "不支持的形状"
		}
	} else if create {
		return "请选择形状"
	}
	if b.Color != nil {
		if !reColor.MatchString(*b.Color) {
			return "颜色格式应为 #RRGGBB"
		}
		c := strings.ToUpper(*b.Color)
		b.Color = &c
	} else if create {
		return "请选择颜色"
	}
	if b.Instructions != nil && utf8.RuneCountInString(*b.Instructions) > 4000 {
		return "设定不能超过 4000 个字符"
	}
	return ""
}

func (s *Server) createBot(w http.ResponseWriter, r *http.Request) {
	var body botBody
	if !decode(w, r, &body) {
		return
	}
	if msg := body.validate(true); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", msg)
		return
	}
	in := store.BotInput{Name: *body.Name, Shape: *body.Shape, Color: *body.Color}
	if body.Instructions != nil {
		in.Instructions = *body.Instructions
	}
	b, err := s.store.CreateBot(r.Context(), currentUser(r).ID, in)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.withBusy(b))
}

func (s *Server) getBot(w http.ResponseWriter, r *http.Request) {
	if b := s.loadBot(w, r); b != nil {
		writeJSON(w, http.StatusOK, b)
	}
}

func (s *Server) updateBot(w http.ResponseWriter, r *http.Request) {
	var body botBody
	if !decode(w, r, &body) {
		return
	}
	if msg := body.validate(false); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", msg)
		return
	}
	b, err := s.store.UpdateBot(r.Context(), currentUser(r).ID, r.PathValue("id"),
		store.BotPatch{Name: body.Name, Shape: body.Shape, Color: body.Color, Instructions: body.Instructions})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Bot 不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.withBusy(b))
}

func (s *Server) deleteBot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.DeleteBot(r.Context(), currentUser(r).ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Bot 不存在")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "default_bot", "默认 Bot 不能删除")
	case err != nil:
		s.internal(w, r, err)
	default:
		s.runner.Stop(id)
		w.WriteHeader(http.StatusNoContent)
	}
}
