package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"icedot.local/server/internal/files"
	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

func newRunner(t *testing.T, p llm.Provider, opts Options) (*Runner, *store.Store, *store.Bot) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, err := st.CreateUser(context.Background(), "u1", "u1", "x")
	if err != nil {
		t.Fatal(err)
	}
	bots, _ := st.Bots(context.Background(), u.ID)
	r := NewRunner(st, &files.Service{Dir: dir, Store: st}, p, nil, opts, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return r, st, bots[0]
}

// A cancelled turn can leave an assistant tool call without a result; the
// history sent to the model must still pair every call with a result.
func TestHistoryRepairsDanglingToolCalls(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "hi", Status: store.StatusComplete})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Status: store.StatusComplete,
		ToolCalls: []store.ToolCall{{ID: "c1", Name: "get_current_time", Arguments: "{}"}}, Reasoning: "think"})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Status: store.StatusStreaming})

	msgs, err := r.buildContext(ctx, bot)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 4 { // system, user, assistant(call), synthetic tool
		t.Fatalf("got %d messages", len(msgs))
	}
	if msgs[3].Role != llm.Tool || msgs[3].ToolCallID != "c1" {
		t.Fatalf("missing synthetic tool result: %+v", msgs[3])
	}
	if msgs[2].Reasoning != "think" {
		t.Fatal("reasoning of the current turn must be echoed back")
	}
}

func TestReasoningOnlyEchoedForCurrentTurn(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "a", Status: store.StatusComplete})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Text: "b", Reasoning: "old", Status: store.StatusComplete})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "c", Status: store.StatusComplete})
	msgs, _ := r.buildContext(ctx, bot)
	if msgs[2].Reasoning != "" {
		t.Fatal("old reasoning should not be sent")
	}
}

func TestMemoryAndInstructionsInSystemPrompt(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	ins := "说话像海盗"
	st.UpdateBot(ctx, bot.UserID, bot.ID, store.BotPatch{Instructions: &ins})
	st.AddMemory(ctx, bot.ID, "用户叫小冰")
	msgs, _ := r.buildContext(ctx, bot)
	if !strings.Contains(msgs[0].Content, ins) || !strings.Contains(msgs[0].Content, "用户叫小冰") {
		t.Fatalf("system prompt missing pieces:\n%s", msgs[0].Content)
	}
}

func TestCompaction(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{ContextTokens: 300})
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: strings.Repeat("问", 40), Status: store.StatusComplete})
		st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Text: strings.Repeat("答", 40), Status: store.StatusComplete})
	}
	if err := r.compact(ctx, bot); err != nil {
		t.Fatal(err)
	}
	fresh, _ := st.Bot(ctx, bot.UserID, bot.ID)
	if fresh.Summary == "" || fresh.SummaryUpto == "" {
		t.Fatal("expected a summary")
	}
	msgs, _ := r.buildContext(ctx, bot)
	if !strings.Contains(msgs[0].Content, "更早对话的摘要") {
		t.Fatal("summary not injected")
	}
	if msgs[1].Role != llm.User {
		t.Fatalf("kept history must start at a user message, got %s", msgs[1].Role)
	}
	if len(msgs) >= 41 {
		t.Fatalf("history not shortened: %d", len(msgs))
	}
}

func TestMergeDeliverablesReplacesSameName(t *testing.T) {
	got := mergeDeliverables(
		[]store.Attachment{{ID: "1", Name: "a.csv"}, {ID: "2", Name: "b.md"}},
		[]store.Attachment{{ID: "3", Name: "a.csv"}, {ID: "4", Name: "c.png"}})
	if len(got) != 3 || got[0].ID != "3" || got[2].ID != "4" {
		t.Fatalf("%+v", got)
	}
}

// A reply the user stopped must reach the model as abandoned, so the next
// turn does not silently resume it.
func TestCancelledReplyMarkedAbandoned(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "write a story", Status: store.StatusComplete})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Status: store.StatusCancelled})
	st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "describe this", Status: store.StatusComplete})
	msgs, _ := r.buildContext(ctx, bot)
	if len(msgs) != 4 || msgs[2].Role != llm.Assistant || !strings.Contains(msgs[2].Content, "停止") {
		t.Fatalf("cancelled reply not represented: %+v", msgs)
	}
}

