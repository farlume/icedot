package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/connectors"
	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/oauth"
	"github.com/nightlume/icedot/server/internal/store"
)

var reConnectorSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

type connectorOAuth struct {
	Token        oauth.Token `json:"token"`
	ClientID     string      `json:"client_id"`
	ClientSecret string      `json:"client_secret,omitempty"`
	AuthURL      string      `json:"auth_url"`
	TokenURL     string      `json:"token_url"`
}

type connectorSecret struct {
	Token   string            `json:"token,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	OAuth   *connectorOAuth   `json:"oauth,omitempty"`
}

type connectorView struct {
	ID           string     `json:"id"`
	Slug         string     `json:"slug"`
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	URL          string     `json:"url"`
	HasSecret    bool       `json:"has_secret"`
	HeaderKeys   []string   `json:"header_keys,omitempty"`
	Tools        []string   `json:"tools"`
	LastError    string     `json:"last_error,omitempty"`
	LastTestedAt *time.Time `json:"last_tested_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (s *Server) decryptConnectorSecret(sealed []byte) connectorSecret {
	if len(sealed) == 0 || s.secret == nil {
		return connectorSecret{}
	}
	raw, err := s.secret.Open(sealed)
	if err != nil {
		return connectorSecret{}
	}
	var cs connectorSecret
	_ = json.Unmarshal(raw, &cs)
	return cs
}

func (s *Server) encryptConnectorSecret(cs connectorSecret) ([]byte, error) {
	cleanHeaders := map[string]string{}
	for k, v := range cs.Headers {
		k = strings.TrimSpace(k)
		if k != "" && strings.TrimSpace(v) != "" {
			cleanHeaders[k] = strings.TrimSpace(v)
		}
	}
	cs.Token = strings.TrimSpace(cs.Token)
	cs.Headers = cleanHeaders
	if cs.Token == "" && len(cs.Headers) == 0 && cs.OAuth == nil {
		return nil, nil
	}
	if s.secret == nil {
		return nil, errors.New("secret box unavailable")
	}
	raw, err := json.Marshal(cs)
	if err != nil {
		return nil, err
	}
	return s.secret.Seal(raw), nil
}

func (cs connectorSecret) toHTTPHeaders() map[string]string {
	out := map[string]string{}
	for k, v := range cs.Headers {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			out[k] = v
		}
	}
	if cs.OAuth != nil && cs.OAuth.Token.Access != "" {
		out["Authorization"] = "Bearer " + cs.OAuth.Token.Access
	} else if cs.Token != "" {
		hasAuth := false
		for k := range out {
			if strings.EqualFold(k, "Authorization") {
				hasAuth = true
				break
			}
		}
		if !hasAuth {
			if strings.Contains(cs.Token, " ") {
				out["Authorization"] = cs.Token
			} else {
				out["Authorization"] = "Bearer " + cs.Token
			}
		}
	}
	return out
}

func (cs connectorSecret) secretValues() []string {
	var vals []string
	if cs.Token != "" {
		vals = append(vals, cs.Token)
	}
	for _, v := range cs.Headers {
		if v != "" {
			vals = append(vals, v)
		}
	}
	if cs.OAuth != nil {
		if cs.OAuth.Token.Access != "" {
			vals = append(vals, cs.OAuth.Token.Access)
		}
		if cs.OAuth.Token.Refresh != "" {
			vals = append(vals, cs.OAuth.Token.Refresh)
		}
		if cs.OAuth.ClientSecret != "" {
			vals = append(vals, cs.OAuth.ClientSecret)
		}
	}
	return vals
}

func (s *Server) viewConnector(c *store.Connector) connectorView {
	cs := s.decryptConnectorSecret(c.SecretEncrypted)
	keys := make([]string, 0, len(cs.Headers))
	for k := range cs.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	tools := c.Tools
	if tools == nil {
		tools = []string{}
	}
	return connectorView{
		ID:           c.ID,
		Slug:         c.Slug,
		Name:         c.Name,
		Kind:         c.Kind,
		URL:          c.URL,
		HasSecret:    cs.Token != "" || len(cs.Headers) > 0 || (cs.OAuth != nil && cs.OAuth.Token.Access != ""),
		HeaderKeys:   keys,
		Tools:        tools,
		LastError:    c.LastError,
		LastTestedAt: c.LastTestedAt,
		CreatedAt:    c.CreatedAt,
		UpdatedAt:    c.UpdatedAt,
	}
}

