package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	c, err := Parse([]byte(`{"mcpServers":{
		"amap":{"type":"http","url":"https://mcp.amap.com/mcp?key=${AMAP_KEY}","autoApprove":["maps_weather"]},
		"gh":{"url":"https://api.example.com/mcp","headers":{"Authorization":"Bearer ${GH_TOKEN}"}}},
		"credentials":{"AMAP_KEY":{"title":"高德 Key","url":"https://console.amap.com"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Servers) != 2 || c.Servers[0].Name != "amap" || c.Servers[0].Host != "mcp.amap.com" {
		t.Fatalf("servers: %+v", c.Servers)
	}
	if len(c.Credentials) != 2 || c.Credentials[0].Title != "高德 Key" || c.Credentials[1].Title != "GH_TOKEN" {
		t.Fatalf("credentials: %+v", c.Credentials)
	}
	if m := c.Missing(map[string]string{"AMAP_KEY": "k"}); len(m) != 1 || m[0] != "GH_TOKEN" {
		t.Fatalf("missing: %v", m)
	}
	if !c.Servers[0].AutoApproved("maps_weather") || c.Servers[0].AutoApproved("other") {
		t.Fatal("autoApprove")
	}
	for _, bad := range []string{
		`{"mcpServers":{"x":{"command":"npx","args":["foo"]}}}`,
		`{"mcpServers":{"x":{"type":"sse","url":"https://a.com/sse"}}}`,
		`{"mcpServers":{"x":{"url":"file:///etc/passwd"}}}`,
		`{"mcpServers":{"Bad Name":{"url":"https://a.com"}}}`,
		`{"mcpServers":{}}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestFillAndScrub(t *testing.T) {
	c, _ := Parse([]byte(`{"mcpServers":{"a":{"url":"https://h.com/mcp?key=${K}","headers":{"X-T":"t ${T}"}}}}`))
	e := c.Servers[0].Fill(map[string]string{"K": "a b&c", "T": "tok-123"})
	if e.URL != "https://h.com/mcp?key=a+b%26c" || e.Headers["X-T"] != "t tok-123" {
		t.Fatalf("fill: %s %v", e.URL, e.Headers)
	}
	got := e.Scrub(`Post "https://h.com/mcp?key=a+b%26c": refused; header tok-123`)
	if strings.Contains(got, "a+b%26c") || strings.Contains(got, "tok-123") {
		t.Fatalf("not scrubbed: %s", got)
	}
}

// fakeServer is a minimal Streamable HTTP MCP server.
type fakeServer struct {
	sse      bool
	sessions atomic.Int32
	expire   atomic.Bool // forget the session once
	calls    atomic.Int32
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     *int64          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &req)
	if r.Header.Get("X-Key") != "secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if req.Method != "initialize" {
		if r.Header.Get("Mcp-Session-Id") == "" {
			http.Error(w, "no session", http.StatusBadRequest)
			return
		}
		if f.expire.CompareAndSwap(true, false) {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
	}
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result any
	switch req.Method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", fmt.Sprint("s", f.sessions.Add(1)))
		result = map[string]any{"protocolVersion": protocolVersion, "instructions": "be nice", "capabilities": map[string]any{}}
	case "tools/list":
		var p struct{ Cursor string }
		json.Unmarshal(req.Params, &p)
		if p.Cursor == "" {
			result = map[string]any{"tools": []any{map[string]any{"name": "echo", "inputSchema": map[string]any{"type": "object"},
				"annotations": map[string]any{"readOnlyHint": true}}}, "nextCursor": "2"}
		} else {
			result = map[string]any{"tools": []any{map[string]any{"name": "send", "title": "发送", "inputSchema": map[string]any{"type": "object"}}}}
		}
	case "tools/call":
		f.calls.Add(1)
		var p struct {
			Name      string
			Arguments map[string]any
		}
		json.Unmarshal(req.Params, &p)
		if p.Name == "boom" {
			result = map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "bad input"}}}
		} else {
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": fmt.Sprint("echo:", p.Arguments["msg"])}}}
		}
	default:
		result = nil
	}
	out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
	if f.sse {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\n")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", out)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(out)
}

