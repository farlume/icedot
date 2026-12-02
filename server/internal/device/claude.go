package device

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// MaxToolResult caps the text of one tool result sent to the server.
const MaxToolResult = 12000

// ClaudeArgs builds the command line for one headless Claude Code turn. The
// prompt goes in on stdin.
func ClaudeArgs(req TurnRequest, permissionMode, mcpConfig string, addDirs, extra []string) []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages"}
	if req.Model != "" && req.Model != "default" {
		args = append(args, "--model", req.Model)
	}
	if permissionMode != "" {
		args = append(args, "--permission-mode", permissionMode)
	}
	if req.SessionID != "" {
		args = append(args, "--resume", req.SessionID)
	}
	if req.System != "" {
		args = append(args, "--append-system-prompt", req.System)
	}
	if mcpConfig != "" {
		allowed := []string{SendFileTool}
		for _, s := range req.MCPServers {
			if name := strings.TrimSpace(s.Name); name != "" && name != "ice" {
				// Claude Code matches MCP server-wide permission with `mcp__<server>`
				// (and some versions accept `mcp__<server>__*`).
				allowed = append(allowed, "mcp__"+name, "mcp__"+name+"__*")
			}
		}
		args = append(args, "--mcp-config", mcpConfig, "--allowedTools", strings.Join(allowed, ","))
	}
	for _, d := range addDirs {
		args = append(args, "--add-dir", d)
	}
	return append(args, extra...)
}

// Parser turns the lines Claude Code prints with --output-format stream-json
// into Events.
type Parser struct {
	cur      string          // id of the assistant message being streamed
	streamed map[string]bool // messages whose text arrived as deltas
	hasText  map[string]bool // messages that already produced text
	calls    map[string]bool // tool calls already reported
	Done     bool
}

func NewParser() *Parser {
	return &Parser{streamed: map[string]bool{}, hasText: map[string]bool{}, calls: map[string]bool{}}
}

type ccLine struct {
	Type      string  `json:"type"`
	Subtype   string  `json:"subtype"`
	SessionID string  `json:"session_id"`
	Parent    *string `json:"parent_tool_use_id"`
	Event     *struct {
		Type    string `json:"type"`
		Message *struct {
			ID string `json:"id"`
		} `json:"message"`
		ContentBlock *struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"content_block"`
		Delta *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	Message *struct {
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
}

type ccBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

func (p *Parser) Line(line []byte) []Event {
	var l ccLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	if l.Parent != nil && *l.Parent != "" {
		return nil // inside a subagent
	}
	switch l.Type {
	case "system":
		if l.Subtype == "init" && l.SessionID != "" {
			return []Event{{Type: EvSession, SessionID: l.SessionID}}
		}
	case "stream_event":
		return p.streamEvent(l)
	case "assistant":
		return p.assistant(l)
	case "user":
		return p.user(l)
	case "result":
		p.Done = true
		ev := Event{Type: EvResult, SessionID: l.SessionID, IsError: l.IsError, Text: l.Result}
		if ev.IsError && ev.Text == "" {
			ev.Text = l.Subtype
		}
		return []Event{ev}
	}
	return nil
}

func (p *Parser) streamEvent(l ccLine) []Event {
	e := l.Event
	if e == nil {
		return nil
	}
	switch e.Type {
	case "message_start":
		if e.Message != nil {
			p.cur = e.Message.ID
		}
	case "content_block_start":
		if e.ContentBlock != nil && e.ContentBlock.Type == "text" && p.hasText[p.cur] {
			return []Event{{Type: EvText, Text: "\n\n"}}
		}
		if b := e.ContentBlock; b != nil && b.Type == "tool_use" && b.ID != "" && b.Name != "" {
			return []Event{{Type: EvToolBegin, ID: b.ID, Name: b.Name}}
		}
	case "content_block_delta":
		if e.Delta != nil && e.Delta.Type == "text_delta" && e.Delta.Text != "" {
			p.streamed[p.cur], p.hasText[p.cur] = true, true
			return []Event{{Type: EvText, Text: e.Delta.Text}}
		}
	case "message_stop":
		return []Event{{Type: EvMessageEnd}}
	}
	return nil
}

func (p *Parser) assistant(l ccLine) []Event {
	if l.Message == nil {
		return nil
	}
	var blocks []ccBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return nil
	}
	var out []Event
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if p.streamed[l.Message.ID] || b.Text == "" {
				continue
			}
			text := b.Text
			if p.hasText[l.Message.ID] {
				text = "\n\n" + text
			}
			p.hasText[l.Message.ID] = true
			out = append(out, Event{Type: EvText, Text: text})
		case "tool_use":
			if p.calls[b.ID] {
				continue
			}
			p.calls[b.ID] = true
			in := b.Input
			if len(in) == 0 || !json.Valid(in) {
				in = json.RawMessage("{}")
			}
			out = append(out, Event{Type: EvToolCall, ID: b.ID, Name: b.Name, Input: in})
		}
	}
	return out
}

func (p *Parser) user(l ccLine) []Event {
	if l.Message == nil {
		return nil
	}
	var blocks []ccBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return nil
	}
	var out []Event
	for _, b := range blocks {
		if b.Type != "tool_result" || !p.calls[b.ToolUseID] {
			continue
		}
		out = append(out, Event{Type: EvToolResult, ID: b.ToolUseID, Text: Truncate(resultText(b.Content), MaxToolResult), IsError: b.IsError})
	}
	return out
}

func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []ccBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			parts = append(parts, b.Text)
		case "image":
			parts = append(parts, "［图片］")
		}
	}
	return strings.Join(parts, "\n")
}

// Truncate cuts s to about max bytes on a rune boundary.
func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "\n…（内容过长，已截断）"
}
