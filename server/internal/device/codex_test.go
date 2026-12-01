package device

import (
	"testing"
)

func TestCodexParser(t *testing.T) {
	p := NewCodexParser()
	lines := []string{
		`{"type":"thread.started","thread_id":"thr_123"}`,
		`{"type":"item.started","item":{"id":"cmd_1","type":"command_execution","command":"go test ./..."}}`,
		`{"type":"item.completed","item":{"id":"cmd_1","type":"command_execution","command":"go test ./...","aggregated_output":"PASS\n","exit_code":0,"status":"completed"}}`,
		`{"type":"item.updated","item":{"id":"msg_1","type":"agent_message","text":"All "}}`,
		`{"type":"item.completed","item":{"id":"msg_1","type":"agent_message","text":"All tests passed."}}`,
		`{"type":"turn.completed"}`,
	}
	var got []Event
	for _, l := range lines {
		got = append(got, p.Line([]byte(l))...)
	}
	if !p.Done {
		t.Fatal("expected parser Done")
	}
	wantTypes := []string{EvSession, EvToolCall, EvToolResult, EvText, EvText, EvMessageEnd, EvResult}
	if len(got) != len(wantTypes) {
		t.Fatalf("got %d events (%+v), want %d", len(got), got, len(wantTypes))
	}
	for i, wt := range wantTypes {
		if got[i].Type != wt {
			t.Fatalf("event[%d] = %s, want %s", i, got[i].Type, wt)
		}
	}
	if got[0].SessionID != "thr_123" {
		t.Fatalf("session = %q, want thr_123", got[0].SessionID)
	}
	if got[3].Text != "All " || got[4].Text != "tests passed." {
		t.Fatalf("deltas = %q + %q", got[3].Text, got[4].Text)
	}
}
