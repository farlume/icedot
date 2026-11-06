package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

const (
	protocolVersion = "2025-06-18"
	maxResponse     = 8 << 20
)

// Tool is a tool a server offers.
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		Title           string `json:"title,omitempty"`
		ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
		DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	} `json:"annotations"`
}

// ReadOnly reports whether the server says the tool does not change anything.
func (t Tool) ReadOnly() bool {
	return t.Annotations.ReadOnlyHint != nil && *t.Annotations.ReadOnlyHint
}

// DisplayTitle is the tool's human-readable name.
func (t Tool) DisplayTitle() string {
	switch {
	case t.Title != "":
		return t.Title
	case t.Annotations.Title != "":
		return t.Annotations.Title
	}
	return t.Name
}

// Client talks to one server over the Streamable HTTP transport. It
// initializes lazily and starts a new session when the server forgets one.
type Client struct {
	ep   Endpoint
	http *http.Client

	mu       sync.Mutex
	session  string
	ready    bool
	instr    string
	nextID   atomic.Int64
	protocol string
}

// NewClient returns a client for ep using hc (which should refuse private
// addresses; see SafeHTTPClient).
func NewClient(ep Endpoint, hc *http.Client) *Client {
	return &Client{ep: ep, http: hc}
}

// Error is a JSON-RPC or transport failure, with secrets scrubbed.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func (c *Client) fail(format string, a ...any) error {
	return &Error{Msg: c.ep.Scrub(fmt.Sprintf(format, a...))}
}

// Instructions returns the server's usage notes from initialize.
func (c *Client) Instructions(ctx context.Context) (string, error) {
	if err := c.init(ctx); err != nil {
		return "", err
	}
	return c.instr, nil
}

func (c *Client) init(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ready {
		return nil
	}
	c.session = ""
	var res struct {
		ProtocolVersion string `json:"protocolVersion"`
		Instructions    string `json:"instructions"`
	}
	err := c.rpc(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "icedot", "version": "0.2"},
	}, &res)
	if err != nil {
		return err
	}
	c.protocol = res.ProtocolVersion
	c.instr = res.Instructions
	if err := c.notify(ctx, "notifications/initialized"); err != nil {
		return err
	}
	c.ready = true
	return nil
}

// call runs a request in the current session, starting a new one once if the
// server has dropped it (404).
func (c *Client) call(ctx context.Context, method string, params, out any) error {
	for attempt := 0; ; attempt++ {
		if err := c.init(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		err := c.rpc(ctx, method, params, out)
		var se *sessionGone
		if errors.As(err, &se) && attempt == 0 {
			c.ready = false
			c.mu.Unlock()
			continue
		}
		c.mu.Unlock()
		return err
	}
}

type sessionGone struct{}

func (*sessionGone) Error() string { return "session expired" }

// ListTools returns every tool, following pagination.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	var all []Tool
	cursor := ""
	for page := 0; page < 20; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var res struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := c.call(ctx, "tools/list", params, &res); err != nil {
			return nil, err
		}
		all = append(all, res.Tools...)
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	return all, nil
}

// Content is one item of a tool result.
type Content struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	Data     string          `json:"data,omitempty"` // base64 for image/audio
	MimeType string          `json:"mimeType,omitempty"`
	Resource json.RawMessage `json:"resource,omitempty"`
}

// Result is a tools/call result.
type Result struct {
	Content           []Content       `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError"`
}

// CallTool runs a tool.
func (c *Client) CallTool(ctx context.Context, name string, args json.RawMessage) (*Result, error) {
	if len(bytes.TrimSpace(args)) == 0 {
		args = json.RawMessage("{}")
	}
	var res Result
	if err := c.call(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Text flattens a result for the model.
func (r *Result) Text() string {
	var b strings.Builder
	for _, it := range r.Content {
		switch it.Type {
		case "text":
			b.WriteString(it.Text)
		case "image", "audio":
			fmt.Fprintf(&b, "[%s %s，未显示]", it.Type, it.MimeType)
		case "resource":
			var res struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			}
			_ = json.Unmarshal(it.Resource, &res)
			if res.Text != "" {
				b.WriteString(res.Text)
			} else {
				fmt.Fprintf(&b, "[资源 %s]", res.URI)
			}
		case "resource_link":
			fmt.Fprintf(&b, "[资源链接]")
		}
		b.WriteString("\n")
	}
	if strings.TrimSpace(b.String()) == "" && len(r.StructuredContent) > 0 {
		return string(r.StructuredContent)
	}
	return strings.TrimSpace(b.String())
}

func (c *Client) notify(ctx context.Context, method string) error {
	_, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method}, 0)
	return err
}

