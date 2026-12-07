package device

import "testing"

func TestParseAgyModels(t *testing.T) {
	raw := `Fetching available models...
gemini-4-neon-high	Gemini 4 Neon (High)
gemini-4-neon-xhigh	Gemini 4 Neon (XHigh)
gemini-4-neon-medium	Gemini 4 Neon (Medium)
gemini-4-neon-high	Gemini 4 Neon (High)
`
	models := ParseAgyModels(raw)
	if len(models) != 3 {
		t.Fatalf("got %d models: %+v", len(models), models)
	}
	if models[0].ID != "gemini-4-neon-high" || models[0].Label != "Gemini 4 Neon (High)" {
		t.Fatalf("unexpected first model: %+v", models[0])
	}
	if models[2].ID != "gemini-4-neon-medium" {
		t.Fatalf("unexpected last model: %+v", models[2])
	}
}

func TestParseAgyModelsToleratesErrors(t *testing.T) {
	if models := ParseAgyModels("Error: not logged in\n"); len(models) != 0 {
		t.Fatalf("expected no models, got %+v", models)
	}
}

func TestAgyArgs(t *testing.T) {
	req := TurnRequest{Prompt: "hi", Model: "gemini-4-neon-high", SessionID: "conv-1"}
	args := AgyArgs(req, "bypassPermissions", []string{"/tmp/inbox"}, []string{"--effort", "high"})
	joined := ""
	for _, a := range args {
		joined += a + " "
	}
	for _, want := range []string{
		"--print=hi", "--model", "gemini-4-neon-high",
		"--dangerously-skip-permissions", "--conversation", "conv-1", "--add-dir", "/tmp/inbox", "--effort", "high",
	} {
		found := false
		for _, a := range args {
			if a == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %q in args: %s", want, joined)
		}
	}

	if !hasArg(args, "--output-format") || !hasArg(args, "stream-json") {
		t.Fatalf("missing stream-json output format: %v", args)
	}

	planArgs := AgyArgs(TurnRequest{Prompt: "hi"}, "plan", nil, nil)
	if got := planArgs[len(planArgs)-2]; got != "--mode" {
		t.Fatalf("plan mode args = %v", planArgs)
	}
	if hasArg(AgyArgs(TurnRequest{Prompt: "hi"}, "acceptEdits", nil, nil), "--dangerously-skip-permissions") {
		t.Fatal("acceptEdits must not skip permissions")
	}
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestAgyParser(t *testing.T) {
	p := NewAgyParser()
	lines := []string{
		`{"event":"init","conversation_id":"conv-1","init":{"cwd":"/tmp","tools":["view_file"],"permission_mode":"always-proceed"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":0,"state":"DONE","step_type":"user_input"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Let me "}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"check."}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"DONE","step_type":"agent_response","text_delta":"\n","duration_seconds":2.1,"usage":{"input_tokens":10,"output_tokens":5}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"/tmp/hello.txt"}}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":2,"state":"DONE","step_type":"tool","tool_name":"read_file","duration_seconds":0.4,"tool_info":{"name":"read_file","parameters":{"Path":"/tmp/hello.txt"},"output":"1 lines, 13 bytes"}}}`,
		`{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","response":"Let me check.\n","num_turns":1,"usage":{"input_tokens":10,"output_tokens":5}}}`,
	}
	var got []Event
	for _, l := range lines {
		got = append(got, p.Line([]byte(l))...)
	}
	if !p.Done {
		t.Fatal("expected parser Done")
	}
	want := []string{EvSession, EvText, EvText, EvMessageEnd, EvToolCall, EvToolResult, EvResult}
	if len(got) != len(want) {
		t.Fatalf("got %d events (%+v), want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Fatalf("event[%d] = %s, want %s", i, got[i].Type, w)
		}
	}
	if got[0].SessionID != "conv-1" {
		t.Fatalf("session = %q", got[0].SessionID)
	}
	if got[4].Name != "read_file" || string(got[4].Input) != `{"Path":"/tmp/hello.txt"}` {
		t.Fatalf("tool call = %+v", got[4])
	}
	if got[5].Text != "1 lines, 13 bytes" || got[5].IsError {
		t.Fatalf("tool result = %+v", got[5])
	}
	if got[6].IsError || got[6].SessionID != "conv-1" {
		t.Fatalf("result = %+v", got[6])
	}
}

func TestAgyParserFallsBackToResultText(t *testing.T) {
	p := NewAgyParser()
	var got []Event
	for _, l := range []string{
		`{"event":"init","conversation_id":"conv-2"}`,
		`{"event":"result","result":{"conversation_id":"conv-2","status":"SUCCESS","response":"hello"}}`,
	} {
		got = append(got, p.Line([]byte(l))...)
	}
	want := []string{EvSession, EvText, EvMessageEnd, EvResult}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Fatalf("event[%d] = %s, want %s", i, got[i].Type, w)
		}
	}
}

func TestAgyParserReportsFailure(t *testing.T) {
	p := NewAgyParser()
	var got []Event
	for _, l := range []string{
		`{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","output":"boom","error":"exit status 1"}}}`,
		`{"event":"result","result":{"status":"ERROR","error":"quota exhausted"}}`,
	} {
		got = append(got, p.Line([]byte(l))...)
	}
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Type != EvToolResult || !got[0].IsError {
		t.Fatalf("tool result = %+v", got[0])
	}
	if !got[1].IsError || got[1].Text != "quota exhausted" {
		t.Fatalf("result = %+v", got[1])
	}
}
