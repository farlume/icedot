// Package figma is a built-in MCP server over the Figma REST API: it lets a
// bot read a design file's structure and export frames as images, with the
// user's own token (OAuth or a personal access token).
//
// It runs in-process: the github-style .mcp.json of the figma skill points
// at https://figma.icedot.internal/mcp, and Transport routes that host to
// Handler instead of the network. Figma's own remote MCP server only admits
// clients on its allowlist, so icedot cannot use it.
package figma

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// APIBase is the Figma REST API; tests point it at a fake.
var APIBase = "https://api.figma.com"

// Handler is the MCP endpoint. api must refuse private addresses
// (mcp.SafeHTTPClient); it is used for calls to the Figma API.
func Handler(api *http.Client) http.Handler {
	return &server{api: api}
}

// Transport sends requests for host to h in-process and everything else to
// next. It lets the connector runtime treat a built-in server like a remote
// one (same client, credentials, approvals and caching).
func Transport(next http.RoundTripper, host string, h http.Handler) http.RoundTripper {
	return roundTripper{next: next, host: host, h: h}
}

type roundTripper struct {
	next http.RoundTripper
	host string
	h    http.Handler
}

func (t roundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.EqualFold(r.URL.Hostname(), t.host) {
		return t.next.RoundTrip(r)
	}
	rec := &recorder{header: http.Header{}, code: http.StatusOK}
	t.h.ServeHTTP(rec, r)
	if r.Body != nil {
		r.Body.Close()
	}
	return &http.Response{
		StatusCode:    rec.code,
		Status:        http.StatusText(rec.code),
		Header:        rec.header,
		Body:          io.NopCloser(strings.NewReader(rec.body.String())),
		ContentLength: int64(rec.body.Len()),
		Proto:         "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Request: r,
	}, nil
}

type recorder struct {
	header http.Header
	code   int
	body   strings.Builder
	wrote  bool
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) WriteHeader(c int) {
	if !r.wrote {
		r.code, r.wrote = c, true
	}
}
func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.body.Write(b)
}