func TestSkillsInPromptAndTools(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "trip"), 0o755)
	os.WriteFile(filepath.Join(dir, "trip/SKILL.md"), []byte("---\ntitle: 旅行\ndescription: 规划行程\n---\n按天排行程"), 0o644)
	os.WriteFile(filepath.Join(dir, "trip/tpl.md"), []byte("模板内容"), 0o644)
	reg, _ := skills.Load(dir)
	r, st, bot := newRunner(t, llm.Fake{}, Options{Skills: skills.NewLibrary(reg, "")})
	ctx := context.Background()

	msgs, _ := r.buildContext(ctx, bot)
	if !strings.Contains(msgs[0].Content, "- trip（旅行）：规划行程") {
		t.Fatalf("skill missing from prompt:\n%s", msgs[0].Content)
	}
	byName := map[string]tool{}
	for _, tl := range r.tools(bot) {
		byName[tl.name] = tl
	}
	env := toolEnv{userID: bot.UserID, bot: bot}
	res, err := byName["load_skill"].run(ctx, env, json.RawMessage(`{"name":"trip"}`))
	if err != nil || !strings.Contains(res.Text, "按天排行程") || !strings.Contains(res.Text, "- tpl.md") {
		t.Fatalf("load_skill: %q %v", res.Text, err)
	}
	res, err = byName["read_skill_file"].run(ctx, env, json.RawMessage(`{"name":"trip","path":"tpl.md"}`))
	if err != nil || res.Text != "模板内容" {
		t.Fatalf("read_skill_file: %q %v", res.Text, err)
	}

	// Turning the skill off applies at once, even to a bot snapshot taken earlier.
	none := []string{}
	if _, err := st.UpdateBot(ctx, bot.UserID, bot.ID, store.BotPatch{Skills: &none}); err != nil {
		t.Fatal(err)
	}
	if _, err := byName["load_skill"].run(ctx, env, json.RawMessage(`{"name":"trip"}`)); err == nil {
		t.Fatal("disabled skill must not load")
	}
	fresh, _ := st.Bot(ctx, bot.UserID, bot.ID)
	msgs, _ = r.buildContext(ctx, fresh)
	if strings.Contains(msgs[0].Content, "# 技能") {
		t.Fatal("no skills section when none enabled")
	}
}

// greedyProvider calls a tool whenever it may, and records the last request.
type greedyProvider struct{ last *llm.Request }

func (g greedyProvider) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	*g.last = req
	if req.NoToolCalls {
		return llm.Response{Text: "总结", ToolCalls: []llm.ToolCall{{ID: "x", Name: "get_current_time", Arguments: "{}"}}}, nil
	}
	return llm.Response{ToolCalls: []llm.ToolCall{{ID: fmt.Sprint(len(req.Messages)), Name: "get_current_time", Arguments: "{}"}}}, nil
}

// On the last step the tools stay listed but calls are off, the model is told
// why, and any call it still makes is dropped.
func TestLastStepKeepsToolsButForbidsCalls(t *testing.T) {
	var last llm.Request
	r, st, bot := newRunner(t, greedyProvider{&last}, Options{MaxSteps: 3})
	ch, _, err := r.Send(context.Background(), bot.UserID, bot, "hi", nil)
	if err != nil {
		t.Fatal(err)
	}
	for range ch {
	}
	if !last.NoToolCalls || len(last.Tools) == 0 || !strings.Contains(last.Messages[len(last.Messages)-1].Content, "上限") {
		t.Fatalf("last request: notools=%v tools=%d", last.NoToolCalls, len(last.Tools))
	}
	msgs, _, _ := st.Messages(context.Background(), bot.ID, "", 50)
	end := msgs[len(msgs)-1]
	if end.Role != "assistant" || end.Text != "总结" || len(end.ToolCalls) != 0 {
		t.Fatalf("final message: %+v", end)
	}
}

// A skill that needs a tool the server lacks (allowed-tools) is hidden.
func TestSkillNeedingMissingToolHidden(t *testing.T) {
	dir := t.TempDir()
	for name, tools := range map[string]string{"vid": "generate_video run_command", "plain": "Bash(git:*) remember"} {
		os.MkdirAll(filepath.Join(dir, name), 0o755)
		os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: d\nallowed-tools: "+tools+"\n---\nbody"), 0o644)
	}
	reg, _ := skills.Load(dir)
	r, _, bot := newRunner(t, llm.Fake{}, Options{Skills: skills.NewLibrary(reg, "")})
	got := skills.Names(r.usableSkills(bot, bot.EnabledSkills))
	if len(got) != 1 || got[0] != "plain" {
		t.Fatalf("usable %v", got)
	}
	r2, _, bot2 := newRunner(t, llm.Fake{}, Options{Skills: skills.NewLibrary(reg, ""), Video: fakeVideo{&llm.VideoRequest{}}, Sandbox: &fakeSandbox{files: map[string][]byte{}}})
	if got := skills.Names(r2.usableSkills(bot2, bot2.EnabledSkills)); len(got) != 2 {
		t.Fatalf("with video: %v", got)
	}
}

