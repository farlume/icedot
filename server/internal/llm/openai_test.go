package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIStreamToolCallsAndReasoning(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" || r.URL.Path != "/chat/completions" {
			t.Errorf("bad request %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		io.WriteString(w, strings.Join([]string{
			`data: {"choices":[{"delta":{"role":"assistant","content":null,"reasoning_content":"想"}}]}`,
			`data: {"choices":[{"delta":{"content":"好"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"remember","arguments":""}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"content\":"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":1,"id":"c2","function":{"name":"get_current_time"}}]}}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":30,"prompt_cache_hit_tokens":100}}`,
			`data: [DONE]`, ``,
		}, "\n\n"))
	}))
	defer srv.Close()

	var deltas []string
	resp, err := NewOpenAI(srv.URL, "k", "m").Chat(context.Background(), Request{
		Messages: []Message{
			{Role: System, Content: "s"},
			{Role: User, Content: "看", Images: []string{"data:image/png;base64,AA=="}},
			{Role: Assistant, ToolCalls: []ToolCall{{ID: "c0", Name: "x", Arguments: "{}"}}, Reasoning: "r"},
			{Role: Tool, ToolCallID: "c0", Content: "ok"},
		},
		Tools: []ToolSpec{{Name: "remember", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "好" || resp.Reasoning != "想" || strings.Join(deltas, "") != "好" {
		t.Fatalf("text/reasoning: %+v", resp)
	}
	if resp.Usage != (Usage{Prompt: 120, Completion: 30, Cached: 100}) || resp.Usage.Billable() != 50 {
		t.Fatalf("usage: %+v", resp.Usage)
	}
	if so, _ := got["stream_options"].(map[string]any); so["include_usage"] != true {
		t.Fatal("stream_options.include_usage not requested")
	}
	if len(resp.ToolCalls) != 2 || resp.ToolCalls[0].Arguments != `{"content":"x"}` || resp.ToolCalls[1].Arguments != "{}" {
		t.Fatalf("tool calls: %+v", resp.ToolCalls)
	}

	msgs := got["messages"].([]any)
	user := msgs[1].(map[string]any)["content"].([]any)
	if len(user) != 2 || user[1].(map[string]any)["type"] != "image_url" {
		t.Fatalf("image content not sent as parts: %v", user)
	}
	asst := msgs[2].(map[string]any)
	if asst["reasoning_content"] != "r" || asst["tool_calls"] == nil {
		t.Fatalf("assistant message: %v", asst)
	}
	if msgs[3].(map[string]any)["tool_call_id"] != "c0" {
		t.Fatal("tool_call_id missing")
	}
}

func TestOpenAIHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()
	_, err := NewOpenAI(srv.URL, "k", "m").Chat(context.Background(), Request{}, nil)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 401 {
		t.Fatalf("expected HTTPError 401, got %v", err)
	}
}
