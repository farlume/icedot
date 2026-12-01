package device

import "testing"

func TestParsePiModels(t *testing.T) {
	raw := `
provider        model                       context  max-out  thinking  images
anthropic       claude-sonnet-4-5           200K     64K      yes       yes
openai          gpt-5.3-codex               272K     128K     yes       yes
anthropic       claude-sonnet-4-5           200K     64K      yes       yes
`
	models := ParsePiModels(raw)
	if len(models) != 2 {
		t.Fatalf("got %d models: %+v", len(models), models)
	}
	if models[0].ID != "anthropic/claude-sonnet-4-5" || models[1].ID != "openai/gpt-5.3-codex" {
		t.Fatalf("unexpected models: %+v", models)
	}
}

func TestPiParser(t *testing.T) {
	p := NewPiParser("/tmp/s.jsonl")
	lines := []string{
		`{"type":"agent_start"}`,
		`{"type":"message_start"}`,
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"Checking..."}}`,
		`{"type":"tool_execution_start","toolCallId":"tc1","toolName":"bash","args":{"command":"ls"}}`,
		`{"type":"tool_execution_end","toolCallId":"tc1","toolName":"bash","result":{"content":[{"type":"text","text":"README.md"}]},"isError":false}`,
		`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Checking..."}]}}`,
		`{"type":"agent_end"}`,
	}
	var got []Event
	for _, l := range lines {
		got = append(got, p.Line([]byte(l))...)
	}
	if !p.Done {
		t.Fatal("expected parser Done")
	}
	want := []string{EvSession, EvText, EvToolCall, EvToolResult, EvMessageEnd, EvResult}
	if len(got) != len(want) {
		t.Fatalf("got %d events (%+v), want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Fatalf("event[%d] = %s, want %s", i, got[i].Type, w)
		}
	}
	if got[2].Name != "Bash" || got[3].Text != "README.md" {
		t.Fatalf("tool events: %+v %+v", got[2], got[3])
	}
}
