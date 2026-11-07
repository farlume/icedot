package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"icedot.local/server/internal/files"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/store"
)

// Sandbox is the subset of *sandbox.Docker the agent uses (faked in tests).
type Sandbox interface {
	// Run executes a command in the bot's workspace; the user's installed
	// skills are mounted alongside the built-in ones.
	Run(ctx context.Context, userID, botID, command string, timeout time.Duration) (*sandbox.Result, error)
	WriteFile(botID, rel string, data []byte) (string, error)
	ReadFile(botID, rel string, max int64) ([]byte, string, error)
	List(botID string, limit int) ([]string, error)
}

const workspacePrompt = `# 工作区
你有一个持久的工作区：Linux 容器里的 /workspace（每个 bot 独立，文件跨轮次保留）。
- 环境：Python 3.12（weasyprint、markdown、python-pptx、python-docx、openpyxl、matplotlib、pandas、pillow、pypdf）和 uv；Node.js 22（npm、pnpm、yarn）；gcc/g++/make；git、curl、jq、zip、ripgrep(rg)、fd、tree、sqlite3、pandoc、ffmpeg、imagemagick；Playwright 1.64.1 + Chromium（Python 用 「from playwright.sync_api import sync_playwright」，Node 直接 「require('playwright')」，可以打开网页、截图、跑前端测试；浏览器已装好且目录只读，不要运行 playwright install，项目里自己装的话必须用 playwright@1.64.1）；中文字体（Noto CJK）。这些都已装好，不要再自己下载 node/nvm/python。没有 root/sudo，不能 apt install。
- 用 write_file 写文件，用 run_command 执行命令（单次最长 120 秒），用 read_file 查看文本结果。
- 生成的成品用 deliver_file 的 path 参数交付给用户；不要让用户自己去工作区找文件。
- 技能目录只读挂载在 /skills/<技能名>，技能说明里提到的脚本从那里运行。`

func (r *Runner) workspaceTools() []tool {
	sb := r.opts.Sandbox
	return []tool{
		{
			name:        "run_command",
			description: "在工作区（/workspace，Linux 容器）里用 bash 执行命令，返回退出码和输出。用于运行脚本、转换文件、处理数据、下载代码（能否联网见系统提示「工作区」）。",
			params:      `{"type":"object","properties":{"command":{"type":"string","description":"bash 命令，工作目录为 /workspace"},"timeout_seconds":{"type":"integer","description":"超时秒数，默认且最多 120"}},"required":["command"]}`,
			limit: func(args json.RawMessage) time.Duration {
				var a struct {
					TimeoutSeconds int `json:"timeout_seconds"`
				}
				json.Unmarshal(args, &a)
				if a.TimeoutSeconds <= 0 || a.TimeoutSeconds > 120 {
					return 120 * time.Second
				}
				return time.Duration(a.TimeoutSeconds) * time.Second
			},
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct {
					Command        string
					TimeoutSeconds int `json:"timeout_seconds"`
				}
				if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Command) == "" {
					return ToolResult{}, errors.New("command 不能为空")
				}
				res, err := sb.Run(ctx, env.bot.UserID, env.bot.ID, a.Command, time.Duration(a.TimeoutSeconds)*time.Second)
				if err != nil {
					return ToolResult{}, err
				}
				var b strings.Builder
				if res.TimedOut {
					b.WriteString("命令超时，已终止。\n")
				} else {
					fmt.Fprintf(&b, "exit_code=%d（%.1fs）\n", res.ExitCode, res.Duration.Seconds())
				}
				if out := strings.TrimSpace(res.Output); out != "" {
					b.WriteString(out)
				} else {
					b.WriteString("（无输出）")
				}
				return ToolResult{Text: b.String()}, nil
			},
		},
		{
			name:        "write_file",
			description: "在工作区写入一个文本文件（覆盖同名文件，自动创建目录）。写好后可用 run_command 处理，或用 deliver_file 交付。",
			params:      `{"type":"object","properties":{"path":{"type":"string","description":"相对 /workspace 的路径，如 report.md"},"content":{"type":"string"}},"required":["path","content"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Path, Content string }
				if err := json.Unmarshal(args, &a); err != nil {
					return ToolResult{}, errors.New("参数格式错误")
				}
				rel, err := sb.WriteFile(env.bot.ID, a.Path, []byte(a.Content))
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: fmt.Sprintf("已写入 /workspace/%s（%d 字节）", rel, len(a.Content))}, nil
			},
		},
		{
			name:        "read_file",
			description: "读取工作区里的文本文件（最多约 30000 字）。",
			params:      `{"type":"object","properties":{"path":{"type":"string","description":"相对 /workspace 的路径"}},"required":["path"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Path string }
				_ = json.Unmarshal(args, &a)
				data, rel, err := sb.ReadFile(env.bot.ID, a.Path, readFileMax)
				if err != nil {
					return ToolResult{}, err
				}
				if !utf8.Valid(data) {
					return ToolResult{}, fmt.Errorf("%s 不是文本文件（%d 字节）", rel, len(data))
				}
				text := string(data)
				if r := []rune(text); len(r) > 30000 {
					text = string(r[:30000]) + "\n…（已截断）"
				}
				return ToolResult{Text: text}, nil
			},
		},
	}
}