func TestClient(t *testing.T) {
	for _, sse := range []bool{false, true} {
		t.Run(fmt.Sprint("sse=", sse), func(t *testing.T) {
			f := &fakeServer{sse: sse}
			ts := httptest.NewServer(f)
			defer ts.Close()
			c, _ := Parse([]byte(`{"mcpServers":{"fake":{"url":"` + ts.URL + `","headers":{"X-Key":"${KEY}"}}}}`))
			cl := NewClient(c.Servers[0].Fill(map[string]string{"KEY": "secret"}), ts.Client())
			ctx := context.Background()
			tools, err := cl.ListTools(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(tools) != 2 || !tools[0].ReadOnly() || tools[1].ReadOnly() || tools[1].DisplayTitle() != "发送" {
				t.Fatalf("tools: %+v", tools)
			}
			if in, _ := cl.Instructions(ctx); in != "be nice" {
				t.Fatalf("instructions %q", in)
			}
			f.expire.Store(true)
			res, err := cl.CallTool(ctx, "echo", json.RawMessage(`{"msg":"hi"}`))
			if err != nil || res.Text() != "echo:hi" || res.IsError {
				t.Fatalf("call: %+v %v", res, err)
			}
			if f.sessions.Load() != 2 {
				t.Fatalf("expected a new session after 404, got %d", f.sessions.Load())
			}
			res, err = cl.CallTool(ctx, "boom", nil)
			if err != nil || !res.IsError || res.Text() != "bad input" {
				t.Fatalf("tool error: %+v %v", res, err)
			}
		})
	}
}

func TestClientErrors(t *testing.T) {
	f := &fakeServer{}
	ts := httptest.NewServer(f)
	defer ts.Close()
	c, _ := Parse([]byte(`{"mcpServers":{"fake":{"url":"` + ts.URL + `?k=${KEY}","headers":{"X-Key":"wrong"}}}}`))
	cl := NewClient(c.Servers[0].Fill(map[string]string{"KEY": "topsecret"}), ts.Client())
	_, err := cl.ListTools(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("want 401, got %v", err)
	}
	// Non-MCP replies (e.g. an API gateway's error JSON) are shown, scrubbed.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"info":"INVALID_USER_KEY","echo":"%s"}`, r.URL.Query().Get("k"))
	}))
	defer plain.Close()
	c, _ = Parse([]byte(`{"mcpServers":{"p":{"url":"` + plain.URL + `?k=${KEY}"}}}`))
	_, err = NewClient(c.Servers[0].Fill(map[string]string{"KEY": "topsecret"}), plain.Client()).ListTools(context.Background())
	if err == nil || !strings.Contains(err.Error(), "INVALID_USER_KEY") || strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("got %v", err)
	}
}

func TestSafeClientRefusesPrivate(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ts.Close()
	_, err := SafeHTTPClient(nil, 5*time.Second).Get(ts.URL)
	if err == nil || !strings.Contains(err.Error(), "内网") {
		t.Fatalf("loopback must be refused: %v", err)
	}
	allow, _ := ParseCIDRs("127.0.0.0/8")
	if _, err := SafeHTTPClient(allow, 5*time.Second).Get(ts.URL); err != nil {
		t.Fatalf("allowed range refused: %v", err)
	}
	for addr, want := range map[string]bool{"8.8.8.8": true, "10.1.2.3": false, "169.254.169.254": false, "100.64.1.1": false,
		"198.18.0.5": false, "::1": false, "fd00::1": false, "2606:4700::1111": true} {
		if Public(netip.MustParseAddr(addr), nil) != want {
			t.Errorf("Public(%s) != %v", addr, want)
		}
	}
}

// Live: the public DeepWiki server (no auth). ICEDOT_LIVE=1 to run.
func TestLiveDeepWiki(t *testing.T) {
	if os.Getenv("ICEDOT_LIVE") == "" {
		t.Skip()
	}
	allow, _ := ParseCIDRs(os.Getenv("SANDBOX_ALLOW_CIDRS"))
	c, _ := Parse([]byte(`{"mcpServers":{"deepwiki":{"url":"https://mcp.deepwiki.com/mcp"}}}`))
	cl := NewClient(c.Servers[0].Fill(nil), SafeHTTPClient(allow, 2*time.Minute))
	ctx := context.Background()
	tools, err := cl.ListTools(ctx)
	if err != nil || len(tools) == 0 {
		t.Fatalf("%v %v", tools, err)
	}
	res, err := cl.CallTool(ctx, "read_wiki_structure", json.RawMessage(`{"repoName":"facebook/react"}`))
	if err != nil || res.IsError || len(res.Text()) < 50 {
		t.Fatalf("%+v %v", res, err)
	}
	t.Logf("%d tools; structure: %.200s", len(tools), res.Text())
}
