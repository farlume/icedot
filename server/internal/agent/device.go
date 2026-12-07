package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/farlume/icedot/server/internal/device"
	"github.com/farlume/icedot/server/internal/ids"
	"github.com/farlume/icedot/server/internal/store"
)

// deviceSilence is how long a turn or setup may go without any event or alive
// heartbeat from the device before it is given up.
var deviceSilence = 90 * time.Second

type deviceError string

func (e deviceError) Error() string { return string(e) }

const (
	errDeviceOffline = deviceError("设备不在线，消息没有送达。请确认电脑开着并且 ice daemon 在运行。")
	errDeviceLost    = deviceError("和设备的连接断了，这次回复没有完成。")
	errDeviceGone    = deviceError("这个智能体绑定的设备已被移除。")
	errNoDevice      = deviceError("这个智能体还没有绑定设备。")
)

const deviceSystemPrompt = `你正在通过 Ice 被远程使用：用户在手机上给你发消息，看不到这台电脑的屏幕，也没法在终端里回答确认提示。
- 你在 Ice 里的名字是「%s」。回复要简洁，适合在手机上读；不要贴大段命令输出，说结论和关键的几行。
- 本机已安装命令行工具 ice（当前环境变量已注入 ICE_AGENT_ID、ICE_TURN_ID、ICE_DEVICE_ID）：
  - 把本机文件/截图/日志发给用户时，运行：ice file send <文件路径>（Claude Code 也可以直接用 %s）。
  - 创建定时任务（如每天/定时执行某事）：ice schedule create --cron "0 9 * * *" --prompt "..." 或 --in 30m --prompt "..."；查看：ice schedule list；取消：ice schedule delete <id>。
  - 记住用户的长期偏好、背景或重要事项（跨会话持久生效）：ice memory add "<内容>"；查看已有记忆：ice memory list。
  - 查看或管理其他智能体与会话：ice agent list / ice chat history <agent> / ice chat send <agent> "..."。
- 用户随消息发来的文件已经保存在这台电脑上，路径写在消息里，直接读取。
- 某个操作因为权限被拒绝时，告诉用户是哪条命令或哪个文件被拒绝，不要换着花样重试。`

func deviceSystem(bot *store.Bot, memories []*store.Memory, conns []*store.Connector) string {
	s := fmt.Sprintf(deviceSystemPrompt, bot.Name, device.SendFileTool)
	if in := strings.TrimSpace(bot.Instructions); in != "" {
		s += "\n\n# 用户给你的设定\n" + in
	}
	if len(memories) > 0 {
		var lines []string
		for _, m := range memories {
			if c := strings.TrimSpace(m.Content); c != "" {
				lines = append(lines, "- "+c)
			}
		}
		if len(lines) > 0 {
			s += "\n\n# 长期记忆（跨会话持久有效）\n" + strings.Join(lines, "\n")
		}
	}
	if len(conns) > 0 {
		var lines []string
		for _, c := range conns {
			toolsStr := ""
			if len(c.Tools) > 0 {
				toolsStr = "（工具：" + strings.Join(c.Tools, ", ") + "）"
			}
			lines = append(lines, fmt.Sprintf("- %s (slug=%s)%s", c.Name, c.Slug, toolsStr))
		}
		s += "\n\n# 已连接的外部服务（连接器）\n" +
			"以下外部服务已授权，可直接调用对应 MCP 工具；若当前引擎未暴露 MCP 工具，可通过命令调用：`ice connector call <slug> <tool> '<json参数>'`（例如 `ice connector call notion notion-search '{\"query\":\"...\"}'`）：\n" +
			strings.Join(lines, "\n")
	}
	return s
}

func devicePrompt(msgs []*store.Message) (string, []device.FileRef) {
	var texts []string
	var refs []device.FileRef
	for _, m := range msgs {
		if t := strings.TrimSpace(m.Text); t != "" {
			texts = append(texts, t)
		}
		for _, a := range m.Attachments {
			refs = append(refs, device.FileRef{ID: a.ID, Name: a.Name, Mime: a.Mime, Size: a.Size})
		}
	}
	prompt := strings.Join(texts, "\n\n")
	if prompt == "" && len(refs) > 0 {
		prompt = "（用户只发来了文件）"
	}
	return prompt, refs
}