type server struct{ api *http.Client }

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"params"`
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if token == "" || token == r.Header.Get("Authorization") {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(req.ID) == 0 { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result any
	switch req.Method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "icedot-figma", "version": "1"},
		}
	case "tools/list":
		// Check the token here so that connecting fails early on a bad one.
		if code, err := s.checkToken(r.Context(), token); err != nil {
			w.WriteHeader(code)
			return
		}
		result = map[string]any{"tools": tools}
	case "tools/call":
		text, err := s.call(r.Context(), token, req.Params.Name, req.Params.Arguments)
		if err != nil {
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}
		} else {
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
		}
	case "ping":
		result = map[string]any{}
	default:
		writeRPC(w, req.ID, nil, map[string]any{"code": -32601, "message": "method not found: " + req.Method})
		return
	}
	writeRPC(w, req.ID, result, nil)
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result, rpcErr any) {
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		msg["error"] = rpcErr
	} else {
		msg["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(msg)
}

var readOnly = map[string]any{"readOnlyHint": true}

var tools = []map[string]any{
	{
		"name":        "get_file",
		"title":       "查看设计文件",
		"description": "列出 Figma 文件的页面和每页的顶层画板（名称、节点 ID、尺寸）。file 可以是文件链接或文件 key；链接里带 node-id 时会一并标出。先用它了解文件结构，再用 get_nodes 看具体画板，用 export_images 导出图片。",
		"annotations": readOnly,
		"inputSchema": map[string]any{"type": "object", "required": []string{"file"}, "properties": map[string]any{
			"file": map[string]any{"type": "string", "description": "Figma 文件链接（figma.com/design/…）或文件 key"},
		}},
	},
	{
		"name":        "get_nodes",
		"title":       "查看画板内容",
		"description": "查看指定节点（画板、组件等）的图层树：每层的类型、名称、ID、尺寸，文字图层的文字内容、字号，以及纯色填充的颜色。用于读懂一个界面上有什么、文案是什么。",
		"annotations": readOnly,
		"inputSchema": map[string]any{"type": "object", "required": []string{"file"}, "properties": map[string]any{
			"file":     map[string]any{"type": "string", "description": "Figma 文件链接或文件 key；链接里的 node-id 会被当作要看的节点"},
			"node_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "节点 ID，如 \"12:34\"（链接里的 12-34 也可以）；不填就用链接里的 node-id"},
			"depth":    map[string]any{"type": "integer", "minimum": 1, "maximum": 6, "description": "往下展开几层，默认 3"},
		}},
	},
	{
		"name":        "export_images",
		"title":       "导出图片",
		"description": "把指定节点渲染成图片，返回每个节点的图片下载地址（30 天内有效）。要把图发给用户：用 run_command 把地址 curl 下载到工作区，再用 deliver_file 交付。",
		"annotations": readOnly,
		"inputSchema": map[string]any{"type": "object", "required": []string{"file"}, "properties": map[string]any{
			"file":     map[string]any{"type": "string", "description": "Figma 文件链接或文件 key"},
			"node_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "要导出的节点 ID；不填就用链接里的 node-id"},
			"format":   map[string]any{"type": "string", "enum": []string{"png", "jpg", "svg", "pdf"}, "description": "默认 png"},
			"scale":    map[string]any{"type": "number", "minimum": 0.01, "maximum": 4, "description": "缩放倍数（png/jpg），默认 2"},
		}},
	},
}

type args struct {
	File    string   `json:"file"`
	NodeIDs []string `json:"node_ids"`
	Depth   int      `json:"depth"`
	Format  string   `json:"format"`
	Scale   float64  `json:"scale"`
}

func (s *server) call(ctx context.Context, token, name string, raw json.RawMessage) (string, error) {
	var a args
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", fmt.Errorf("参数无效：%v", err)
		}
	}
	key, linkNode, err := ParseFile(a.File)
	if err != nil {
		return "", err
	}
	ids := normalizeIDs(a.NodeIDs)
	if len(ids) == 0 && linkNode != "" {
		ids = []string{linkNode}
	}
	switch name {
	case "get_file":
		return s.getFile(ctx, token, key, linkNode)
	case "get_nodes":
		if len(ids) == 0 {
			return "", fmt.Errorf("需要 node_ids，或者带 node-id 的链接；先用 get_file 找到画板的节点 ID")
		}
		depth := a.Depth
		if depth <= 0 || depth > 6 {
			depth = 3
		}
		return s.getNodes(ctx, token, key, ids, depth)
	case "export_images":
		if len(ids) == 0 {
			return "", fmt.Errorf("需要 node_ids，或者带 node-id 的链接；先用 get_file 找到画板的节点 ID")
		}
		return s.exportImages(ctx, token, key, ids, a.Format, a.Scale)
	}
	return "", fmt.Errorf("没有这个工具：%s", name)
}

var (
	reFileURL = regexp.MustCompile(`figma\.com/(?:file|design|proto|board|slides)/([A-Za-z0-9]+)(?:/branch/([A-Za-z0-9]+))?`)
	reKey     = regexp.MustCompile(`^[A-Za-z0-9]{10,64}$`)
)

// ParseFile extracts the file key (a branch key for branch links) and the
// node-id, if any, from a Figma link or a bare key.
func ParseFile(s string) (key, node string, err error) {
	s = strings.TrimSpace(s)
	if reKey.MatchString(s) {
		return s, "", nil
	}
	m := reFileURL.FindStringSubmatch(s)
	if m == nil {
		return "", "", fmt.Errorf("认不出 Figma 文件：%q。请给 figma.com/design/… 链接或文件 key", s)
	}
	key = m[1]
	if m[2] != "" {
		key = m[2]
	}
	if u, err := url.Parse(s); err == nil {
		node = strings.ReplaceAll(u.Query().Get("node-id"), "-", ":")
	}
	return key, node, nil
}

func normalizeIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, strings.ReplaceAll(id, "-", ":"))
		}
	}
	return out
}

// get calls the Figma API and decodes the JSON answer into out.
func (s *server) get(ctx context.Context, token, path string, q url.Values, out any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	u := APIBase + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	// Personal access tokens (figd_…) go in X-Figma-Token; OAuth tokens as Bearer.
	if strings.HasPrefix(token, "figd_") {
		req.Header.Set("X-Figma-Token", token)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.api.Do(req)
	if err != nil {
		return 0, fmt.Errorf("连接 Figma 失败：%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Err     string `json:"err"`
			Message string `json:"message"`
		}
		json.Unmarshal(body, &e)
		msg := e.Err
		if msg == "" {
			msg = e.Message
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return resp.StatusCode, fmt.Errorf("Figma 拒绝访问（%s）：令牌失效，或你没有这个文件的权限。可以请用户在「技能」页面重新连接 Figma", msg)
		case http.StatusNotFound:
			return resp.StatusCode, fmt.Errorf("Figma 找不到这个文件或节点（或你没有权限）")
		case http.StatusTooManyRequests:
			return resp.StatusCode, fmt.Errorf("Figma 请求太频繁，稍等一会儿再试")
		}
		return resp.StatusCode, fmt.Errorf("Figma 返回 HTTP %d：%s", resp.StatusCode, msg)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, fmt.Errorf("Figma 的返回无法解析：%v", err)
	}
	return resp.StatusCode, nil
}

func (s *server) checkToken(ctx context.Context, token string) (int, error) {
	var me struct{}
	code, err := s.get(ctx, token, "/v1/me", nil, &me)
	if err == nil {
		return 0, nil
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return code, err
	}
	return http.StatusBadGateway, err
}

type node struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	Type                string  `json:"type"`
	Characters          string  `json:"characters"`
	Children            []*node `json:"children"`
	AbsoluteBoundingBox *struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"absoluteBoundingBox"`
	Style *struct {
		FontFamily string  `json:"fontFamily"`
		FontSize   float64 `json:"fontSize"`
		FontWeight float64 `json:"fontWeight"`
	} `json:"style"`
	Fills []struct {
		Type    string   `json:"type"`
		Visible *bool    `json:"visible"`
		Opacity *float64 `json:"opacity"`
		Color   *struct {
			R, G, B, A float64
		} `json:"color"`
	} `json:"fills"`
	Visible *bool `json:"visible"`
}

