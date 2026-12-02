// Package connectors defines built-in connector presets and a lightweight
// Streamable HTTP MCP prober used to verify remote connectors before saving.
package connectors

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Preset describes a recommended connector template shown in the App.
type Preset struct {
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Kind          string `json:"kind"` // "github" | "mcp_http"
	DefaultURL    string `json:"default_url,omitempty"`
	AuthHint      string `json:"auth_hint,omitempty"`
	NeedsAuth     bool   `json:"needs_auth"`
	SupportsOAuth bool   `json:"supports_oauth"`
	DocsURL       string `json:"docs_url,omitempty"`
}

// Presets returns the built-in connector catalog.
func Presets() []Preset {
	return []Preset{
		{
			Slug:          "github",
			Name:          "GitHub",
			Description:   "连接 GitHub 账号，浏览仓库并在创建助理时自动克隆工作区",
			Kind:          "github",
			AuthHint:      "支持浏览器 OAuth 或 Personal Access Token",
			NeedsAuth:     true,
			SupportsOAuth: true,
			DocsURL:       "https://github.com/settings/tokens",
		},
		{
			Slug:        "deepwiki",
			Name:        "DeepWiki",
			Description: "检索任意公开 GitHub 仓库的架构文档与源码问答（免密钥）",
			Kind:        "mcp_http",
			DefaultURL:  "https://mcp.deepwiki.com/mcp",
			AuthHint:    "无需鉴权，直接连接",
			NeedsAuth:   false,
			DocsURL:     "https://docs.devin.ai/work-with-devin/deepwiki-mcp",
		},
		{
			Slug:        "context7",
			Name:        "Context7",
			Description: "为助理提供最新的开源库与框架官方文档检索",
			Kind:        "mcp_http",
			DefaultURL:  "https://mcp.context7.com/mcp",
			AuthHint:    "可选填写 CONTEXT7_API_KEY（Bearer Token）",
			NeedsAuth:   false,
			DocsURL:     "https://context7.com",
		},
		{
			Slug:          "google",
			Name:          "Google 全家桶",
			Description:   "连接 Gmail 邮件、Google 日历与 Google Drive 云盘",
			Kind:          "google",
			DefaultURL:    "__ICE_SERVER__/api/mcp/google",
			AuthHint:      "使用 Google 账号一键浏览器授权（需服务端配置 GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET）",
			NeedsAuth:     true,
			SupportsOAuth: true,
			DocsURL:       "https://console.cloud.google.com/apis/credentials",
		},
		{
			Slug:          "notion",
			Name:          "Notion",
			Description:   "读写你的 Notion 笔记、文档与数据库",
			Kind:          "mcp_http",
			DefaultURL:    "https://mcp.notion.com/mcp",
			AuthHint:      "支持浏览器一键 OAuth 授权，无需手动获取密钥",
			NeedsAuth:     true,
			SupportsOAuth: true,
			DocsURL:       "https://developers.notion.com/docs/mcp",
		},
		{
			Slug:          "linear",
			Name:          "Linear",
			Description:   "查询、创建与更新 Linear Issue 与项目进度",
			Kind:          "mcp_http",
			DefaultURL:    "https://mcp.linear.app/mcp",
			AuthHint:      "支持浏览器一键 OAuth 授权，无需手动获取密钥",
			NeedsAuth:     true,
			SupportsOAuth: true,
			DocsURL:       "https://linear.app/docs/mcp",
		},
		{
			Slug:        "amap",
			Name:        "高德地图",
			Description: "查询天气、路线规划、地点搜索与地理编码",
			Kind:        "mcp_http",
			DefaultURL:  "https://mcp.amap.com/mcp?key=YOUR_AMAP_KEY",
			AuthHint:    "将 URL 中的 YOUR_AMAP_KEY 替换为高德 Web 服务 Key",
			NeedsAuth:   false,
			DocsURL:     "https://console.amap.com/dev/key/app",
		},
	}
}