// History written by two overlapping processes (a restart) can put a user
// message between a call and its result; the model must still get each call
// immediately followed by its own result.
func TestHistoryInterleavedToolResults(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	add := func(m *store.Message) { m.BotID = bot.ID; m.Status = store.StatusComplete; st.InsertMessage(ctx, m) }
	add(&store.Message{Role: "user", Text: "做视频"})
	add(&store.Message{Role: "assistant", ToolCalls: []store.ToolCall{{ID: "a", Name: "run_command", Arguments: "{}"}}})
	add(&store.Message{Role: "user", Text: "继续"})
	add(&store.Message{Role: "assistant", ToolCalls: []store.ToolCall{{ID: "b", Name: "run_command", Arguments: "{}"}}})
	add(&store.Message{Role: "tool", ToolCallID: "a", Text: "A 的结果"})
	add(&store.Message{Role: "tool", ToolCallID: "b", Text: "B 的结果"})
	add(&store.Message{Role: "tool", ToolCallID: "zzz", Text: "孤儿结果"})
	msgs, _ := r.buildContext(ctx, bot)
	var got []string
	for _, m := range msgs[1:] {
		got = append(got, string(m.Role)+":"+m.ToolCallID+m.Content)
	}
	want := []string{"user:做视频", "assistant:", "tool:aA 的结果", "user:继续", "assistant:", "tool:bB 的结果"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// Shutdown interrupts a running turn instead of letting it run on.
func TestShutdownInterruptsTurns(t *testing.T) {
	sb := &blockingSandbox{fakeSandbox{files: map[string][]byte{}}}
	r, st, bot := newRunner(t, loopProvider{}, Options{Sandbox: sb})
	ch, _, err := r.Send(context.Background(), bot.UserID, bot, "跑一下", nil)
	if err != nil {
		t.Fatal(err)
	}
	codes := make(chan string, 1)
	go func() {
		code := ""
		for ev := range ch {
			if ev.Name == "tool_start" {
				go r.Shutdown(0, 5*time.Second)
			}
			if ev.Name == "error" {
				code, _ = ev.Data.(map[string]any)["code"].(string)
			}
		}
		codes <- code
	}()
	select {
	case code := <-codes:
		if code != "shutdown" {
			t.Fatalf("error code %q", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("turn did not stop")
	}
	r.Wait()
	msgs, _, _ := st.Messages(context.Background(), bot.ID, "", 50)
	for _, m := range msgs {
		if m.Status == store.StatusStreaming {
			t.Fatalf("left streaming: %+v", m)
		}
	}
}

// gateProvider answers once release is closed (or its context ends).
type gateProvider struct{ release chan struct{} }

func (g gateProvider) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	select {
	case <-g.release:
		return llm.Response{Text: "写完了"}, nil
	case <-ctx.Done():
		return llm.Response{}, ctx.Err()
	}
}

// Shutdown lets a running turn finish within the grace period and refuses
// new ones meanwhile; past the grace period the turn is interrupted.
func TestShutdownGrace(t *testing.T) {
	for _, finish := range []bool{true, false} {
		g := gateProvider{release: make(chan struct{})}
		r, st, bot := newRunner(t, g, Options{})
		ch, _, err := r.Send(context.Background(), bot.UserID, bot, "写个攻略", nil)
		if err != nil {
			t.Fatal(err)
		}
		grace := 300 * time.Millisecond
		if finish {
			grace = 5 * time.Second
		}
		stopped := make(chan struct{})
		go func() { r.Shutdown(grace, 5*time.Second); close(stopped) }()
		// Draining: new turns are refused (Shutdown sets the flag first thing).
		deadline := time.Now().Add(2 * time.Second)
		for {
			other := *bot
			other.ID = "b_other"
			_, _, err := r.Send(context.Background(), bot.UserID, &other, "在吗", nil)
			if errors.Is(err, ErrDraining) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("new turn not refused while draining: %v", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if finish {
			close(g.release)
		}
		code := ""
		for ev := range ch {
			if ev.Name == "error" {
				code, _ = ev.Data.(map[string]any)["code"].(string)
			}
		}
		<-stopped
		msgs, _, _ := st.Messages(context.Background(), bot.ID, "", 50)
		last := msgs[len(msgs)-1]
		if finish && (code != "" || last.Text != "写完了" || last.Status != store.StatusComplete) {
			t.Fatalf("finish within grace: code %q last %+v", code, last)
		}
		if !finish && code != "shutdown" {
			t.Fatalf("past grace: code %q", code)
		}
	}
}
