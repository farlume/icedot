package main

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func cmdMemory(args []string) error {
	if len(args) == 0 {
		fmt.Print("用法:\n  ice memory list [--agent <id>]\n  ice memory add [--agent <id>] <内容>\n  ice memory delete [--agent <id>] <memory_id>\n")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("memory list", flag.ExitOnError)
		cfgPath := configFlag(fs)
		agent := fs.String("agent", os.Getenv("ICE_AGENT_ID"), "助理 ID 或名称")
		_ = fs.Parse(rest)
		if strings.TrimSpace(*agent) == "" {
			return fmt.Errorf("请指定 --agent 或在助理对话环境内运行")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var res struct {
			Memories []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"memories"`
		}
		if err := apiCall(http.MethodGet, cfg.Server+"/api/bots/"+url.PathEscape(*agent)+"/memories", cfg.Token, nil, &res); err != nil {
			return err
		}
		for _, m := range res.Memories {
			fmt.Printf("%s\t%s\n", m.ID, m.Content)
		}
		return nil

	case "add":
		fs := flag.NewFlagSet("memory add", flag.ExitOnError)
		cfgPath := configFlag(fs)
		agent := fs.String("agent", os.Getenv("ICE_AGENT_ID"), "助理 ID 或名称")
		_ = fs.Parse(rest)
		content := strings.TrimSpace(strings.Join(fs.Args(), " "))
		if strings.TrimSpace(*agent) == "" || content == "" {
			return fmt.Errorf("用法: ice memory add [--agent <id>] <记忆内容>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var created struct {
			ID string `json:"id"`
		}
		if err := apiCall(http.MethodPost, cfg.Server+"/api/bots/"+url.PathEscape(*agent)+"/memories", cfg.Token, map[string]any{"content": content}, &created); err != nil {
			return err
		}
		fmt.Printf("✓ 已存入长期记忆 (%s)\n", created.ID)
		return nil

	case "delete", "rm":
		fs := flag.NewFlagSet("memory delete", flag.ExitOnError)
		cfgPath := configFlag(fs)
		agent := fs.String("agent", os.Getenv("ICE_AGENT_ID"), "助理 ID 或名称")
		_ = fs.Parse(rest)
		pos := fs.Args()
		if strings.TrimSpace(*agent) == "" || len(pos) < 1 {
			return fmt.Errorf("用法: ice memory delete [--agent <id>] <memory_id>")
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		if err := apiCall(http.MethodDelete, cfg.Server+"/api/bots/"+url.PathEscape(*agent)+"/memories/"+url.PathEscape(pos[0]), cfg.Token, nil, nil); err != nil {
			return err
		}
		fmt.Println("✓ 已删除长期记忆")
		return nil

	default:
		return fmt.Errorf("未知子命令: memory %s", sub)
	}
}
