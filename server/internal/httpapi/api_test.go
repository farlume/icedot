package httpapi_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"icedot.local/server/internal/agent"
	"icedot.local/server/internal/files"
	"icedot.local/server/internal/httpapi"
	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/skills"
	"icedot.local/server/internal/store"
)

type env struct {
	t   *testing.T
	srv *httptest.Server
	api *httpapi.Server
	st  *store.Store
}

func newEnv(t *testing.T, p llm.Provider) *env {
	t.Helper()
	return newEnvWith(t, p, agent.Options{})
}

func newEnvWith(t *testing.T, p llm.Provider, opts agent.Options) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	fs := &files.Service{Dir: filepath.Join(dir, "files"), Store: st}
	r := agent.NewRunner(st, fs, p, nil, opts, log)
	api := httpapi.New(st, fs, r, log)
	api.Registration = httpapi.RegisterOpen
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(func() { srv.Close(); r.Wait() })
	return &env{t: t, srv: srv, api: api, st: st}
}

func (e *env) do(method, path, token string, body any, out any) int {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

type apiErr struct {
	Error struct{ Code string } `json:"error"`
}

func (e *env) register(name string) string {
	var res struct{ Token string }
	if code := e.do("POST", "/api/auth/register", "", map[string]string{"username": name, "password": "secret1"}, &res); code != 201 {
		e.t.Fatalf("register: %d", code)
	}
	return res.Token
}

type sseEvent struct {
	name string
	data map[string]any
}

func (e *env) send(token, botID, text string, atts []string) (int, []sseEvent) {
	e.t.Helper()
	b, _ := json.Marshal(map[string]any{"text": text, "attachment_ids": atts})
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/bots/"+botID+"/messages", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return readSSE(resp)
}

// readSSE collects a whole event stream (non-200 responses yield no events).
func readSSE(resp *http.Response) (int, []sseEvent) {
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return resp.StatusCode, nil
	}
	var evs []sseEvent
	sc := bufio.NewScanner(resp.Body)
	var name string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			var d map[string]any
			_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &d)
			evs = append(evs, sseEvent{name, d})
		}
	}
	return 200, evs
}

type bot struct {
	ID        string
	Name      string
	IsDefault bool `json:"is_default"`
	Unread    bool
}

