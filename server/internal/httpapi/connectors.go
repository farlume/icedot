package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/connectors"
	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/store"
)

var reConnectorSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

type connectorSecret struct {
	Token   string            `json:"token,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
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
	if cs.Token == "" && len(cs.Headers) == 0 {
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
	if cs.Token != "" {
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
		HasSecret:    cs.Token != "" || len(cs.Headers) > 0,
		HeaderKeys:   keys,
		Tools:        tools,
		LastError:    c.LastError,
		LastTestedAt: c.LastTestedAt,
		CreatedAt:    c.CreatedAt,
		UpdatedAt:    c.UpdatedAt,
	}
}

// MCPServersForBot resolves enabled remote MCP connectors for a bot turn.
func (s *Server) MCPServersForBot(ctx context.Context, userID string, connectorIDs []string) []device.MCPServerConfig {
	if len(connectorIDs) == 0 {
		return nil
	}
	all, err := s.store.Connectors(ctx, userID)
	if err != nil || len(all) == 0 {
		return nil
	}
	byID := make(map[string]*store.Connector, len(all))
	bySlug := make(map[string]*store.Connector, len(all))
	for _, c := range all {
		byID[c.ID] = c
		bySlug[c.Slug] = c
	}
	seen := map[string]bool{}
	var out []device.MCPServerConfig
	for _, ref := range connectorIDs {
		c := byID[ref]
		if c == nil {
			c = bySlug[ref]
		}
		if c == nil || c.Kind != store.ConnectorKindMCPHTTP || c.URL == "" || seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		cs := s.decryptConnectorSecret(c.SecretEncrypted)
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
