package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/farlume/icedot/server/internal/agent"
	"github.com/farlume/icedot/server/internal/device"
	"github.com/farlume/icedot/server/internal/store"
)

var (
	Shapes    = []string{"round", "cloud", "square", "spark", "flower", "bean", "puff", "drop", "pill", "tri", "gem", "star", "hex"}
	Providers = []string{device.ProviderClaude, device.ProviderCodex, device.ProviderPi, device.ProviderAgy}
	reColor   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	reEnvKey  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func (s *Server) withBusy(b *store.Bot) *store.Bot {
	b.Busy = s.runner.Busy(b.ID)
	if b.DeviceID != "" {
		on := s.runner.Devices() != nil && s.runner.Devices().Online(b.DeviceID)
		b.DeviceOnline = &on
	}
	if len(b.EnvEncrypted) > 0 {
		if m, err := s.runner.DecryptEnv(b.EnvEncrypted); err == nil && len(m) > 0 {
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			b.EnvKeys = keys
		}
	}
	return b
}

func (s *Server) loadBot(w http.ResponseWriter, r *http.Request) *store.Bot {
	b, err := s.store.BotByIDOrName(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "智能体不存在")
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
	Name           *string           `json:"name"`
	Shape          *string           `json:"shape"`
	Color          *string           `json:"color"`
	Instructions   *string           `json:"instructions"`
	DeviceID       *string           `json:"device_id"`
	DeviceDir      *string           `json:"device_dir"`
	Provider       *string           `json:"provider"`
	Model          *string           `json:"model"`
	PermissionMode *string           `json:"permission_mode"`
	GitHubRepo     *string           `json:"github_repo"`
	GitHubBranch   *string           `json:"github_branch"`
	InitScript     *string           `json:"init_script"`
	Env            map[string]string `json:"env,omitempty"`
	ClearEnv       bool              `json:"clear_env,omitempty"`
	Connectors     *[]string         `json:"connectors,omitempty"`
	RunSetup       *bool             `json:"run_setup,omitempty"`
}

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
			return "不支持的头像形状"
		}
	} else if create {
		def := "round"
		b.Shape = &def
	}
	if b.Color != nil {
		if !reColor.MatchString(*b.Color) {
			return "颜色格式应为 #RRGGBB"
		}
		c := strings.ToUpper(*b.Color)
		b.Color = &c
	} else if create {
		def := "#3B6FE0"
		b.Color = &def
	}
	if b.Provider != nil {
		p := strings.ToLower(strings.TrimSpace(*b.Provider))
		if p == "" {
			p = device.ProviderClaude
		}
		if !slices.Contains(Providers, p) {
			return "不支持的 provider（仅支持 claude / codex / pi / agy）"
		}
		b.Provider = &p
	} else if create {
		def := device.ProviderClaude
		b.Provider = &def
	}
	if b.Model != nil {
		m := strings.TrimSpace(*b.Model)
		if len(m) > 120 {
			return "模型名过长"
		}
		b.Model = &m
	}
	if b.DeviceDir != nil {
		d := strings.TrimSpace(*b.DeviceDir)
		if len(d) > 1000 {
			return "工作目录过长"
		}
		b.DeviceDir = &d
	}
	if b.GitHubRepo != nil {
		g := strings.TrimSpace(*b.GitHubRepo)
		if len(g) > 300 {
			return "GitHub 仓库地址过长"
		}
		b.GitHubRepo = &g
	}
	if b.GitHubBranch != nil {
		br := strings.TrimSpace(*b.GitHubBranch)
		if len(br) > 120 {
			return "分支名过长"
		}
		b.GitHubBranch = &br
	}
	if b.InitScript != nil && utf8.RuneCountInString(*b.InitScript) > 10000 {
		return "初始化脚本不能超过 10000 字符"
	}
	if b.Instructions != nil && utf8.RuneCountInString(*b.Instructions) > 4000 {
		return "系统设定不能超过 4000 字符"
	}
	if len(b.Env) > 100 {
		return "环境变量不能超过 100 项"
	}
	for k, v := range b.Env {
		if !reEnvKey.MatchString(k) {
			return "环境变量名不合法：" + k
		}
		if len(v) > 8000 {
			return "环境变量值过长：" + k
		}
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
	uid := currentUser(r).ID

	// Resolve device_id: explicit, or fall back to caller's `ice` CLI device if present.
	deviceID := ""
	if body.DeviceID != nil {
		deviceID = strings.TrimSpace(*body.DeviceID)
	}
	if deviceID == "" {
		if d := currentAuthDevice(r); d != nil {
			deviceID = d.ID
		}
	}
	if deviceID == "" {
		writeError(w, http.StatusBadRequest, "device_required", "请选择一台运行智能体的设备")
		return
	}
	if _, err := s.store.Device(r.Context(), uid, deviceID); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_device", "所选设备不存在")
		return
	} else if err != nil {
		s.internal(w, r, err)
		return
	}

	in := store.BotInput{
		Name:     *body.Name,
		Shape:    *body.Shape,
		Color:    *body.Color,
		DeviceID: deviceID,
		Provider: *body.Provider,
	}
	if body.Instructions != nil {
		in.Instructions = *body.Instructions
	}
	if body.DeviceDir != nil {
		in.DeviceDir = *body.DeviceDir
	}
	if body.Model != nil {
		in.Model = *body.Model
	}
	if body.PermissionMode != nil {
		in.PermissionMode = strings.TrimSpace(*body.PermissionMode)
	}
	if body.GitHubRepo != nil {
		in.GitHubRepo = *body.GitHubRepo
	}
	if body.GitHubBranch != nil {
		in.GitHubBranch = *body.GitHubBranch
	}
	if body.InitScript != nil {
		in.InitScript = *body.InitScript
	}
	if len(body.Env) > 0 {
		sealed, err := s.runner.EncryptEnv(body.Env)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		in.EnvEncrypted = sealed
	}
	if body.Connectors != nil {
		in.Connectors = *body.Connectors
	}

	needsSetup := in.GitHubRepo != "" || strings.TrimSpace(in.InitScript) != ""
	if body.RunSetup != nil {
		needsSetup = *body.RunSetup
	}
	if needsSetup {
		in.SetupStatus = store.SetupPending
	} else {
		in.SetupStatus = store.SetupReady
	}

	b, err := s.store.CreateBot(r.Context(), uid, in)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if needsSetup {
		if err := s.runner.StartSetup(r.Context(), uid, b); err != nil {
			s.log.Warn("auto setup could not start", "bot", b.ID, "err", err)
		}
		if refreshed, err := s.store.Bot(r.Context(), uid, b.ID); err == nil {
			b = refreshed
		}
	}
	s.NotifyUser(uid, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "created"})
	writeJSON(w, http.StatusCreated, s.withBusy(b))
}

