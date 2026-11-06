package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/secret"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

// miniMCP answers initialize, tools/list and tools/call; it needs header
// X-Key: good. "lookup" is read-only, "send" is not.
func miniMCP(t *testing.T, calls *[]string, mu *sync.Mutex) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &req)
		if req.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{"name": "lookup", "description": "查东西", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}},
					"annotations": map[string]any{"readOnlyHint": true}},
				map[string]any{"name": "send", "title": "发送消息", "description": "发消息", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			mu.Lock()
			*calls = append(*calls, req.Params.Name+" "+string(req.Params.Arguments))
			mu.Unlock()
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "done:" + req.Params.Name}}}
		}
		out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}))
}

// script replies with a fixed sequence of tool calls, then text, and keeps
// the tool names offered at each step.
type script struct {
	mu    sync.Mutex
	steps []llm.ToolCall
	seen  [][]string
	last  string // the last tool message content
}

func (s *script) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for _, t := range req.Tools {
		names = append(names, t.Name)
	}
	s.seen = append(s.seen, names)
	if m := req.Messages[len(req.Messages)-1]; m.Role == llm.Tool {
		s.last = m.Content
	}
	if len(s.steps) == 0 {
		return llm.Response{Text: "好了"}, nil
	}
	tc := s.steps[0]
	s.steps = s.steps[1:]
	return llm.Response{ToolCalls: []llm.ToolCall{tc}, FinishReason: "tool_calls"}, nil
}

func TestConnectorFlow(t *testing.T) {
	var calls []string
	var mu sync.Mutex
	srv := miniMCP(t, &calls, &mu)
	defer srv.Close()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "chat"), 0o755)
	os.WriteFile(filepath.Join(dir, "chat/SKILL.md"), []byte("---\nname: chat\ndescription: 收发消息\nmetadata:\n  title: 聊天\n---\n用工具发消息"), 0o644)
	os.WriteFile(filepath.Join(dir, "chat/.mcp.json"), []byte(`{"mcpServers":{"im":{"url":"`+srv.URL+`","headers":{"X-Key":"${IM_KEY}"}}},
		"credentials":{"IM_KEY":{"title":"消息 Key"}}}`), 0o644)
	reg, errs := skills.Load(dir)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	box, _ := secret.New(make([]byte, 32))
	sc := &script{steps: []llm.ToolCall{
		{ID: "c1", Name: "load_skill", Arguments: `{"name":"chat"}`},
		{ID: "c2", Name: "im__lookup", Arguments: `{"q":"x"}`},
		{ID: "c3", Name: "im__send", Arguments: `{"to":"a"}`},
		{ID: "c4", Name: "im__send", Arguments: `{"to":"b"}`},
	}}
	r, st, bot := newRunner(t, sc, Options{Skills: skills.NewLibrary(reg, ""), MaxSteps: 10})
	r.opts.Connectors = NewConnectors(st, box, srv.Client())
	c := r.opts.Connectors
	ctx := context.Background()
	sk := reg.Get("chat")

	// Not connected: marked in the prompt, and load_skill says how to connect.
	msgs, _ := r.buildContext(ctx, bot)
	if !strings.Contains(msgs[0].Content, "chat（聊天）［用户尚未连接］") {
		t.Fatalf("prompt:\n%s", msgs[0].Content)
	}
	env := toolEnv{userID: bot.UserID, bot: bot}
	if s := r.connectorSection(ctx, env, sk); !strings.Contains(s, "点「连接」填写 消息 Key") {
		t.Fatalf("section: %s", s)
	}
	// Bad credentials are refused when saving; good ones are stored sealed.
	if err := c.Save(ctx, bot.UserID, sk, map[string]string{"IM_KEY": "bad"}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("bad key: %v", err)
	}
	if err := c.Save(ctx, bot.UserID, sk, map[string]string{"IM_KEY": "good"}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := st.Credentials(ctx, bot.UserID, "chat"); strings.Contains(string(raw), "good") {
		t.Fatal("credentials stored in the clear")
	}

	events, _, err := r.Send(ctx, bot.UserID, bot, "发个消息", nil)
	if err != nil {
		t.Fatal(err)
	}
	approvals := 0
	for e := range events {
		if e.Name != "tool_result" {
			continue
		}
		m := e.Data.(map[string]any)["message"].(store.Message)
		if m.Approval != nil && m.Approval.Status == store.ApprovalPending {
			approvals++
			if m.Approval.Tool == nil || m.Approval.Tool.Title != "发送消息" || !strings.Contains(m.Approval.Tool.Arguments, `"to"`) {
				t.Fatalf("approval info: %+v", m.Approval.Tool)
			}
			go r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, approvals == 1) // allow the first, reject the second
		}
	}
	if approvals != 2 {
		t.Fatalf("approvals: %d", approvals)
	}
	// Connector tools appear only after load_skill.
	has := func(step int, name string) bool {
		for _, n := range sc.seen[step] {
			if n == name {
				return true
			}
		}
		return false
	}
	if has(0, "im__lookup") || !has(1, "im__lookup") || !has(1, "im__send") {
		t.Fatalf("tools per step: %v", sc.seen)
	}
	mu.Lock()
	got := strings.Join(calls, "; ")
	mu.Unlock()
	if got != `lookup {"q":"x"}; send {"to":"a"}` {
		t.Fatalf("server calls: %s", got)
	}
	if !strings.Contains(sc.last, "用户拒绝") {
		t.Fatalf("last tool result: %s", sc.last)
	}
	// The stored tool messages carry the final state.
	hist, _, _ := st.Messages(ctx, bot.ID, "", 50)
	var states []string
	for _, m := range hist {
		if m.Approval != nil {
			states = append(states, m.Approval.Status+":"+strings.SplitN(m.Text, "\n", 2)[0])
		}
	}
	if fmt.Sprint(states) != "[approved:用户已确认并执行。结果： rejected:用户拒绝了这个操作，没有执行。除非用户再次要求，不要重试。]" {
		t.Fatalf("stored: %v", states)
	}
	// A late answer to a finished turn is refused cleanly.
	if _, err := r.ResolveApproval(ctx, bot.UserID, "nope", true); err == nil {
		t.Fatal("unknown approval accepted")
	}

}