// MCPServersForBot resolves enabled remote MCP connectors for a bot turn.
// When connectorIDs is empty, all configured connectors for the user are enabled by default.
func (s *Server) MCPServersForBot(ctx context.Context, userID string, connectorIDs []string) []device.MCPServerConfig {
	all, err := s.store.Connectors(ctx, userID)
	if err != nil || len(all) == 0 {
		return nil
	}
	targets := connectorIDs
	if len(targets) == 0 {
		for _, c := range all {
			targets = append(targets, c.ID)
		}
	}
	byID := make(map[string]*store.Connector, len(all))
	bySlug := make(map[string]*store.Connector, len(all))
	for _, c := range all {
		byID[c.ID] = c
		bySlug[c.Slug] = c
	}
	seen := map[string]bool{}
	var out []device.MCPServerConfig
	for _, ref := range targets {
		c := byID[ref]
		if c == nil {
			c = bySlug[ref]
		}
		if c == nil || c.URL == "" || seen[c.ID] {
			continue
		}
		if c.Kind == "google" {
			seen[c.ID] = true
			out = append(out, device.MCPServerConfig{
				Name: "google",
				URL:  "__ICE_SERVER__/api/mcp/google",
			})
			continue
		}
		if c.Kind != store.ConnectorKindMCPHTTP {
			continue
		}
		seen[c.ID] = true
		cs := s.refreshConnectorOAuthIfNeeded(ctx, userID, c)
		out = append(out, device.MCPServerConfig{
			Name:    c.Slug,
			URL:     c.URL,
			Headers: cs.toHTTPHeaders(),
		})
	}
	return out
}

