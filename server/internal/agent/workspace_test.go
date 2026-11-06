package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/skills"
)

// fakeSandbox keeps workspace files in memory; "commands" are a tiny script
// language good enough to exercise the tools.
type fakeSandbox struct {
	files map[string][]byte
	ran   []string
}

func (f *fakeSandbox) Run(ctx context.Context, botID, command string, timeout time.Duration) (*sandbox.Result, error) {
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
func (f *fakeSandbox) ReadFile(botID, rel string) ([]byte, string, error) {
	rel = strings.TrimPrefix(rel, "/workspace/")
	d, ok := f.files[rel]
	if !ok {
		return nil, "", errors.New("文件不存在：" + rel)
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
	r, _, bot := newRunner(t, llm.Fake{}, Options{Skills: reg, Sandbox: sb})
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
	if res, err := call("deliver_file", `{"filename":"n.md","content":"x"}`); err != nil || res.Attachments[0].Mime != "text/markdown" {
		t.Fatalf("text deliver: %+v %v", res, err)
	}
}
