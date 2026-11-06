package llm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Fake is an offline model for development and tests. It echoes the last user
// message, and calls get_current_time when asked about time, so the full
// agent loop can be exercised without an API key.
type Fake struct {
	Delay time.Duration
}

func (f Fake) Chat(ctx context.Context, req Request, onText func(string)) (Response, error) {
	var last Message
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == User || req.Messages[i].Role == Tool {
			last = req.Messages[i]
			break
		}
	}
	var reply string
	switch {
	case last.Role == Tool:
		reply = "工具结果：" + last.Content
	case strings.Contains(last.Content, "时间") || strings.Contains(strings.ToLower(last.Content), "time"):
		if hasTool(req.Tools, "get_current_time") && !req.NoToolCalls {
			return Response{ToolCalls: []ToolCall{{ID: fmt.Sprintf("call_%d", time.Now().UnixNano()), Name: "get_current_time", Arguments: "{}"}}, FinishReason: "tool_calls"}, nil
		}
		reply = "（离线模式）"
	case strings.Contains(last.Content, "文件") && hasTool(req.Tools, "deliver_file") && !req.NoToolCalls:
		return Response{ToolCalls: []ToolCall{{ID: fmt.Sprintf("call_%d", time.Now().UnixNano()), Name: "deliver_file",
			Arguments: `{"filename":"note.md","content":"# 笔记\n\n` + strings.ReplaceAll(last.Content, `"`, `'`) + `\n"}`}}, FinishReason: "tool_calls"}, nil
	case len(req.Tools) == 0:
		reply = "摘要：" + truncate(last.Content, 200)
	default:
		reply = fmt.Sprintf("（离线模式，未配置 LLM_API_KEY）你说：%s", last.Content)
		if len(last.Images) > 0 {
			reply += fmt.Sprintf("，并附了 %d 张图片", len(last.Images))
		}
	}
	var out strings.Builder
	for _, r := range reply {
		if err := ctx.Err(); err != nil {
			return Response{Text: out.String()}, err
		}
		out.WriteRune(r)
		if onText != nil {
			onText(string(r))
		}
		if f.Delay > 0 {
			time.Sleep(f.Delay)
		}
	}
	return Response{Text: out.String(), FinishReason: "stop"}, nil
}

func hasTool(ts []ToolSpec, name string) bool {
	for _, t := range ts {
		if t.Name == name {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