func (r *Runner) runDevice(ctx context.Context, t *turn, userID string, bot *store.Bot, first *store.Message) (err error) {
	defer func() {
		t.closeQueueNow()
		if _, ferr := r.flushQueue(ctx, t); ferr != nil {
			err = errors.Join(err, ferr)
		}
	}()
	pending := []*store.Message{first}
	for {
		if err := r.deviceTurn(ctx, t, userID, bot, pending); err != nil {
			return err
		}
		if t.closeQueue() {
			return nil
		}
		if pending, err = r.flushQueueMsgs(ctx, t); err != nil {
			return err
		}
	}
}

func (r *Runner) deviceTurn(ctx context.Context, t *turn, userID string, bot *store.Bot, pending []*store.Message) (err error) {
	bg := context.WithoutCancel(ctx)
	fresh, err := r.store.Bot(ctx, userID, bot.ID)
	if err != nil {
		return err
	}

	type call struct {
		name  string
		began time.Time
	}
	var (
		cur       *store.Message
		curBegan  time.Time
		last      *store.Message
		prev      *store.Message
		saved     time.Time
		calls     = map[string]call{}
		order     []string
		delivered []store.Attachment
	)
	open := func() error {
		if cur != nil {
			return nil
		}
		m := &store.Message{BotID: bot.ID, SessionID: t.sessionID, Role: "assistant", Status: store.StatusStreaming}
		if err := r.store.InsertMessage(bg, m); err != nil {
			return err
		}
		cur, curBegan, prev, last, saved = m, time.Now(), last, m, time.Now()
		t.emit(Event{"assistant_start", map[string]any{"message": snapshot(m)}})
		return nil
	}
	closeMsg := func(status string) error {
		if cur == nil {
			return nil
		}
		cur.Status = status
		cur.DurationMs = time.Since(curBegan).Milliseconds()
		if len(delivered) > 0 && len(cur.ToolCalls) == 0 {
			cur.Attachments = delivered
			delivered = nil
		}
		if err := r.store.UpdateMessage(bg, cur); err != nil {
			return err
		}
		t.emit(Event{"assistant_end", map[string]any{"message": snapshot(cur)}})
		cur = nil
		return nil
	}
	drop := func() error {
		if cur == nil {
			return nil
		}
		if err := r.store.DeleteMessage(bg, cur.ID); err != nil {
			return err
		}
		t.emit(Event{"message_deleted", map[string]any{"message_id": cur.ID}})
		cur, last = nil, prev
		return nil
	}
	blank := func() bool { return cur == nil || (cur.Text == "" && len(cur.ToolCalls) == 0) }
	split := func() error {
		if cur == nil || cur.Text == "" || len(cur.ToolCalls) > 0 {
			return nil
		}
		return closeMsg(store.StatusComplete)
	}
	fail := func(status, reason string) {
		for _, id := range order {
			c := calls[id]
			tm := &store.Message{BotID: bot.ID, SessionID: t.sessionID, Role: "tool", ToolCallID: id, ToolName: c.name,
				Text: "［被中断］", Status: status, DurationMs: time.Since(c.began).Milliseconds()}
			if r.store.InsertMessage(bg, tm) == nil {
				t.emit(Event{"tool_result", map[string]any{"message": snapshot(tm)}})
			}
		}
		order = nil
		if cur == nil {
			if reason != "" || len(delivered) > 0 {
				if open() != nil {
					return
				}
			} else {
				return
			}
		}
		if reason != "" {
			if cur.Text != "" {
				cur.Text += "\n\n"
			}
			cur.Text += reason
		}
		_ = closeMsg(status)
	}

	if fresh.DeviceID == "" {
		fail(store.StatusError, string(errNoDevice))
		return errNoDevice
	}
	if _, err := r.store.Device(ctx, userID, fresh.DeviceID); errors.Is(err, store.ErrNotFound) {
		fail(store.StatusError, string(errDeviceGone))
		return errDeviceGone
	} else if err != nil {
		return err
	}

	envVars, err := r.DecryptEnv(fresh.EnvEncrypted)
	if err != nil {
		r.log.Warn("decrypt agent env failed", "bot", fresh.ID, "err", err)
	}

	providerSession := fresh.DeviceSession
	if t.sessionID != "" {
		if bs, serr := r.store.BotSession(ctx, bot.ID, t.sessionID); serr == nil {
			providerSession = bs.DeviceSession
		}
	}
	// Guard against mismatched session IDs across engines (e.g. Pi .jsonl path vs Claude/Codex UUID).
	if providerSession != "" {
		isPiFile := strings.HasSuffix(providerSession, ".jsonl") || strings.Contains(providerSession, "/")
		if (fresh.Provider == device.ProviderPi && !isPiFile) || (fresh.Provider != device.ProviderPi && isPiFile) {
			providerSession = ""
		}
	}

	var recentHistory string
	if providerSession == "" && len(pending) > 0 {
		if hist, _, herr := r.store.MessagesInSession(ctx, bot.ID, t.sessionID, pending[0].ID, 12); herr == nil && len(hist) > 0 {
			var lines []string
			for _, m := range hist {
				if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Text) == "" {
					continue
				}
				txt := strings.TrimSpace(m.Text)
				if len([]rune(txt)) > 400 {
					txt = string([]rune(txt)[:400]) + "…"
				}
				who := "用户"
				if m.Role == "assistant" {
					who = "助理"
				}
				lines = append(lines, who+"："+txt)
			}
			if len(lines) > 0 {
				recentHistory = "\n\n# 最近对话上下文（切换引擎后自动衔接）\n" + strings.Join(lines, "\n")
			}
		}
	}

	var mcpServers []device.MCPServerConfig
	if r.opts.MCPServers != nil {
		mcpServers = r.opts.MCPServers(ctx, userID, fresh.Connectors)
	}
	memories, _ := r.store.Memories(ctx, bot.ID)
	allConns, _ := r.store.Connectors(ctx, userID)
	var enabledConns []*store.Connector
	if len(fresh.Connectors) == 0 {
		enabledConns = allConns
	} else {
		want := map[string]bool{}
		for _, id := range fresh.Connectors {
			want[id] = true
		}
		for _, c := range allConns {
			if want[c.ID] || want[c.Slug] {
				enabledConns = append(enabledConns, c)
			}
		}
	}

	prompt, refs := devicePrompt(pending)
	req := device.TurnRequest{
		TurnID:         ids.New("t"),
		BotID:          bot.ID,
		Provider:       fresh.Provider,
		Model:          fresh.Model,
		PermissionMode: fresh.PermissionMode,
		Prompt:         prompt,
		Dir:            fresh.DeviceDir,
		SessionID:      providerSession,
		System:         deviceSystem(fresh, memories, enabledConns) + recentHistory,
		Env:            envVars,
		Files:          refs,
		MCPServers:     mcpServers,
	}
	dt, err := r.opts.Devices.Start(fresh.DeviceID, req)
	if err != nil || dt == nil {
		fail(store.StatusError, string(errDeviceOffline))
		return errDeviceOffline
	}
	defer dt.Close()
	if err := open(); err != nil {
		return err
	}

	silence := time.NewTimer(deviceSilence)
	defer silence.Stop()
	for {
		var ev device.Event
		select {
		case <-ctx.Done():
			fail(interruptedStatus(ctx, store.StatusCancelled), "")
			return ctx.Err()
		case <-silence.C:
			fail(store.StatusError, string(errDeviceLost))
			return errDeviceLost
		case ev = <-dt.Events:
		}
		if !silence.Stop() {
			select {
			case <-silence.C:
			default:
			}
		}
		silence.Reset(deviceSilence)

		switch ev.Type {
		case device.EvSession:
			if ev.SessionID != "" && ev.SessionID != providerSession {
				providerSession = ev.SessionID
				if err := r.store.SetSessionDeviceSession(bg, bot.ID, t.sessionID, ev.SessionID); err != nil {
					return err
				}
			}
		case device.EvText:
			if err := open(); err != nil {
				return err
			}
			cur.Text += ev.Text
			t.emit(Event{"text_delta", map[string]any{"message_id": cur.ID, "delta": ev.Text}})
			if time.Since(saved) > 2*time.Second {
				saved = time.Now()
				if err := r.store.UpdateMessage(bg, cur); err != nil {
					return err
				}
			}
		case device.EvToolBegin:
			if err := split(); err != nil {
				return err
			}
			if err := open(); err != nil {
				return err
			}
			tc := store.ToolCall{ID: ev.ID, Name: ev.Name, Arguments: "{}"}
			t.emit(Event{"tool_pending", map[string]any{"message_id": cur.ID, "tool_call": tc}})
		case device.EvToolCall:
			if err := split(); err != nil {
				return err
			}
			if err := open(); err != nil {
				return err
			}
			tc := store.ToolCall{ID: ev.ID, Name: ev.Name, Arguments: string(ev.Input)}
			if tc.Arguments == "" {
				tc.Arguments = "{}"
			}
			cur.ToolCalls = append(cur.ToolCalls, tc)
			calls[tc.ID] = call{name: tc.Name, began: time.Now()}
			order = append(order, tc.ID)
			t.emit(Event{"tool_call", map[string]any{"message_id": cur.ID, "tool_call": tc}})
		case device.EvMessageEnd:
			if blank() {
				continue
			}
			if err := closeMsg(store.StatusComplete); err != nil {
				return err
			}
		case device.EvToolResult:
			if !blank() {
				if err := closeMsg(store.StatusComplete); err != nil {
					return err
				}
			}
			c, ok := calls[ev.ID]
			if !ok {
				continue
			}
			delete(calls, ev.ID)
			for i, id := range order {
				if id == ev.ID {
					order = append(order[:i], order[i+1:]...)
					break
				}
			}
			tm := &store.Message{
				BotID: bot.ID, SessionID: t.sessionID, Role: "tool", ToolCallID: ev.ID, ToolName: c.name,
				Text: device.Truncate(ev.Text, device.MaxToolResult), Status: store.StatusComplete,
				DurationMs: time.Since(c.began).Milliseconds(),
			}
			if ev.IsError {
				tm.Status = store.StatusError
			}
			if err := r.store.InsertMessage(bg, tm); err != nil {
				return err
			}
			t.emit(Event{"tool_result", map[string]any{"message": snapshot(tm)}})
			if len(order) == 0 {
				if err := open(); err != nil {
					return err
				}
			}
		case device.EvFile:
			if f, err := r.store.File(bg, userID, ev.FileID); err == nil {
				delivered = mergeDeliverables(delivered, []store.Attachment{f.Attachment()})
			}
		case device.EvResult:
			dt.Finished()
			if ev.SessionID != "" && ev.SessionID != providerSession {
				if err := r.store.SetSessionDeviceSession(bg, bot.ID, t.sessionID, ev.SessionID); err != nil {
					return err
				}
			}
			if ev.IsError {
				msg := providerLabel(fresh.Provider) + " 没有完成这次回复"
				if s := strings.TrimSpace(ev.Text); s != "" {
					msg += "：" + truncateRunes(s, 600)
				}
				fail(store.StatusError, msg)
				return deviceError(msg)
			}
			if blank() && len(delivered) == 0 {
				err = drop()
			} else {
				err = closeMsg(store.StatusComplete)
			}
			if err != nil {
				return err
			}
			if len(order) > 0 {
				fail(store.StatusError, "")
			}
			return nil
		}
	}
}

