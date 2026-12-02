// Package oauth runs the authorization-code flow (with PKCE) for connected
// apps whose credential is an OAuth access token instead of a pasted key.
//
// Providers are configured on the server (client id and secret come from the
// environment); a skill's .mcp.json only names one ("oauth": "github"). A
// provider lists the MCP hosts its tokens may be sent to, so a skill pointing
// at some other host cannot ask for the user's token.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Provider is one OAuth authorization server.
type Provider struct {
	Name         string // as referenced from .mcp.json
	Title        string // shown to the user, e.g. "GitHub"
	AuthURL      string
	TokenURL     string
	ClientID     string
	ClientSecret string
	Scopes       []string
	Hosts        []string // MCP hosts that may receive the token
	// InstallURL, when set, is where the user picks which resources the app
	// may reach (a GitHub App's installation page).
	InstallURL string
	// BasicAuth sends the client credentials in an Authorization: Basic
	// header instead of the form body (Figma accepts only that).
	BasicAuth bool
	// RefreshURL, when set, is where refresh_token requests go instead of
	// TokenURL.
	RefreshURL string
}

// GitHub returns the GitHub provider for a GitHub App (or OAuth App) with
// these credentials. appSlug is optional; with it, users are sent on to
// install the app on their repositories after authorizing.
func GitHub(clientID, clientSecret, appSlug string) *Provider {
	p := &Provider{
		Name:         "github",
		Title:        "GitHub",
		AuthURL:      "https://github.com/login/oauth/authorize",
		TokenURL:     "https://github.com/login/oauth/access_token",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Hosts:        []string{"api.githubcopilot.com", "api.github.com"},
	}
	if appSlug != "" {
		p.InstallURL = "https://github.com/apps/" + url.PathEscape(appSlug) + "/installations/new"
	}
	return p
}

// Google returns the OAuth 2.0 provider for Google Workspace (Gmail, Calendar, Drive).
func Google(clientID, clientSecret string) *Provider {
	return &Provider{
		Name:         "google",
		Title:        "Google 全家桶",
		AuthURL:      "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:     "https://oauth2.googleapis.com/token",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes: []string{
			"https://www.googleapis.com/auth/gmail.modify",
			"https://www.googleapis.com/auth/calendar.events",
			"https://www.googleapis.com/auth/drive.readonly",
		},
	}
}

// Figma returns the Figma provider for an OAuth app with these credentials.
// Its tokens only go to the built-in Figma connector, which calls the REST
// API itself.
func Figma(clientID, clientSecret string) *Provider {
	return &Provider{
		Name:         "figma",
		Title:        "Figma",
		AuthURL:      "https://www.figma.com/oauth",
		TokenURL:     "https://api.figma.com/v1/oauth/token",
		RefreshURL:   "https://api.figma.com/v1/oauth/refresh",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       []string{"current_user:read", "file_content:read"}, // /v1/me checks the token when connecting
		Hosts:        []string{FigmaHost},
		BasicAuth:    true,
	}
}

// FigmaHost is the in-process host of the built-in Figma connector.
const FigmaHost = "figma.icedot.internal"

