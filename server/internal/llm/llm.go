// Package llm abstracts a streaming chat model with tool calling.
package llm

import (
	"context"
	"encoding/json"
)

type Role string

const (
	System    Role = "system"
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool"
)

type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Message struct {
	Role       Role
	Content    string
	Images     []string // data: URLs, user messages only
	Reasoning  string   // assistant reasoning to echo back within a tool loop
	ToolCalls  []ToolCall
	ToolCallID string
}

type ToolSpec struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema object
}

type Request struct {
	Messages []Message
	Tools    []ToolSpec
	// NoToolCalls keeps the tool list visible (so the model stays in its
	// normal format) but tells it not to call any (tool_choice "none").
	NoToolCalls bool
}

type Response struct {
	Text         string
	Reasoning    string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        Usage
}

// Usage is the token count the provider reports for one call.
type Usage struct {
	Prompt     int // input tokens, including cache hits
	Completion int // output tokens, including reasoning
	Cached     int // input tokens served from the provider's cache
}

// Billable is the usage counted against limits: cache hits cost a fraction
// of normal input, so they are left out.
func (u Usage) Billable() int { return max(u.Prompt-u.Cached, 0) + u.Completion }

// Provider streams one model call. onText receives visible text deltas.
// On error the returned Response holds whatever was produced so far.
type Provider interface {
	Chat(ctx context.Context, req Request, onText func(string)) (Response, error)
}

// ImageGenerator turns a prompt into encoded image bytes.
type ImageGenerator interface {
	// Generate returns encoded image bytes; size is "WxH" or empty for the default.
	Generate(ctx context.Context, prompt, size string) ([]byte, error)
}
