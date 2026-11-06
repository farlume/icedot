package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"icedot.local/server/internal/skills"
)

// enabledSkill looks a skill up among the ones this bot may use, re-reading
// the bot's setting so a change made mid-conversation applies at once.
func (r *Runner) enabledSkill(ctx context.Context, env toolEnv, name string) (*skills.Skill, error) {
	enabled := env.bot.EnabledSkills
	if fresh, err := r.store.Bot(ctx, env.bot.UserID, env.bot.ID); err == nil {
		enabled = fresh.EnabledSkills
	}
	name = strings.TrimSpace(name)
	list := r.opts.Skills.Resolve(enabled)
	for _, s := range list {
		if s.Name == name {
			return s, nil
		}
	}
	return nil, fmt.Errorf("没有名为 %q 的可用技能（可用：%s）", name, strings.Join(skills.Names(list), ", "))
}

func (r *Runner) skillTools() []tool {
	return []tool{
		{
			name:        "load_skill",
			description: "读取一个技能的完整说明。用户的请求与系统提示「技能」列表中的某项相符时，先调用它，再按说明做事。",
			params:      `{"type":"object","properties":{"name":{"type":"string","description":"技能名，如 travel-planner"}},"required":["name"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Name string }
				_ = json.Unmarshal(args, &a)
				s, err := r.enabledSkill(ctx, env, a.Name)
				if err != nil {
					return ToolResult{}, err
				}
				var b strings.Builder
				fmt.Fprintf(&b, "# 技能：%s（%s）\n", s.Name, s.Title)
				if r.opts.Sandbox != nil {
					fmt.Fprintf(&b, "技能目录（只读）：/skills/%s\n", s.Folder())
				}
				b.WriteString("\n" + s.Body)
				if len(s.Files) > 0 {
					b.WriteString("\n\n---\n该技能附带的文件（需要时用 read_skill_file 读取）：\n")
					for _, f := range s.Files {
						b.WriteString("- " + f + "\n")
					}
				}
				return ToolResult{Text: b.String()}, nil
			},
		},
		{
			name:        "read_skill_file",
			description: "读取技能附带的文件（模板、参考资料等）。只能读 load_skill 结果里列出的文件。",
			params:      `{"type":"object","properties":{"name":{"type":"string","description":"技能名"},"path":{"type":"string","description":"文件的相对路径，如 template.md"}},"required":["name","path"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Name, Path string }
				_ = json.Unmarshal(args, &a)
				s, err := r.enabledSkill(ctx, env, a.Name)
				if err != nil {
					return ToolResult{}, err
				}
				text, err := s.ReadFile(a.Path)
				if err != nil {
					return ToolResult{}, err
				}
				return ToolResult{Text: text}, nil
			},
		},
	}
}
