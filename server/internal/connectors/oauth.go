package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// OAuthMetadata holds discovered MCP OAuth 2.1 endpoints (RFC 9728 + RFC 8414).
type OAuthMetadata struct {
	AuthURL         string
	TokenURL        string
	RegistrationURL string
	Scopes          []string
}

var reResourceMeta = regexp.MustCompile(`(?i)resource_metadata="([^"]+)"`)

// DiscoverOAuth probes a remote MCP endpoint to discover its OAuth 2.1
// authorization server metadata and Dynamic Client Registration endpoint.
func DiscoverOAuth(ctx context.Context, client *http.Client, mcpEndpoint string) (*OAuthMetadata, error) {
	if client == nil {
		client = http.DefaultClient
	}
	parsed, err := url.Parse(mcpEndpoint)
	if err != nil || parsed.Host == "" {
		return nil, errors.New("无效的 MCP 地址")
	}
	origin := parsed.Scheme + "://" + parsed.Host

	// Step 1: Probe MCP endpoint to look for WWW-Authenticate resource_metadata hint.
	var resourceMetaURL string
	probeBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"icedot","version":"0.2.0"}}}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, mcpEndpoint, bytes.NewReader(probeBody))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if resp, rerr := client.Do(req); rerr == nil {
			if m := reResourceMeta.FindStringSubmatch(resp.Header.Get("WWW-Authenticate")); len(m) == 2 {
				resourceMetaURL = strings.TrimSpace(m[1])
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
		}
	}

	// Step 2: Fetch Protected Resource Metadata (RFC 9728) to find authorization server(s).
	if resourceMetaURL == "" {
		resourceMetaURL = origin + "/.well-known/oauth-protected-resource"
	}
	authServerOrigin := origin
	var resourceScopes []string
	var prm struct {
		AuthorizationServers []string `json:"authorization_servers"`
		ScopesSupported      []string `json:"scopes_supported"`
	}
	if fetchJSON(ctx, client, resourceMetaURL, &prm) == nil {
		if len(prm.AuthorizationServers) > 0 && strings.TrimSpace(prm.AuthorizationServers[0]) != "" {
			authServerOrigin = strings.TrimRight(strings.TrimSpace(prm.AuthorizationServers[0]), "/")
		}
		resourceScopes = prm.ScopesSupported
	}

	// Step 3: Fetch Authorization Server Metadata (RFC 8414, fallback OIDC).
	var asm struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		RegistrationEndpoint  string `json:"registration_endpoint"`
	}
	candidates := []string{
		authServerOrigin + "/.well-known/oauth-authorization-server",
		authServerOrigin + "/.well-known/openid-configuration",
	}
	var found bool
	for _, u := range candidates {
		if fetchJSON(ctx, client, u, &asm) == nil && asm.AuthorizationEndpoint != "" && asm.TokenEndpoint != "" {
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("该 MCP 服务未公开 OAuth 2.0 发现信息，请改用手动填写 Token")
	}
	return &OAuthMetadata{
		AuthURL:         asm.AuthorizationEndpoint,
		TokenURL:        asm.TokenEndpoint,
		RegistrationURL: asm.RegistrationEndpoint,
		Scopes:          resourceScopes,
	}, nil
}

// RegisterDynamicClient registers Icedot as a public PKCE OAuth client via RFC 7591.
func RegisterDynamicClient(ctx context.Context, client *http.Client, registrationURL, redirectURI string) (clientID, clientSecret string, err error) {
	if strings.TrimSpace(registrationURL) == "" {
		return "", "", errors.New("该服务不支持动态客户端注册（DCR），请改用手动填写 Token")
	}
	if client == nil {
		client = http.DefaultClient
	}
	payload := map[string]any{
		"client_name":                "Icedot",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registrationURL, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("动态注册 OAuth 客户端失败：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("动态注册 OAuth 客户端失败（HTTP %d）", resp.StatusCode)
	}
	var out struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ClientID == "" {
		return "", "", errors.New("动态注册未返回有效的 client_id")
	}
	return out.ClientID, out.ClientSecret, nil
}

func fetchJSON(ctx context.Context, client *http.Client, targetURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(out)
}
