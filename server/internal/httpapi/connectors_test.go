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
