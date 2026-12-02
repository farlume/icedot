package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func cmdConnector(args []string) error {
	if len(args) == 0 {
		fmt.Print("用法:\n  ice connector list\n  ice connector call <slug> <tool> [json_args]\n")
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("connector list", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var res struct {
			Connectors []struct {
				Slug  string   `json:"slug"`
				Name  string   `json:"name"`
				Tools []string `json:"tools"`
			} `json:"connectors"`
		}
		if err := apiCall(http.MethodGet, cfg.Server+"/api/connectors", cfg.Token, nil, &res); err != nil {
			return err
		}
		for _, c := range res.Connectors {
			fmt.Printf("%s\t%s\ttools=%s\n", c.Slug, c.Name, strings.Join(c.Tools, ","))
		}
		return nil

	case "call":
		fs := flag.NewFlagSet("connector call", flag.ExitOnError)
		cfgPath := configFlag(fs)
		_ = fs.Parse(rest)
		pos := fs.Args()
		if len(pos) < 2 {
			return fmt.Errorf("用法: ice connector call <slug> <tool> [json_args]")
		}
		slug, tool := pos[0], pos[1]
		var rawArgs json.RawMessage = json.RawMessage(`{}`)
		if len(pos) >= 3 && strings.TrimSpace(pos[2]) != "" {
			rawArgs = json.RawMessage(pos[2])
		}
		cfg, err := loadConfig(*cfgPath)
		if err != nil {
			return err
		}
		var res struct {
			OK    bool   `json:"ok"`
			Text  string `json:"text"`
			Error string `json:"error"`
		}
		body := map[string]any{"tool": tool, "arguments": rawArgs}
		if err := apiCall(http.MethodPost, cfg.Server+"/api/connectors/"+url.PathEscape(slug)+"/call", cfg.Token, body, &res); err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("%s", firstNonEmpty(res.Error, res.Text, "调用失败"))
		}
		fmt.Println(res.Text)
		return nil

	default:
		return fmt.Errorf("未知子命令: connector %s", sub)
	}
}
