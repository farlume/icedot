package deviceagent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Claude Code starts `ice mcp` for each turn (an MCP server on stdin/stdout)
// to expose `send_file`, while Codex, Pi, and users can also run `ice file send`.

const maxSendFile = 100 << 20

const sendFileDescription = "把这台电脑上的一个文件发给用户，文件会出现在用户手机的聊天里。path 用绝对路径。" +
	"任何类型的文件都可以直接发（图片、文档、压缩包、音视频、安装包、代码……），单个不超过 100MB；目录先打成 zip 再发。" +
	"截图也用它：先把截图存成文件，再发送。"

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// ServeMCP answers MCP requests on in/out until in ends.
func ServeMCP(cfg Config, turnID string, in io.Reader, out io.Writer) error {
	br := bufio.NewReaderSize(in, 1<<20)
	enc := json.NewEncoder(out)
	reply := func(id json.RawMessage, result any) error {
		return enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	for {
		line, err := br.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var req rpcRequest
			if json.Unmarshal(line, &req) == nil && len(req.ID) > 0 {
				var rerr error
				switch req.Method {
				case "initialize":
					var p struct {
						ProtocolVersion string `json:"protocolVersion"`
					}
					_ = json.Unmarshal(req.Params, &p)
					if p.ProtocolVersion == "" {
						p.ProtocolVersion = "2024-11-05"
					}
					rerr = reply(req.ID, map[string]any{
						"protocolVersion": p.ProtocolVersion,
						"capabilities":    map[string]any{"tools": map[string]any{}},
						"serverInfo":      map[string]any{"name": "ice", "version": "1"},
					})
				case "ping":
					rerr = reply(req.ID, map[string]any{})
				case "tools/list":
					rerr = reply(req.ID, map[string]any{"tools": []any{map[string]any{
						"name":        "send_file",
						"description": sendFileDescription,
						"inputSchema": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"path": map[string]any{"type": "string", "description": "文件的绝对路径"},
								"name": map[string]any{"type": "string", "description": "用户看到的文件名，默认用原文件名"},
							},
							"required": []string{"path"},
						},
					}}})
				case "tools/call":
					var p struct {
						Name      string `json:"name"`
						Arguments struct {
							Path string `json:"path"`
							Name string `json:"name"`
						} `json:"arguments"`
					}
					_ = json.Unmarshal(req.Params, &p)
					text, serr := "", fmt.Errorf("没有这个工具：%s", p.Name)
					if p.Name == "send_file" {
						text, serr = SendFile(cfg, turnID, p.Arguments.Path, p.Arguments.Name)
					}
					if serr != nil {
						text = "发送失败：" + serr.Error()
					}
					rerr = reply(req.ID, map[string]any{
						"content": []any{map[string]any{"type": "text", "text": text}},
						"isError": serr != nil,
					})
				default:
					rerr = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID,
						"error": map[string]any{"code": -32601, "message": "method not found"}})
				}
				if rerr != nil {
					return rerr
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// SendFile uploads a local file into an active turn so it appears as an attachment
// on the assistant's message in Ice. Used by both `ice mcp` and `ice file send`.
func SendFile(cfg Config, turnID, path, name string) (string, error) {
	path = strings.TrimSpace(path)
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		} else {
			return "", fmt.Errorf("path 需要是有效路径")
		}
	}
	st, err := os.Stat(path)
	switch {
	case err != nil:
		return "", fmt.Errorf("找不到文件 %s", path)
	case st.IsDir():
		return "", fmt.Errorf("%s 是目录，先打成 zip 再发", path)
	case st.Size() > maxSendFile:
		return "", fmt.Errorf("文件有 %dMB，超过 100MB 的上限", st.Size()>>20)
	}
	if name = strings.TrimSpace(name); name == "" {
		name = filepath.Base(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	u := cfg.Server + "/api/device/turns/" + url.PathEscape(turnID) + "/files?name=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, f)
	if err != nil {
		return "", err
	}
	req.ContentLength = st.Size()
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("连不上 Ice 服务器：%v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
			return "", fmt.Errorf("%s", e.Error.Message)
		}
		return "", fmt.Errorf("服务器返回 %s", resp.Status)
	}
	var saved struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(body, &saved)
	if saved.Name == "" {
		saved.Name = name
	}
	return fmt.Sprintf("已发给用户：%s。它会随你这一轮的回复一起出现在用户的聊天里，不需要再发一次。", saved.Name), nil
}