func (s *Server) listConnectors(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	list, err := s.store.Connectors(r.Context(), uid)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	views := make([]connectorView, 0, len(list))
	for _, c := range list {
		views = append(views, s.viewConnector(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connectors": views,
		"presets":    connectors.Presets(),
	})
}

type connectorBody struct {
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	URL         string            `json:"url"`
	Token       string            `json:"token"`
	Headers     map[string]string `json:"headers"`
	ClearSecret bool              `json:"clear_secret"`
	Test        bool              `json:"test"`
}

func slugifyConnector(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-_")
}

func (s *Server) createConnector(w http.ResponseWriter, r *http.Request) {
	var req connectorBody
	if !decode(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 48 {
		writeError(w, http.StatusBadRequest, "invalid_request", "连接器名称需为 1–48 个字符")
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug == "" {
		slug = slugifyConnector(req.Name)
	}
	if slug == "" {
		slug = "mcp-" + time.Now().Format("150405")
	}
	if slug == "ice" || slug == "github" || !reConnectorSlug.MatchString(slug) {
		writeError(w, http.StatusBadRequest, "invalid_request", "标识需为小写字母/数字/连字符（且不能为保留名 ice/github）")
		return
	}
	cleanURL, err := connectors.ValidateURL(req.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	cs := connectorSecret{Token: req.Token, Headers: req.Headers}
	sealed, err := s.encryptConnectorSecret(cs)
	if err != nil {
		s.internal(w, r, err)
		return
	}

	var tools []string
	var lastErr string
	var testedAt *time.Time
	if req.Test {
		tctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		discovered, perr := connectors.ProbeMCP(tctx, s.httpClient, cleanURL, cs.toHTTPHeaders())
		nowT := time.Now().UTC()
		testedAt = &nowT
		if perr != nil {
			lastErr = connectors.SanitizeError(perr, cs.secretValues()...)
		} else {
			tools = discovered
		}
	}

	c, err := s.store.CreateConnector(r.Context(), currentUser(r).ID, store.ConnectorInput{
		Slug:            slug,
		Name:            req.Name,
		Kind:            store.ConnectorKindMCPHTTP,
		URL:             cleanURL,
		SecretEncrypted: sealed,
		Tools:           tools,
		LastError:       lastErr,
		LastTestedAt:    testedAt,
	})
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "已存在同名标识的连接器，请更换标识或直接编辑已有连接器")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.viewConnector(c))
}

func (s *Server) updateConnector(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	existing, err := s.store.Connector(r.Context(), uid, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "连接器不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	var req connectorBody
	if !decode(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = existing.Name
	}
	if utf8.RuneCountInString(name) > 48 {
		writeError(w, http.StatusBadRequest, "invalid_request", "连接器名称不能超过 48 个字符")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	if rawURL == "" {
		rawURL = existing.URL
	}
	cleanURL, err := connectors.ValidateURL(rawURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	setSecret := false
	var sealed []byte
	if req.ClearSecret {
		setSecret = true
		sealed = nil
	} else if strings.TrimSpace(req.Token) != "" || len(req.Headers) > 0 {
		setSecret = true
		sealed, err = s.encryptConnectorSecret(connectorSecret{Token: req.Token, Headers: req.Headers})
		if err != nil {
			s.internal(w, r, err)
			return
		}
	}

	updated, err := s.store.UpdateConnector(r.Context(), uid, existing.ID, name, cleanURL, setSecret, sealed)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if req.Test {
		cs := s.decryptConnectorSecret(updated.SecretEncrypted)
		tctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		tools, perr := connectors.ProbeMCP(tctx, s.httpClient, updated.URL, cs.toHTTPHeaders())
		lastErr := ""
		if perr != nil {
			lastErr = connectors.SanitizeError(perr, cs.secretValues()...)
		}
		if probed, uerr := s.store.UpdateConnectorProbe(r.Context(), uid, updated.ID, tools, lastErr); uerr == nil {
			updated = probed
		}
	}
	writeJSON(w, http.StatusOK, s.viewConnector(updated))
}

func (s *Server) testConnector(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	c, err := s.store.Connector(r.Context(), uid, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "连接器不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	cs := s.decryptConnectorSecret(c.SecretEncrypted)
	tctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	tools, perr := connectors.ProbeMCP(tctx, s.httpClient, c.URL, cs.toHTTPHeaders())
	lastErr := ""
	if perr != nil {
		lastErr = connectors.SanitizeError(perr, cs.secretValues()...)
	}
	updated, uerr := s.store.UpdateConnectorProbe(r.Context(), uid, c.ID, tools, lastErr)
	if uerr != nil {
		s.internal(w, r, uerr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        perr == nil,
		"tools":     updated.Tools,
		"error":     lastErr,
		"connector": s.viewConnector(updated),
	})
}

func (s *Server) deleteConnector(w http.ResponseWriter, r *http.Request) {
	err := s.store.DeleteConnector(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "连接器不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- MCP OAuth 2.1 (RFC 9728 + RFC 8414 + RFC 7591 DCR + PKCE) ---

type mcpOAuthFlow struct {
	UserID      string
	ConnectorID string
	Slug        string
	Name        string
	URL         string
	Provider    *oauth.Provider
	Verifier    string
	CreatedAt   time.Time
}

type mcpOAuthFlows struct {
	mu sync.Mutex
	m  map[string]mcpOAuthFlow
}

func newMCPOAuthFlows() *mcpOAuthFlows { return &mcpOAuthFlows{m: map[string]mcpOAuthFlow{}} }

func randomBase64URL(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (f *mcpOAuthFlows) Start(fl mcpOAuthFlow) (state, verifier string) {
	state = "mcp_" + randomBase64URL(24)
	verifier = randomBase64URL(32)
	fl.Verifier = verifier
	fl.CreatedAt = time.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	cutoff := time.Now().Add(-15 * time.Minute)
	for k, v := range f.m {
		if v.CreatedAt.Before(cutoff) {
			delete(f.m, k)
		}
	}
	f.m[state] = fl
	return state, verifier
}

func (f *mcpOAuthFlows) Take(state string) (mcpOAuthFlow, bool) {
	if !strings.HasPrefix(state, "mcp_") {
		return mcpOAuthFlow{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	fl, ok := f.m[state]
	if ok {
		delete(f.m, state)
		if time.Since(fl.CreatedAt) > 15*time.Minute {
			return mcpOAuthFlow{}, false
		}
	}
	return fl, ok
}

func (s *Server) refreshConnectorOAuthIfNeeded(ctx context.Context, userID string, c *store.Connector) connectorSecret {
	cs := s.decryptConnectorSecret(c.SecretEncrypted)
	if cs.OAuth == nil || !cs.OAuth.Token.Expired(time.Now()) || cs.OAuth.Token.Refresh == "" {
		return cs
	}
	prov := &oauth.Provider{
		Name:         c.Slug,
		Title:        c.Name,
		AuthURL:      cs.OAuth.AuthURL,
		TokenURL:     cs.OAuth.TokenURL,
		ClientID:     cs.OAuth.ClientID,
		ClientSecret: cs.OAuth.ClientSecret,
	}
	fresh, err := prov.Refresh(ctx, s.httpClient, cs.OAuth.Token.Refresh)
	if err != nil {
		s.log.Warn("connector oauth refresh failed", "connector", c.ID, "err", err)
		return cs
	}
	if fresh.Refresh == "" {
		fresh.Refresh = cs.OAuth.Token.Refresh
	}
	cs.OAuth.Token = fresh
	if sealed, err := s.encryptConnectorSecret(cs); err == nil {
		_, _ = s.store.UpdateConnector(ctx, userID, c.ID, c.Name, c.URL, true, sealed)
	}
	return cs
}

func (s *Server) startConnectorOAuth(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConnectorID string `json:"connector_id"`
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		URL         string `json:"url"`
	}
	if !decode(w, r, &req) {
		return
	}
	base := s.baseURL(r)
	if base == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "服务端未配置可访问的 PUBLIC_URL，无法完成浏览器 OAuth 回调")
		return
	}
	name := strings.TrimSpace(req.Name)
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	rawURL := strings.TrimSpace(req.URL)
	if req.ConnectorID != "" {
		if existing, err := s.store.Connector(r.Context(), currentUser(r).ID, req.ConnectorID); err == nil {
			if name == "" {
				name = existing.Name
			}
			if slug == "" {
				slug = existing.Slug
			}
			if rawURL == "" {
				rawURL = existing.URL
			}
		}
	}
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "连接器名称不能为空")
		return
	}
	if slug == "" {
		slug = slugifyConnector(name)
	}
	if slug == "" {
		slug = "mcp-" + time.Now().Format("150405")
	}
	if slug == "ice" || slug == "github" || !reConnectorSlug.MatchString(slug) {
		writeError(w, http.StatusBadRequest, "invalid_request", "标识不合法")
		return
	}

	cb := base + "/api/oauth/callback"
	if slug == "google" {
		if s.GoogleOAuth == nil {
			writeError(w, http.StatusBadRequest, "oauth_unconfigured", "服务端未配置 GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET，请先在 server/.env 中配置")
			return
		}
		state, verifier := s.mcpFlows.Start(mcpOAuthFlow{
			UserID:      currentUser(r).ID,
			ConnectorID: req.ConnectorID,
			Slug:        "google",
			Name:        "Google 全家桶",
			URL:         "__ICE_SERVER__/api/mcp/google",
			Provider:    s.GoogleOAuth,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"url": s.GoogleOAuth.AuthorizeURL(state, cb, verifier),
		})
		return
	}

	cleanURL, err := connectors.ValidateURL(rawURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	dctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	meta, err := connectors.DiscoverOAuth(dctx, s.httpClient, cleanURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, "oauth_discovery_failed", err.Error())
		return
	}
	clientID, clientSecret, err := connectors.RegisterDynamicClient(dctx, s.httpClient, meta.RegistrationURL, cb)
	if err != nil {
		writeError(w, http.StatusBadRequest, "oauth_register_failed", err.Error())
		return
	}
	prov := &oauth.Provider{
		Name:         slug,
		Title:        name,
		AuthURL:      meta.AuthURL,
		TokenURL:     meta.TokenURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       meta.Scopes,
	}
	state, verifier := s.mcpFlows.Start(mcpOAuthFlow{
		UserID:      currentUser(r).ID,
		ConnectorID: req.ConnectorID,
		Slug:        slug,
		Name:        name,
		URL:         cleanURL,
		Provider:    prov,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"url": prov.AuthorizeURL(state, cb, verifier),
	})
}

func (s *Server) finishMCPOAuth(w http.ResponseWriter, r *http.Request, fl mcpOAuthFlow) {
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		text := "你取消了授权，没有连接。"
		if e != "access_denied" {
			text = "授权没有完成：" + firstNonEmpty(q.Get("error_description"), e)
		}
		oauthPage(w, http.StatusOK, page{Title: "没有连接", Text: text})
		return
	}
	cb := s.baseURL(r) + "/api/oauth/callback"
	tok, err := fl.Provider.Exchange(r.Context(), s.httpClient, q.Get("code"), cb, fl.Verifier)
	if err != nil {
		s.log.Warn("mcp oauth exchange failed", "slug", fl.Slug, "err", err)
		oauthPage(w, http.StatusOK, page{Title: "连接失败", Text: err.Error()})
		return
	}
	cs := connectorSecret{
		OAuth: &connectorOAuth{
			Token:        tok,
			ClientID:     fl.Provider.ClientID,
			ClientSecret: fl.Provider.ClientSecret,
			AuthURL:      fl.Provider.AuthURL,
			TokenURL:     fl.Provider.TokenURL,
		},
	}
	sealed, err := s.encryptConnectorSecret(cs)
	if err != nil {
		oauthPage(w, http.StatusInternalServerError, page{Title: "保存失败", Text: "无法加密保存授权凭据。"})
		return
	}

	kind := store.ConnectorKindMCPHTTP
	if fl.Slug == "google" {
		kind = "google"
	}
	var saved *store.Connector
	if fl.ConnectorID != "" {
		saved, err = s.store.UpdateConnector(r.Context(), fl.UserID, fl.ConnectorID, fl.Name, fl.URL, true, sealed)
	} else if existing, gerr := s.store.Connector(r.Context(), fl.UserID, fl.Slug); gerr == nil {
		saved, err = s.store.UpdateConnector(r.Context(), fl.UserID, existing.ID, fl.Name, fl.URL, true, sealed)
	} else {
		saved, err = s.store.CreateConnector(r.Context(), fl.UserID, store.ConnectorInput{
			Slug:            fl.Slug,
			Name:            fl.Name,
			Kind:            kind,
			URL:             fl.URL,
			SecretEncrypted: sealed,
		})
	}
	if err != nil {
		oauthPage(w, http.StatusInternalServerError, page{Title: "保存失败", Text: "无法保存连接器配置。"})
		return
	}

	var tools []string
	var lastErr string
	if fl.Slug == "google" {
		tools = connectors.GoogleToolNames()
	} else {
		// Probe discovered tools right after authorization.
		pctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		var perr error
		tools, perr = connectors.ProbeMCP(pctx, s.httpClient, saved.URL, cs.toHTTPHeaders())
		if perr != nil {
			lastErr = connectors.SanitizeError(perr, cs.secretValues()...)
		}
	}
	_, _ = s.store.UpdateConnectorProbe(r.Context(), fl.UserID, saved.ID, tools, lastErr)

	text := "回到 Ice 即可为个人助理启用该连接器。"
	if lastErr == "" && len(tools) > 0 {
		text = fmt.Sprintf("已发现 %d 个可用工具，回到 Ice 即可为个人助理启用。", len(tools))
	}
	oauthPage(w, http.StatusOK, page{OK: true, Title: "已连接 " + fl.Name, Text: text})
}

func (s *Server) googleMCP(w http.ResponseWriter, r *http.Request) {
	uid := currentDevice(r).UserID
	c, err := s.store.Connector(r.Context(), uid, "google")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "尚未连接 Google 全家桶")
		return
	}
	cs := s.refreshConnectorOAuthIfNeeded(r.Context(), uid, c)
	if cs.OAuth == nil || cs.OAuth.Token.Access == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Google 授权已失效，请重新连接")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "读取请求失败")
		return
	}
	out, err := connectors.ServeGoogleMCP(r.Context(), s.httpClient, cs.OAuth.Token.Access, raw)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

func (s *Server) callConnector(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	c, err := s.store.Connector(r.Context(), uid, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "连接器不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	var req struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Tool = strings.TrimSpace(req.Tool)
	if req.Tool == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "缺少 tool 名称")
		return
	}
	cs := s.refreshConnectorOAuthIfNeeded(r.Context(), uid, c)
	cctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	if c.Kind == "google" {
		if cs.OAuth == nil || cs.OAuth.Token.Access == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Google 授权已失效，请重新连接")
			return
		}
		rpcBody, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": req.Tool, "arguments": req.Arguments},
		})
		out, err := connectors.ServeGoogleMCP(cctx, s.httpClient, cs.OAuth.Token.Access, rpcBody)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		var parsed struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		_ = json.Unmarshal(out, &parsed)
		text := ""
		if len(parsed.Result.Content) > 0 {
			text = parsed.Result.Content[0].Text
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": !parsed.Result.IsError, "text": text})
		return
	}

	text, cerr := connectors.CallMCPTool(cctx, s.httpClient, c.URL, cs.toHTTPHeaders(), req.Tool, req.Arguments)
	if cerr != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    false,
			"error": connectors.SanitizeError(cerr, cs.secretValues()...),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "text": text})
}
