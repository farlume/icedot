package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// OpenAI talks to any OpenAI-compatible /chat/completions endpoint
// (DeepSeek, Volcengine Ark, OpenAI, …).
type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

func NewOpenAI(baseURL, apiKey, model string) *OpenAI {
	return &OpenAI{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		HTTP:    &http.Client{Timeout: 10 * time.Minute},
	}
}

type oaContentPart struct {
	Type     string            `json:"type"`
	Text     string            `json:"text,omitempty"`
	ImageURL map[string]string `json:"image_url,omitempty"`
}

type oaToolCall struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaMessage struct {
	Role             string       `json:"role"`
	Content          any          `json:"content"`
	ReasoningContent string       `json:"reasoning_content,omitempty"`
	ToolCalls        []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string       `json:"tool_call_id,omitempty"`
}

type oaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type oaChunk struct {
	Choices []struct {
		Delta struct {
			Content          *string      `json:"content"`
			ReasoningContent *string      `json:"reasoning_content"`
			ToolCalls        []oaToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens         int `json:"prompt_tokens"`
		CompletionTokens     int `json:"completion_tokens"`
		PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"` // DeepSeek
		PromptTokensDetails  *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"` // OpenAI, Ark
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func toOAMessages(msgs []Message) []oaMessage {
	out := make([]oaMessage, 0, len(msgs))
	for _, m := range msgs {
		om := oaMessage{Role: string(m.Role), ToolCallID: m.ToolCallID, ReasoningContent: m.Reasoning}
		if len(m.Images) > 0 {
			parts := []oaContentPart{}
			if m.Content != "" {
				parts = append(parts, oaContentPart{Type: "text", Text: m.Content})
			}
			for _, u := range m.Images {
				parts = append(parts, oaContentPart{Type: "image_url", ImageURL: map[string]string{"url": u}})
			}
			om.Content = parts
		} else {
			om.Content = m.Content
		}
		for _, tc := range m.ToolCalls {
			var c oaToolCall
			c.ID, c.Type = tc.ID, "function"
			c.Function.Name, c.Function.Arguments = tc.Name, tc.Arguments
			om.ToolCalls = append(om.ToolCalls, c)
		}
		out = append(out, om)
	}
	return out
}

func (o *OpenAI) Chat(ctx context.Context, req Request, onText func(string)) (Response, error) {
	body := map[string]any{
		"model":    o.Model,
		"stream":   true,
		"messages": toOAMessages(req.Messages),
		// The last chunk then carries the token usage.
		"stream_options": map[string]any{"include_usage": true},
	}
	if len(req.Tools) > 0 {
		tools := make([]oaTool, len(req.Tools))
		for i, t := range req.Tools {
			tools[i].Type = "function"
			tools[i].Function.Name = t.Name
			tools[i].Function.Description = t.Description
			tools[i].Function.Parameters = t.Parameters
		}
		body["tools"] = tools
		if req.NoToolCalls {
			body["tool_choice"] = "none"
		}
	}
	buf, _ := json.Marshal(body)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Response{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	hr.Header.Set("Authorization", "Bearer "+o.APIKey)
	resp, err := o.HTTP.Do(hr)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Response{}, &HTTPError{Status: resp.StatusCode, Body: string(b)}
	}

	var (
		out       Response
		text      strings.Builder
		reasoning strings.Builder
		calls     = map[int]*ToolCall{}
		filter    = &dsmlFilter{out: onText}
	)
	finish := func() Response {
		out.Text, out.Reasoning = text.String(), reasoning.String()
		var leaked []ToolCall
		out.Text, leaked = extractDSML(out.Text)
		idx := make([]int, 0, len(calls))
		for i := range calls {
			idx = append(idx, i)
		}
		sort.Ints(idx)
		out.ToolCalls = nil
		for _, i := range idx {
			if calls[i].Arguments == "" {
				calls[i].Arguments = "{}"
			}
			out.ToolCalls = append(out.ToolCalls, *calls[i])
		}
		if req.NoToolCalls {
			out.ToolCalls = nil
		} else if len(out.ToolCalls) == 0 && len(leaked) > 0 && len(req.Tools) > 0 {
			out.ToolCalls = leaked
			out.FinishReason = "tool_calls"
		}
		return out
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var ch oaChunk
		if err := json.Unmarshal([]byte(data), &ch); err != nil {
			continue
		}
		if ch.Error != nil {
			return finish(), errors.New(ch.Error.Message)
		}
		if u := ch.Usage; u != nil {
			out.Usage = Usage{Prompt: u.PromptTokens, Completion: u.CompletionTokens, Cached: u.PromptCacheHitTokens}
			if d := u.PromptTokensDetails; d != nil && d.CachedTokens > out.Usage.Cached {
				out.Usage.Cached = d.CachedTokens
			}
		}
		for _, c := range ch.Choices {
			if c.Delta.Content != nil && *c.Delta.Content != "" {
				text.WriteString(*c.Delta.Content)
				filter.write(*c.Delta.Content)
			}
			if c.Delta.ReasoningContent != nil {
				reasoning.WriteString(*c.Delta.ReasoningContent)
			}
			for _, tc := range c.Delta.ToolCalls {
				i := len(calls)
				if tc.Index != nil {
					i = *tc.Index
				}
				cur := calls[i]
				if cur == nil {
					cur = &ToolCall{}
					calls[i] = cur
				}
				if tc.ID != "" {
					cur.ID = tc.ID
				}
				if tc.Function.Name != "" {
					cur.Name = tc.Function.Name
				}
				cur.Arguments += tc.Function.Arguments
			}
			if c.FinishReason != nil {
				out.FinishReason = *c.FinishReason
			}
		}
	}
	filter.flush()
	if err := sc.Err(); err != nil {
		return finish(), err
	}
	if err := ctx.Err(); err != nil {
		return finish(), err
	}
	return finish(), nil
}

type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("model API returned %d: %s", e.Status, e.Body)
}

// ContextTooLong reports whether err is the model API refusing a request
// because the prompt does not fit in the model's context window.
func ContextTooLong(err error) bool {
	var he *HTTPError
	if !errors.As(err, &he) || (he.Status != http.StatusBadRequest && he.Status != http.StatusRequestEntityTooLarge) {
		return false
	}
	b := strings.ToLower(he.Body)
	for _, s := range []string{"context length", "context_length", "context window", "maximum context", "too many tokens", "prompt is too long", "reduce the length", "input is too long"} {
		if strings.Contains(b, s) {
			return true
		}
	}
	return false
}

// OpenAIImages calls an OpenAI-compatible /images/generations endpoint.
type OpenAIImages struct {
	BaseURL, APIKey, Model, Size string
	HTTP                         *http.Client
}

func NewOpenAIImages(baseURL, apiKey, model, size string) *OpenAIImages {
	return &OpenAIImages{BaseURL: strings.TrimRight(baseURL, "/"), APIKey: apiKey, Model: model, Size: size,
		HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

func (g *OpenAIImages) Generate(ctx context.Context, prompt, size string) ([]byte, error) {
	body := map[string]any{"model": g.Model, "prompt": prompt, "response_format": "b64_json", "n": 1}
	if size == "" {
		size = g.Size
	}
	if size != "" {
		body["size"] = size
	}
	if strings.Contains(g.BaseURL, "volces.com") {
		body["watermark"] = false // Ark stamps "AI生成" unless told otherwise
	}
	buf, _ := json.Marshal(body)
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, g.BaseURL+"/images/generations", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+g.APIKey)
	resp, err := g.HTTP.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, &HTTPError{Status: resp.StatusCode, Body: string(b[:min(len(b), 4096)])}
	}
	var r struct {
		Data []struct {
			B64 string `json:"b64_json"`
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Data) == 0 {
		return nil, errors.New("image API returned no image")
	}
	if r.Data[0].B64 != "" {
		return base64.StdEncoding.DecodeString(r.Data[0].B64)
	}
	dr, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Data[0].URL, nil)
	if err != nil {
		return nil, err
	}
	dresp, err := g.HTTP.Do(dr)
	if err != nil {
		return nil, err
	}
	defer dresp.Body.Close()
	if dresp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("image download returned %d", dresp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(dresp.Body, 32<<20))
}
