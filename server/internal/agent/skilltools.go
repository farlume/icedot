package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"icedot.local/server/internal/ids"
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
	list := r.usableSkills(env.bot, enabled)
	for _, s := range list {
		if s.Name == name {
			return s, nil
		}
	}
	return nil, fmt.Errorf("没有名为 %q 的可用技能（可用：%s）", name, strings.Join(skills.Names(list), ", "))
}

// usableSkills is the bot's enabled skills minus those that need a tool this
// server does not offer (e.g. generate_video without a video model).
func (r *Runner) usableSkills(bot *store.Bot, enabled *[]string) []*skills.Skill {
	have := map[string]bool{}
	for _, t := range r.tools(bot) {
		have[t.name] = true
	}
	var out []*skills.Skill
	for _, s := range r.opts.Skills.For(bot.UserID).Resolve(enabled) {
		ok := true
		for _, t := range s.AllowedTools {
			// Only tool names count; spec patterns such as "Bash(git:*)" are other agents' tools.
			if isToolName(t) && !have[t] {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, s)
		}
	}
	return out
}

func isToolName(s string) bool {
	for _, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

const installHelp = `把一个 Agent Skills 规范的技能（文件夹里有 SKILL.md）提交给用户确认安装；用户在界面上点「安装」后才生效，之后这位用户的所有 bot 都能用。只在用户明确要求安装、添加或创建技能时调用。
path 是工作区里的目录：
- 别人的技能：先用 run_command 下载到工作区（如 git clone --depth 1 https://github.com/owner/repo tmp/repo，或 curl 下载压缩包解压），再把技能所在目录（或整个仓库目录，配合 skill 参数指定名字）交给本工具。
- 自己写技能：建目录 <name>/，写 <name>/SKILL.md，开头是 YAML front matter（name 与目录同名，只用小写字母、数字和单个连字符；description 写清做什么、什么时候用，不超过 1024 字；可选 metadata.title 作为中文显示名），正文写步骤；脚本放 scripts/，参考资料放 references/，模板放 assets/，正文里用相对路径（如 scripts/run.py）引用，不要写 /workspace、/skills、/user-skills 这类绝对路径。先自测脚本再提交。`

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
				b.WriteString(r.connectorSection(ctx, env, s))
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
			params:      `{"type":"object","properties":{"path":{"type":"string","description":"工作区里的技能目录（或包含多个技能的仓库目录）"},"skill":{"type":"string","description":"目录里有多个技能时，要安装的那个的名字"}},"required":["path"]}`,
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
	var a struct{ Path, Skill string }
	if err := json.Unmarshal(args, &a); err != nil {
		return ToolResult{}, err
	}
	a.Path, a.Skill = strings.TrimSpace(a.Path), strings.TrimSpace(a.Skill)
	if a.Path == "" {
		return ToolResult{}, errors.New("请提供工作区里的技能目录 path")
	}
	hp, ok := r.opts.Sandbox.(interface {
		HostPath(botID, rel string) (string, error)
	})
	if !ok {
		return ToolResult{}, errors.New("没有工作区，无法安装技能")
	}
	dir, err := hp.HostPath(env.bot.ID, a.Path)
	if err != nil {
		return ToolResult{}, err
	}
	src, err := skills.Pick(dir, a.Skill)
	if err != nil {
		return ToolResult{}, err
	}
	id := ids.New("ap")
	st, err := r.opts.Skills.Stage(env.bot.UserID, id, src)
	if err != nil {
		return ToolResult{}, err
	}
	s := st.Skill
	rel := strings.TrimPrefix(strings.TrimPrefix(src, dir), string(os.PathSeparator))
	from := "工作区 " + strings.TrimSuffix(a.Path, "/")
	if rel != "" {
		from += "/" + filepath.ToSlash(rel)
	}
	// The workspace root: dir minus the relative path the bot gave.
	wsRoot := strings.TrimSuffix(dir, filepath.FromSlash(strings.Trim(path.Clean("/"+strings.TrimPrefix(a.Path, "/workspace")), "/")))
	if origin := gitOrigin(src, strings.TrimSuffix(wsRoot, string(os.PathSeparator))); origin != "" {
		from = origin
	}
	text := fmt.Sprintf("已把技能 %s（%s）提交给用户确认。用户在界面上点「安装」后才会生效；不要重复提交，请告诉用户在上方确认。", s.Name, s.Title)
	for _, abs := range []string{"/workspace/", "/user-skills/", "/skills/"} {
		if strings.Contains(s.Body, abs) {
			text += "\n注意：SKILL.md 正文里写了 " + abs + " 开头的绝对路径，换个环境就会失效；建议改成相对技能目录的路径（如 scripts/xxx.py）后重新提交。"
			break
		}
	}
	return ToolResult{Text: text, Approval: &store.Approval{
		ID: id, Kind: "install_skill", Status: store.ApprovalPending,
		Skill: &store.SkillInfo{
			Name: s.Name, Title: s.Title, Description: s.Description,
			Compatibility: s.Compatibility, License: s.License,
			From: from, Files: append([]string{"SKILL.md"}, s.Files...), Replaces: st.Replaces, Connects: connectHosts(s),
		},
	}}, nil
}