func (s *Server) getBot(w http.ResponseWriter, r *http.Request) {
	if b := s.loadBot(w, r); b != nil {
		writeJSON(w, http.StatusOK, b)
	}
}

func (s *Server) getBotEnv(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	env, err := s.runner.DecryptEnv(b.EnvEncrypted)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if env == nil {
		env = map[string]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"env": env})
}

func (s *Server) updateBot(w http.ResponseWriter, r *http.Request) {
	existing := s.loadBot(w, r)
	if existing == nil {
		return
	}
	var body botBody
	if !decode(w, r, &body) {
		return
	}
	if msg := body.validate(false); msg != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", msg)
		return
	}
	uid := currentUser(r).ID
	if body.DeviceID != nil && *body.DeviceID != "" {
		if _, err := s.store.Device(r.Context(), uid, *body.DeviceID); errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "invalid_device", "所选设备不存在")
			return
		} else if err != nil {
			s.internal(w, r, err)
			return
		}
	}

	patch := store.BotPatch{
		Name:           body.Name,
		Shape:          body.Shape,
		Color:          body.Color,
		Instructions:   body.Instructions,
		DeviceID:       body.DeviceID,
		DeviceDir:      body.DeviceDir,
		Provider:       body.Provider,
		Model:          body.Model,
		PermissionMode: body.PermissionMode,
		GitHubRepo:     body.GitHubRepo,
		GitHubBranch:   body.GitHubBranch,
		InitScript:     body.InitScript,
	}
	if body.ClearEnv {
		patch.SetEnv = true
		patch.EnvEncrypted = nil
	} else if body.Env != nil {
		sealed, err := s.runner.EncryptEnv(body.Env)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		patch.SetEnv = true
		patch.EnvEncrypted = sealed
	}
	if body.Connectors != nil {
		patch.SetConnectors = true
		patch.Connectors = *body.Connectors
	}
	b, err := s.store.UpdateBot(r.Context(), uid, existing.ID, patch)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "智能体不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	// If provider or device changed, clear the old provider session ID so the next turn starts cleanly.
	if (body.Provider != nil && *body.Provider != existing.Provider) || (body.DeviceID != nil && *body.DeviceID != existing.DeviceID) {
		_ = s.store.SetSessionDeviceSession(r.Context(), b.ID, b.ActiveSessionID, "")
		b.DeviceSession = ""
	}
	s.NotifyUser(uid, "bot_changed", map[string]any{"bot_id": b.ID, "kind": "updated"})
	writeJSON(w, http.StatusOK, s.withBusy(b))
}

func (s *Server) deleteBot(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	uid := currentUser(r).ID
	err := s.store.DeleteBot(r.Context(), uid, b.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "智能体不存在")
	case err != nil:
		s.internal(w, r, err)
	default:
		s.runner.Stop(b.ID)
		s.NotifyUser(uid, "bot_deleted", map[string]any{"bot_id": b.ID})
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) runBotSetup(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	err := s.runner.StartSetup(r.Context(), currentUser(r).ID, b)
	switch {
	case errors.Is(err, agent.ErrBusy):
		writeError(w, http.StatusConflict, "setup_busy", "初始化正在进行中")
	case err != nil:
		writeError(w, http.StatusConflict, "setup_failed", err.Error())
	default:
		if refreshed, err := s.store.Bot(r.Context(), currentUser(r).ID, b.ID); err == nil {
			b = s.withBusy(refreshed)
		}
		writeJSON(w, http.StatusAccepted, b)
	}
}

func (s *Server) streamBotSetup(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	events, unsub, ok := s.runner.AttachSetup(b.ID)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	defer unsub()
	s.streamEvents(w, r, events)
}