// AllowsHost reports whether the provider's tokens may be sent to host.
func (p *Provider) AllowsHost(host string) bool {
	for _, h := range p.Hosts {
		if strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

// Token is what the token endpoint returns. Zero times mean "does not expire".
type Token struct {
	Access        string    `json:"access"`
	Refresh       string    `json:"refresh,omitempty"`
	Expiry        time.Time `json:"expiry,omitempty"`
	RefreshExpiry time.Time `json:"refresh_expiry,omitempty"`
}

// Expired reports whether the access token is expired or about to be.
func (t Token) Expired(now time.Time) bool {
	return !t.Expiry.IsZero() && now.Add(5*time.Minute).After(t.Expiry)
}

// Usable reports whether the token works now or can be refreshed.
func (t Token) Usable(now time.Time) bool {
	if t.Access == "" {
		return false
	}
	if !t.Expired(now) {
		return true
	}
	return t.Refresh != "" && (t.RefreshExpiry.IsZero() || now.Before(t.RefreshExpiry))
}

// AuthorizeURL is where the user's browser goes to grant access.
func (p *Provider) AuthorizeURL(state, redirect, verifier string) string {
	q := url.Values{
		"client_id":             {p.ClientID},
		"redirect_uri":          {redirect},
		"state":                 {state},
		"response_type":         {"code"},
		"code_challenge":        {challenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	if len(p.Scopes) > 0 {
		q.Set("scope", strings.Join(p.Scopes, " "))
	}
	if p.Name == "google" {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	return p.AuthURL + "?" + q.Encode()
}

// Exchange trades an authorization code for a token.
func (p *Provider) Exchange(ctx context.Context, hc *http.Client, code, redirect, verifier string) (Token, error) {
	return p.token(ctx, hc, p.TokenURL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"code_verifier": {verifier},
	})
}

// Refresh gets a new access token with a refresh token. ErrRevoked means the
// user has to authorize again.
func (p *Provider) Refresh(ctx context.Context, hc *http.Client, refresh string) (Token, error) {
	endpoint := p.TokenURL
	if p.RefreshURL != "" {
		endpoint = p.RefreshURL
	}
	return p.token(ctx, hc, endpoint, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
}

// ErrRevoked is returned when the provider rejects a code or refresh token.
var ErrRevoked = errors.New("授权已失效")

func (p *Provider) token(ctx context.Context, hc *http.Client, endpoint string, form url.Values) (Token, error) {
	if !p.BasicAuth {
		form.Set("client_id", p.ClientID)
		if p.ClientSecret != "" {
			form.Set("client_secret", p.ClientSecret)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if p.BasicAuth {
		req.SetBasicAuth(url.QueryEscape(p.ClientID), url.QueryEscape(p.ClientSecret))
	}
	resp, err := hc.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("连接 %s 失败：%w", p.Title, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	// GitHub answers errors with 200 and an "error" string; Figma with a
	// status code and "error": true plus "message".
	var r struct {
		AccessToken           string          `json:"access_token"`
		RefreshToken          string          `json:"refresh_token"`
		ExpiresIn             int64           `json:"expires_in"`
		RefreshTokenExpiresIn int64           `json:"refresh_token_expires_in"`
		Error                 json.RawMessage `json:"error"`
		ErrorDescription      string          `json:"error_description"`
		Message               string          `json:"message"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Token{}, fmt.Errorf("%s 返回了无法识别的内容（HTTP %d）", p.Title, resp.StatusCode)
	}
	var code string
	json.Unmarshal(r.Error, &code)
	if r.AccessToken == "" || code != "" {
		refreshing := form.Get("grant_type") == "refresh_token"
		if code == "bad_verification_code" || code == "invalid_grant" || code == "bad_refresh_token" ||
			(refreshing && (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized)) {
			return Token{}, ErrRevoked
		}
		msg := firstOf(r.ErrorDescription, r.Message, code, fmt.Sprintf("HTTP %d", resp.StatusCode))
		return Token{}, fmt.Errorf("%s 拒绝了授权：%s", p.Title, msg)
	}
	now := time.Now()
	t := Token{Access: r.AccessToken, Refresh: r.RefreshToken}
	if r.ExpiresIn > 0 {
		t.Expiry = now.Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	if r.RefreshTokenExpiresIn > 0 {
		t.RefreshExpiry = now.Add(time.Duration(r.RefreshTokenExpiresIn) * time.Second)
	}
	return t, nil
}

// Flow is an authorization in progress, keyed by its state parameter.
type Flow struct {
	UserID   string
	Skill    string
	Verifier string
	at       time.Time
}

// Flows keeps pending authorizations in memory for flowTTL; a restart drops
// them and the user simply starts again.
type Flows struct {
	mu sync.Mutex
	m  map[string]Flow
}

const flowTTL = 15 * time.Minute

func NewFlows() *Flows { return &Flows{m: map[string]Flow{}} }

// Start records a new flow and returns its state and PKCE verifier.
func (f *Flows) Start(userID, skill string) (state, verifier string) {
	state, verifier = random(24), random(48)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for k, v := range f.m {
		if now.Sub(v.at) > flowTTL {
			delete(f.m, k)
		}
	}
	f.m[state] = Flow{UserID: userID, Skill: skill, Verifier: verifier, at: now}
	return state, verifier
}

// Take removes and returns the flow for state; each state works once.
func (f *Flows) Take(state string) (Flow, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl, ok := f.m[state]
	delete(f.m, state)
	if !ok || time.Since(fl.at) > flowTTL {
		return Flow{}, false
	}
	return fl, true
}

func firstOf(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func challenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// NeedsInstall reports whether the user still has to install the app before
// its token can reach any resources. Only GitHub Apps have installations;
// for other providers, or if the check fails, it reports false.
func (p *Provider) NeedsInstall(ctx context.Context, hc *http.Client, tok Token) bool {
	if p.InstallURL == "" || p.Name != "github" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.apiBase()+"/user/installations?per_page=1", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+tok.Access)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var r struct {
		TotalCount *int `json:"total_count"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r) != nil || r.TotalCount == nil {
		return false
	}
	return *r.TotalCount == 0
}

// APIBase overrides https://api.github.com in tests.
var APIBase = ""

func (p *Provider) apiBase() string {
	if APIBase != "" {
		return APIBase
	}
	return "https://api.github.com"
}
