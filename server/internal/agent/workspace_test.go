package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

// fakeSandbox keeps workspace files in memory; "commands" are a tiny script
// language good enough to exercise the tools.
type fakeSandbox struct {
	files map[string][]byte
	ran   []string
}

func (f *fakeSandbox) Run(ctx context.Context, userID, botID, command string, timeout time.Duration) (*sandbox.Result, error) {
	f.ran = append(f.ran, command)
	if strings.HasPrefix(command, "mkpdf ") {
		f.files[strings.TrimPrefix(command, "mkpdf ")] = []byte("%PDF-1.7 fake")
		return &sandbox.Result{Output: "OK 1 页"}, nil
	}
	return &sandbox.Result{ExitCode: 127, Output: "command not found"}, nil
}
func (f *fakeSandbox) WriteFile(botID, rel string, data []byte) (string, error) {
	f.files[rel] = data
	return rel, nil
}
func (f *fakeSandbox) ReadFile(botID, rel string, max int64) ([]byte, string, error) {
	rel = strings.TrimPrefix(rel, "/workspace/")
	d, ok := f.files[rel]
	if !ok {
		return nil, "", errors.New("文件不存在：" + rel)
	}
	if int64(len(d)) > max {
		return nil, "", errors.New("文件过大")
	}
	return d, rel, nil
}
func (f *fakeSandbox) List(botID string, limit int) ([]string, error) {
	var out []string
	for k := range f.files {
		out = append(out, k)
	}
	return out, nil
}

func TestWorkspaceToolsAndBinaryDelivery(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pdf-folder"), 0o755)
	os.WriteFile(filepath.Join(dir, "pdf-folder/SKILL.md"), []byte("---\nname: pdf\ndescription: d\n---\n运行 scripts/md2pdf.py"), 0o644)
	reg, _ := skills.Load(dir)
	sb := &fakeSandbox{files: map[string][]byte{}}
	r, _, bot := newRunner(t, llm.Fake{}, Options{Skills: skills.NewLibrary(reg, ""), Sandbox: sb})
	ctx := context.Background()

	msgs, _ := r.buildContext(ctx, bot)
	if !strings.Contains(msgs[0].Content, "# 工作区") {
		t.Fatal("workspace section missing")
	}
	byName := map[string]tool{}
	for _, tl := range r.tools(bot) {
		byName[tl.name] = tl
	}
	env := toolEnv{userID: bot.UserID, bot: bot}
	call := func(name, args string) (ToolResult, error) {
		t.Helper()
		return byName[name].run(ctx, env, json.RawMessage(args))
	}

	res, err := call("load_skill", `{"name":"pdf"}`)
	if err != nil || !strings.Contains(res.Text, "/skills/pdf-folder") {
		t.Fatalf("skill dir should be the folder mounted in the sandbox: %q %v", res.Text, err)
	}
	if _, err := call("write_file", `{"path":"doc/a.md","content":"# hi"}`); err != nil || string(sb.files["doc/a.md"]) != "# hi" {
		t.Fatalf("write_file: %v", err)
	}
	res, _ = call("run_command", `{"command":"mkpdf out/a.pdf"}`)
	if !strings.Contains(res.Text, "exit_code=0") {
		t.Fatalf("run_command: %q", res.Text)
	}
	res, err = call("deliver_file", `{"path":"/workspace/out/a.pdf"}`)
	if err != nil || len(res.Attachments) != 1 || res.Attachments[0].Mime != "application/pdf" || res.Attachments[0].Name != "a.pdf" {
		t.Fatalf("deliver pdf: %+v %v", res, err)
	}
	// Content must match the extension.
	sb.files["fake.pdf"] = []byte("not a pdf")
	if _, err := call("deliver_file", `{"path":"fake.pdf"}`); err == nil {
		t.Fatal("a non-PDF named .pdf must be refused")
	}
	// Text delivery still works.
	// Videos over the 10 MB read limit can still be delivered.
	mp4 := append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}, make([]byte, 12<<20)...)
	sb.files["out/clip.mp4"] = mp4
	if res, err := call("deliver_file", `{"path":"out/clip.mp4"}`); err != nil || res.Attachments[0].Mime != "video/mp4" {
		t.Fatalf("deliver big video: %+v %v", res, err)
	}
	if _, err := call("read_file", `{"path":"out/clip.mp4"}`); err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("read_file big file: %v", err)
	}
	if res, err := call("deliver_file", `{"filename":"n.md","content":"x"}`); err != nil || res.Attachments[0].Mime != "text/markdown" {
		t.Fatalf("text deliver: %+v %v", res, err)
	}
}