func providerLabel(p string) string {
	switch p {
	case device.ProviderCodex:
		return "Codex"
	case device.ProviderPi:
		return "Pi"
	case device.ProviderAgy:
		return "Antigravity"
	default:
		return "Claude Code"
	}
}

// setupRun fans setup log lines out to SSE subscribers while persisting them.
type setupRun struct {
	mu     sync.Mutex
	events []Event
	subs   map[chan Event]struct{}
	done   bool
}

func (sr *setupRun) emit(e Event) {
	sr.mu.Lock()
	defer sr.mu.Unlock()
	sr.events = append(sr.events, e)
	for ch := range sr.subs {
		select {
		case ch <- e:
		default:
			delete(sr.subs, ch)
			close(ch)
		}
	}
}

func (sr *setupRun) finish() {
	sr.mu.Lock()
	defer sr.mu.Unlock()
	sr.done = true
	for ch := range sr.subs {
		close(ch)
	}
	sr.subs = nil
}

func (sr *setupRun) subscribe() (<-chan Event, func()) {
	sr.mu.Lock()
	defer sr.mu.Unlock()
	ch := make(chan Event, len(sr.events)+256)
	for _, e := range sr.events {
		ch <- e
	}
	if sr.done {
		close(ch)
		return ch, func() {}
	}
	sr.subs[ch] = struct{}{}
	return ch, func() {
		sr.mu.Lock()
		defer sr.mu.Unlock()
		if _, ok := sr.subs[ch]; ok {
			delete(sr.subs, ch)
			close(ch)
		}
	}
}

