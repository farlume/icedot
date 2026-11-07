package figma

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"icedot.local/server/internal/mcp"
)

func fakeFigma(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer figu_good" || r.Header.Get("X-Figma-Token") == "figd_pat"
		if !auth {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"status":403,"err":"Invalid token"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/me":
			w.Write([]byte(`{"id":"1","handle":"a"}`))
		case "/v1/files/AbCdEfGhIjKl":
			if r.URL.Query().Get("depth") != "2" {
				t.Errorf("depth: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"name":"App","lastModified":"2026-11-01T00:00:00Z","document":{"children":[
				{"id":"0:1","name":"Page 1","type":"CANVAS","children":[
					{"id":"1:2","name":"首页","type":"FRAME","absoluteBoundingBox":{"width":375,"height":812}}]}]}}`))
		case "/v1/files/AbCdEfGhIjKl/nodes":
			if r.URL.Query().Get("ids") != "1:2" {
				t.Errorf("ids: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"nodes":{"1:2":{"document":{"id":"1:2","name":"首页","type":"FRAME","absoluteBoundingBox":{"width":375,"height":812},
				"fills":[{"type":"SOLID","color":{"r":1,"g":1,"b":1,"a":1}}],
				"children":[{"id":"1:3","name":"标题","type":"TEXT","characters":"欢迎回来","style":{"fontFamily":"PingFang SC","fontSize":24,"fontWeight":600},
				"fills":[{"type":"SOLID","color":{"r":0.1,"g":0.1,"b":0.1,"a":1},"opacity":0.5}]}]}}}}`))
		case "/v1/images/AbCdEfGhIjKl":
			if q := r.URL.Query(); q.Get("format") != "png" || q.Get("scale") != "2" || q.Get("ids") != "1:2,9:9" {
				t.Errorf("images query: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"err":null,"images":{"1:2":"https://figma-alpha-api.s3/img.png","9:9":null}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"status":404,"err":"Not found"}`))
		}
	}))
}

func TestFigmaConnector(t *testing.T) {
	api := fakeFigma(t)
	defer api.Close()
	APIBase = api.URL
	defer func() { APIBase = "https://api.figma.com" }()

	cfg, err := mcp.Parse([]byte(`{"mcpServers":{"figma":{"url":"https://figma.icedot.internal/mcp","headers":{"Authorization":"Bearer ${FIGMA_TOKEN}"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	// Anything not for the built-in host must go to the network transport.
	hc := &http.Client{Transport: Transport(failTransport{t}, "figma.icedot.internal", Handler(api.Client()))}
	ctx := context.Background()

	if _, err := mcp.NewClient(cfg.Servers[0].Fill(map[string]string{"FIGMA_TOKEN": "figu_bad"}), hc).ListTools(ctx); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("bad token: %v", err)
	}
	for _, tok := range []string{"figu_good", "figd_pat"} {
		cl := mcp.NewClient(cfg.Servers[0].Fill(map[string]string{"FIGMA_TOKEN": tok}), hc)
		tools, err := cl.ListTools(ctx)
		if err != nil || len(tools) != 3 || !tools[0].ReadOnly() {
			t.Fatalf("%s tools: %v %v", tok, tools, err)
		}
	}
	cl := mcp.NewClient(cfg.Servers[0].Fill(map[string]string{"FIGMA_TOKEN": "figu_good"}), hc)
	call := func(name, args string) (string, bool) {
		res, err := cl.CallTool(ctx, name, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return res.Text(), res.IsError
	}
	link := "https://www.figma.com/design/AbCdEfGhIjKl/App?node-id=1-2&t=x"
	if out, isErr := call("get_file", `{"file":"`+link+`"}`); isErr || !strings.Contains(out, "[FRAME] 首页（1:2） 375×812") || !strings.Contains(out, "链接指向的节点：1:2") {
		t.Fatalf("get_file: %s", out)
	}
	if out, isErr := call("get_nodes", `{"file":"`+link+`"}`); isErr || !strings.Contains(out, "填充 #FFFFFF") || !strings.Contains(out, "文字「欢迎回来」 PingFang SC 24px/600") || !strings.Contains(out, "#1A1A1A 50%") {
		t.Fatalf("get_nodes: %s", out)
	}
	if out, isErr := call("export_images", `{"file":"AbCdEfGhIjKl","node_ids":["1-2","9:9"]}`); isErr || !strings.Contains(out, "1:2：https://figma-alpha-api.s3/img.png") || !strings.Contains(out, "9:9：渲染失败") {
		t.Fatalf("export: %s", out)
	}
	if out, isErr := call("get_nodes", `{"file":"AbCdEfGhIjKl"}`); !isErr || !strings.Contains(out, "需要 node_ids") {
		t.Fatalf("missing ids: %s", out)
	}
	if out, isErr := call("get_file", `{"file":"https://www.figma.com/design/ZzZzZzZzZzZz/x"}`); !isErr || !strings.Contains(out, "找不到") {
		t.Fatalf("404: %s", out)
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Fatalf("unexpected network request to %s", r.URL)
	return nil, nil
}

func TestParseFile(t *testing.T) {
	cases := []struct{ in, key, node string }{
		{"AbCdEfGhIjKl", "AbCdEfGhIjKl", ""},
		{"https://www.figma.com/design/AbCdEfGhIjKl/My-App?node-id=12-345", "AbCdEfGhIjKl", "12:345"},
		{"https://www.figma.com/file/AbCdEfGhIjKl/x", "AbCdEfGhIjKl", ""},
		{"https://www.figma.com/design/AbCdEfGhIjKl/branch/BrAnChKeY123/x?node-id=1-2", "BrAnChKeY123", "1:2"},
	}
	for _, c := range cases {
		key, node, err := ParseFile(c.in)
		if err != nil || key != c.key || node != c.node {
			t.Errorf("%s → %s %s %v", c.in, key, node, err)
		}
	}
	if _, _, err := ParseFile("https://example.com/x"); err == nil {
		t.Error("non-figma link accepted")
	}
}
