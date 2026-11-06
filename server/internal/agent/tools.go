package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"icedot.local/server/internal/files"
	"icedot.local/server/internal/store"
)

// ToolResult is what a tool hands back to the loop.
type ToolResult struct {
	Text        string
	Attachments []store.Attachment
}

type toolEnv struct {
	userID string
	bot    *store.Bot
}

type tool struct {
	name        string
	description string
	params      string
	run         func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error)
}

func (r *Runner) tools() []tool {
	ts := []tool{
		{
			name:        "get_current_time",
			description: "获取当前日期、时间和时区。",
			params:      `{"type":"object","properties":{}}`,
			run: func(ctx context.Context, env toolEnv, _ json.RawMessage) (ToolResult, error) {
				now := time.Now()
				return ToolResult{Text: now.Format("2006-01-02 15:04:05 Monday MST (UTC-07:00)")}, nil
			},
		},
		{
			name:        "remember",
			description: "把关于用户的长期有用信息（偏好、事实、约定、未完成事项）记入长期记忆。记忆会出现在之后每次对话的系统提示中。只记重要且稳定的信息。",
			params:      `{"type":"object","properties":{"content":{"type":"string","description":"要记住的内容，一句话"}},"required":["content"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Content string }
				if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Content) == "" {
					return ToolResult{}, errors.New("content 不能为空")
				}
				id, err := r.store.AddMemory(ctx, env.bot.ID, strings.TrimSpace(a.Content))
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: "已记住，id=" + id}, nil
			},
		},
		{
			name:        "forget",
			description: "删除一条过时或错误的长期记忆。",
			params:      `{"type":"object","properties":{"id":{"type":"string","description":"记忆 id"}},"required":["id"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ ID string }
				_ = json.Unmarshal(args, &a)
				if err := r.store.DeleteMemory(ctx, env.bot.ID, a.ID); err != nil {
					return ToolResult{}, fmt.Errorf("删除失败：%w", err)
				}
				return ToolResult{Text: "已删除"}, nil
			},
		},
		{
			name:        "fetch_url",
			description: "抓取一个公开网页并返回其文本内容（截断到约 8000 字）。",
			params:      `{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ URL string }
				_ = json.Unmarshal(args, &a)
				text, err := fetchText(ctx, a.URL)
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: text}, nil
			},
		},
	}
	if r.images != nil {
		ts = append(ts, tool{
			name:        "generate_image",
			description: "根据描述生成一张图片，图片会直接展示给用户。",
			params:      `{"type":"object","properties":{"prompt":{"type":"string","description":"详细的画面描述"}},"required":["prompt"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Prompt string }
				if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Prompt) == "" {
					return ToolResult{}, errors.New("prompt 不能为空")
				}
				data, err := r.images.Generate(ctx, a.Prompt)
				if err != nil {
					return ToolResult{}, err
				}
				f, err := r.files.SaveDeliverable(ctx, env.userID, imageName(a.Prompt), data)
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: "图片已生成：" + f.Name + "，会随你本轮的最终回复一起交付给用户。", Attachments: []store.Attachment{f.Attachment()}}, nil
			},
		})
	}
	ts = append(ts, tool{
		name: "deliver_file",
		description: "把任务的成品（文档、报告、代码、表格、配置、数据等文本文件）作为文件交付给用户。" +
			"内容较长、用户需要保存/复用、或用户明确要文件时使用；简短回答直接在回复里写。" +
			"交付的文件会附在你本轮的最终回复下方，最终回复里简要说明交付了什么即可，不要再把全文贴一遍。" +
			"支持扩展名：md txt csv tsv json yaml xml html css svg sql toml js ts py go kt java swift c cpp rs sh log ini。",
		params: `{"type":"object","properties":{"filename":{"type":"string","description":"带扩展名的文件名，如 report.md"},"content":{"type":"string","description":"完整的文件内容"}},"required":["filename","content"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct{ Filename, Content string }
			if err := json.Unmarshal(args, &a); err != nil {
				return ToolResult{}, errors.New("参数格式错误")
			}
			f, err := r.files.SaveDeliverable(ctx, env.userID, a.Filename, []byte(a.Content))
			switch {
			case errors.Is(err, files.ErrBadName):
				return ToolResult{}, errors.New("文件名不能为空")
			case errors.Is(err, files.ErrUnsupported):
				return ToolResult{}, errors.New("不支持的文件类型，请换用支持的扩展名")
			case err != nil:
				return ToolResult{}, err
			}
			return ToolResult{Text: fmt.Sprintf("文件 %s（%d 字节）已准备好，会随你本轮的最终回复一起交付给用户。", f.Name, f.Size),
				Attachments: []store.Attachment{f.Attachment()}}, nil
		},
	})
	return ts
}

var (
	reScript = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</(script|style|noscript)>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]+>`)
	reSpace  = regexp.MustCompile(`[ \t\r\f\v]+`)
	reLines  = regexp.MustCompile(`\n\s*\n+`)
)

// fetchText downloads a public http(s) page, refusing private addresses so
// the bot cannot be used to probe the server's network.
func fetchText(ctx context.Context, raw string) (string, error) {
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "", errors.New("只支持 http/https 链接")
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil {
					return nil, err
				}
				for _, ip := range ips {
					if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsUnspecified() {
						return nil, errors.New("不允许访问内网地址")
					}
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
			},
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "icedot-bot/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	s := string(b)
	if strings.Contains(resp.Header.Get("Content-Type"), "html") {
		s = reScript.ReplaceAllString(s, " ")
		s = strings.NewReplacer("<br>", "\n", "</p>", "\n", "</div>", "\n", "</li>", "\n", "</h1>", "\n", "</h2>", "\n", "</h3>", "\n").Replace(s)
		s = reTag.ReplaceAllString(s, " ")
		s = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'").Replace(s)
	}
	s = reSpace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(reLines.ReplaceAllString(s, "\n\n"))
	if r := []rune(s); len(r) > 8000 {
		s = string(r[:8000]) + "\n…（已截断）"
	}
	return s, nil
}

// imageName derives a readable file name from an image prompt.
func imageName(prompt string) string {
	r := []rune(strings.Join(strings.Fields(prompt), "-"))
	if len(r) > 24 {
		r = r[:24]
	}
	name := strings.Trim(string(r), "-./")
	if name == "" {
		name = "image"
	}
	return name + ".png"
}