func TestAuthAndBots(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	tok := e.register("alice")

	var ae apiErr
	if code := e.do("POST", "/api/auth/register", "", map[string]string{"username": "ALICE", "password": "secret1"}, &ae); code != 409 || ae.Error.Code != "username_taken" {
		t.Fatalf("duplicate register: %d %s", code, ae.Error.Code)
	}
	if code := e.do("POST", "/api/auth/login", "", map[string]string{"username": "alice", "password": "nope"}, &ae); code != 401 || ae.Error.Code != "invalid_credentials" {
		t.Fatalf("bad login: %d", code)
	}
	if code := e.do("GET", "/api/bots", "", nil, nil); code != 401 {
		t.Fatalf("unauthenticated: %d", code)
	}

	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	if len(list.Bots) != 1 || !list.Bots[0].IsDefault {
		t.Fatalf("expected one default bot, got %+v", list.Bots)
	}
	def := list.Bots[0]
	if code := e.do("DELETE", "/api/bots/"+def.ID, tok, nil, &ae); code != 409 || ae.Error.Code != "default_bot" {
		t.Fatalf("delete default: %d %s", code, ae.Error.Code)
	}

	if code := e.do("POST", "/api/bots", tok, map[string]any{"name": "x", "shape": "nope", "color": "#000000"}, &ae); code != 400 {
		t.Fatalf("bad shape accepted: %d", code)
	}
	var nb bot
	if code := e.do("POST", "/api/bots", tok, map[string]any{"name": " 画师 ", "shape": "cloud", "color": "#13b8a6"}, &nb); code != 201 || nb.Name != "画师" {
		t.Fatalf("create: %d %+v", code, nb)
	}

	// Another user can't see or touch it.
	other := e.register("bob")
	if code := e.do("GET", "/api/bots/"+nb.ID, other, nil, nil); code != 404 {
		t.Fatalf("cross-user read: %d", code)
	}
	if code := e.do("DELETE", "/api/bots/"+nb.ID, other, nil, nil); code != 404 {
		t.Fatalf("cross-user delete: %d", code)
	}

	newName := "画师2"
	var upd bot
	e.do("PATCH", "/api/bots/"+nb.ID, tok, map[string]any{"name": newName}, &upd)
	if upd.Name != newName {
		t.Fatalf("patch: %+v", upd)
	}
	if code := e.do("DELETE", "/api/bots/"+nb.ID, tok, nil, nil); code != 204 {
		t.Fatalf("delete: %d", code)
	}

	if code := e.do("POST", "/api/auth/logout", tok, nil, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if code := e.do("GET", "/api/me", tok, nil, nil); code != 401 {
		t.Fatalf("token still valid after logout: %d", code)
	}
}

func TestLoginThrottle(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	e.register("carol")
	var ae apiErr
	for i := 0; i < 5; i++ {
		e.do("POST", "/api/auth/login", "", map[string]string{"username": "carol", "password": "wrong"}, nil)
	}
	if code := e.do("POST", "/api/auth/login", "", map[string]string{"username": "carol", "password": "secret1"}, &ae); code != 429 || ae.Error.Code != "too_many_attempts" {
		t.Fatalf("expected throttle, got %d %s", code, ae.Error.Code)
	}
}

func TestConversationWithTools(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	tok := e.register("dave")
	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	b := list.Bots[0]

	code, evs := e.send(tok, b.ID, "现在什么时间", nil)
	if code != 200 {
		t.Fatalf("send: %d", code)
	}
	var names []string
	for _, ev := range evs {
		names = append(names, ev.name)
	}
	got := strings.Join(names, ",")
	if !strings.HasPrefix(got, "user_message,assistant_start,tool_call,assistant_end,tool_start,tool_result,assistant_start,text_delta") ||
		!strings.HasSuffix(got, "assistant_end,done") {
		t.Fatalf("unexpected event order: %s", got)
	}

	e.do("GET", "/api/bots", tok, nil, &list)
	if !list.Bots[0].Unread {
		t.Fatal("expected unread after reply")
	}

	var page struct {
		Messages []store.Message
		HasMore  bool `json:"has_more"`
	}
	e.do("GET", "/api/bots/"+b.ID+"/messages", tok, nil, &page)
	if len(page.Messages) != 4 {
		t.Fatalf("expected 4 messages (user, assistant+call, tool, assistant), got %d", len(page.Messages))
	}
	roles := []string{"user", "assistant", "tool", "assistant"}
	for i, m := range page.Messages {
		if m.Role != roles[i] || m.Status != "complete" {
			t.Fatalf("message %d: %s/%s", i, m.Role, m.Status)
		}
	}
	if !strings.HasPrefix(page.Messages[3].Text, "工具结果：") {
		t.Fatalf("final text: %q", page.Messages[3].Text)
	}
	e.do("GET", "/api/bots", tok, nil, &list)
	if list.Bots[0].Unread {
		t.Fatal("expected read after fetching latest page")
	}

	// Paging.
	var older struct {
		Messages []store.Message
		HasMore  bool `json:"has_more"`
	}
	e.do("GET", "/api/bots/"+b.ID+"/messages?limit=2", tok, nil, &page)
	if len(page.Messages) != 2 || !page.HasMore {
		t.Fatalf("page: %d more=%v", len(page.Messages), page.HasMore)
	}
	e.do("GET", "/api/bots/"+b.ID+"/messages?limit=2&before="+page.Messages[0].ID, tok, nil, &older)
	if len(older.Messages) != 2 || older.HasMore || older.Messages[1].ID >= page.Messages[0].ID {
		t.Fatalf("older page wrong: %+v", older)
	}

	// Search.
	var sr struct {
		Bots     []bot
		Messages []store.Message
	}
	e.do("GET", "/api/search?q="+"什么时间", tok, nil, &sr)
	if len(sr.Messages) != 1 || sr.Messages[0].Role != "user" {
		t.Fatalf("search: %+v", sr.Messages)
	}
	e.do("GET", "/api/search?q=ice", tok, nil, &sr)
	if len(sr.Bots) != 1 {
		t.Fatalf("bot search: %+v", sr.Bots)
	}
}

func TestBusyAndStop(t *testing.T) {
	e := newEnv(t, llm.Fake{Delay: 20 * time.Millisecond})
	tok := e.register("erin")
	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	b := list.Bots[0]

	done := make(chan []sseEvent)
	go func() {
		_, evs := e.send(tok, b.ID, strings.Repeat("长", 200), nil)
		done <- evs
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		var bb struct{ Busy bool }
		e.do("GET", "/api/bots/"+b.ID, tok, nil, &bb)
		if bb.Busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bot never became busy")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var ae apiErr
	if code, _ := e.send(tok, b.ID, "again", nil); code != 409 {
		t.Fatalf("expected 409 while busy, got %d", code)
	}
	_ = ae

	// A client that lost its stream re-attaches: the turn so far is replayed
	// from user_message, then it follows live until done.
	attach := func() (int, []sseEvent) {
		req, _ := http.NewRequest("GET", e.srv.URL+"/api/bots/"+b.ID+"/stream", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return readSSE(resp)
	}
	attached := make(chan []sseEvent)
	go func() { _, evs := attach(); attached <- evs }()
	time.Sleep(50 * time.Millisecond)

	e.do("POST", "/api/bots/"+b.ID+"/stop", tok, nil, nil)
	evs := <-done
	if re := <-attached; len(re) < 3 || re[0].name != "user_message" || re[len(re)-1].name != "done" {
		t.Fatalf("attached stream: %v", re)
	}
	if code, _ := attach(); code != 204 {
		t.Fatalf("attach when idle: %d", code)
	}
	last := evs[len(evs)-1]
	if last.name != "done" {
		t.Fatalf("last event %s", last.name)
	}
	var page struct{ Messages []store.Message }
	e.do("GET", "/api/bots/"+b.ID+"/messages", tok, nil, &page)
	if st := page.Messages[len(page.Messages)-1].Status; st != "cancelled" {
		t.Fatalf("expected cancelled, got %s", st)
	}
	// The bot accepts new messages after stopping.
	if code, _ := e.send(tok, b.ID, "hi", nil); code != 200 {
		t.Fatalf("send after stop: %d", code)
	}
}

func TestUploadAndAttachment(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	tok := e.register("frank")
	other := e.register("grace")

	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.White)
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)

	upload := func(token string, data []byte) (int, store.Attachment) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "a.png")
		fw.Write(data)
		mw.Close()
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/uploads", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var a store.Attachment
		_ = json.NewDecoder(resp.Body).Decode(&a)
		return resp.StatusCode, a
	}
	if code, _ := upload(tok, []byte("not an image")); code != 415 {
		t.Fatalf("text upload: %d", code)
	}
	code, att := upload(tok, pngBuf.Bytes())
	if code != 201 || att.Width != 3 || att.Height != 2 || att.Mime != "image/png" {
		t.Fatalf("upload: %d %+v", code, att)
	}

	resp, err := http.Get(e.srv.URL + att.URL + "?access_token=" + tok)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("download via access_token: %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()
	resp, _ = http.Get(e.srv.URL + att.URL + "?access_token=" + other)
	if resp.StatusCode != 404 {
		t.Fatalf("other user downloaded file: %d", resp.StatusCode)
	}
	resp.Body.Close()
	// access_token is only honoured for file downloads.
	resp, _ = http.Get(e.srv.URL + "/api/bots?access_token=" + tok)
	if resp.StatusCode != 401 {
		t.Fatalf("access_token accepted outside /api/files: %d", resp.StatusCode)
	}
	resp.Body.Close()

	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	_, evs := e.send(tok, list.Bots[0].ID, "看图", []string{att.ID})
	var final string
	for _, ev := range evs {
		if ev.name == "assistant_end" {
			final = ev.data["message"].(map[string]any)["text"].(string)
		}
	}
	if !strings.Contains(final, "1 张图片") {
		t.Fatalf("model did not receive image: %q", final)
	}

	// Another user can't attach my file.
	var ol struct{ Bots []bot }
	e.do("GET", "/api/bots", other, nil, &ol)
	if code, _ := e.send(other, ol.Bots[0].ID, "steal", []string{att.ID}); code != 400 {
		t.Fatalf("cross-user attachment: %d", code)
	}
}

