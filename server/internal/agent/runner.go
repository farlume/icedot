// Package agent runs the per-bot agent loop: every bot owns exactly one
// persistent conversation, and at most one turn runs per bot at a time.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"icedot.local/server/internal/files"
	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
	"icedot.local/server/internal/websearch"
)

var ErrBusy = errors.New("bot is busy")

// ErrShutdown interrupts turns when the server exits.
var ErrShutdown = errors.New("服务重启，这次回复被中断")

// ErrDraining refuses new turns while the server lets running ones finish
// before it exits.
var ErrDraining = errors.New("服务正在重启，请稍后再发")

// Event is one SSE event of a turn (see docs/api.md).
type Event struct {
	Name string
	Data any
}

type Options struct {
	ContextTokens int
	MaxSteps      int
	TurnTimeout   time.Duration // wall-clock limit of one turn; 0 = 10 minutes
	Skills        *skills.Library
	// Sandbox, when set, gives bots a workspace and the run_command,
	// write_file and read_file tools; skill scripts run there.
	Sandbox Sandbox
	// Video, when set, enables the generate_video tool.
	Video llm.VideoGenerator
	// VideoAudio says the video model can generate sound.
	VideoAudio bool
	// Search, when set, enables the web_search tool.
	Search websearch.Searcher
	// Connectors, when set, runs the MCP servers skills declare in .mcp.json.
	Connectors *Connectors
	// Limits caps each user's daily usage; Models names models in usage records.
	Limits Limits
	Models Models
	// JobLimit caps how long a background job may run; 0 = 72 hours.
	JobLimit time.Duration
}

type Runner struct {
	store    *store.Store
	files    *files.Service
	provider llm.Provider
	images   llm.ImageGenerator
	opts     Options
	log      *slog.Logger

	mu      sync.Mutex
	turns   map[string]*turn     // by bot id
	waiters map[string]chan bool // approvals a running tool waits on, by approval id
	wg      sync.WaitGroup
	// draining is set at shutdown: no new turns start.
	draining bool
}

func NewRunner(st *store.Store, fs *files.Service, p llm.Provider, img llm.ImageGenerator, opts Options, log *slog.Logger) *Runner {
	if opts.ContextTokens <= 0 {
		opts.ContextTokens = 128000
	}
	if opts.MaxSteps <= 0 {
		opts.MaxSteps = 8
	}
	if opts.JobLimit <= 0 {
		opts.JobLimit = 72 * time.Hour
	}
	if opts.TurnTimeout <= 0 {
		opts.TurnTimeout = 10 * time.Minute
	}
	if opts.Skills == nil {
		opts.Skills = skills.NewLibrary(nil, "")
	}
	return &Runner{store: st, files: fs, provider: p, images: img, opts: opts, log: log, turns: map[string]*turn{}, waiters: map[string]chan bool{}}
}

// ForgetBot drops per-bot state kept outside the database (the workspace
// and running background jobs).
func (r *Runner) ForgetBot(botID string) {
	if jr := r.jobs(); jr != nil {
		jr.StopBotJobs(context.Background(), botID)
	}
	if rm, ok := r.opts.Sandbox.(interface{ RemoveWorkspace(string) error }); ok {
		if err := rm.RemoveWorkspace(botID); err != nil {
			r.log.Warn("remove workspace", "bot", botID, "err", err)
		}
	}
}

// Skills is the skill registry the runner was built with.
func (r *Runner) Skills() *skills.Library { return r.opts.Skills }

// Connectors runs skills' MCP connections; nil when disabled.
func (r *Runner) Connectors() *Connectors { return r.opts.Connectors }

// turn fans events out to any number of subscribers and keeps a replay log,
// so a client that reconnects mid-turn can still catch up.
type turn struct {
	cancel   context.CancelFunc // the user pressed stop
	shutdown context.CancelFunc // the server is exiting
	mu       sync.Mutex
	events   []Event
	subs     map[chan Event]struct{}
	done     bool
}

