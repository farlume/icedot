package device

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// testdata/turn.jsonl is what Claude Code 2.1 really printed for a turn with
// one Bash call (trimmed to the fields that matter).
func parseFixture(t *testing.T) []Event {
	t.Helper()
	f, err := os.Open("testdata/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p := NewParser()
	var evs []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		evs = append(evs, p.Line(sc.Bytes())...)
	}
	if !p.Done {
		t.Fatal("the result line was not recognised")
	}
	return evs
}

func TestParserFollowsARealTurn(t *testing.T) {
	var kinds []string
	var text strings.Builder
	var call, result, final Event
	for _, e := range parseFixture(t) {
		if e.Type == EvText {
			text.WriteString(e.Text)
			if len(kinds) > 0 && kinds[len(kinds)-1] == EvText {
				continue
			}
		}
		kinds = append(kinds, e.Type)
		switch e.Type {
		case EvToolCall:
			call = e
		case EvToolResult:
			result = e
		case EvResult:
			final = e
		}
	}
	want := "session tool_begin tool_call message_end tool_result text message_end result"
	if got := strings.Join(kinds, " "); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
	if call.Name != "Bash" || !strings.Contains(string(call.Input), `"cat note.txt"`) || call.ID == "" {
		t.Fatalf("tool call: %+v", call)
	}
	if result.ID != call.ID || result.Text != "hello" || result.IsError {
		t.Fatalf("tool result: %+v", result)
	}
	if !strings.Contains(text.String(), "hello") || text.String() != final.Text {
		t.Fatalf("streamed text %q, result text %q", text.String(), final.Text)
	}
	if final.IsError || final.SessionID == "" {
		t.Fatalf("result: %+v", final)
	}
}

// Without --include-partial-messages the text only comes in whole messages;
// it must still be reported, once.
func TestParserWithoutPartialMessages(t *testing.T) {
	p := NewParser()
	var got []Event
	for _, l := range []string{
		`{"type":"assistant","parent_tool_use_id":null,"message":{"id":"m1","content":[{"type":"text","text":"先看看。"}]}}`,
		`{"type":"assistant","parent_tool_use_id":null,"message":{"id":"m1","content":[{"type":"tool_use","id":"c1","name":"Read","input":{"file_path":"/a"}}]}}`,
		`{"type":"assistant","parent_tool_use_id":null,"message":{"id":"m1","content":[{"type":"tool_use","id":"c1","name":"Read","input":{"file_path":"/a"}}]}}`,
		`{"type":"user","parent_tool_use_id":null,"message":{"content":[{"type":"tool_result","tool_use_id":"c1","content":[{"type":"text","text":"内容"},{"type":"image","source":{}}],"is_error":true}]}}`,
		`{"type":"assistant","parent_tool_use_id":"c9","message":{"id":"m2","content":[{"type":"text","text":"子代理说的话"}]}}`,
		`{"type":"user","parent_tool_use_id":null,"message":{"content":"plain prompt"}}`,
		`not json`,
		`{"type":"result","subtype":"error_max_turns","is_error":true,"session_id":"s1"}`,
	} {
		got = append(got, p.Line([]byte(l))...)
	}
	if len(got) != 4 {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	if got[0].Type != EvText || got[0].Text != "先看看。" {
		t.Fatalf("text: %+v", got[0])
	}
	if got[1].Type != EvToolCall || got[1].Name != "Read" {
		t.Fatalf("call: %+v", got[1])
	}
	if got[2].Type != EvToolResult || got[2].Text != "内容\n［图片］" || !got[2].IsError {
		t.Fatalf("result: %+v", got[2])
	}
	if got[3].Type != EvResult || !got[3].IsError || got[3].Text != "error_max_turns" {
		t.Fatalf("final: %+v", got[3])
	}
}

func TestClaudeArgs(t *testing.T) {
	args := ClaudeArgs(TurnRequest{SessionID: "s1", System: "sys"}, "acceptEdits", `{"mcpServers":{}}`, []string{"/tmp/in"}, []string{"--model", "haiku"})
	got := strings.Join(args, " ")
	want := `-p --output-format stream-json --verbose --include-partial-messages --permission-mode acceptEdits --resume s1 --append-system-prompt sys --mcp-config {"mcpServers":{}} --allowedTools mcp__ice__send_file --add-dir /tmp/in --model haiku`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	if got := strings.Join(ClaudeArgs(TurnRequest{}, "", "", nil, nil), " "); strings.Contains(got, "--resume") || strings.Contains(got, "--mcp-config") {
		t.Fatalf("unexpected flags: %s", got)
	}
}

func TestTruncateKeepsRunesWhole(t *testing.T) {
	s := strings.Repeat("好", 10) // 30 bytes
	got := Truncate(s, 10)
	if !strings.HasPrefix(got, "好好好\n") {
		t.Fatalf("got %q", got)
	}
	if Truncate("short", 10) != "short" {
		t.Fatal("short text must stay as it is")
	}
}

func TestHubRoutesTurns(t *testing.T) {
	h := NewHub()
	if _, err := h.Start("d1", TurnRequest{TurnID: "t1"}); err != ErrOffline {
		t.Fatalf("offline device: %v", err)
	}
	out, unregister := h.Connect("d1")
	defer unregister()
	turn, err := h.Start("d1", TurnRequest{TurnID: "t1", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if o := <-out; o.Name != OutTurn || o.Data.(TurnRequest).Prompt != "hi" {
		t.Fatalf("device got %+v", o)
	}
	if err := h.Deliver("d2", "t1", []Event{{Type: EvText}}); err != ErrNoTurn {
		t.Fatalf("another device must not report for the turn: %v", err)
	}
	if err := h.Deliver("d1", "t1", []Event{{Type: EvText, Text: "a"}}); err != nil {
		t.Fatal(err)
	}
	if e := <-turn.Events; e.Text != "a" {
		t.Fatalf("event %+v", e)
	}
	turn.Close()
	if o := <-out; o.Name != OutStop {
		t.Fatalf("closing an unfinished turn must stop it on the device, got %+v", o)
	}
	if err := h.Deliver("d1", "t1", []Event{{Type: EvText}}); err != ErrNoTurn {
		t.Fatalf("closed turn: %v", err)
	}

	// A finished turn is not stopped; a newer stream replaces the old one.
	turn2, _ := h.Start("d1", TurnRequest{TurnID: "t2"})
	<-out
	turn2.Finished()
	turn2.Close()
	out2, unregister2 := h.Connect("d1")
	defer unregister2()
	if o, ok := <-out; ok {
		t.Fatalf("old stream should be closed, got %+v", o)
	}
	if !h.Online("d1") || out2 == nil {
		t.Fatal("device should be online on the new stream")
	}
}