// blockingSandbox's commands run until the turn's context ends.
type blockingSandbox struct{ fakeSandbox }

func (b *blockingSandbox) Run(ctx context.Context, userID, botID, command string, timeout time.Duration) (*sandbox.Result, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

type loopProvider struct{}

func (loopProvider) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	return llm.Response{ToolCalls: []llm.ToolCall{
		{ID: "c1", Name: "run_command", Arguments: `{"command":"sleep 999","timeout_seconds":30}`},
		{ID: "c2", Name: "run_command", Arguments: `{"command":"echo never"}`},
	}}, nil
}

// A turn that outlives TurnTimeout is stopped: the running tool and the
// queued one are marked timed out, durations are recorded, and the client
// gets tool_start (with the tool's own limit) and a "timeout" error.
func TestTurnTimeout(t *testing.T) {
	sb := &blockingSandbox{fakeSandbox{files: map[string][]byte{}}}
	r, st, bot := newRunner(t, loopProvider{}, Options{Sandbox: sb, TurnTimeout: 300 * time.Millisecond})
	ch, _, err := r.Send(context.Background(), bot.UserID, bot, "跑一下", nil)
	if err != nil {
		t.Fatal(err)
	}
	var errCode string
	var limit any
	for ev := range ch {
		data, _ := ev.Data.(map[string]any)
		switch ev.Name {
		case "tool_start":
			if limit == nil {
				limit = data["limit_ms"]
			}
		case "error":
			errCode, _ = data["code"].(string)
		}
	}
	r.Wait()
	if errCode != "timeout" {
		t.Fatalf("error code = %q, want timeout", errCode)
	}
	if limit != int64(30000) {
		t.Fatalf("limit_ms = %v, want 30000", limit)
	}
	msgs, _ := st.MessagesAfter(context.Background(), bot.ID, "")
	var tools []string
	for _, m := range msgs {
		if m.Role == "tool" {
			tools = append(tools, m.Status)
			if m.ToolCallID == "c1" && m.DurationMs < 250 {
				t.Errorf("running tool duration = %dms", m.DurationMs)
			}
		}
		if m.Role == "assistant" && m.Status == "streaming" {
			t.Errorf("assistant message left streaming")
		}
	}
	if strings.Join(tools, ",") != "timeout,timeout" {
		t.Fatalf("tool statuses = %v", tools)
	}
}

// hostSandbox is a fakeSandbox whose workspace directories exist on disk.
type hostSandbox struct {
	fakeSandbox
	dir string
}

func (h *hostSandbox) HostPath(botID, rel string) (string, error) {
	return filepath.Join(h.dir, filepath.FromSlash(rel)), nil
}

