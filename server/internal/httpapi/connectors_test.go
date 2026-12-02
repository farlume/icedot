package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConnectorsCRUDAndBotResolution(t *testing.T) {
	e := newEnv(t)

	// Mock remote MCP server
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "initialize" {
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"lookup"}]}}`))
	}))
	defer mcpSrv.Close()

	var auth struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if code := e.do(http.MethodPost, "/api/auth/register", "", map[string]any{
		"username": "alice",
		"password": "password123",
	}, &auth); code != http.StatusCreated {
		t.Fatalf("register = %d", code)
	}

	var created struct {
		ID        string   `json:"id"`
		Slug      string   `json:"slug"`
		HasSecret bool     `json:"has_secret"`
		Tools     []string `json:"tools"`
	}
	if code := e.do(http.MethodPost, "/api/connectors", auth.Token, map[string]any{
		"slug":  "demo",
		"name":  "Demo MCP",
		"url":   mcpSrv.URL,
		"token": "tok_secret_123",
		"test":  true,
	}, &created); code != http.StatusCreated {
		t.Fatalf("create connector = %d", code)
	}
	if !created.HasSecret || len(created.Tools) != 1 || created.Tools[0] != "lookup" {
		t.Fatalf("unexpected created connector: %+v", created)
	}

	// Verify MCPServersForBot resolves decrypted Bearer header for the bot
	resolved := e.api.MCPServersForBot(context.Background(), auth.User.ID, []string{created.ID})
	if len(resolved) != 1 || resolved[0].Name != "demo" || resolved[0].Headers["Authorization"] != "Bearer tok_secret_123" {
		t.Fatalf("unexpected resolved MCP servers: %+v", resolved)
	}

	// List connectors returns both user connectors and built-in presets
	var list struct {
		Connectors []struct {
			ID string `json:"id"`
		} `json:"connectors"`
		Presets []struct {
			Slug string `json:"slug"`
		} `json:"presets"`
	}
	if code := e.do(http.MethodGet, "/api/connectors", auth.Token, nil, &list); code != http.StatusOK {
		t.Fatalf("list connectors = %d", code)
	}
	if len(list.Connectors) != 1 || len(list.Presets) == 0 {
		t.Fatalf("unexpected list response: %+v", list)
	}

	// Delete connector
	if code := e.do(http.MethodDelete, "/api/connectors/"+created.ID, auth.Token, nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete connector = %d", code)
	}
}

func TestConnectorMCPOAuth21EndToEnd(t *testing.T) {
	e := newEnv(t)

	// Full mock MCP OAuth 2.1 server (401 -> RFC 9728 -> RFC 8414 -> RFC 7591 DCR -> Token -> MCP tools/list)
	var mockURL string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mcp":
			if r.Header.Get("Authorization") != "Bearer oauth_access_xyz" {
				w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+mockURL+`/.well-known/oauth-protected-resource"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var req struct {
				Method string `json:"method"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			w.Header().Set("Content-Type", "application/json")
			if req.Method == "initialize" {
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
				return
			}
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"notion_search"}]}}`))
		case "/.well-known/oauth-protected-resource":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"authorization_servers":["` + mockURL + `"],"scopes_supported":["read"]}`))
		case "/.well-known/oauth-authorization-server":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"authorization_endpoint":"` + mockURL + `/authorize","token_endpoint":"` + mockURL + `/token","registration_endpoint":"` + mockURL + `/register"}`))
		case "/register":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"client_id":"dyn_client_1"}`))
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"oauth_access_xyz","refresh_token":"oauth_refresh_xyz","expires_in":3600}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mock.Close()
	mockURL = mock.URL
	e.api.PublicURL = e.srv.URL

	var auth struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if code := e.do(http.MethodPost, "/api/auth/register", "", map[string]any{
		"username": "bob",
		"password": "password123",
	}, &auth); code != http.StatusCreated {
		t.Fatalf("register = %d", code)
	}

	var startRes struct {
		URL string `json:"url"`
	}
	if code := e.do(http.MethodPost, "/api/connectors/oauth/start", auth.Token, map[string]any{
		"slug": "notion",
		"name": "Notion",
		"url":  mockURL + "/mcp",
	}, &startRes); code != http.StatusOK {
		t.Fatalf("oauth start = %d", code)
	}
	if startRes.URL == "" {
		t.Fatal("expected non-empty authorize URL")
	}

	// Extract state from authorize URL and simulate browser callback to /api/oauth/callback
	parsed, err := http.NewRequest(http.MethodGet, startRes.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := parsed.URL.Query().Get("state")
	if state == "" {
		t.Fatalf("missing state in authorize URL: %s", startRes.URL)
	}
	cbResp, err := http.Get(e.srv.URL + "/api/oauth/callback?state=" + state + "&code=auth_code_1")
	if err != nil {
		t.Fatal(err)
	}
	defer cbResp.Body.Close()
	if cbResp.StatusCode != http.StatusOK {
		t.Fatalf("callback status = %d", cbResp.StatusCode)
	}

	// Verify connector was saved with discovered tools and resolves decrypted Bearer token
	resolved := e.api.MCPServersForBot(context.Background(), auth.User.ID, []string{"notion"})
	if len(resolved) != 1 || resolved[0].Headers["Authorization"] != "Bearer oauth_access_xyz" {
		t.Fatalf("unexpected resolved OAuth MCP server: %+v", resolved)
	}
}