func (t *turn) emit(e Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, e)
	for ch := range t.subs {
		select {
		case ch <- e:
		default: // subscriber too slow: drop it; it can refetch messages.
			delete(t.subs, ch)
			close(ch)
		}
	}
}

func (t *turn) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.done = true
	for ch := range t.subs {
		close(ch)
	}
	t.subs = nil
}

func (t *turn) subscribe() (<-chan Event, func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ch := make(chan Event, len(t.events)+1024)
	for _, e := range t.events {
		ch <- e
	}
	if t.done {
		close(ch)
		return ch, func() {}
	}
	t.subs[ch] = struct{}{}
	return ch, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if _, ok := t.subs[ch]; ok {
			delete(t.subs, ch)
			close(ch)
		}
	}
}

func (r *Runner) Busy(botID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.turns[botID]
	return ok
}

// Attach subscribes to the bot's running turn, replaying its events so far
// (starting with user_message), so a client that lost its stream can rebuild
// the turn and follow it live. ok is false when no turn is running.
func (r *Runner) Attach(botID string) (events <-chan Event, unsub func(), ok bool) {
	r.mu.Lock()
	t := r.turns[botID]
	r.mu.Unlock()
	if t == nil {
		return nil, nil, false
	}
	ch, un := t.subscribe()
	return ch, un, true
}

// Stop cancels the running turn of a bot, if any.
func (r *Runner) Stop(botID string) {
	r.mu.Lock()
	t := r.turns[botID]
	r.mu.Unlock()
	if t != nil {
		t.cancel()
	}
}

// Wait blocks until every running turn has finished (for shutdown).
func (r *Runner) Wait() { r.wg.Wait() }

// Shutdown stops new turns, gives running ones up to grace to finish on
// their own, then interrupts the rest (recording them as interrupted, so the
// history stays well-formed) and waits up to timeout. Turns must not outlive
// the process: a new server may already be taking messages for the same bots.
func (r *Runner) Shutdown(grace, timeout time.Duration) {
	r.mu.Lock()
	r.draining = true
	n := len(r.turns)
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	if n > 0 && grace > 0 {
		r.log.Info("waiting for running turns to finish", "turns", n, "grace", grace)
		select {
		case <-done:
			return
		case <-time.After(grace):
		}
	}
	r.mu.Lock()
	for _, t := range r.turns {
		t.shutdown()
	}
	r.mu.Unlock()
	select {
	case <-done:
	case <-time.After(timeout):
		r.log.Warn("turns still running at shutdown")
	}
}

// Send stores the user's message and starts a turn in the background. The turn
// is detached from the caller's context: a client disconnecting does not stop
// the reply. The returned channel streams the turn's events.
func (r *Runner) Send(ctx context.Context, userID string, bot *store.Bot, text string, attachmentIDs []string) (<-chan Event, func(), error) {
	var atts []store.Attachment
	for _, id := range attachmentIDs {
		f, err := r.store.File(ctx, userID, id)
		if err != nil {
			return nil, nil, fmt.Errorf("attachment %s: %w", id, err)
		}
		atts = append(atts, f.Attachment())
	}

	tctx, cancel := context.WithTimeout(context.Background(), r.opts.TurnTimeout)
	tctx, cause := context.WithCancelCause(tctx)
	t := &turn{cancel: cancel, shutdown: func() { cause(ErrShutdown) }, subs: map[chan Event]struct{}{}}
	r.mu.Lock()
	if r.draining {
		r.mu.Unlock()
		cancel()
		return nil, nil, ErrDraining
	}
	if _, busy := r.turns[bot.ID]; busy {
		r.mu.Unlock()
		cancel()
		return nil, nil, ErrBusy
	}
	r.turns[bot.ID] = t
	r.mu.Unlock()
	if err := r.checkTokens(ctx, userID); err != nil {
		r.release(bot.ID)
		cancel()
		return nil, nil, err
	}

	um := &store.Message{BotID: bot.ID, Role: "user", Text: text, Attachments: atts, Status: store.StatusComplete}
	if err := r.store.InsertMessage(ctx, um); err != nil {
		r.release(bot.ID)
		cancel()
		return nil, nil, err
	}
	t.emit(Event{"user_message", map[string]any{"message": snapshot(um)}})
	ch, unsub := t.subscribe()

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer cancel()
		defer r.release(bot.ID)
		defer t.finish()
		defer t.emit(Event{"done", map[string]any{}})
		if err := r.run(tctx, t, userID, bot); err != nil {
			code, msg := "internal", publicError(err)
			switch {
			case errors.Is(context.Cause(tctx), ErrShutdown):
				code, msg = "shutdown", ErrShutdown.Error()
			case errors.Is(err, context.Canceled):
				code = "cancelled"
			case errors.Is(err, context.DeadlineExceeded):
				code, msg = "timeout", fmt.Sprintf("超过单轮 %s 的时间上限，已停止", humanDuration(r.opts.TurnTimeout))
			}
			r.log.Warn("turn ended with error", "bot", bot.ID, "err", err)
			t.emit(Event{"error", map[string]any{"code": code, "message": msg}})
		}
	}()
	return ch, unsub, nil
}