// readFileMax caps workspace files read into memory for the model (text,
// reference images); deliverables may be larger (files.MaxDeliverable).
const readFileMax = 10 << 20

// workspaceSection lists the workspace for the system prompt.
func (r *Runner) workspaceSection(botID string) string {
	var b strings.Builder
	b.WriteString("\n\n" + workspacePrompt)
	if r.jobs() != nil {
		b.WriteString("\n" + r.jobsPrompt())
	}
	if n, ok := r.opts.Sandbox.(interface{ Network() string }); ok && n.Network() == "public" {
		b.WriteString("\n- 网络：可以访问公网的 http/https（git clone、curl、pip/uv、npm/pnpm/yarn 都行。pip 包装在工作区 .pydeps，npm -g 装在 .npm-global，缓存在 .cache，都会一直保留，装好的命令行工具直接可用）；内网和本机地址不可访问。")
	} else {
		b.WriteString("\n- 网络：没有网络，不能下载或 pip install。")
	}
	list, err := r.opts.Sandbox.List(botID, 40)
	if err == nil && len(list) > 0 {
		b.WriteString("\n当前工作区文件：\n")
		for _, f := range list {
			b.WriteString("- " + f + "\n")
		}
	}
	return b.String()
}

func (r *Runner) deliverTool() tool {
	desc := "把任务的成品作为文件交付给用户。内容较长、用户需要保存/复用、或用户明确要文件时使用；简短回答直接在回复里写。" +
		"交付的文件会附在你本轮的最终回复下方，最终回复里简要说明交付了什么即可，不要再把全文贴一遍。"
	params := `{"type":"object","properties":{"filename":{"type":"string","description":"带扩展名的文件名，如 report.md"},"content":{"type":"string","description":"完整的文件内容"}},"required":["filename","content"]}`
	if r.opts.Sandbox != nil {
		desc += "两种用法：①直接给 filename + content 交付文本文件；②给 path 交付工作区里已生成的文件（PDF、PPTX、DOCX、XLSX、图片、ZIP 或文本），可选 filename 指定给用户看到的文件名。"
		params = `{"type":"object","properties":{"path":{"type":"string","description":"工作区里的文件路径，如 out/report.pdf"},"filename":{"type":"string","description":"带扩展名的文件名"},"content":{"type":"string","description":"文本文件的完整内容（不用 path 时）"}}}`
	} else {
		desc += "支持扩展名：md txt csv tsv json yaml xml html css svg sql toml js ts py go kt java swift c cpp rs sh log ini。"
	}
	return tool{
		name:        "deliver_file",
		description: desc,
		params:      params,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct{ Path, Filename, Content string }
			if err := json.Unmarshal(args, &a); err != nil {
				return ToolResult{}, errors.New("参数格式错误")
			}
			name, data := a.Filename, []byte(a.Content)
			if strings.TrimSpace(a.Path) != "" {
				if r.opts.Sandbox == nil {
					return ToolResult{}, errors.New("没有工作区，请用 filename + content")
				}
				d, rel, err := r.opts.Sandbox.ReadFile(env.bot.ID, a.Path, files.MaxDeliverable)
				if err != nil {
					return ToolResult{}, err
				}
				data = d
				if strings.TrimSpace(name) == "" {
					name = rel[strings.LastIndex(rel, "/")+1:]
				}
			}
			f, err := r.files.SaveDeliverable(ctx, env.userID, name, data)
			switch {
			case errors.Is(err, files.ErrBadName):
				return ToolResult{}, errors.New("文件名不能为空")
			case errors.Is(err, files.ErrUnsupported):
				return ToolResult{}, errors.New("不支持的文件类型，或文件内容与扩展名不符")
			case err != nil:
				return ToolResult{}, err
			}
			return ToolResult{Text: fmt.Sprintf("文件 %s（%d 字节）已准备好，会随你本轮的最终回复一起交付给用户。", f.Name, f.Size),
				Attachments: []store.Attachment{f.Attachment()}}, nil
		},
	}
}
