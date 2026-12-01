package device

import (
	"encoding/json"
	"strings"
)

// PiArgs builds the command line for one non-interactive Pi coding agent turn.
// Pi persists conversation history in a session JSONL file (`--session`).
func PiArgs(req TurnRequest, sessionFile string, extra []string) []string {
	args := []string{"--mode", "json", "-p"}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if sessionFile != "" {
		args = append(args, "--session", sessionFile)
	}
	if req.System != "" {
		args = append(args, "--append-system-prompt", req.System)
	}
	args = append(args, extra...)
	args = append(args, req.Prompt)
	return args
}

// ParsePiModels parses the output of `pi --list-models` into ModelInfo entries.
// Typical output lines are tabular: `provider   model   context   max-out   thinking   images`.
func ParsePiModels(output string) []ModelInfo {
	var out []ModelInfo
	seen := map[string]bool{}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "-") || strings.HasPrefix(line, "─") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		prov, mod := fields[0], fields[1]
		if strings.EqualFold(prov, "provider") && strings.EqualFold(mod, "model") {
			continue
		}
		id := prov + "/" + mod
		if seen[id] {
			continue
		}
		seen[id] = true
		desc := prov
		if len(fields) >= 4 {
			desc = prov + " · 上下文 " + fields[2] + " · 输出 " + fields[3]
		}
		out = append(out, ModelInfo{ID: id, Label: mod, Description: desc})
	}
	return out
}

// PiParser translates `pi --mode json -p` JSONL events into unified device.Events.
type PiParser struct {
	streamedMsg bool
	calls       map[string]bool
	sessionFile string
	Done        bool
}

func NewPiParser(sessionFile string) *PiParser {
	return &PiParser{calls: map[string]bool{}, sessionFile: sessionFile}
}

type piLine struct {
	Type                  string          `json:"type"`
	ToolCallID            string          `json:"toolCallId"`
	ToolName              string          `json:"toolName"`
	Args                  json.RawMessage `json:"args"`
	Result                json.RawMessage `json:"result"`
	IsError               bool            `json:"isError"`
	Error                 string          `json:"error"`
	AssistantMessageEvent *struct {
		Type     string `json:"type"`
		Delta    string `json:"delta"`
		ToolCall *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"toolCall"`
	} `json:"assistantMessageEvent"`
	Message *struct {
		Role         string          `json:"role"`
		Content      json.RawMessage `json:"content"`
		ErrorMessage string          `json:"errorMessage"`
		StopReason   string          `json:"stopReason"`
	} `json:"message"`
}

func (p *PiParser) Line(line []byte) []Event {
	var l piLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	switch l.Type {
	case "agent_start":
		if p.sessionFile != "" {
			return []Event{{Type: EvSession, SessionID: p.sessionFile}}
		}
	case "message_start":
		p.streamedMsg = false
	case "message_update":
		ae := l.AssistantMessageEvent
		if ae == nil {
			return nil
		}
		switch ae.Type {
		case "text_delta":
			if ae.Delta != "" {
				p.streamedMsg = true
				return []Event{{Type: EvText, Text: ae.Delta}}
			}
		case "toolcall_start":
			if ae.ToolCall != nil && ae.ToolCall.ID != "" && ae.ToolCall.Name != "" {
				return []Event{{Type: EvToolBegin, ID: ae.ToolCall.ID, Name: ae.ToolCall.Name}}
			}
		}
	case "message_end":
		if l.Message == nil || l.Message.Role != "assistant" {
			return nil
		}
		var out []Event
		if !p.streamedMsg {
			if txt := extractPiContentText(l.Message.Content); txt != "" {
				out = append(out, Event{Type: EvText, Text: txt})
			}
		}
		if l.Message.StopReason == "error" && l.Message.ErrorMessage != "" {
			out = append(out, Event{Type: EvText, Text: "\n⚠️ " + l.Message.ErrorMessage})
		}
		out = append(out, Event{Type: EvMessageEnd})
		return out
	case "tool_execution_start":
		id := l.ToolCallID
		if id == "" {
			id = l.ToolName
		}
		if p.calls[id] {
			return nil
		}
		p.calls[id] = true
		in := l.Args
		if len(in) == 0 || !json.Valid(in) {
			in = json.RawMessage("{}")
		}
		return []Event{{Type: EvToolCall, ID: id, Name: normalizePiToolName(l.ToolName), Input: in}}
	case "tool_execution_end":
		id := l.ToolCallID
		if id == "" {
			id = l.ToolName
		}
		text := extractPiToolResult(l.Result)
		return []Event{{Type: EvToolResult, ID: id, Text: Truncate(text, MaxToolResult), IsError: l.IsError}}
	case "agent_end":
		p.Done = true
		return []Event{{Type: EvResult, SessionID: p.sessionFile, IsError: l.Error != "", Text: l.Error}}
	}
	return nil
}

func normalizePiToolName(name string) string {
	switch strings.ToLower(name) {
	case "bash":
		return "Bash"
	case "read":
		return "Read"
	case "write":
		return "Write"
	case "edit":
		return "Edit"
	case "grep":
		return "Grep"
	case "find", "glob":
		return "Glob"
	case "ls":
		return "LS"
	default:
		return name
	}
}

func extractPiContentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func extractPiToolResult(raw json.RawMessage) string {
	if s := extractPiContentText(raw); s != "" {
		return s
	}
	var obj struct {
		Content json.RawMessage `json:"content"`
		Text    string          `json:"text"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		if s := extractPiContentText(obj.Content); s != "" {
			return s
		}
		if obj.Text != "" {
			return obj.Text
		}
	}
	return strings.TrimSpace(string(raw))
}