func (n *node) size() string {
	if n.AbsoluteBoundingBox == nil {
		return ""
	}
	return fmt.Sprintf(" %.0f×%.0f", n.AbsoluteBoundingBox.Width, n.AbsoluteBoundingBox.Height)
}

func (s *server) getFile(ctx context.Context, token, key, linkNode string) (string, error) {
	var f struct {
		Name         string `json:"name"`
		LastModified string `json:"lastModified"`
		Document     node   `json:"document"`
	}
	if _, err := s.get(ctx, token, "/v1/files/"+url.PathEscape(key), url.Values{"depth": {"2"}}, &f); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "文件：%s（key %s，最后修改 %s）\n", f.Name, key, f.LastModified)
	if linkNode != "" {
		fmt.Fprintf(&b, "链接指向的节点：%s\n", linkNode)
	}
	lines := 0
	for _, page := range f.Document.Children {
		fmt.Fprintf(&b, "\n页面「%s」（%s）：%d 个顶层图层\n", page.Name, page.ID, len(page.Children))
		for _, c := range page.Children {
			if lines >= 300 {
				b.WriteString("…（图层太多，只列出前 300 个）\n")
				return b.String(), nil
			}
			fmt.Fprintf(&b, "- [%s] %s（%s）%s\n", c.Type, c.Name, c.ID, c.size())
			lines++
		}
	}
	return b.String(), nil
}

