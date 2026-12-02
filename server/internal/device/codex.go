package device

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CodexArgs builds the command line for one non-interactive Codex CLI turn.
// The prompt is fed on stdin ("-").
func CodexArgs(req TurnRequest, permissionMode string, extra []string) []string {
	var args []string
	if req.SessionID != "" {
		args = []string{"exec", "resume", "--json"}
	} else {
		args = []string{"exec", "--json"}
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	switch permissionMode {
	case "", "bypassPermissions", "danger":
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
	case "acceptEdits", "full-auto":
		args = append(args, "--full-auto")
	}
	args = append(args, extra...)
	if req.SessionID != "" {
		args = append(args, req.SessionID)
	}
	args = append(args, "-")
	return args
}

// CodexMCPArgs returns `-c` overrides that register the `ice` MCP server for Codex
// so Codex can call `send_file` natively (in addition to `ice file send` via shell).
func CodexMCPArgs(self, configPath, turnID string) []string {
	if self == "" || turnID == "" {
		return nil
	}
	cmdVal, _ := json.Marshal(self)
	argsList := []string{"mcp"}
	if configPath != "" {
		argsList = append(argsList, "--config", configPath)
	}
	argsList = append(argsList, "--turn", turnID)
	argsVal, _ := json.Marshal(argsList)
	return []string{
		"-c", "mcp_servers.ice.command=" + string(cmdVal),
		"-c", "mcp_servers.ice.args=" + string(argsVal),
	}
}

// CodexRemoteMCPArgs returns `-c` overrides that register remote HTTP MCP
// connectors enabled for this assistant.
func CodexRemoteMCPArgs(servers []MCPServerConfig) []string {
	var args []string
	for _, s := range servers {
		name := strings.TrimSpace(s.Name)
		if name == "" || name == "ice" || strings.TrimSpace(s.URL) == "" {
			continue
		}
		urlVal, _ := json.Marshal(s.URL)
		args = append(args, "-c", "mcp_servers."+name+".url="+string(urlVal))
		if len(s.Headers) > 0 {
			hdrVal, _ := json.Marshal(s.Headers)
			args = append(args, "-c", "mcp_servers."+name+".http_headers="+string(hdrVal))
		}
	}
	return args
}

// CodexParser translates `codex exec --json` JSONL events into unified device.Events.
type CodexParser struct {
	threadID  string
	sentText  map[string]string
	toolCalls map[string]bool
	Done      bool
}

func NewCodexParser() *CodexParser {
	return &CodexParser{
		sentText:  map[string]string{},
		toolCalls: map[string]bool{},
	}
}

type codexLine struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Message  string `json:"message"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`
	Item *struct {
		ID               string          `json:"id"`
		Type             string          `json:"type"`
		Text             string          `json:"text"`
		Command          string          `json:"command"`
		AggregatedOutput string          `json:"aggregated_output"`
		ExitCode         *int            `json:"exit_code"`
		Status           string          `json:"status"`
		Server           string          `json:"server"`
		Tool             string          `json:"tool"`
		Arguments        json.RawMessage `json:"arguments"`
		Result           json.RawMessage `json:"result"`
		Error            *struct {
			Message string `json:"message"`
		} `json:"error"`
		Changes []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"changes"`
	} `json:"item"`
}

func (p *CodexParser) Line(line []byte) []Event {
	var l codexLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	switch l.Type {
	case "thread.started":
		if l.ThreadID != "" {
			p.threadID = l.ThreadID
			return []Event{{Type: EvSession, SessionID: l.ThreadID}}
		}
	case "item.started", "item.updated", "item.completed":
		return p.handleItem(l.Type, l.Item)
	case "turn.completed":
		p.Done = true
		return []Event{{Type: EvResult, SessionID: p.threadID}}
	case "turn.failed":
		p.Done = true
		msg := l.Message
		if msg == "" && l.Error != nil {
			msg = l.Error.Message
		}
		return []Event{{Type: EvResult, SessionID: p.threadID, IsError: true, Text: msg}}
	case "error":
		if l.Message != "" {
			return []Event{{Type: EvText, Text: "\n⚠️ " + l.Message + "\n"}}
		}
	}
	return nil
}

func (p *CodexParser) handleItem(evType string, item *struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	Text             string          `json:"text"`
	Command          string          `json:"command"`
	AggregatedOutput string          `json:"aggregated_output"`
	ExitCode         *int            `json:"exit_code"`
	Status           string          `json:"status"`
	Server           string          `json:"server"`
	Tool             string          `json:"tool"`
	Arguments        json.RawMessage `json:"arguments"`
	Result           json.RawMessage `json:"result"`
	Error            *struct {
		Message string `json:"message"`
	} `json:"error"`
	Changes []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
}) []Event {
	if item == nil {
		return nil
	}
	id := item.ID
	if id == "" {
		id = item.Type
	}
	switch item.Type {
	case "agent_message":
		var out []Event
		prev := p.sentText[id]
		if len(item.Text) > len(prev) && strings.HasPrefix(item.Text, prev) {
			delta := item.Text[len(prev):]
			p.sentText[id] = item.Text
			if delta != "" {
				out = append(out, Event{Type: EvText, Text: delta})
			}
		} else if item.Text != "" && item.Text != prev {
			p.sentText[id] = item.Text
			out = append(out, Event{Type: EvText, Text: item.Text})
		}
		if evType == "item.completed" {
			out = append(out, Event{Type: EvMessageEnd})
		}
		return out

	case "command_execution":
		var out []Event
		if !p.toolCalls[id] {
			p.toolCalls[id] = true
			in, _ := json.Marshal(map[string]string{"command": item.Command})
			out = append(out, Event{Type: EvToolCall, ID: id, Name: "Bash", Input: in})
		}
		if evType == "item.completed" {
			isErr := item.Status == "failed" || (item.ExitCode != nil && *item.ExitCode != 0)
			text := item.AggregatedOutput
			if text == "" && item.ExitCode != nil {
				text = fmt.Sprintf("exit code %d", *item.ExitCode)
			}
			out = append(out, Event{Type: EvToolResult, ID: id, Text: Truncate(text, MaxToolResult), IsError: isErr})
		}
		return out

	case "file_change":
		if evType != "item.completed" {
			return nil
		}
		var paths []string
		for _, c := range item.Changes {
			paths = append(paths, fmt.Sprintf("%s %s", c.Kind, c.Path))
		}
		in, _ := json.Marshal(map[string]any{"changes": item.Changes})
		return []Event{
			{Type: EvToolCall, ID: id, Name: "Edit", Input: in},
			{Type: EvToolResult, ID: id, Text: strings.Join(paths, "\n"), IsError: item.Status == "failed"},
		}

	case "mcp_tool_call":
		var out []Event
		name := item.Tool
		if item.Server != "" {
			name = "mcp__" + item.Server + "__" + item.Tool
		}
		if !p.toolCalls[id] {
			p.toolCalls[id] = true
			in := item.Arguments
			if len(in) == 0 || !json.Valid(in) {
				in = json.RawMessage("{}")
			}
			out = append(out, Event{Type: EvToolCall, ID: id, Name: name, Input: in})
		}
		if evType == "item.completed" {
			isErr := item.Error != nil || item.Status == "failed"
			text := string(item.Result)
			if item.Error != nil {
				text = item.Error.Message
			}
			out = append(out, Event{Type: EvToolResult, ID: id, Text: Truncate(text, MaxToolResult), IsError: isErr})
		}
		return out
	}
	return nil
}