// rpc sends one request and decodes its result into out. Callers hold c.mu.
func (c *Client) rpc(ctx context.Context, method string, params, out any) error {
	id := c.nextID.Add(1)
	msg, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}, id)
	if err != nil {
		return err
	}
	if msg.Error != nil {
		return c.fail("%s 出错：%s（%d）", c.ep.Server.Name, msg.Error.Message, msg.Error.Code)
	}
	if out != nil && len(msg.Result) > 0 {
		if err := json.Unmarshal(msg.Result, out); err != nil {
			return c.fail("%s 返回的 %s 结果无法解析：%v", c.ep.Server.Name, method, err)
		}
	}
	return nil
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// post sends a JSON-RPC message. For a request (id > 0) it returns the
// matching response, whether the server answers with JSON or an SSE stream.
func (c *Client) post(ctx context.Context, body map[string]any, id int64) (*rpcMessage, error) {
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ep.URL, bytes.NewReader(data))
	if err != nil {
		return nil, c.fail("%s 地址无效", c.ep.Server.Name)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.protocol != "" {
		req.Header.Set("MCP-Protocol-Version", c.protocol)
	}
	if c.session != "" {
		req.Header.Set("Mcp-Session-Id", c.session)
	}
	for k, v := range c.ep.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, c.fail("连接 %s 失败：%v", c.ep.Server.Host, err)
	}
	defer resp.Body.Close()
	if s := resp.Header.Get("Mcp-Session-Id"); s != "" {
		c.session = s
	}
	if resp.StatusCode == http.StatusNotFound && c.session != "" && body["method"] != "initialize" {
		return nil, &sessionGone{}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, c.fail("%s 拒绝了访问（HTTP %d）：凭证无效、过期，或需要 OAuth 授权（暂不支持）", c.ep.Server.Name, resp.StatusCode)
	}
	if id == 0 {
		if resp.StatusCode >= 300 {
			return nil, c.fail("%s 返回 HTTP %d", c.ep.Server.Name, resp.StatusCode)
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, nil
	}
	ct := resp.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "text/event-stream") && resp.StatusCode < 300 {
		return c.readSSE(resp.Body, id)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	var m rpcMessage
	if err := json.Unmarshal(raw, &m); err != nil || (m.Result == nil && m.Error == nil) {
		return nil, c.fail("%s 返回的不是 MCP 响应（HTTP %d）：%s", c.ep.Server.Name, resp.StatusCode, snippet(raw))
	}
	return &m, nil
}

func (c *Client) readSSE(r io.Reader, id int64) (*rpcMessage, error) {
	sc := bufio.NewScanner(io.LimitReader(r, maxResponse))
	sc.Buffer(make([]byte, 64<<10), maxResponse)
	var data strings.Builder
	want := fmt.Sprint(id)
	flush := func() *rpcMessage {
		defer data.Reset()
		var m rpcMessage
		if json.Unmarshal([]byte(data.String()), &m) != nil || string(m.ID) != want {
			return nil // a notification or a request from the server: ignore
		}
		return &m
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if data.Len() > 0 {
				if m := flush(); m != nil {
					return m, nil
				}
			}
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if data.Len() > 0 {
		if m := flush(); m != nil {
			return m, nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, c.fail("读取 %s 的响应失败：%v", c.ep.Server.Name, err)
	}
	return nil, c.fail("%s 没有返回结果就断开了", c.ep.Server.Name)
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		s += "…"
	}
	if s == "" {
		return "（空）"
	}
	return s
}
