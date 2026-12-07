package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/farlume/icedot/server/internal/deviceagent"
)

type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ",") }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// =========================================================================
// ice device
// =========================================================================

const deviceUsage = `用法: ice device <子命令>
  ice device list [--json]                  列出所有设备及在线状态、支持的 Provider
  ice device probe [device_id]              通知设备重新探测本地 Agent 与模型列表
  ice device rename <device_id> <新名称>     重命名设备
  ice device remove <device_id>             移除设备
`

func cmdDevice(args []string) error {
	if len(args) == 0 {
		fmt.Print(deviceUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("device list", flag.ExitOnError)
		cfgPath := configFlag(fs)
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var out struct {
			Devices []struct {
				ID           string `json:"id"`
				Name         string `json:"name"`
				Platform     string `json:"platform"`
				Online       bool   `json:"online"`
				CLIEnabled   bool   `json:"cli_enabled"`
				Capabilities *struct {
					Providers []struct {
						ID        string `json:"id"`
						Installed bool   `json:"installed"`
					} `json:"providers"`
				} `json:"capabilities"`
			} `json:"devices"`
		}
		if err := apiCall(http.MethodGet, cfg.Server+"/api/devices", cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out.Devices)
		}
		if len(out.Devices) == 0 {
			fmt.Println("暂无设备。")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t名称\t状态\t平台\t已安装 Agent\tCLI")
		for _, d := range out.Devices {
			st := "离线"
			if d.Online {
				st = "在线"
			}
			var provs []string
			if d.Capabilities != nil {
				for _, p := range d.Capabilities.Providers {
					if p.Installed {
						provs = append(provs, p.ID)
					}
				}
			}
			cliStr := "开启"
			if !d.CLIEnabled {
				cliStr = "关闭"
			}
			mark := ""
			if d.ID == cfg.DeviceID {
				mark = " *"
			}
			fmt.Fprintf(tw, "%s%s\t%s\t%s\t%s\t%s\t%s\n", d.ID, mark, d.Name, st, d.Platform, firstNonEmpty(strings.Join(provs, ","), "-"), cliStr)
		}
		return tw.Flush()

	case "probe":
		fs := flag.NewFlagSet("device probe", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		id := cfg.DeviceID
		if fs.NArg() > 0 {
			id = fs.Arg(0)
		}
		if err := apiCall(http.MethodPost, cfg.Server+"/api/devices/"+url.PathEscape(id)+"/probe", cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ 已向设备 %s 发送能力探测请求\n", id)
		return nil

	case "rename":
		fs := flag.NewFlagSet("device rename", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 2 {
			return errors.New("用法: ice device rename <device_id> <新名称>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		id, name := fs.Arg(0), fs.Arg(1)
		if err := apiCall(http.MethodPatch, cfg.Server+"/api/devices/"+url.PathEscape(id), cfg.Token, map[string]any{"name": name}, nil); err != nil {
			return err
		}
		fmt.Printf("✓ 设备 %s 已改名为「%s」\n", id, name)
		return nil

	case "remove", "rm", "delete":
		fs := flag.NewFlagSet("device remove", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice device remove <device_id>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		id := fs.Arg(0)
		if err := apiCall(http.MethodDelete, cfg.Server+"/api/devices/"+url.PathEscape(id), cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ 已移除设备 %s\n", id)
		return nil

	default:
		fmt.Print(deviceUsage)
		return nil
	}
}

// =========================================================================
// ice agent
// =========================================================================

const agentUsage = `用法: ice agent <子命令>
  ice agent list [--json]
  ice agent show <id|名称> [--json]
  ice agent create --name <名称> [--device <id>] [--provider claude|codex|pi|agy]
                   [--model <模型>] [--dir <工作目录>] [--repo <owner/repo>]
                   [--branch <分支>] [--init <初始化脚本>] [--env K=V]...
                   [--shape <形状>] [--color <#RRGGBB>] [--instructions <设定>]
  ice agent update <id|名称> [--name ...] [--provider ...] [--model ...] [--dir ...] [--env K=V]...
  ice agent delete <id|名称>
  ice agent setup <id|名称> [--follow]
`

func cmdAgent(args []string) error {
	if len(args) == 0 {
		fmt.Print(agentUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("agent list", flag.ExitOnError)
		cfgPath := configFlag(fs)
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var out struct {
			Bots []struct {
				ID           string `json:"id"`
				Name         string `json:"name"`
				DeviceID     string `json:"device_id"`
				DeviceOnline *bool  `json:"device_online"`
				Provider     string `json:"provider"`
				Model        string `json:"model"`
				DeviceDir    string `json:"device_dir"`
				SetupStatus  string `json:"setup_status"`
				Busy         bool   `json:"busy"`
			} `json:"bots"`
		}
		if err := apiCall(http.MethodGet, cfg.Server+"/api/bots", cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out.Bots)
		}
		if len(out.Bots) == 0 {
			fmt.Println("暂无智能体。使用 ice agent create --name <名称> 创建。")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t名称\tProvider\t模型\t状态\t工作目录")
		for _, b := range out.Bots {
			st := "空闲"
			if b.Busy {
				st = "运行中"
			} else if b.SetupStatus == "running" {
				st = "初始化中"
			} else if b.SetupStatus == "failed" {
				st = "初始化失败"
			} else if b.DeviceOnline != nil && !*b.DeviceOnline {
				st = "设备离线"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", b.ID, b.Name, firstNonEmpty(b.Provider, "claude"), firstNonEmpty(b.Model, "默认"), st, firstNonEmpty(b.DeviceDir, "~"))
		}
		return tw.Flush()

	case "show", "get":
		fs := flag.NewFlagSet("agent show", flag.ExitOnError)
		cfgPath := configFlag(fs)
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice agent show <id|名称>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var b map[string]any
		if err := apiCall(http.MethodGet, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0)), cfg.Token, nil, &b); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(b)
		}
		fmt.Printf("ID:        %v\n", b["id"])
		fmt.Printf("名称:      %v\n", b["name"])
		fmt.Printf("设备:      %v\n", b["device_id"])
		fmt.Printf("Provider:  %v\n", b["provider"])
		fmt.Printf("模型:      %v\n", firstNonEmpty(fmt.Sprint(b["model"]), "默认"))
		fmt.Printf("工作目录:  %v\n", firstNonEmpty(fmt.Sprint(b["device_dir"]), "~"))
		if repo, _ := b["github_repo"].(string); repo != "" {
			fmt.Printf("仓库:      %s (分支: %v)\n", repo, firstNonEmpty(fmt.Sprint(b["github_branch"]), "默认"))
		}
		fmt.Printf("初始化状态: %v\n", b["setup_status"])
		return nil

	case "create", "new":
		fs := flag.NewFlagSet("agent create", flag.ExitOnError)
		cfgPath := configFlag(fs)
		name := fs.String("name", "", "智能体名称")
		deviceID := fs.String("device", "", "目标设备 ID（默认当前本机）")
		provider := fs.String("provider", "claude", "Provider: claude | codex | pi | agy")
		model := fs.String("model", "", "模型 ID")
		dir := fs.String("dir", "", "工作目录")
		repo := fs.String("repo", "", "GitHub 仓库（owner/repo 或 URL）")
		branch := fs.String("branch", "", "Git 分支")
		initScript := fs.String("init", "", "初始化脚本")
		shape := fs.String("shape", "round", "头像形状")
		color := fs.String("color", "#3B6FE0", "头像颜色")
		instructions := fs.String("instructions", "", "系统设定")
		var envs stringSlice
		fs.Var(&envs, "env", "环境变量 K=V（可重复传多次）")
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)

		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if strings.TrimSpace(*name) == "" {
			return errors.New("请通过 --name 指定智能体名称")
		}
		dev := firstNonEmpty(*deviceID, cfg.DeviceID)
		envMap := map[string]string{}
		for _, kv := range envs {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || strings.TrimSpace(k) == "" {
				return fmt.Errorf("无效的 --env 参数: %s（应为 KEY=VALUE）", kv)
			}
			envMap[strings.TrimSpace(k)] = v
		}
		payload := map[string]any{
			"name":          strings.TrimSpace(*name),
			"shape":         *shape,
			"color":         *color,
			"device_id":     dev,
			"provider":      *provider,
			"model":         *model,
			"device_dir":    *dir,
			"github_repo":   *repo,
			"github_branch": *branch,
			"init_script":   *initScript,
			"instructions":  *instructions,
		}
		if len(envMap) > 0 {
			payload["env"] = envMap
		}
		var created map[string]any
		if err := apiCall(http.MethodPost, cfg.Server+"/api/bots", cfg.Token, payload, &created); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(created)
		}
		fmt.Printf("✓ 已创建智能体「%v」(%v)\n", created["name"], created["id"])
		if st, _ := created["setup_status"].(string); st == "running" || st == "pending" {
			fmt.Printf("  正在后台执行工作区初始化，可运行 ice agent setup %v --follow 查看日志。\n", created["id"])
		}
		return nil

	case "update":
		fs := flag.NewFlagSet("agent update", flag.ExitOnError)
		cfgPath := configFlag(fs)
		name := fs.String("name", "", "新名称")
		provider := fs.String("provider", "", "Provider: claude | codex | pi | agy")
		model := fs.String("model", "", "模型 ID")
		dir := fs.String("dir", "", "工作目录")
		repo := fs.String("repo", "", "GitHub 仓库")
		branch := fs.String("branch", "", "分支")
		initScript := fs.String("init", "", "初始化脚本")
		instructions := fs.String("instructions", "", "系统设定")
		var envs stringSlice
		fs.Var(&envs, "env", "环境变量 K=V（传入后会整体覆盖）")
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice agent update <id|名称> [选项]")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		patch := map[string]any{}
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "name":
				patch["name"] = *name
			case "provider":
				patch["provider"] = *provider
			case "model":
				patch["model"] = *model
			case "dir":
				patch["device_dir"] = *dir
			case "repo":
				patch["github_repo"] = *repo
			case "branch":
				patch["github_branch"] = *branch
			case "init":
				patch["init_script"] = *initScript
			case "instructions":
				patch["instructions"] = *instructions
			}
		})
		if len(envs) > 0 {
			m := map[string]string{}
			for _, kv := range envs {
				k, v, ok := strings.Cut(kv, "=")
				if !ok {
					return fmt.Errorf("无效的 --env: %s", kv)
				}
				m[strings.TrimSpace(k)] = v
			}
			patch["env"] = m
		}
		var updated map[string]any
		if err := apiCall(http.MethodPatch, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0)), cfg.Token, patch, &updated); err != nil {
			return err
		}
		fmt.Printf("✓ 已更新智能体「%v」(%v)\n", updated["name"], updated["id"])
		return nil

	case "delete", "rm":
		fs := flag.NewFlagSet("agent delete", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice agent delete <id|名称>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err := apiCall(http.MethodDelete, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0)), cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ 已删除智能体 %s\n", fs.Arg(0))
		return nil

	case "setup":
		fs := flag.NewFlagSet("agent setup", flag.ExitOnError)
		cfgPath := configFlag(fs)
		follow := fs.Bool("follow", true, "实时输出初始化日志")
		trigger := fs.Bool("run", false, "重新触发初始化")
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice agent setup <id|名称> [--run] [--follow]")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		id := fs.Arg(0)
		if *trigger {
			if err := apiCall(http.MethodPost, cfg.Server+"/api/bots/"+url.PathEscape(id)+"/setup", cfg.Token, nil, nil); err != nil {
				return err
			}
		}
		if !*follow {
			fmt.Println("✓ 已触发初始化")
			return nil
		}
		return streamSSE(context.Background(), http.MethodGet, cfg.Server+"/api/bots/"+url.PathEscape(id)+"/setup/stream", cfg.Token, nil, "", func(name, data string) {
			switch name {
			case "setup_log":
				var p struct{ Text string }
				if json.Unmarshal([]byte(data), &p) == nil {
					fmt.Print(p.Text)
				}
			case "setup_done":
				var p struct {
					Status string `json:"status"`
					Error  string `json:"error"`
					Dir    string `json:"dir"`
				}
				if json.Unmarshal([]byte(data), &p) == nil {
					if p.Status == "ready" {
						fmt.Printf("\n✓ 初始化完成（目录: %s）\n", p.Dir)
					} else {
						fmt.Printf("\n✗ 初始化失败: %s\n", p.Error)
					}
				}
			}
		})

	default:
		fmt.Print(agentUsage)
		return nil
	}
}