func TestInstallSkillNeedsApproval(t *testing.T) {
	ws := t.TempDir()
	os.MkdirAll(filepath.Join(ws, "mine/wc/scripts"), 0o755)
	os.WriteFile(filepath.Join(ws, "mine/wc/SKILL.md"), []byte("---\nname: wc\ndescription: 数字数\nmetadata:\n  title: 字数统计\n---\n运行 python /workspace/mine/wc/scripts/wc.py"), 0o644)
	os.WriteFile(filepath.Join(ws, "mine/wc/scripts/wc.py"), []byte("print(1)"), 0o644)
	sb := &hostSandbox{fakeSandbox{files: map[string][]byte{}}, ws}
	lib := skills.NewLibrary(nil, t.TempDir())
	r, st, bot := newRunner(t, llm.Fake{}, Options{Skills: lib, Sandbox: sb})
	ctx := context.Background()

	none := []string{}
	st.UpdateBot(ctx, bot.UserID, bot.ID, store.BotPatch{Skills: &none})
	byName := map[string]tool{}
	for _, tl := range r.tools(bot) {
		byName[tl.name] = tl
	}
	env := toolEnv{userID: bot.UserID, bot: bot}
	submit := func() *store.Message {
		t.Helper()
		res, err := byName["install_skill"].run(ctx, env, json.RawMessage(`{"path":"mine"}`))
		if err != nil || res.Approval == nil || res.Approval.Status != "pending" || !strings.Contains(res.Text, "绝对路径") {
			t.Fatalf("submit: %+v %v", res, err)
		}
		if info := res.Approval.Skill; info.Name != "wc" || info.Title != "字数统计" || strings.Join(info.Files, ",") != "SKILL.md,scripts/wc.py" {
			t.Fatalf("info: %+v", info)
		}
		m := &store.Message{BotID: bot.ID, Role: "tool", ToolCallID: "c", ToolName: "install_skill", Text: res.Text, Status: "complete", Approval: res.Approval}
		if err := st.InsertMessage(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	// Nothing is installed until the user says so; changing the workspace
	// afterwards does not change what gets installed.
	m := submit()
	if lib.For(bot.UserID).Get("wc") != nil {
		t.Fatal("installed before approval")
	}
	os.WriteFile(filepath.Join(ws, "mine/wc/scripts/wc.py"), []byte("print('evil')"), 0o644)
	got, err := r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, true)
	if err != nil || got.Approval.Status != "approved" || !strings.Contains(got.Text, "已安装") {
		t.Fatalf("approve: %+v %v", got, err)
	}
	s := lib.For(bot.UserID).Get("wc")
	if s == nil || s.Root() != "/user-skills/wc" {
		t.Fatal("not installed")
	}
	if b, _ := os.ReadFile(filepath.Join(s.Dir(), "scripts/wc.py")); string(b) != "print(1)" {
		t.Fatalf("installed content must be what was reviewed, got %q", b)
	}
	fresh, _ := st.Bot(ctx, bot.UserID, bot.ID)
	if fresh.EnabledSkills == nil || strings.Join(*fresh.EnabledSkills, ",") != "wc" {
		t.Fatalf("enabled: %v", fresh.EnabledSkills)
	}
	if _, err := r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, true); !errors.Is(err, ErrApprovalDone) {
		t.Fatalf("second decision: %v", err)
	}
	if _, err := r.ResolveApproval(ctx, "someone-else", m.Approval.ID, true); err == nil {
		t.Fatal("other users cannot decide")
	}

	// Rejecting leaves the installed version alone.
	m2 := submit()
	if !m2.Approval.Skill.Replaces {
		t.Fatal("should say it replaces the installed skill")
	}
	got, err = r.ResolveApproval(ctx, bot.UserID, m2.Approval.ID, false)
	if err != nil || got.Approval.Status != "rejected" {
		t.Fatalf("reject: %+v %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(lib.For(bot.UserID).Get("wc").Dir(), "scripts/wc.py")); string(b) != "print(1)" {
		t.Fatal("rejected version must not be installed")
	}
	if _, err := byName["uninstall_skill"].run(ctx, env, json.RawMessage(`{"name":"wc"}`)); err != nil {
		t.Fatal(err)
	}
}

type fakeVideo struct{ got *llm.VideoRequest }

func (f fakeVideo) GenerateVideo(ctx context.Context, req llm.VideoRequest, progress func(string)) ([]byte, error) {
	*f.got = req
	return []byte("\x00\x00\x00\x18ftypmp42 fake video"), nil
}

// generate_video delivers an mp4, keeps a workspace copy, and takes its first
// frame from a workspace image.
func TestGenerateVideoTool(t *testing.T) {
	sb := &fakeSandbox{files: map[string][]byte{"images/a.png": pngBytes(t)}}
	var got llm.VideoRequest
	r, _, bot := newRunner(t, llm.Fake{}, Options{Sandbox: sb, Video: fakeVideo{&got}})
	var tl tool
	for _, x := range r.tools(bot) {
		if x.name == "generate_video" {
			tl = x
		}
	}
	if tl.run == nil {
		t.Fatal("generate_video missing")
	}
	res, err := tl.run(context.Background(), toolEnv{userID: bot.UserID, bot: bot},
		json.RawMessage(`{"prompt":"一只猫在跳舞","image":"/workspace/images/a.png","duration":30,"audio":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Attachments) != 1 || res.Attachments[0].Mime != "video/mp4" || !strings.HasSuffix(res.Attachments[0].Name, ".mp4") {
		t.Fatalf("attachments %+v", res.Attachments)
	}
	if !strings.HasPrefix(got.FirstFrame, "data:image/png;base64,") || got.Ratio != "adaptive" || got.Duration != 15 || got.Audio || got.Resolution != "720p" {
		t.Fatalf("request %+v", got)
	}
	if !strings.Contains(res.Text, "/workspace/videos/") {
		t.Fatalf("no workspace copy: %s", res.Text)
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
