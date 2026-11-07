package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/oauth"
	"icedot.local/server/internal/secret"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

// fakeGitHub is an authorization server, the installations API and an MCP
// server that accepts the tokens it issued.
type fakeGitHub struct {
	mu        sync.Mutex
	challenge string
	issued    map[string]bool
	n         int
	revoked   bool // refresh tokens no longer work
	installs  int
}

func (g *fakeGitHub) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		g.mu.Lock()
		defer g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Form.Get("client_secret") != "shh" {
			json.NewEncoder(w).Encode(map[string]string{"error": "incorrect_client_credentials", "error_description": "bad secret"})
			return
		}
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			h := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if r.Form.Get("code") != "c1" || base64.RawURLEncoding.EncodeToString(h[:]) != g.challenge {
				json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
				return
			}
		case "refresh_token":
			if g.revoked || !strings.HasPrefix(r.Form.Get("refresh_token"), "r") {
				json.NewEncoder(w).Encode(map[string]string{"error": "bad_refresh_token"})
				return
			}
		}
		g.n++
		tok := "tok-" + string(rune('0'+g.n))
		g.issued[tok] = true
		// expires_in under five minutes: already "expired" for the refresher.
		json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "expires_in": 60, "refresh_token": "r" + tok, "refresh_token_expires_in": 3600})
	})
	mux.HandleFunc("GET /user/installations", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int{"total_count": g.installs})
	})
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		ok := g.issued[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		g.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &req)
		if req.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}}
		if req.Method == "tools/list" {
			result = map[string]any{"tools": []any{map[string]any{"name": "get_me", "inputSchema": map[string]any{"type": "object"}}}}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
	})
	return mux
}

func TestGitHubOAuth(t *testing.T) {
	g := &fakeGitHub{issued: map[string]bool{}}
	gh := httptest.NewServer(g.handler(t))
	defer gh.Close()
	oauth.APIBase = gh.URL
	defer func() { oauth.APIBase = "" }()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "gh"), 0o755)
	os.WriteFile(filepath.Join(dir, "gh/SKILL.md"), []byte("---\nname: gh\ndescription: 仓库\nmetadata:\n  title: GitHub\n---\n用工具"), 0o644)
	os.WriteFile(filepath.Join(dir, "gh/.mcp.json"), []byte(`{"mcpServers":{"github":{"url":"`+gh.URL+`/mcp","headers":{"Authorization":"Bearer ${GH_TOKEN}"}}},
		"credentials":{"GH_TOKEN":{"title":"令牌","oauth":"github"}}}`), 0o644)
	reg, errs := skills.Load(dir)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	credStore, err := store.Open(filepath.Join(t.TempDir(), "creds.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer credStore.Close()
	box, _ := secret.New(make([]byte, 32))
	conns := agent.NewConnectors(credStore, box, gh.Client())
	p := &oauth.Provider{Name: "github", Title: "GitHub", AuthURL: gh.URL + "/login/oauth/authorize", TokenURL: gh.URL + "/login/oauth/access_token",
		ClientID: "id", ClientSecret: "shh", Hosts: []string{"127.0.0.1"}, InstallURL: "https://github.com/apps/icedot/installations/new"}
	conns.SetOAuth(p)
	e := newEnvWith(t, nil, agent.Options{Skills: skills.NewLibrary(reg, ""), Connectors: conns})
	e.api.PublicURL = e.srv.URL
	tok := e.register("alice")

	listGH := func() map[string]any {
		var out struct{ Skills []map[string]any }
		e.do("GET", "/api/skills", tok, nil, &out)
		for _, s := range out.Skills {
			if s["name"] == "gh" {
				return s
			}
		}
		t.Fatal("skill gh missing")
		return nil
	}
	if s := listGH(); s["oauth"] != "GitHub" || s["connected"] != false {
		t.Fatalf("before: %v", s)
	}

	var start struct{ URL string }
	if code := e.do("POST", "/api/skills/gh/oauth", tok, nil, &start); code != 200 {
		t.Fatalf("start: %d", code)
	}
	u, _ := url.Parse(start.URL)
	q := u.Query()
	if u.Path != "/login/oauth/authorize" || q.Get("client_id") != "id" || q.Get("redirect_uri") != e.srv.URL+"/api/oauth/callback" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize url: %s", start.URL)
	}
	g.challenge = q.Get("code_challenge")

	callback := func(query string) (int, string) {
		resp, err := http.Get(e.srv.URL + "/api/oauth/callback?" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	// No installations yet: connected, and pointed at the install page.
	code, body := callback("code=c1&state=" + url.QueryEscape(q.Get("state")))
	if code != 200 || !strings.Contains(body, "已连接") || !strings.Contains(body, "installations/new") {
		t.Fatalf("callback: %d %s", code, body)
	}
	if s := listGH(); s["connected"] != true {
		t.Fatalf("after: %v", s)
	}
	// A state works once.
	if code, body := callback("code=c1&state=" + url.QueryEscape(q.Get("state"))); code != 400 || !strings.Contains(body, "已失效") {
		t.Fatalf("replay: %d %s", code, body)
	}
	// Coming back from the installation page.
	if code, body := callback("installation_id=1&setup_action=install"); code != 200 || !strings.Contains(body, "已设置好") {
		t.Fatalf("installed: %d %s", code, body)
	}

	// The token "expires" within five minutes, so using it refreshes first.
	ctx := context.Background()
	sk := reg.Get("gh")
	var me struct{ ID string }
	e.do("GET", "/api/me", tok, nil, &me)
	v, err := conns.Values(ctx, me.ID, sk)
	if err != nil || v["GH_TOKEN"] != "tok-2" {
		t.Fatalf("refreshed: %v %v", v["GH_TOKEN"], err)
	}
	if raw, _ := credStore.Credentials(ctx, me.ID, "gh"); strings.Contains(string(raw), "tok-") {
		t.Fatal("token stored in the clear")
	}
	// Revoked: the connection is dropped and the app shows 未连接.
	g.mu.Lock()
	g.revoked = true
	g.mu.Unlock()
	if _, err := conns.Values(ctx, me.ID, sk); err == nil || !strings.Contains(err.Error(), "重新连接") {
		t.Fatalf("revoked: %v", err)
	}
	if s := listGH(); s["connected"] != false {
		t.Fatalf("after revoke: %v", s)
	}

	// Denied in the browser.
	e.do("POST", "/api/skills/gh/oauth", tok, nil, &start)
	u, _ = url.Parse(start.URL)
	if _, body := callback("error=access_denied&state=" + url.QueryEscape(u.Query().Get("state"))); !strings.Contains(body, "取消了授权") {
		t.Fatalf("denied: %s", body)
	}

	// A provider that may not send tokens to the server's host is not offered.
	p.Hosts = []string{"api.github.com"}
	if s := listGH(); s["oauth"] != nil {
		t.Fatalf("host check: %v", s)
	}
	if code := e.do("POST", "/api/skills/gh/oauth", tok, nil, nil); code != 400 {
		t.Fatalf("start with foreign host: %d", code)
	}
}