// AttachSetup subscribes to a running setup stream for botID.
func (r *Runner) AttachSetup(botID string) (<-chan Event, func(), bool) {
	r.mu.Lock()
	sr := r.setups[botID]
	r.mu.Unlock()
	if sr == nil {
		return nil, nil, false
	}
	ch, unsub := sr.subscribe()
	return ch, unsub, true
}

// StartSetup starts workspace provisioning (mkdir, git clone, init_script) on the agent's device.
func (r *Runner) StartSetup(ctx context.Context, userID string, bot *store.Bot) error {
	if bot.DeviceID == "" {
		return errNoDevice
	}
	r.mu.Lock()
	if _, running := r.setups[bot.ID]; running {
		r.mu.Unlock()
		return ErrBusy
	}
	sr := &setupRun{subs: map[chan Event]struct{}{}}
	r.setups[bot.ID] = sr
	r.wg.Add(1)
	r.mu.Unlock()

	envVars, _ := r.DecryptEnv(bot.EnvEncrypted)
	ghTok := ""
	if bot.GitHubRepo != "" && r.opts.GitHubToken != nil {
		ghTok = r.opts.GitHubToken(ctx, userID)
	}

	req := device.SetupRequest{
		SetupID:      ids.New("stp"),
		BotID:        bot.ID,
		Dir:          bot.DeviceDir,
		GitHubRepo:   bot.GitHubRepo,
		GitHubBranch: bot.GitHubBranch,
		GitHubToken:  ghTok,
		InitScript:   bot.InitScript,
		Env:          envVars,
	}
	ds, err := r.opts.Devices.StartSetup(bot.DeviceID, req)
	if err != nil {
		r.mu.Lock()
		delete(r.setups, bot.ID)
		r.mu.Unlock()
		r.wg.Done()
		_ = r.store.SetBotSetup(context.WithoutCancel(ctx), bot.ID, store.SetupFailed, "", "设备不在线，无法执行初始化", "")
		return errDeviceOffline
	}

	_ = r.store.SetBotSetup(context.WithoutCancel(ctx), bot.ID, store.SetupRunning, "", "", "")
	r.notifyBot(userID, bot.ID, "setup_start")
	sr.emit(Event{"setup_start", map[string]any{"bot_id": bot.ID, "setup_id": req.SetupID}})

	go func() {
		defer func() {
			ds.Close()
			sr.finish()
			r.mu.Lock()
			delete(r.setups, bot.ID)
			r.mu.Unlock()
			r.notifyBot(userID, bot.ID, "setup_done")
			r.wg.Done()
		}()
		bg := context.Background()
		deadline := time.NewTimer(r.opts.SetupTimeout)
		defer deadline.Stop()
		silence := time.NewTimer(deviceSilence)
		defer silence.Stop()

		var logBuf strings.Builder
		const maxSetupLog = 64 * 1024
		appendLog := func(s string) {
			if logBuf.Len() < maxSetupLog {
				rem := maxSetupLog - logBuf.Len()
				if len(s) > rem {
					s = s[:rem]
				}
				logBuf.WriteString(s)
			}
		}
		lastSave := time.Now()

		for {
			select {
			case <-deadline.C:
				errMsg := "初始化超时"
				_ = r.store.SetBotSetup(bg, bot.ID, store.SetupFailed, logBuf.String(), errMsg, "")
				sr.emit(Event{"setup_done", map[string]any{"status": store.SetupFailed, "error": errMsg}})
				return
			case <-silence.C:
				errMsg := "设备连接中断，初始化未完成"
				_ = r.store.SetBotSetup(bg, bot.ID, store.SetupFailed, logBuf.String(), errMsg, "")
				sr.emit(Event{"setup_done", map[string]any{"status": store.SetupFailed, "error": errMsg}})
				return
			case ev := <-ds.Events:
				if !silence.Stop() {
					select {
					case <-silence.C:
					default:
					}
				}
				silence.Reset(deviceSilence)

				switch ev.Type {
				case device.SetupEvLog:
					appendLog(ev.Text)
					sr.emit(Event{"setup_log", map[string]any{"text": ev.Text}})
					if time.Since(lastSave) > 2*time.Second {
						lastSave = time.Now()
						_ = r.store.SetBotSetup(bg, bot.ID, store.SetupRunning, logBuf.String(), "", "")
					}
				case device.SetupEvDone:
					status := store.SetupReady
					errMsg := ""
					if ev.IsError {
						status = store.SetupFailed
						errMsg = strings.TrimSpace(ev.Text)
						if errMsg == "" {
							errMsg = "初始化脚本执行失败"
						}
					}
					_ = r.store.SetBotSetup(bg, bot.ID, status, logBuf.String(), errMsg, ev.ResolvedDir)
					sr.emit(Event{"setup_done", map[string]any{"status": status, "error": errMsg, "dir": ev.ResolvedDir}})
					return
				}
			}
		}
	}()
	return nil
}