func TestDeliverableAttachedToFinalReply(t *testing.T) {
	e := newEnv(t, llm.Fake{})
	tok := e.register("henry")
	var list struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &list)
	b := list.Bots[0]

	_, evs := e.send(tok, b.ID, "帮我写个文件", nil)
	if evs[len(evs)-1].name != "done" {
		t.Fatalf("turn did not finish: %+v", evs[len(evs)-1])
	}
	var page struct{ Messages []store.Message }
	e.do("GET", "/api/bots/"+b.ID+"/messages", tok, nil, &page)
	if len(page.Messages) != 4 {
		t.Fatalf("expected user, assistant(call), tool, assistant; got %d", len(page.Messages))
	}
	tool, final := page.Messages[2], page.Messages[3]
	if len(tool.Attachments) != 0 {
		t.Fatal("deliverable must not stay on the tool message")
	}
	if final.Role != "assistant" || len(final.Attachments) != 1 {
		t.Fatalf("final reply should carry the deliverable: %+v", final)
	}
	att := final.Attachments[0]
	if att.Name != "note.md" || att.Mime != "text/markdown" || att.Size == 0 {
		t.Fatalf("attachment: %+v", att)
	}

	resp, err := http.Get(e.srv.URL + att.URL + "?access_token=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") || !strings.Contains(cd, "note.md") {
		t.Fatalf("Content-Disposition: %q", cd)
	}
	if !strings.Contains(string(body), "帮我写个文件") {
		t.Fatalf("body: %q", body)
	}

	var bl struct {
		Bots []struct {
			Preview *string `json:"last_message_preview"`
		}
	}
	e.do("GET", "/api/bots", tok, nil, &bl)
	if bl.Bots[0].Preview == nil || *bl.Bots[0].Preview == "" {
		t.Fatal("expected a preview")
	}
}

