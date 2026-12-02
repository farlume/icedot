package connectors

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GoogleAPIBase overrides Google API base URLs in tests when non-empty.
var GoogleAPIBase string

func googleEndpoint(defaultBase, path string) string {
	if GoogleAPIBase != "" {
		return strings.TrimRight(GoogleAPIBase, "/") + path
	}
	return defaultBase + path
}

// GoogleToolNames returns the built-in MCP tool names exposed by the Google Workspace connector.
func GoogleToolNames() []string {
	return []string{
		"gmail_search",
		"gmail_read",
		"gmail_create_draft",
		"gmail_send",
		"calendar_list_events",
		"calendar_create_event",
		"drive_search",
		"drive_read_doc",
	}
}

// ServeGoogleMCP handles one Streamable HTTP JSON-RPC MCP request for Google Workspace.
func ServeGoogleMCP(ctx context.Context, client *http.Client, accessToken string, rawBody []byte) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return marshalRPCError(nil, -32700, "invalid JSON-RPC request"), nil
	}

	switch req.Method {
	case "initialize":
		return marshalRPCResult(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "icedot-google", "version": "0.2.0"},
		}), nil
	case "notifications/initialized", "ping":
		return marshalRPCResult(req.ID, map[string]any{}), nil
	case "tools/list":
		return marshalRPCResult(req.ID, map[string]any{"tools": googleToolSchemas()}), nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return marshalRPCError(req.ID, -32602, "invalid tool call params"), nil
		}
		text, err := execGoogleTool(ctx, client, accessToken, p.Name, p.Arguments)
		if err != nil {
			return marshalRPCResult(req.ID, map[string]any{
				"content": []any{map[string]any{"type": "text", "text": "调用失败：" + err.Error()}},
				"isError": true,
			}), nil
		}
		return marshalRPCResult(req.ID, map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"isError": false,
		}), nil
	default:
		return marshalRPCError(req.ID, -32601, "method not found: "+req.Method), nil
	}
}

func marshalRPCResult(id json.RawMessage, result any) []byte {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	return b
}

func marshalRPCError(id json.RawMessage, code int, msg string) []byte {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	return b
}

func googleToolSchemas() []map[string]any {
	return []map[string]any{
		{
			"name":        "gmail_search",
			"description": "搜索 Gmail 邮件（支持 Gmail 搜索语法，如 from:alice is:unread）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":       map[string]any{"type": "string", "description": "Gmail 搜索关键词"},
					"max_results": map[string]any{"type": "integer", "description": "最多返回条数，默认 10"},
				},
			},
		},
		{
			"name":        "gmail_read",
			"description": "按 message_id 读取一封 Gmail 邮件的发件人、主题与正文摘要",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"message_id": map[string]any{"type": "string"}},
				"required":   []string{"message_id"},
			},
		},
		{
			"name":        "gmail_create_draft",
			"description": "创建一封 Gmail 草稿邮件（不会立即发送）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"to":      map[string]any{"type": "string"},
					"subject": map[string]any{"type": "string"},
					"body":    map[string]any{"type": "string"},
				},
				"required": []string{"to", "subject", "body"},
			},
		},
		{
			"name":        "gmail_send",
			"description": "直接发送一封 Gmail 邮件",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"to":      map[string]any{"type": "string"},
					"subject": map[string]any{"type": "string"},
					"body":    map[string]any{"type": "string"},
				},
				"required": []string{"to", "subject", "body"},
			},
		},
		{
			"name":        "calendar_list_events",
			"description": "查询 Google 日历即将到来的日程事件",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"time_min":    map[string]any{"type": "string", "description": "RFC3339 起始时间，默认当前时间"},
					"time_max":    map[string]any{"type": "string", "description": "RFC3339 结束时间（可选）"},
					"max_results": map[string]any{"type": "integer", "description": "最多返回条数，默认 10"},
				},
			},
		},
		{
			"name":        "calendar_create_event",
			"description": "在主 Google 日历中创建新日程",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"summary":     map[string]any{"type": "string", "description": "日程标题"},
					"start":       map[string]any{"type": "string", "description": "RFC3339 开始时间，如 2026-12-03T10:00:00+08:00"},
					"end":         map[string]any{"type": "string", "description": "RFC3339 结束时间"},
					"description": map[string]any{"type": "string", "description": "备注（可选）"},
				},
				"required": []string{"summary", "start", "end"},
			},
		},
		{
			"name":        "drive_search",
			"description": "按关键词搜索 Google Drive 云盘文件",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":       map[string]any{"type": "string", "description": "文件名关键词"},
					"max_results": map[string]any{"type": "integer", "description": "最多返回条数，默认 10"},
				},
			},
		},
		{
			"name":        "drive_read_doc",
			"description": "读取 Google Docs 文档的纯文本内容（传入 file_id）",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"file_id": map[string]any{"type": "string"}},
				"required":   []string{"file_id"},
			},
		},
	}
}