// connectHosts lists the hosts a skill's MCP servers live on.
func connectHosts(s *skills.Skill) []string {
	if s.Connector == nil {
		return nil
	}
	var out []string
	for _, srv := range s.Connector.Servers {
		if !slices.Contains(out, srv.Host) {
			out = append(out, srv.Host)
		}
	}
	return out
}

// gitOrigin returns the remote URL when src sits in a git checkout at or
// below top (for showing the user where a skill came from).
func gitOrigin(src, top string) string {
	for d := src; strings.HasPrefix(d, top); d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, ".git", "config")); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.TrimSpace(k) == "url" {
					return strings.TrimSpace(v)
				}
			}
			return ""
		}
		if d == top {
			break
		}
	}
	return ""
}

// ErrApprovalDone is returned when an approval was already decided.
var ErrApprovalDone = errors.New("这项请求已经处理过了")

// ResolveApproval applies the user's decision on a pending approval and
// returns the updated tool message.
func (r *Runner) ResolveApproval(ctx context.Context, userID, id string, approve bool) (*store.Message, error) {
	m, err := r.store.MessageByApproval(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	ap := m.Approval
	if ap.Status != store.ApprovalPending {
		return m, ErrApprovalDone
	}
	switch ap.Kind {
	case "mcp_call":
		return r.resolveToolCall(ctx, m, approve)
	case "update_instructions":
		return r.resolveInstructions(ctx, userID, m, approve)
	}
	name := ""
	if ap.Skill != nil {
		name = ap.Skill.Name
	}
	switch {
	case !approve:
		r.opts.Skills.Discard(userID, id)
		ap.Status = store.ApprovalRejected
		m.Text = "用户拒绝安装技能 " + name + "。"
	default:
		s, err := r.opts.Skills.Commit(userID, id)
		if err != nil {
			ap.Status, ap.Error = store.ApprovalFailed, err.Error()
			m.Text = "技能 " + name + " 安装失败：" + err.Error()
			break
		}
		ap.Status = store.ApprovalApproved
		m.Text = fmt.Sprintf("用户已确认，技能 %s（%s）已安装，可以用 load_skill 使用。", s.Name, s.Title)
		// A bot with an explicit skill list gets the new skill switched on.
		if b, err := r.store.Bot(ctx, userID, m.BotID); err == nil && b.EnabledSkills != nil && !slices.Contains(*b.EnabledSkills, s.Name) {
			list := append(slices.Clone(*b.EnabledSkills), s.Name)
			r.store.UpdateBot(ctx, userID, b.ID, store.BotPatch{Skills: &list})
		}
	}
	if err := r.store.UpdateMessage(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// resolveToolCall hands the user's decision to the tool waiting for it. A
// request whose turn has ended (stopped, restarted) can no longer run.
func (r *Runner) resolveToolCall(ctx context.Context, m *store.Message, approve bool) (*store.Message, error) {
	r.mu.Lock()
	ch := r.waiters[m.Approval.ID]
	r.mu.Unlock()
	ap := m.Approval
	switch {
	case ch == nil:
		ap.Status, ap.Error = store.ApprovalFailed, "这次请求已经失效（回复已结束）"
		m.Text = "没有得到用户确认，操作没有执行。"
	case approve:
		ap.Status = store.ApprovalApproved
		m.Text = "用户已允许，正在执行……"
	default:
		ap.Status = store.ApprovalRejected
		m.Text = "用户拒绝了这个操作，没有执行。"
	}
	if err := r.store.UpdateMessage(ctx, m); err != nil {
		return nil, err
	}
	if ch != nil {
		select {
		case ch <- approve:
		default:
		}
	}
	return m, nil
}