// =========================================================================
// ice chat
// =========================================================================

const chatUsage = `用法: ice chat <子命令>
  ice chat send <agent> "<消息>" [--file <路径>]... [--queue]
  ice chat history <agent> [--limit 30] [--json]
  ice chat attach <agent>
  ice chat stop <agent>
  ice chat new-session <agent>
`

func cmdChat(args []string) error {
	if len(args) == 0 {
		fmt.Print(chatUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "send":
		fs := flag.NewFlagSet("chat send", flag.ExitOnError)
		cfgPath := configFlag(fs)
		queue := fs.Bool("queue", false, "若智能体正忙则排队插队")
		var filesFlag stringSlice
		fs.Var(&filesFlag, "file", "附带本地文件（可重复）")
		_ = fs.Parse(rest)
		if fs.NArg() < 2 {
			return errors.New(`用法: ice chat send <agent> "<消息>" [--file <路径>]`)
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		agentRef := fs.Arg(0)
		text := strings.Join(fs.Args()[1:], " ")

		var attIDs []string
		for _, fp := range filesFlag {
			id, err := uploadUserFile(cfg, fp)
			if err != nil {
				return fmt.Errorf("上传 %s 失败: %w", fp, err)
			}
			attIDs = append(attIDs, id)
		}
		payload, _ := json.Marshal(map[string]any{
			"text":           text,
			"attachment_ids": attIDs,
			"queue":          *queue,
		})
		return streamSSE(context.Background(), http.MethodPost, cfg.Server+"/api/bots/"+url.PathEscape(agentRef)+"/messages", cfg.Token, bytes.NewReader(payload), "application/json", printChatEvent)

	case "attach":
		fs := flag.NewFlagSet("chat attach", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice chat attach <agent>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		return streamSSE(context.Background(), http.MethodGet, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0))+"/stream", cfg.Token, nil, "", printChatEvent)

	case "history", "pull", "messages":
		fs := flag.NewFlagSet("chat history", flag.ExitOnError)
		cfgPath := configFlag(fs)
		limit := fs.Int("limit", 30, "拉取消息条数")
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		agentRef := os.Getenv("ICE_AGENT_ID")
		if fs.NArg() >= 1 {
			agentRef = fs.Arg(0)
		}
		if agentRef == "" {
			return errors.New("用法: ice chat history <agent> [--limit 30]")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var out struct {
			Messages []struct {
				ID        string    `json:"id"`
				Role      string    `json:"role"`
				ToolName  string    `json:"tool_name"`
				Text      string    `json:"text"`
				Status    string    `json:"status"`
				CreatedAt time.Time `json:"created_at"`
			} `json:"messages"`
		}
		u := fmt.Sprintf("%s/api/bots/%s/messages?limit=%d", cfg.Server, url.PathEscape(agentRef), *limit)
		if err := apiCall(http.MethodGet, u, cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out.Messages)
		}
		for _, m := range out.Messages {
			ts := m.CreatedAt.Local().Format("01-02 15:04")
			switch m.Role {
			case "user":
				fmt.Printf("[%s] 你: %s\n", ts, m.Text)
			case "assistant":
				if strings.TrimSpace(m.Text) != "" {
					fmt.Printf("[%s] Agent: %s\n", ts, m.Text)
				}
			case "tool":
				preview := strings.ReplaceAll(strings.TrimSpace(m.Text), "\n", " ")
				if len(preview) > 100 {
					preview = preview[:100] + "…"
				}
				fmt.Printf("[%s] [工具 %s] %s\n", ts, m.ToolName, preview)
			}
		}
		return nil

	case "stop":
		fs := flag.NewFlagSet("chat stop", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice chat stop <agent>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err := apiCall(http.MethodPost, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0))+"/stop", cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Println("✓ 已发送停止指令")
		return nil

	case "new-session", "reset":
		fs := flag.NewFlagSet("chat new-session", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice chat new-session <agent>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err := apiCall(http.MethodPost, cfg.Server+"/api/bots/"+url.PathEscape(fs.Arg(0))+"/new_session", cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Println("✓ 已开启新会话")
		return nil

	default:
		fmt.Print(chatUsage)
		return nil
	}
}

func printChatEvent(name, data string) {
	switch name {
	case "text_delta":
		var p struct {
			Delta string `json:"delta"`
		}
		if json.Unmarshal([]byte(data), &p) == nil {
			fmt.Print(p.Delta)
		}
	case "tool_call":
		var p struct {
			ToolCall struct {
				Name string `json:"name"`
			} `json:"tool_call"`
		}
		if json.Unmarshal([]byte(data), &p) == nil {
			fmt.Fprintf(os.Stderr, "\n▸ 调用工具: %s\n", p.ToolCall.Name)
		}
	case "queued":
		fmt.Println("✓ 消息已排队，等待当前轮次结束。")
	case "error":
		var p struct {
			Message string `json:"message"`
		}
		if json.Unmarshal([]byte(data), &p) == nil && p.Message != "" {
			fmt.Fprintf(os.Stderr, "\n✗ 错误: %s\n", p.Message)
		}
	case "done":
		fmt.Println()
	}
}

// =========================================================================
// ice schedule
// =========================================================================

const scheduleUsage = `用法: ice schedule <子命令>
  ice schedule list [--agent <agent>] [--json]
  ice schedule create [--agent <agent>] --prompt "<任务内容>"
                      (--cron "0 9 * * *" | --every 60m | --in 30m | --at "2026-12-01 09:00")
                      [--tz Asia/Shanghai] [--max-runs N]
  ice schedule delete <sch_xxx>
`

func cmdSchedule(args []string) error {
	if len(args) == 0 {
		fmt.Print(scheduleUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("schedule list", flag.ExitOnError)
		cfgPath := configFlag(fs)
		agentRef := fs.String("agent", "", "只看某个智能体的定时任务")
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		endpoint := cfg.Server + "/api/schedules"
		if strings.TrimSpace(*agentRef) != "" {
			endpoint = cfg.Server + "/api/bots/" + url.PathEscape(strings.TrimSpace(*agentRef)) + "/tasks"
		}
		var out struct {
			Schedules []struct {
				ID         string `json:"id"`
				BotID      string `json:"bot_id"`
				BotName    string `json:"bot_name"`
				Prompt     string `json:"prompt"`
				NextText   string `json:"next_text"`
				RepeatText string `json:"repeat_text"`
				Runs       int    `json:"runs"`
			} `json:"schedules"`
		}
		if err := apiCall(http.MethodGet, endpoint, cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out.Schedules)
		}
		if len(out.Schedules) == 0 {
			fmt.Println("暂无生效中的定时任务。")
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t智能体\t下次运行\t周期\t任务内容")
		for _, sc := range out.Schedules {
			p := strings.ReplaceAll(sc.Prompt, "\n", " ")
			if len([]rune(p)) > 48 {
				p = string([]rune(p)[:48]) + "…"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", sc.ID, firstNonEmpty(sc.BotName, sc.BotID), sc.NextText, sc.RepeatText, p)
		}
		return tw.Flush()

	case "create", "new", "add":
		fs := flag.NewFlagSet("schedule create", flag.ExitOnError)
		cfgPath := configFlag(fs)
		agentRef := fs.String("agent", os.Getenv("ICE_AGENT_ID"), "智能体 ID 或名称（在 agent 回合内自动默认当前智能体）")
		prompt := fs.String("prompt", "", "定时触发时发给智能体的消息")
		cronExpr := fs.String("cron", "", `5 位 cron 表达式，如 "0 9 * * *"`)
		every := fs.String("every", "", "重复间隔，如 30m / 2h / 24h")
		inStr := fs.String("in", "", "延迟多久执行，如 15m / 1h")
		atStr := fs.String("at", "", `指定时间，如 "2026-12-01 09:00"`)
		tz := fs.String("tz", "", "时区，如 Asia/Shanghai")
		maxRuns := fs.Int("max-runs", 0, "最多执行次数（0 表示不限）")
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)

		if strings.TrimSpace(*agentRef) == "" {
			return errors.New("请通过 --agent 指定智能体 ID 或名称")
		}
		if strings.TrimSpace(*prompt) == "" {
			return errors.New("请通过 --prompt 指定任务内容")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		body := map[string]any{
			"prompt":    *prompt,
			"cron_expr": *cronExpr,
			"at":        *atStr,
			"timezone":  *tz,
			"max_runs":  *maxRuns,
		}
		if *every != "" {
			m, err := parseMinutes(*every)
			if err != nil {
				return fmt.Errorf("无效的 --every: %w", err)
			}
			body["every_minutes"] = m
		}
		if *inStr != "" {
			m, err := parseMinutes(*inStr)
			if err != nil {
				return fmt.Errorf("无效的 --in: %w", err)
			}
			body["in_minutes"] = m
		}
		var created map[string]any
		u := cfg.Server + "/api/bots/" + url.PathEscape(strings.TrimSpace(*agentRef)) + "/tasks"
		if err := apiCall(http.MethodPost, u, cfg.Token, body, &created); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(created)
		}
		fmt.Printf("✓ 已创建定时任务 %v（下次运行: %v，周期: %v）\n", created["id"], created["next_text"], created["repeat_text"])
		return nil

	case "delete", "rm", "cancel":
		fs := flag.NewFlagSet("schedule delete", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice schedule delete <sch_xxx>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err := apiCall(http.MethodDelete, cfg.Server+"/api/schedules/"+url.PathEscape(fs.Arg(0)), cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Printf("✓ 已取消定时任务 %s\n", fs.Arg(0))
		return nil

	default:
		fmt.Print(scheduleUsage)
		return nil
	}
}

func parseMinutes(s string) (int, error) {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	mins := int(d.Minutes())
	if mins <= 0 {
		return 0, errors.New("时间必须大于等于 1 分钟")
	}
	return mins, nil
}

// =========================================================================
// ice file
// =========================================================================

const fileUsage = `用法: ice file <子命令>
  ice file send <本地路径> [--name <文件名>] [--turn <turn_id>]   在当前智能体回合中发送文件给用户
  ice file upload <本地路径>                                      上传文件并返回 file_id
  ice file download <file_id> [-o <输出路径>]                     下载平台文件
`

func cmdFile(args []string) error {
	if len(args) == 0 {
		fmt.Print(fileUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "send":
		fs := flag.NewFlagSet("file send", flag.ExitOnError)
		cfgPath := configFlag(fs)
		turnID := fs.String("turn", firstNonEmpty(os.Getenv("ICE_TURN_ID"), os.Getenv("ICE_CURRENT_TURN_ID")), "当前回合 ID（在智能体执行中自动注入）")
		name := fs.String("name", "", "显示给用户的文件名")
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice file send <本地路径>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if strings.TrimSpace(*turnID) == "" {
			// Outside a turn: fall back to normal upload.
			id, err := uploadUserFile(cfg, fs.Arg(0))
			if err != nil {
				return err
			}
			fmt.Printf("✓ 已上传文件 (file_id: %s)\n", id)
			return nil
		}
		msg, err := deviceagent.SendFile(cfg, *turnID, fs.Arg(0), *name)
		if err != nil {
			return err
		}
		fmt.Println(msg)
		return nil

	case "upload":
		fs := flag.NewFlagSet("file upload", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice file upload <本地路径>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		id, err := uploadUserFile(cfg, fs.Arg(0))
		if err != nil {
			return err
		}
		fmt.Println(id)
		return nil

	case "download":
		fs := flag.NewFlagSet("file download", flag.ExitOnError)
		cfgPath := configFlag(fs)
		outPath := fs.String("o", "", "输出文件路径")
		_ = fs.Parse(rest)
		if fs.NArg() < 1 {
			return errors.New("用法: ice file download <file_id> [-o <路径>]")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		fid := fs.Arg(0)
		req, err := http.NewRequest(http.MethodGet, cfg.Server+"/api/files/"+url.PathEscape(fid), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("下载失败: %s", resp.Status)
		}
		dst := strings.TrimSpace(*outPath)
		if dst == "" {
			dst = fid
		}
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, resp.Body); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Printf("✓ 已下载到 %s\n", dst)
		return nil

	default:
		fmt.Print(fileUsage)
		return nil
	}
}

func uploadUserFile(cfg deviceagent.Config, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, f); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, cfg.Server+"/api/uploads", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("上传失败 (%s): %s", resp.Status, string(b))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// =========================================================================
// ice github
// =========================================================================

const githubUsage = `用法: ice github <子命令>
  ice github status        查看 GitHub 连接状态
  ice github repos [--q]   列出可访问的 GitHub 仓库
`

func cmdGitHub(args []string) error {
	if len(args) == 0 {
		fmt.Print(githubUsage)
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "status":
		fs := flag.NewFlagSet("github status", flag.ExitOnError)
		cfgPath := configFlag(fs)
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var out map[string]any
		if err := apiCall(http.MethodGet, cfg.Server+"/api/github/status", cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out)
		}
		if conn, _ := out["connected"].(bool); conn {
			fmt.Printf("✓ 已连接 GitHub (@%v)\n", out["username"])
		} else {
			fmt.Println("未连接 GitHub（可在 Ice App「我的」页面连接）")
		}
		return nil

	case "repos", "list":
		fs := flag.NewFlagSet("github repos", flag.ExitOnError)
		cfgPath := configFlag(fs)
		q := fs.String("q", "", "按关键字过滤")
		asJSON := fs.Bool("json", false, "JSON 输出")
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		u := cfg.Server + "/api/github/repos"
		if *q != "" {
			u += "?q=" + url.QueryEscape(*q)
		}
		var out struct {
			Repos []struct {
				FullName      string `json:"full_name"`
				Private       bool   `json:"private"`
				DefaultBranch string `json:"default_branch"`
				Description   string `json:"description"`
			} `json:"repos"`
		}
		if err := apiCall(http.MethodGet, u, cfg.Token, nil, &out); err != nil {
			return err
		}
		if *asJSON {
			return printJSON(out.Repos)
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "仓库\t可见性\t默认分支\t简介")
		for _, r := range out.Repos {
			vis := "public"
			if r.Private {
				vis = "private"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.FullName, vis, r.DefaultBranch, r.Description)
		}
		return tw.Flush()

	default:
		fmt.Print(githubUsage)
		return nil
	}
}