// ValidateURL checks that raw is a valid http(s) URL without control characters.
func ValidateURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" || len(u) > 2000 || strings.ContainsAny(u, "\r\n\x00") {
		return "", errors.New("连接器 URL 不能为空或包含非法字符")
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", errors.New("连接器 URL 需为合法的 http:// 或 https:// 地址")
	}
	return u, nil
}

// SanitizeError removes secrets/tokens/query strings from error messages before returning to clients.
func SanitizeError(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if len(s) >= 4 {
			msg = strings.ReplaceAll(msg, s, "[REDACTED]")
		}
	}
	return msg
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// ProbeMCP performs a Streamable HTTP MCP handshake (`initialize` + `tools/list`)
// and returns the list of discovered tool names.
func ProbeMCP(ctx context.Context, client *http.Client, endpoint string, headers map[string]string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	sessionID, err := mcpCall(ctx, client, endpoint, headers, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "icedot", "version": "0.2.0"},
		},
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("初始化连接失败：%w", err)
	}

	var listRes struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if _, err := mcpCall(ctx, client, endpoint, headers, sessionID, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	}, &listRes); err != nil {
		return nil, fmt.Errorf("获取工具列表失败：%w", err)
	}

	tools := make([]string, 0, len(listRes.Tools))
	for _, t := range listRes.Tools {
		if t.Name != "" {
			tools = append(tools, t.Name)
		}
	}
	return tools, nil
}

// CallMCPTool executes a single tool on a remote Streamable HTTP MCP server.
func CallMCPTool(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, toolName string, arguments json.RawMessage) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	sessionID, err := mcpCall(ctx, client, endpoint, headers, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "icedot", "version": "0.2.0"},
		},
	}, nil)
	if err != nil {
		return "", fmt.Errorf("初始化连接失败：%w", err)
	}
	var args any = map[string]any{}
	if len(bytes.TrimSpace(arguments)) > 0 {
		_ = json.Unmarshal(arguments, &args)
	}
	var callRes struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if _, err := mcpCall(ctx, client, endpoint, headers, sessionID, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	}, &callRes); err != nil {
		return "", err
	}
	var parts []string
	for _, c := range callRes.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	text := strings.Join(parts, "\n")
	if callRes.IsError {
		if text == "" {
			text = "工具返回错误"
		}
		return "", errors.New(text)
	}
	return text, nil
}

func mcpCall(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, sessionID string, payload any, out any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("User-Agent", "icedot-server")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	nextSession := resp.Header.Get("Mcp-Session-Id")
	if nextSession == "" {
		nextSession = sessionID
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nextSession, err
	}
	jsonPayload, err := extractJSONRPC(resp.Header.Get("Content-Type"), raw)
	if err != nil {
		return nextSession, err
	}
	var rpc rpcResponse
	if err := json.Unmarshal(jsonPayload, &rpc); err != nil {
		return nextSession, fmt.Errorf("响应格式无法解析：%w", err)
	}
	if rpc.Error != nil {
		return nextSession, fmt.Errorf("MCP 错误 (%d): %s", rpc.Error.Code, rpc.Error.Message)
	}
	if out != nil && len(rpc.Result) > 0 {
		if err := json.Unmarshal(rpc.Result, out); err != nil {
			return nextSession, err
		}
	}
	return nextSession, nil
}

func extractJSONRPC(contentType string, raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("空响应")
	}
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") || bytes.HasPrefix(trimmed, []byte("event:")) || bytes.HasPrefix(trimmed, []byte("data:")) {
		sc := bufio.NewScanner(bytes.NewReader(trimmed))
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		var dataLines []string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			} else if line == "" && len(dataLines) > 0 {
				joined := strings.Join(dataLines, "\n")
				if strings.HasPrefix(strings.TrimSpace(joined), "{") {
					return []byte(joined), nil
				}
				dataLines = nil
			}
		}
		if len(dataLines) > 0 {
			return []byte(strings.Join(dataLines, "\n")), nil
		}
		return nil, errors.New("SSE 响应中未找到有效 JSON-RPC 数据")
	}
	return trimmed, nil
}
