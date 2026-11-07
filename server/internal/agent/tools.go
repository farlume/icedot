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

	"icedot.local/server/internal/store"
	"icedot.local/server/internal/websearch"
)

// ToolResult is what a tool hands back to the loop.
type ToolResult struct {
	Text        string
	Attachments []store.Attachment
	Approval    *store.Approval // the user must confirm before it takes effect
}

type toolEnv struct {
	userID string
	bot    *store.Bot
	// approve shows ap to the user and waits for the decision (true =
	// allowed). text is the tool message shown while waiting.
	approve func(ctx context.Context, ap *store.Approval, text string) (bool, error)
}

type tool struct {
	name        string
	description string
	params      string
	run         func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error)
	// limit, when set, reports the tool's own time limit for these arguments
	// so clients can show it while the tool runs.
	limit func(args json.RawMessage) time.Duration
}

func (r *Runner) tools(bot *store.Bot) []tool {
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
	if r.opts.Search != nil {
		ts = append(ts, tool{
			name:        "web_search",
			description: "搜索网页，返回标题、链接和摘要。用于新闻、近况、价格、版本号、你不确定的事实等。关键词要简短具体；查英文资料用英文关键词。需要细节时再用 fetch_url 打开结果链接。一般问题搜 1～3 次、读 2～3 个网页就够了，信息够回答就停；不要用 run_command 抓网页或搜索。",
			params:      `{"type":"object","properties":{"query":{"type":"string","description":"搜索关键词"},"recency":{"type":"string","enum":["day","week","month"],"description":"只看最近一天/一周/一个月的结果，查新闻时用"},"count":{"type":"integer","minimum":1,"maximum":10,"description":"结果条数，默认 8"}},"required":["query"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct {
					Query, Recency string
					Count          int
				}
				if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Query) == "" {
					return ToolResult{}, errors.New("query 不能为空")
				}
				if a.Count <= 0 || a.Count > 10 {
					a.Count = 8
				}
				res, err := r.opts.Search.Search(ctx, strings.TrimSpace(a.Query), a.Count, a.Recency)
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: websearch.Format(a.Query, res)}, nil
			},
		})
	}
	ts = append(ts, r.instructionsTool())
	ts = append(ts, r.taskTools()...)
	ts = append(ts, r.skillTools()...)
	if r.images != nil {
		ts = append(ts, tool{
			name:        "generate_image",
			description: "根据描述生成一张图片，图片会直接展示给用户。描述要具体（主体、场景、风格、构图、光线），图里需要出现的文字用引号写明。",
			params:      `{"type":"object","properties":{"prompt":{"type":"string","description":"详细的画面描述"},"aspect":{"type":"string","enum":["1:1","4:3","3:4","16:9","9:16"],"description":"画幅比例，默认 1:1；横幅/封面/PPT 配图用 16:9，手机壁纸/海报用 9:16"}},"required":["prompt"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Prompt, Aspect string }
				if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Prompt) == "" {
					return ToolResult{}, errors.New("prompt 不能为空")
				}
				if err := r.checkMedia(ctx, env.userID, false); err != nil {
					return ToolResult{}, err
				}
				data, err := r.images.Generate(ctx, a.Prompt, aspectSizes[a.Aspect])
				if err != nil {
					return ToolResult{}, err
				}
				r.addUsage(env.bot, store.Usage{Model: r.opts.Models.Image, Images: 1})
				name := imageName(a.Prompt, data)
				f, err := r.files.SaveDeliverable(ctx, env.userID, name, data)
				if err != nil {
					return ToolResult{}, err
				}
				text := "图片已生成：" + f.Name + "（id=" + f.ID + "），已自动交付给用户，不要再用 deliver_file 重复交付。"
				if sb := r.opts.Sandbox; sb != nil {
					if rel, err := sb.WriteFile(env.bot.ID, "images/"+name, data); err == nil {
						text += "工作区副本：/workspace/" + rel + "（仅供做 PPT、文档时引用）。"
					}
				}
				return ToolResult{Text: text, Attachments: []store.Attachment{f.Attachment()}}, nil
			},
		})
	}
	if r.opts.Video != nil {
		ts = append(ts, r.videoTool())
	}
	if r.opts.Sandbox != nil {
		ts = append(ts, r.workspaceTools()...)
	}
	ts = append(ts, r.deliverTool())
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
// aspectSizes maps the tool's aspect choices to ~4MP sizes accepted by
// Seedream-class models. Unknown or empty aspects use the configured default.
var aspectSizes = map[string]string{
	"1:1": "2048x2048", "4:3": "2304x1728", "3:4": "1728x2304",
	"16:9": "2560x1440", "9:16": "1440x2560",
}

func imageName(prompt string, data []byte) string {
	r := []rune(strings.Join(strings.Fields(prompt), "-"))
	if len(r) > 24 {
		r = r[:24]
	}
	name := strings.Trim(string(r), "-./")
	name = strings.Map(func(c rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, c) {
			return '-'
		}
		return c
	}, name)
	if name == "" {
		name = "image"
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return name + ".jpg"
	case "image/webp":
		return name + ".webp"
	}
	return name + ".png"
}