func googleDo(ctx context.Context, client *http.Client, token, method, targetURL string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Google API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func buildRFC2822Raw(to, subject, body string) string {
	msg := fmt.Sprintf("To: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s", to, subject, body)
	return base64.RawURLEncoding.EncodeToString([]byte(msg))
}

func execGoogleTool(ctx context.Context, client *http.Client, token, name string, args json.RawMessage) (string, error) {
	switch name {
	case "gmail_search":
		var a struct {
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		}
		_ = json.Unmarshal(args, &a)
		if a.MaxResults <= 0 || a.MaxResults > 25 {
			a.MaxResults = 10
		}
		q := url.Values{"maxResults": {fmt.Sprintf("%d", a.MaxResults)}}
		if strings.TrimSpace(a.Query) != "" {
			q.Set("q", a.Query)
		}
		raw, err := googleDo(ctx, client, token, http.MethodGet, googleEndpoint("https://gmail.googleapis.com", "/gmail/v1/users/me/messages?"+q.Encode()), nil)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "gmail_read":
		var a struct {
			MessageID string `json:"message_id"`
		}
		_ = json.Unmarshal(args, &a)
		if strings.TrimSpace(a.MessageID) == "" {
			return "", fmt.Errorf("message_id is required")
		}
		raw, err := googleDo(ctx, client, token, http.MethodGet, googleEndpoint("https://gmail.googleapis.com", "/gmail/v1/users/me/messages/"+url.PathEscape(a.MessageID)+"?format=full"), nil)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "gmail_create_draft":
		var a struct {
			To      string `json:"to"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		}
		_ = json.Unmarshal(args, &a)
		raw, err := googleDo(ctx, client, token, http.MethodPost, googleEndpoint("https://gmail.googleapis.com", "/gmail/v1/users/me/drafts"), map[string]any{
			"message": map[string]any{"raw": buildRFC2822Raw(a.To, a.Subject, a.Body)},
		})
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "gmail_send":
		var a struct {
			To      string `json:"to"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		}
		_ = json.Unmarshal(args, &a)
		raw, err := googleDo(ctx, client, token, http.MethodPost, googleEndpoint("https://gmail.googleapis.com", "/gmail/v1/users/me/messages/send"), map[string]any{
			"raw": buildRFC2822Raw(a.To, a.Subject, a.Body),
		})
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "calendar_list_events":
		var a struct {
			TimeMin    string `json:"time_min"`
			TimeMax    string `json:"time_max"`
			MaxResults int    `json:"max_results"`
		}
		_ = json.Unmarshal(args, &a)
		if a.MaxResults <= 0 || a.MaxResults > 30 {
			a.MaxResults = 10
		}
		if strings.TrimSpace(a.TimeMin) == "" {
			a.TimeMin = time.Now().UTC().Format(time.RFC3339)
		}
		q := url.Values{
			"singleEvents": {"true"},
			"orderBy":      {"startTime"},
			"timeMin":      {a.TimeMin},
			"maxResults":   {fmt.Sprintf("%d", a.MaxResults)},
		}
		if strings.TrimSpace(a.TimeMax) != "" {
			q.Set("timeMax", a.TimeMax)
		}
		raw, err := googleDo(ctx, client, token, http.MethodGet, googleEndpoint("https://www.googleapis.com", "/calendar/v3/calendars/primary/events?"+q.Encode()), nil)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "calendar_create_event":
		var a struct {
			Summary     string `json:"summary"`
			Start       string `json:"start"`
			End         string `json:"end"`
			Description string `json:"description"`
		}
		_ = json.Unmarshal(args, &a)
		payload := map[string]any{
			"summary":     a.Summary,
			"description": a.Description,
			"start":       map[string]any{"dateTime": a.Start},
			"end":         map[string]any{"dateTime": a.End},
		}
		raw, err := googleDo(ctx, client, token, http.MethodPost, googleEndpoint("https://www.googleapis.com", "/calendar/v3/calendars/primary/events"), payload)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "drive_search":
		var a struct {
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		}
		_ = json.Unmarshal(args, &a)
		if a.MaxResults <= 0 || a.MaxResults > 25 {
			a.MaxResults = 10
		}
		q := url.Values{
			"pageSize": {fmt.Sprintf("%d", a.MaxResults)},
			"fields":   {"files(id,name,mimeType,modifiedTime,webViewLink)"},
		}
		if s := strings.TrimSpace(a.Query); s != "" {
			escaped := strings.ReplaceAll(s, "'", `\'`)
			q.Set("q", fmt.Sprintf("name contains '%s' and trashed = false", escaped))
		} else {
			q.Set("q", "trashed = false")
		}
		raw, err := googleDo(ctx, client, token, http.MethodGet, googleEndpoint("https://www.googleapis.com", "/drive/v3/files?"+q.Encode()), nil)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "drive_read_doc":
		var a struct {
			FileID string `json:"file_id"`
		}
		_ = json.Unmarshal(args, &a)
		if strings.TrimSpace(a.FileID) == "" {
			return "", fmt.Errorf("file_id is required")
		}
		raw, err := googleDo(ctx, client, token, http.MethodGet, googleEndpoint("https://www.googleapis.com", "/drive/v3/files/"+url.PathEscape(a.FileID)+"/export?mimeType=text/plain"), nil)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	default:
		return "", fmt.Errorf("未知工具：%s", name)
	}
}