func (r *Runner) release(botID string) {
	r.mu.Lock()
	delete(r.turns, botID)
	r.mu.Unlock()
}

// publicError hides provider response bodies (which may echo request data)
// behind a short message.
func publicError(err error) string {
	var he *llm.HTTPError
	switch {
	case errors.Is(err, context.Canceled):
		return "已停止"
	case errors.Is(err, ErrQuota):
		return ErrQuota.Error()
	case llm.ContextTooLong(err):
		return "对话内容超出了模型能处理的长度，压缩后仍然放不下。请精简这次的请求，或让 bot 分几步做。"
	case errors.As(err, &he):
		switch {
		case he.Status == 401 || he.Status == 403:
			return "模型服务鉴权失败，请检查 API Key"
		case he.Status == 402:
			return "模型服务余额不足"
		case he.Status == 429:
			return "模型服务限流，请稍后再试"
		default:
			return fmt.Sprintf("模型服务返回错误（%d）", he.Status)
		}
	default:
		return "回复失败，请重试"
	}
}

// run executes one turn. Files produced by tools during the turn are the
// turn's deliverables: they are attached to the last assistant message of the
// turn, so they reach the user alongside the bot's closing reply — even when
// the turn ends early through an error or cancellation.
func (r *Runner) run(ctx context.Context, t *turn, userID string, bot *store.Bot) (err error) {
	var (
		delivered []store.Attachment
		last      *store.Message
	)
	defer func() {
		if len(delivered) == 0 {
			return
		}
		if last == nil {
			last = &store.Message{BotID: bot.ID, Role: "assistant", Status: store.StatusComplete}
			if ierr := r.store.InsertMessage(context.WithoutCancel(ctx), last); ierr != nil {
				err = errors.Join(err, ierr)
				return
			}
		}
		last.Attachments = append(last.Attachments, delivered...)
		if serr := r.saveFinal(t, last); serr != nil {
			err = errors.Join(err, serr)
		}
	}()
	attach := func(am *store.Message) {
		// Attach pending deliverables to a message that is about to be saved
		// as the turn's final reply.
		am.Attachments = append(am.Attachments, delivered...)
		delivered = nil
	}

	if err := r.compact(ctx, bot); err != nil {
		// Compaction failing should not block the reply; the model may still fit.
		r.log.Warn("compaction failed", "bot", bot.ID, "err", err)
	}
	baseTools := r.tools(bot)
	shrunk := false // forced compaction is tried at most once per turn

	for step := 0; step < r.opts.MaxSteps; step++ {
		if step > 0 {
			// A long turn stops once the day's tokens are used up.
			if err := r.checkTokens(ctx, userID); err != nil {
				return err
			}
		}
		msgs, err := r.buildContext(ctx, bot)
		if err != nil {
			return err
		}
		// Connector tools join once their skill is loaded, so they are
		// recomputed every step.
		taken := map[string]bool{}
		for _, tl := range baseTools {
			taken[tl.name] = true
		}
		tools := append(slices.Clip(baseTools), r.connectorTools(ctx, userID, bot, msgs, taken)...)
		specs := make([]llm.ToolSpec, len(tools))
		byName := map[string]tool{}
		for i, tl := range tools {
			specs[i] = llm.ToolSpec{Name: tl.name, Description: tl.description, Parameters: json.RawMessage(tl.params)}
			byName[tl.name] = tl
		}
		am := &store.Message{BotID: bot.ID, Role: "assistant", Status: store.StatusStreaming}
		if err := r.store.InsertMessage(ctx, am); err != nil {
			return err
		}
		last = am
		t.emit(Event{"assistant_start", map[string]any{"message": snapshot(am)}})

		// Last step: no more tool calls, but keep the tools listed. Taking
		// them away mid-task makes DeepSeek write its calls into the text.
		final := step == r.opts.MaxSteps-1
		finalNote := llm.Message{Role: llm.System, Content: fmt.Sprintf(
			"本轮已经用到 %d 步的上限，不能再调用工具。请直接回复用户：已经完成了什么、还没完成什么，以及用户说「继续」后你会接着做什么。", r.opts.MaxSteps)}
		if final {
			msgs = append(msgs, finalNote)
		}
		started := time.Now()
		onDelta := func(d string) {
			t.emit(Event{"text_delta", map[string]any{"message_id": am.ID, "delta": d}})
		}
		resp, callErr := r.chat(ctx, bot, llm.Request{Messages: msgs, Tools: specs, NoToolCalls: final}, onDelta)
		if callErr != nil && llm.ContextTooLong(callErr) && !shrunk && resp.Text == "" {
			// The estimate let through more than the model takes: fold more of
			// the history into the summary and try once more.
			shrunk = true
			r.log.Warn("prompt too long for the model, compacting", "bot", bot.ID)
			if ok, err := r.shrink(ctx, bot); err != nil {
				r.log.Warn("forced compaction failed", "bot", bot.ID, "err", err)
			} else if ok {
				if msgs, err = r.buildContext(ctx, bot); err != nil {
					return err
				}
				if final {
					msgs = append(msgs, finalNote)
				}
				resp, callErr = r.chat(ctx, bot, llm.Request{Messages: msgs, Tools: specs, NoToolCalls: final}, onDelta)
			}
		}
		am.Text, am.Reasoning = resp.Text, resp.Reasoning
		am.DurationMs = time.Since(started).Milliseconds()
		if callErr != nil {
			am.Status = interruptedStatus(ctx, store.StatusError)
			am.ToolCalls = nil // never persist half-streamed tool calls
			attach(am)
			r.saveFinal(t, am)
			return callErr
		}
		if final {
			resp.ToolCalls = nil
		}
		for _, tc := range resp.ToolCalls {
			am.ToolCalls = append(am.ToolCalls, store.ToolCall{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
			t.emit(Event{"tool_call", map[string]any{"message_id": am.ID, "tool_call": tc}})
		}
		if len(am.ToolCalls) == 0 {
			attach(am)
		}
		am.Status = store.StatusComplete
		if err := r.saveFinal(t, am); err != nil {
			return err
		}
		if len(am.ToolCalls) == 0 {
			return nil
		}

		for _, tc := range am.ToolCalls {
			tm := &store.Message{BotID: bot.ID, Role: "tool", ToolCallID: tc.ID, ToolName: tc.Name, Status: store.StatusComplete}
			if ctx.Err() != nil {
				// The turn was stopped or timed out mid-batch: close out the rest
				// so the history stays well-formed, without running them.
				tm.Status = interruptedStatus(ctx, store.StatusCancelled)
				tm.Text = statusText(tm.Status)
				if err := r.store.InsertMessage(context.WithoutCancel(ctx), tm); err != nil {
					return err
				}
				t.emit(Event{"tool_result", map[string]any{"message": snapshot(tm)}})
				continue
			}
			tl, ok := byName[tc.Name]
			if !ok {
				tm.Text, tm.Status = "未知工具："+tc.Name, store.StatusError
			} else {
				args := json.RawMessage(tc.Arguments)
				if !json.Valid(args) {
					args = json.RawMessage("{}")
				}
				start := map[string]any{"message_id": am.ID, "tool_call_id": tc.ID}
				if tl.limit != nil {
					start["limit_ms"] = tl.limit(args).Milliseconds()
				}
				t.emit(Event{"tool_start", start})
				began := time.Now()
				env := toolEnv{userID: userID, bot: bot, approve: func(ctx context.Context, ap *store.Approval, text string) (bool, error) {
					return r.waitApproval(ctx, t, tm, ap, text)
				}}
				res, err := tl.run(ctx, env, args)
				tm.DurationMs = time.Since(began).Milliseconds()
				switch {
				case ctx.Err() != nil && err != nil:
					tm.Status = interruptedStatus(ctx, store.StatusCancelled)
					tm.Text = statusText(tm.Status)
				case err != nil:
					tm.Text, tm.Status = "工具出错："+err.Error(), store.StatusError
				default:
					tm.Text, tm.Approval = res.Text, res.Approval
					delivered = mergeDeliverables(delivered, res.Attachments)
				}
				if res.Approval != nil && tm.Approval == nil {
					tm.Approval = res.Approval
				}
			}
			save := r.store.InsertMessage
			if tm.ID != "" { // already shown while waiting for an approval
				save = r.store.UpdateMessage
			}
			if err := save(context.WithoutCancel(ctx), tm); err != nil {
				return err
			}
			t.emit(Event{"tool_result", map[string]any{"message": snapshot(tm)}})
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

// interruptedStatus tells a turn timeout apart from the user pressing stop.
func interruptedStatus(ctx context.Context, otherwise string) string {
	switch {
	case errors.Is(context.Cause(ctx), ErrShutdown):
		return store.StatusError
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return store.StatusTimeout
	case ctx.Err() != nil:
		return store.StatusCancelled
	}
	return otherwise
}

func statusText(status string) string {
	if status == store.StatusTimeout {
		return "已超时，未完成"
	}
	return "已取消"
}

// humanDuration renders 10m0s as "10 分钟", 90s as "90 秒".
func humanDuration(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%d 分钟", int(d/time.Minute))
	}
	return fmt.Sprintf("%d 秒", int(d.Round(time.Second)/time.Second))
}

// saveFinal persists a finished assistant message even if the turn was
// cancelled, then announces it.
func (r *Runner) saveFinal(t *turn, m *store.Message) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := r.store.UpdateMessage(ctx, m)
	t.emit(Event{"assistant_end", map[string]any{"message": snapshot(m)}})
	return err
}

const basePrompt = `你是 icedot 里的一个 bot。你和用户之间只有一个长期持续的会话：没有"新对话"，之前聊过的内容都属于同一段关系。
- 用用户使用的语言回复，简洁自然。
- 遇到值得长期记住的信息（用户偏好、身份事实、约定、未完成事项）时调用 remember；信息过时时调用 forget。
- 用户要你以后一直怎样（改称呼、语气、角色、长期规则）时，用 update_instructions 提议修改你的设定，用户确认后生效；一次性的要求直接照做。
` + schedulePrompt + `
- 需要实时信息时用工具，不要编造。问到新闻、近况、价格、版本、你不确定的事实时，先 web_search（有这个工具时），再用 fetch_url 读最相关的原文核实；回答里附上来源链接。今天的日期用 get_current_time 确认。
- 任务产出成品（文档、报告、代码、表格等）时，用 deliver_file 把成品作为文件交付；全部完成后，用一两句话说明交付了什么。`

// buildContext assembles system prompt + summary + recent history.
func (r *Runner) buildContext(ctx context.Context, bot *store.Bot) ([]llm.Message, error) {
	fresh, err := r.store.Bot(ctx, bot.UserID, bot.ID)
	if err != nil {
		return nil, err
	}
	var sys strings.Builder
	sys.WriteString(basePrompt)
	fmt.Fprintf(&sys, "\n\n你的名字是「%s」。", fresh.Name)
	if s := strings.TrimSpace(fresh.Instructions); s != "" {
		sys.WriteString("\n\n# 用户给你的设定\n" + s)
	}
	if r.opts.Sandbox != nil {
		sys.WriteString(r.workspaceSection(bot.ID))
	}
	if list := r.usableSkills(fresh, fresh.EnabledSkills); len(list) > 0 {
		sys.WriteString("\n\n# 技能\n用户的请求与下面某个技能相符时，先调用 load_skill 读取它的完整说明，再严格按说明完成任务；不相符就不要加载。同一个技能在本会话里已经加载过且说明还在上文中时，不必重复加载。\n")
		for _, sk := range list {
			note := ""
			if sk.Connector != nil && r.opts.Connectors != nil && !r.opts.Connectors.Connected(ctx, bot.UserID, sk) {
				note = "［用户尚未连接］"
			}
			fmt.Fprintf(&sys, "- %s（%s）%s：%s\n", sk.Name, sk.Title, note, sk.Description)
		}
	}
	mems, err := r.store.Memories(ctx, bot.ID)
	if err != nil {
		return nil, err
	}
	if len(mems) > 0 {
		sys.WriteString("\n\n# 长期记忆\n")
		for _, m := range mems {
			fmt.Fprintf(&sys, "- [%s] %s\n", m.ID, m.Content)
		}
	}
	if fresh.Summary != "" {
		sys.WriteString("\n\n# 更早对话的摘要\n" + fresh.Summary)
	}
	out := []llm.Message{{Role: llm.System, Content: sys.String()}}

	hist, err := r.store.MessagesAfter(ctx, bot.ID, fresh.SummaryUpto)
	if err != nil {
		return nil, err
	}
	return append(out, r.historyMessages(bot.UserID, hist)...), nil
}

// historyMessages converts stored messages into a well-formed model history:
// every assistant tool call is followed by exactly one tool result, images are
// only inlined for the most recent user messages, and reasoning is only echoed
// for the current turn (after the last user message).
func (r *Runner) historyMessages(userID string, hist []*store.Message) []llm.Message {
	lastUser := -1
	userSeen := 0
	imageFrom := len(hist)
	for i := len(hist) - 1; i >= 0; i-- {
		if hist[i].Role == "user" {
			if lastUser < 0 {
				lastUser = i
			}
			userSeen++
			if userSeen <= 3 {
				imageFrom = i
			}
		}
	}
	// Tool results are emitted right after the call that asked for them,
	// wherever they ended up in storage: the API rejects a call that is not
	// immediately followed by its results (history can interleave when two
	// server processes briefly overlapped during a restart).
	results := map[string]llm.Message{}
	for _, m := range hist {
		if m.Role == "tool" {
			txt := m.Text
			if len(m.Attachments) > 0 {
				txt += fmt.Sprintf("\n（附带 %d 张图片，已展示给用户）", len(m.Attachments))
			}
			results[m.ToolCallID] = llm.Message{Role: llm.Tool, ToolCallID: m.ToolCallID, Content: txt}
		}
	}
	var out []llm.Message
	for i, m := range hist {
		switch m.Role {
		case "user":
			lm := llm.Message{Role: llm.User}
			lm.Images, lm.Content = r.userImages(userID, m, i >= imageFrom)
			out = append(out, lm)
		case "assistant":
			if m.Status == store.StatusStreaming {
				continue // the message being generated right now
			}
			lm := llm.Message{Role: llm.Assistant, Content: m.Text}
			if len(m.Attachments) > 0 {
				names := make([]string, len(m.Attachments))
				for j, a := range m.Attachments {
					names[j] = a.Name
				}
				lm.Content += "\n（这条回复已向用户交付文件：" + strings.Join(names, "、") + "）"
			}
			// Tell the model how an unfinished reply ended, so it neither
			// resumes a request the user abandoned nor pretends it finished.
			switch m.Status {
			case store.StatusCancelled:
				lm.Content = strings.TrimSpace(lm.Content + "\n（用户中途停止了这次回复，视为放弃该请求，除非用户再次提出）")
			case store.StatusError:
				lm.Content = strings.TrimSpace(lm.Content + "\n（这次回复因服务错误中断）")
			}
			if i > lastUser {
				lm.Reasoning = m.Reasoning
			}
			for _, tc := range m.ToolCalls {
				lm.ToolCalls = append(lm.ToolCalls, llm.ToolCall{ID: tc.ID, Name: tc.Name, Arguments: tc.Arguments})
			}
			if lm.Content == "" && len(lm.ToolCalls) == 0 {
				continue
			}
			out = append(out, lm)
			for _, tc := range m.ToolCalls {
				res, ok := results[tc.ID]
				if !ok {
					res = llm.Message{Role: llm.Tool, ToolCallID: tc.ID, Content: "（工具调用被中断，没有结果）"}
				}
				delete(results, tc.ID) // each result is used once
				out = append(out, res)
			}
		case "tool":
			// Emitted with its call above; results without a call are dropped.
		}
	}
	return out
}

func (r *Runner) userImages(userID string, m *store.Message, inline bool) ([]string, string) {
	text := m.Text
	var urls []string
	for _, a := range m.Attachments {
		text += "\n[图片 id=" + a.ID + "]"
		if !inline {
			continue
		}
		f, err := r.store.File(context.Background(), userID, a.ID)
		if err != nil {
			text += "\n[图片不可用]"
			continue
		}
		u, err := r.files.DataURL(f)
		if err != nil {
			text += "\n[图片不可用]"
			continue
		}
		urls = append(urls, u)
	}
	return urls, text
}

// snapshot copies a message for an event, since the loop keeps mutating the
// original while subscribers serialise events concurrently.
func snapshot(m *store.Message) store.Message {
	c := *m
	c.Attachments = append([]store.Attachment{}, m.Attachments...)
	c.ToolCalls = append([]store.ToolCall{}, m.ToolCalls...)
	return c
}

// mergeDeliverables appends new files, replacing an earlier deliverable of the
// same name from this turn (a model re-delivering a revised file).
func mergeDeliverables(cur, add []store.Attachment) []store.Attachment {
	for _, a := range add {
		replaced := false
		for i := range cur {
			if a.Name != "" && cur[i].Name == a.Name {
				cur[i], replaced = a, true
				break
			}
		}
		if !replaced {
			cur = append(cur, a)
		}
	}
	return cur
}

// waitApproval saves tm early with a pending approval, shows it, and blocks
// until the user decides, the turn ends, or approvalWait passes.
func (r *Runner) waitApproval(ctx context.Context, t *turn, tm *store.Message, ap *store.Approval, text string) (bool, error) {
	tm.Text, tm.Approval = text, ap
	if err := r.store.InsertMessage(context.WithoutCancel(ctx), tm); err != nil {
		return false, err
	}
	ch := make(chan bool, 1)
	r.mu.Lock()
	r.waiters[ap.ID] = ch
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.waiters, ap.ID)
		r.mu.Unlock()
	}()
	t.emit(Event{"tool_result", map[string]any{"message": snapshot(tm)}})
	timer := time.NewTimer(approvalWait)
	defer timer.Stop()
	select {
	case ok := <-ch:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-timer.C:
		return false, fmt.Errorf("等了 %s 用户没有确认", humanDuration(approvalWait))
	}
}