func TestBotSkills(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"alpha", "beta"} {
		os.MkdirAll(filepath.Join(dir, n), 0o755)
		os.WriteFile(filepath.Join(dir, n, "SKILL.md"), []byte("---\ntitle: T-"+n+"\ndescription: d\n---\nbody"), 0o644)
	}
	reg, _ := skills.Load(dir)
	e := newEnvWith(t, llm.Fake{}, agent.Options{Skills: skills.NewLibrary(reg, filepath.Join(t.TempDir(), "user-skills"))})
	tok := e.register("skiller")

	var list struct {
		Skills []struct{ Name, Title, Description string }
	}
	if code := e.do("GET", "/api/skills", tok, nil, &list); code != 200 || len(list.Skills) != 2 || list.Skills[0].Title != "T-alpha" {
		t.Fatalf("list skills: %d %+v", code, list)
	}

	type bot struct {
		ID     string
		Skills []string
	}
	var bots struct{ Bots []bot }
	e.do("GET", "/api/bots", tok, nil, &bots)
	def := bots.Bots[0]
	if strings.Join(def.Skills, ",") != "alpha,beta" {
		t.Fatalf("default bot gets every skill: %v", def.Skills)
	}

	var b bot
	if code := e.do("PATCH", "/api/bots/"+def.ID, tok, map[string]any{"skills": []string{"beta", "beta"}}, &b); code != 200 || strings.Join(b.Skills, ",") != "beta" {
		t.Fatalf("patch: %d %v", code, b.Skills)
	}
	// Absent key leaves the setting alone.
	e.do("PATCH", "/api/bots/"+def.ID, tok, map[string]any{"name": "Ice2"}, &b)
	if strings.Join(b.Skills, ",") != "beta" {
		t.Fatalf("absent skills should not change: %v", b.Skills)
	}
	if code := e.do("PATCH", "/api/bots/"+def.ID, tok, map[string]any{"skills": []string{}}, &b); code != 200 || len(b.Skills) != 0 {
		t.Fatalf("empty list disables all: %v", b.Skills)
	}
	if code := e.do("PATCH", "/api/bots/"+def.ID, tok, map[string]any{"skills": nil}, &b); code != 200 || len(b.Skills) != 2 {
		t.Fatalf("null resets to all: %v", b.Skills)
	}
	var ae apiErr
	if code := e.do("PATCH", "/api/bots/"+def.ID, tok, map[string]any{"skills": []string{"nope"}}, &ae); code != 400 || ae.Error.Code != "invalid_request" {
		t.Fatalf("unknown skill: %d %+v", code, ae)
	}
	if code := e.do("POST", "/api/bots", tok, map[string]any{"name": "x", "shape": "round", "color": "#112233", "skills": []string{"alpha"}}, &b); code != 201 || strings.Join(b.Skills, ",") != "alpha" {
		t.Fatalf("create with skills: %d %v", code, b.Skills)
	}
}
