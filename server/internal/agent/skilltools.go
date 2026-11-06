package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

// enabledSkill looks a skill up among the ones this bot may use, re-reading
// the bot's setting so a change made mid-conversation applies at once.
func (r *Runner) enabledSkill(ctx context.Context, env toolEnv, name string) (*skills.Skill, error) {
	enabled := env.bot.EnabledSkills
	if fresh, err := r.store.Bot(ctx, env.bot.UserID, env.bot.ID); err == nil {
		enabled = fresh.EnabledSkills
	}
	name = strings.TrimSpace(name)
	list := r.opts.Skills.For(env.bot.UserID).Resolve(enabled)
	for _, s := range list {
		if s.Name == name {
			return s, nil
		}
	}
	return nil, fmt.Errorf("没有名为 %q 的可用技能（可用：%s）", name, strings.Join(skills.Names(list), ", "))
}

const installHelp = `安装一个 Agent Skills 规范的技能（文件夹里有 SKILL.md），装好后这位用户的所有 bot 都能用。只在用户明确要求安装、添加或创建技能时调用。
两种来源（二选一）：
- github：GitHub 上的技能，如 "anthropics/skills"、"owner/repo/skills/xxx" 或 https://github.com/owner/repo/tree/main/路径；仓库里有多个技能时用 skill 指定名字。
- path：你在工作区里写好的技能目录，如 "my-skills/xxx"。自己写技能时：建目录 <name>/，写 <name>/SKILL.md，开头是 YAML front matter（name 与目录同名，只用小写字母、数字和单个连字符；description 写清做什么、什么时候用，不超过 1024 字；可选 metadata.title 作为中文显示名），正文写步骤；脚本放 scripts/，参考资料放 references/，模板放 assets/，正文里用相对路径（如 scripts/run.py）引用它们，不要写 /workspace、/skills、/user-skills 这类绝对路径——安装后的位置由 load_skill 告诉你。`

func (r *Runner) skillTools() []tool {
	ts := []tool{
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
					fmt.Fprintf(&b, "技能目录（只读）：%s。说明里的相对路径都相对这个目录，例如 scripts/x.py 要写成 %s/scripts/x.py。\n", s.Root(), s.Root())
				}
				if s.Compatibility != "" {
					b.WriteString("运行要求：" + s.Compatibility + "\n")
				}
				b.WriteString("\n" + s.Body)
				if len(s.Files) > 0 {
					b.WriteString("\n\n---\n该技能附带的文件（文本文件可用 read_skill_file 读取）：\n")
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
			params:      `{"type":"object","properties":{"name":{"type":"string","description":"技能名"},"path":{"type":"string","description":"文件的相对路径，如 references/guide.md"}},"required":["name","path"]}`,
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
	if !r.opts.Skills.CanInstall() {
		return ts
	}
	return append(ts,
		tool{
			name:        "install_skill",
			description: installHelp,
			params:      `{"type":"object","properties":{"github":{"type":"string","description":"GitHub 仓库或目录地址"},"path":{"type":"string","description":"工作区里的技能目录"},"skill":{"type":"string","description":"仓库里有多个技能时，要安装的那个的名字"}}}`,
			run:         r.installSkill,
		},
		tool{
			name:        "uninstall_skill",
			description: "删除用户安装的技能（内置技能不能删）。只在用户明确要求时调用。",
			params:      `{"type":"object","properties":{"name":{"type":"string","description":"技能名"}},"required":["name"]}`,
			run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
				var a struct{ Name string }
				_ = json.Unmarshal(args, &a)
				if err := r.opts.Skills.Remove(env.bot.UserID, strings.TrimSpace(a.Name)); err != nil {
					if errors.Is(err, skills.ErrNotFound) {
						return ToolResult{}, fmt.Errorf("没有安装名为 %q 的技能", a.Name)
					}
					return ToolResult{}, err
				}
				return ToolResult{Text: "已删除技能 " + a.Name}, nil
			},
		},
	)
}

func (r *Runner) installSkill(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
	var a struct{ GitHub, Path, Skill string }
	if err := json.Unmarshal(args, &a); err != nil {
		return ToolResult{}, err
	}
	a.GitHub, a.Path, a.Skill = strings.TrimSpace(a.GitHub), strings.TrimSpace(a.Path), strings.TrimSpace(a.Skill)
	var src, from string
	switch {
	case a.GitHub != "" && a.Path != "":
		return ToolResult{}, errors.New("github 和 path 只能填一个")
	case a.GitHub != "":
		g, err := skills.ParseGitHub(a.GitHub)
		if err != nil {
			return ToolResult{}, err
		}
		tmp, err := os.MkdirTemp("", "icedot-skill-")
		if err != nil {
			return ToolResult{}, err
		}
		defer os.RemoveAll(tmp)
		root, err := g.Fetch(ctx, nil, tmp)
		if err != nil {
			return ToolResult{}, err
		}
		if src, err = skills.Pick(root, a.Skill); err != nil {
			return ToolResult{}, err
		}
		from = "GitHub " + g.String()
	case a.Path != "":
		hp, ok := r.opts.Sandbox.(interface {
			HostPath(botID, rel string) (string, error)
		})
		if !ok {
			return ToolResult{}, errors.New("没有工作区，只能从 GitHub 安装")
		}
		dir, err := hp.HostPath(env.bot.ID, a.Path)
		if err != nil {
			return ToolResult{}, err
		}
		if src, err = skills.Pick(dir, a.Skill); err != nil {
			return ToolResult{}, err
		}
		from = "工作区 " + a.Path
	default:
		return ToolResult{}, errors.New("请提供 github 或 path")
	}

	s, err := r.opts.Skills.Install(env.bot.UserID, src)
	if err != nil {
		return ToolResult{}, err
	}
	// A bot with an explicit skill list gets the new skill switched on.
	if fresh, err := r.store.Bot(ctx, env.bot.UserID, env.bot.ID); err == nil && fresh.EnabledSkills != nil && !slices.Contains(*fresh.EnabledSkills, s.Name) {
		list := append(slices.Clone(*fresh.EnabledSkills), s.Name)
		r.store.UpdateBot(ctx, env.bot.UserID, env.bot.ID, store.BotPatch{Skills: &list})
	}
	text := fmt.Sprintf("已安装技能 %s（%s），来源：%s。\n描述：%s\n", s.Name, s.Title, from, s.Description)
	if r.opts.Sandbox != nil {
		text += "安装位置（容器内，只读）：" + s.Root() + "\n"
	}
	text += "现在就可以用 load_skill 加载它。"
	for _, abs := range []string{"/workspace/", "/user-skills/", "/skills/"} {
		if strings.Contains(s.Body, abs) {
			text += "\n注意：SKILL.md 正文里写了 " + abs + " 开头的绝对路径，换个环境就会失效；建议改成相对技能目录的路径（如 scripts/xxx.py）后重新安装。"
			break
		}
	}
	if s.Compatibility != "" {
		text += "\n运行要求：" + s.Compatibility + "（如果和你的环境不符，告诉用户哪些部分可能用不了）"
	}
	return ToolResult{Text: text}, nil
}