func (s *server) getNodes(ctx context.Context, token, key string, ids []string, depth int) (string, error) {
	var r struct {
		Name  string `json:"name"`
		Nodes map[string]*struct {
			Document *node `json:"document"`
		} `json:"nodes"`
	}
	q := url.Values{"ids": {strings.Join(ids, ",")}, "depth": {fmt.Sprint(depth)}}
	if _, err := s.get(ctx, token, "/v1/files/"+url.PathEscape(key)+"/nodes", q, &r); err != nil {
		return "", err
	}
	var b strings.Builder
	budget := 400
	for _, id := range ids {
		n := r.Nodes[id]
		if n == nil || n.Document == nil {
			fmt.Fprintf(&b, "节点 %s：不存在\n\n", id)
			continue
		}
		writeTree(&b, n.Document, 0, &budget)
		b.WriteString("\n")
	}
	if budget <= 0 {
		b.WriteString("…（图层太多，已截断；可以对子节点再调用 get_nodes，或减小 depth）\n")
	}
	return b.String(), nil
}

func writeTree(b *strings.Builder, n *node, level int, budget *int) {
	if *budget <= 0 {
		return
	}
	*budget--
	hidden := ""
	if n.Visible != nil && !*n.Visible {
		hidden = "（隐藏）"
	}
	fmt.Fprintf(b, "%s- [%s] %s（%s）%s%s", strings.Repeat("  ", level), n.Type, n.Name, n.ID, n.size(), hidden)
	if c := solidFill(n); c != "" {
		fmt.Fprintf(b, " 填充 %s", c)
	}
	if n.Type == "TEXT" {
		text := strings.Join(strings.Fields(n.Characters), " ")
		if r := []rune(text); len(r) > 200 {
			text = string(r[:200]) + "…"
		}
		fmt.Fprintf(b, " 文字「%s」", text)
		if n.Style != nil {
			fmt.Fprintf(b, " %s %.0fpx/%.0f", n.Style.FontFamily, n.Style.FontSize, n.Style.FontWeight)
		}
	}
	b.WriteString("\n")
	for _, c := range n.Children {
		writeTree(b, c, level+1, budget)
	}
}

func solidFill(n *node) string {
	for _, f := range n.Fills {
		if f.Type != "SOLID" || f.Color == nil || (f.Visible != nil && !*f.Visible) {
			continue
		}
		c := fmt.Sprintf("#%02X%02X%02X", int(f.Color.R*255+0.5), int(f.Color.G*255+0.5), int(f.Color.B*255+0.5))
		alpha := f.Color.A
		if f.Opacity != nil {
			alpha *= *f.Opacity
		}
		if alpha < 0.999 {
			c += fmt.Sprintf(" %.0f%%", alpha*100)
		}
		return c
	}
	return ""
}

func (s *server) exportImages(ctx context.Context, token, key string, ids []string, format string, scale float64) (string, error) {
	switch format {
	case "":
		format = "png"
	case "png", "jpg", "svg", "pdf":
	default:
		return "", fmt.Errorf("format 只能是 png、jpg、svg 或 pdf")
	}
	if scale <= 0 || scale > 4 {
		scale = 2
	}
	q := url.Values{"ids": {strings.Join(ids, ",")}, "format": {format}}
	if format == "png" || format == "jpg" {
		q.Set("scale", fmt.Sprint(scale))
	}
	var r struct {
		Err    *string            `json:"err"`
		Images map[string]*string `json:"images"`
	}
	if _, err := s.get(ctx, token, "/v1/images/"+url.PathEscape(key), q, &r); err != nil {
		return "", err
	}
	if r.Err != nil && *r.Err != "" {
		return "", fmt.Errorf("Figma 导出失败：%s", *r.Err)
	}
	keys := make([]string, 0, len(r.Images))
	for k := range r.Images {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "导出 %s（%d 个节点）。地址 30 天内有效；要交给用户，先用 run_command 下载（curl -L -o 文件名 \"地址\"），再 deliver_file。\n", format, len(keys))
	for _, id := range keys {
		if u := r.Images[id]; u != nil && *u != "" {
			fmt.Fprintf(&b, "- %s：%s\n", id, *u)
		} else {
			fmt.Fprintf(&b, "- %s：渲染失败（节点不存在或不可见）\n", id)
		}
	}
	return b.String(), nil
}
