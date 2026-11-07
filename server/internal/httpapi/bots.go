package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

var (
	Shapes  = []string{"round", "cloud", "square", "spark", "flower", "bean", "puff", "drop", "pill", "tri", "gem", "star", "hex"}
	reColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// withBusy fills the fields that come from the runner rather than the store:
// whether a turn is running, and the skills the bot can use.
func (s *Server) withBusy(b *store.Bot) *store.Bot {
	b.Busy = s.runner.Busy(b.ID)
	b.Skills = skills.Names(s.runner.Skills().For(b.UserID).Resolve(b.EnabledSkills))
	return b
}

// skillView is a skill plus, for skills with connections, whether this user
// has connected it.
type skillView struct {
	*skills.Skill
	Connected *bool `json:"connected,omitempty"`
	// OAuth is the provider's title ("GitHub") when the user can connect by
	// authorizing in the browser (POST /api/skills/{name}/oauth).
	OAuth string `json:"oauth,omitempty"`
}

func (s *Server) skillView(r *http.Request, sk *skills.Skill) skillView {
	v := skillView{Skill: sk}
	if c := s.runner.Connectors(); sk.Connector != nil && c != nil {
		ok := c.Connected(r.Context(), currentUser(r).ID, sk)
		v.Connected = &ok
		if p := c.OAuth(sk); p != nil && s.PublicURL != "" {
			v.OAuth = p.Title
		}
	}
	return v
}

func (s *Server) listSkills(w http.ResponseWriter, r *http.Request) {
	all := s.runner.Skills().For(currentUser(r).ID).All()
	out := make([]skillView, len(all))
	for i, sk := range all {
		out[i] = s.skillView(r, sk)
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": out})
}

// connectSkill saves the credentials for a skill's MCP servers after
// checking that they work: {"values": {"AMAP_KEY": "…"}} → {"skill": …}.
func (s *Server) connectSkill(w http.ResponseWriter, r *http.Request) {
	sk, c := s.connectorSkill(w, r)
	if sk == nil {
		return
	}
	var body struct {
		Values map[string]string `json:"values"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := c.Save(r.Context(), currentUser(r).ID, sk, body.Values); err != nil {
		writeError(w, http.StatusBadRequest, "connect_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skill": s.skillView(r, sk)})
}

// disconnectSkill forgets the user's credentials for a skill.
func (s *Server) disconnectSkill(w http.ResponseWriter, r *http.Request) {
	sk, c := s.connectorSkill(w, r)
	if sk == nil {
		return
	}
	if err := c.Delete(r.Context(), currentUser(r).ID, sk.Name); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) connectorSkill(w http.ResponseWriter, r *http.Request) (*skills.Skill, *agent.Connectors) {
	sk := s.runner.Skills().For(currentUser(r).ID).Get(r.PathValue("name"))
	c := s.runner.Connectors()
	switch {
	case sk == nil:
		writeError(w, http.StatusNotFound, "not_found", "技能不存在")
	case sk.Connector == nil || c == nil:
		writeError(w, http.StatusBadRequest, "invalid_request", "这个技能不需要连接")
	default:
		return sk, c
	}
	return nil, nil
}

// resolveApproval answers a bot's request that needs the user's OK
// (installing a skill): {"approve": true|false} → the updated tool message.
func (s *Server) resolveApproval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Approve *bool `json:"approve"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Approve == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "需要 approve: true 或 false")
		return
	}
	m, err := s.runner.ResolveApproval(r.Context(), currentUser(r).ID, r.PathValue("id"), *body.Approve)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "请求不存在")
	case errors.Is(err, agent.ErrApprovalDone):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case err != nil:
		s.internal(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"message": m})
	}
}

// deleteSkill uninstalls one of the user's own skills.
func (s *Server) deleteSkill(w http.ResponseWriter, r *http.Request) {
	err := s.runner.Skills().Remove(currentUser(r).ID, r.PathValue("name"))
	switch {
	case errors.Is(err, skills.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "技能不存在")
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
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
	// Skills: an array of enabled skill names, or null for "all skills".
	// Absent leaves the setting unchanged (on create: all skills).
	Skills skillsField `json:"skills"`
}

// skillsField tells an absent "skills" key apart from an explicit null.
type skillsField struct {
	Set   bool
	Names *[]string
}

func (f *skillsField) UnmarshalJSON(b []byte) error {
	f.Set = true
	if string(b) == "null" {
		return nil
	}
	var names []string
	if err := json.Unmarshal(b, &names); err != nil {
		return err
	}
	f.Names = &names
	return nil
}

// validate trims and checks the provided fields; create requires name/shape/color.
func (b *botBody) validate(create bool, reg *skills.Registry) string {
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
	if b.Skills.Names != nil {
		seen := map[string]bool{}
		clean := []string{}
		for _, n := range *b.Skills.Names {
			if reg.Get(n) == nil {
				return "未知技能：" + n
			}
			if !seen[n] {
				seen[n] = true
				clean = append(clean, n)
			}
		}
		b.Skills.Names = &clean
	}
	return ""
}

func (s *Server) createBot(w http.ResponseWriter, r *http.Request) {
	var body botBody
	if !decode(w, r, &body) {
		return
	}
	if msg := body.validate(true, s.runner.Skills().For(currentUser(r).ID)); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", msg)
		return
	}
	in := store.BotInput{Name: *body.Name, Shape: *body.Shape, Color: *body.Color}
	if body.Instructions != nil {
		in.Instructions = *body.Instructions
	}
	in.Skills = body.Skills.Names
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
	if msg := body.validate(false, s.runner.Skills().For(currentUser(r).ID)); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", msg)
		return
	}
	b, err := s.store.UpdateBot(r.Context(), currentUser(r).ID, r.PathValue("id"),
		store.BotPatch{Name: body.Name, Shape: body.Shape, Color: body.Color, Instructions: body.Instructions,
			Skills: body.Skills.Names, AllSkills: body.Skills.Set && body.Skills.Names == nil})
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
		s.runner.ForgetBot(id)
		w.WriteHeader(http.StatusNoContent)
	}
}
