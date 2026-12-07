package device

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// AgyArgs builds the command line for one non-interactive Antigravity CLI
// (`agy`) turn. `agy --print` does not read the prompt from stdin, so it is
// passed inline in the `--print=` form; `--conversation` resumes a saved
// conversation.
func AgyArgs(req TurnRequest, permissionMode string, addDirs, extra []string) []string {
	args := []string{"--print=" + req.Prompt, "--output-format", "stream-json"}
	if req.Model != "" && req.Model != "default" {
		args = append(args, "--model", req.Model)
	}
	switch permissionMode {
	case "", "bypassPermissions", "danger":
		args = append(args, "--dangerously-skip-permissions")
	case "acceptEdits", "full-auto":
		// agy has no per-mode flag beyond `--mode`, so pin the tool permission
		// preset for this session only (never written to the user's settings).
		args = append(args, "--settings", `{"toolPermission":"accept-edits"}`)
	case "plan":
		args = append(args, "--mode", "plan")
	}
	if req.SessionID != "" {
		args = append(args, "--conversation", req.SessionID)
	}
	for _, d := range addDirs {
		args = append(args, "--add-dir", d)
	}
	return append(args, extra...)
}

// ParseAgyModels parses the output of `agy models` into ModelInfo entries.
// Each model is printed as `<id>\t<label>`, preceded by a status line such as
// `Fetching available models...`.
func ParseAgyModels(output string) []ModelInfo {
	var out []ModelInfo
	seen := map[string]bool{}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "fetch") || strings.HasPrefix(low, "error") ||
			strings.HasPrefix(low, "warning") || strings.HasSuffix(line, "...") {
			continue
		}
		id, label := "", ""
		if i := strings.Index(line, "\t"); i >= 0 {
			id, label = strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
		} else {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			id, label = fields[0], strings.Join(fields[1:], " ")
		}
		if id == "" || seen[id] || strings.ContainsAny(id, " \t") {
			continue
		}
		seen[id] = true
		if label == "" {
			label = id
		}
		out = append(out, ModelInfo{ID: id, Label: label})
	}
	return out
}

// AgyParser translates `agy --print --output-format stream-json` NDJSON events
// into unified device.Events. agy reports progress as step updates
// (`init` / `step_update` / `result`) and includes token usage on completion.
type AgyParser struct {
	streamed bool // the current agent_response step already streamed text
	texted   bool // the turn produced any text at all
	tools    map[int]bool
	Done     bool
}

func NewAgyParser() *AgyParser {
	return &AgyParser{tools: map[int]bool{}}
}

type agyLine struct {
	Event          string `json:"event"`
	ConversationID string `json:"conversation_id"`
	StepUpdate     *struct {
		ConversationID string `json:"conversation_id"`
		StepIndex      int    `json:"step_index"`
		State          string `json:"state"`
		StepType       string `json:"step_type"`
		TextDelta      string `json:"text_delta"`
		ToolName       string `json:"tool_name"`
		ToolInfo       *struct {
			Name       string          `json:"name"`
			Parameters json.RawMessage `json:"parameters"`
			Output     json.RawMessage `json:"output"`
			Error      string          `json:"error"`
		} `json:"tool_info"`
		Error string `json:"error"`
	} `json:"step_update"`
	Result *struct {
		ConversationID string `json:"conversation_id"`
		Status         string `json:"status"`
		Response       string `json:"response"`
		Error          string `json:"error"`
	} `json:"result"`
}

func (p *AgyParser) Line(line []byte) []Event {
	var l agyLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	switch l.Event {
	case "init":
		if l.ConversationID != "" {
			return []Event{{Type: EvSession, SessionID: l.ConversationID}}
		}
	case "step_update":
		su := l.StepUpdate
		if su == nil {
			return nil
		}
		switch su.StepType {
		case "agent_response":
			var out []Event
			if su.TextDelta != "" && (su.State != "DONE" || !p.streamed) {
				p.streamed = true
				p.texted = true
				out = append(out, Event{Type: EvText, Text: su.TextDelta})
			}
			if su.State == "DONE" {
				p.streamed = false
				out = append(out, Event{Type: EvMessageEnd})
			}
			return out
		case "tool":
			id := fmt.Sprintf("agy-%d", su.StepIndex)
			name := su.ToolName
			if su.ToolInfo != nil && su.ToolInfo.Name != "" {
				name = su.ToolInfo.Name
			}
			if name == "" {
				name = "tool"
			}
			if su.State == "ACTIVE" {
				if p.tools[su.StepIndex] {
					return nil
				}
				p.tools[su.StepIndex] = true
				in := json.RawMessage("{}")
				if su.ToolInfo != nil && len(su.ToolInfo.Parameters) > 0 && json.Valid(su.ToolInfo.Parameters) {
					in = su.ToolInfo.Parameters
				}
				return []Event{{Type: EvToolCall, ID: id, Name: name, Input: in}}
			}
			delete(p.tools, su.StepIndex)
			text, failed := "", su.State != "DONE"
			if su.ToolInfo != nil {
				if t := agyToolOutput(su.ToolInfo.Output); t != "" {
					text = t
				}
				if su.ToolInfo.Error != "" {
					text = firstNonBlank(text+"\n"+su.ToolInfo.Error, su.ToolInfo.Error)
					failed = true
				}
			}
			if text == "" {
				text = su.Error
			}
			return []Event{{Type: EvToolResult, ID: id, Text: text, IsError: failed}}
		}
	case "result":
		p.Done = true
		res := l.Result
		sessionID := l.ConversationID
		if sessionID == "" && res != nil {
			sessionID = res.ConversationID
		}
		var out []Event
		result := Event{Type: EvResult, SessionID: sessionID}
		if res != nil && res.Status != "" && !strings.EqualFold(res.Status, "SUCCESS") {
			result.IsError = true
			result.Text = firstNonBlank(res.Error, res.Status)
		} else if res != nil && !p.texted && strings.TrimSpace(res.Response) != "" {
			out = append(out,
				Event{Type: EvText, Text: res.Response},
				Event{Type: EvMessageEnd},
			)
		}
		return append(out, result)
	}
	return nil
}

// agyToolOutput renders a tool_info.output payload, which is a summary string
// for most agy tools but may be a structured object for others.
func agyToolOutput(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err == nil {
		return buf.String()
	}
	return strings.TrimSpace(string(raw))
}

func firstNonBlank(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
