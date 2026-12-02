package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nightlume/icedot/server/internal/agent"
	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/httpapi"
	"github.com/nightlume/icedot/server/internal/secret"
	"github.com/nightlume/icedot/server/internal/store"
)

type testEnv struct {
	t      *testing.T
	st     *store.Store
	hub    *device.Hub
	runner *agent.Runner
	api    *httpapi.Server
	srv    *httptest.Server
}

type apiErr struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "ice.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := secret.Load("", filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	fs := &files.Service{Dir: filepath.Join(dir, "files"), Store: st}
	hub := device.NewHub()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner := agent.NewRunner(st, fs, agent.Options{
		Devices:           hub,
		DeviceTurnTimeout: 30 * time.Second,
		SetupTimeout:      30 * time.Second,
		Secret:            box,
	}, log)
	api := httpapi.New(st, fs, runner, box, log)
	api.Registration = httpapi.RegisterOpen
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return &testEnv{t: t, st: st, hub: hub, runner: runner, api: api, srv: srv}
}

func (e *testEnv) do(method, path, token string, in, out any) int {
	e.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			e.t.Fatalf("%s %s (%d): unmarshal %q: %v", method, path, resp.StatusCode, string(b), err)
		}
	}
	return resp.StatusCode
}

func (e *testEnv) register(username string) string {
	var res struct {
		Token string `json:"token"`
	}
	code := e.do("POST", "/api/auth/register", "", map[string]string{
		"username": username, "password": "password123", "display_name": username,
	}, &res)
	if code != http.StatusCreated {
		e.t.Fatalf("register %s: status %d", username, code)
	}
	return res.Token
}

func TestInviteRegistration(t *testing.T) {
	e := newEnv(t)
	e.api.Registration = httpapi.RegisterInvite
	reg := func(name, code string) (int, string) {
		var ae apiErr
		n := e.do("POST", "/api/auth/register", "", map[string]string{"username": name, "password": "secret1", "invite_code": code}, &ae)
		return n, ae.Error.Code
	}
	var opts struct{ Registration string }
	if e.do("GET", "/api/auth/options", "", nil, &opts); opts.Registration != "invite" {
		t.Fatalf("options: %+v", opts)
	}
	if n, c := reg("newbie1", ""); n != 400 || c != "invite_required" {
		t.Fatalf("no code: %d %s", n, c)
	}
	inv, err := e.st.CreateInvite(context.Background(), 1, 0, "test")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := reg("newbie1", strings.ToLower(inv.Code)); n != 201 {
		t.Fatalf("good code: %d", n)
	}
	if n, c := reg("newbie2", inv.Display()); n != 400 || c != "invalid_invite" {
		t.Fatalf("used code: %d %s", n, c)
	}
	e.api.Registration = httpapi.RegisterClosed
	if n, c := reg("newbie3", inv.Code); n != 403 || c != "registration_closed" {
		t.Fatalf("closed: %d %s", n, c)
	}
}

func TestPairingCLIAuthAgentTurnAndSchedules(t *testing.T) {
	e := newEnv(t)
	userTok := e.register("alice")

	// 1. Create pairing token & check install script
	var pair struct {
		ID         string `json:"id"`
		Token      string `json:"token"`
		InstallCmd string `json:"install_cmd"`
	}
	if n := e.do("POST", "/api/pairings", userTok, nil, &pair); n != 201 {
		t.Fatalf("create pairing: %d", n)
	}
	if !strings.HasPrefix(pair.Token, "pair_") || !strings.Contains(pair.InstallCmd, pair.Token) {
		t.Fatalf("unexpected pairing: %+v", pair)
	}
	resp, err := http.Get(e.srv.URL + "/install.sh")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("install.sh: %v %v", resp, err)
	}
	scriptBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(scriptBytes), "downloads/ice-") {
		t.Fatalf("install.sh missing download url")
	}

	// 2. Device enrolls using pairing token (no password)
	var enroll struct {
		Device struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"device"`
		Token string `json:"token"`
	}
	caps := device.Capabilities{
		Platform: "darwin/arm64",
		Hostname: "macbook.local",
		HomeDir:  "/Users/alice",
		Providers: []device.ProviderCapability{
			{ID: device.ProviderClaude, Name: "Claude Code", Installed: true, Version: "2.1.0", DefaultModel: "sonnet", Models: []device.ModelInfo{{ID: "sonnet"}}},
			{ID: device.ProviderCodex, Name: "Codex", Installed: true, Version: "0.9.0", DefaultModel: "gpt-5.3-codex", Models: []device.ModelInfo{{ID: "gpt-5.3-codex"}}},
		},
	}
	if n := e.do("POST", "/api/devices/enroll", "", map[string]any{
		"token": pair.Token, "name": "Alice MacBook", "platform": "darwin/arm64", "hostname": "macbook.local", "capabilities": caps,
	}, &enroll); n != 201 {
		t.Fatalf("enroll: %d", n)
	}
	devTok := enroll.Token
	if !strings.HasPrefix(devTok, "dev_") {
		t.Fatalf("expected dev_ token, got %q", devTok)
	}
	// Pairing token cannot be reused
	if n := e.do("POST", "/api/devices/enroll", "", map[string]any{"token": pair.Token}, nil); n != 400 {
		t.Fatalf("reused pairing token should fail, got %d", n)
	}
	// Poll pairing status -> enrolled
	var pstat struct {
		Status   string `json:"status"`
		DeviceID string `json:"device_id"`
	}
	if n := e.do("GET", "/api/pairings/"+pair.ID, userTok, nil, &pstat); n != 200 || pstat.Status != "enrolled" || pstat.DeviceID != enroll.Device.ID {
		t.Fatalf("pairing status: %d %+v", n, pstat)
	}

	// 3. Connect simulated device daemon to Hub
	out, unregister := e.hub.Connect(enroll.Device.ID)
	defer unregister()

	// 4. Use dev_ token (as `ice` CLI) to create an agent with Codex + env vars + init script!
	var bot struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Provider    string   `json:"provider"`
		Model       string   `json:"model"`
		SetupStatus string   `json:"setup_status"`
		EnvKeys     []string `json:"env_keys"`
	}
	if n := e.do("POST", "/api/bots", devTok, map[string]any{
		"name":        "backend-bot",
		"provider":    "codex",
		"model":       "gpt-5.3-codex",
		"device_dir":  "/Users/alice/work/api",
		"init_script": "echo ready",
		"env":         map[string]string{"API_KEY": "secret-val", "ENV": "dev"},
	}, &bot); n != 201 {
		t.Fatalf("create bot via dev_ token: %d", n)
	}
	if bot.Provider != "codex" || bot.Model != "gpt-5.3-codex" || len(bot.EnvKeys) != 2 {
		t.Fatalf("unexpected bot: %+v", bot)
	}

	// Device receives OutSetup and completes it
	select {
	case o := <-out:
		if o.Name != device.OutSetup {
			t.Fatalf("expected OutSetup, got %s", o.Name)
		}
		sr := o.Data.(device.SetupRequest)
		if sr.Env["API_KEY"] != "secret-val" {
			t.Fatalf("setup env missing API_KEY: %+v", sr.Env)
		}
		if n := e.do("POST", "/api/device/setups/"+sr.SetupID+"/events", devTok, device.SetupEventBatch{
			Events: []device.SetupEvent{
				{Type: device.SetupEvLog, Text: "ready\n"},
				{Type: device.SetupEvDone, ResolvedDir: "/Users/alice/work/api"},
			},
		}, nil); n != 204 {
			t.Fatalf("post setup events: %d", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for OutSetup")
	}

	// Wait briefly for setup goroutine to persist ready status
	time.Sleep(50 * time.Millisecond)
	if n := e.do("GET", "/api/bots/backend-bot", devTok, nil, &bot); n != 200 || bot.SetupStatus != "ready" {
		t.Fatalf("bot lookup by name after setup: %d %+v", n, bot)
	}

	// 5. Send a chat message and simulate Codex responding via device events
	doneChat := make(chan string, 1)
	go func() {
		body, _ := json.Marshal(map[string]any{"text": "hello codex"})
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/bots/"+bot.ID+"/messages", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+userTok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			doneChat <- "err:" + err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		doneChat <- string(b)
	}()

	select {
	case o := <-out:
		if o.Name != device.OutTurn {
			t.Fatalf("expected OutTurn, got %s", o.Name)
		}
		tr := o.Data.(device.TurnRequest)
		if tr.Provider != "codex" || tr.Model != "gpt-5.3-codex" || tr.Env["API_KEY"] != "secret-val" {
			t.Fatalf("unexpected TurnRequest: %+v", tr)
		}
		e.do("POST", "/api/device/turns/"+tr.TurnID+"/events", devTok, device.EventBatch{
			Events: []device.Event{
				{Type: device.EvSession, SessionID: "thr_99"},
				{Type: device.EvText, Text: "Hi from Codex!"},
				{Type: device.EvResult, SessionID: "thr_99"},
			},
		}, nil)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for OutTurn")
	}

	sseBody := <-doneChat
	if !strings.Contains(sseBody, "Hi from Codex!") {
		t.Fatalf("unexpected SSE body: %s", sseBody)
	}

	// 6. Create & list cron schedule via `dev_` CLI token
	var sched struct {
		ID         string `json:"id"`
		RepeatText string `json:"repeat_text"`
	}
	if n := e.do("POST", "/api/bots/backend-bot/tasks", devTok, map[string]any{
		"cron_expr": "0 9 * * *",
		"prompt":    "检查测试状态",
	}, &sched); n != 201 {
		t.Fatalf("create schedule: %d", n)
	}
	if !strings.Contains(sched.RepeatText, "0 9 * * *") {
		t.Fatalf("unexpected schedule: %+v", sched)
	}
	var allScheds struct {
		Schedules []map[string]any `json:"schedules"`
	}
	if n := e.do("GET", "/api/schedules", devTok, nil, &allScheds); n != 200 || len(allScheds.Schedules) != 1 {
		t.Fatalf("list schedules: %d %+v", n, allScheds)
	}
	if n := e.do("DELETE", "/api/schedules/"+sched.ID, devTok, nil, nil); n != 204 {
		t.Fatalf("delete schedule: %d", n)
	}

	// 7. Disable CLI on device -> dev_ token must be rejected with 403 on /api/bots
	f := false
	if n := e.do("PATCH", "/api/devices/"+enroll.Device.ID, userTok, map[string]any{"cli_enabled": f}, nil); n != 200 {
		t.Fatalf("disable cli: %d", n)
	}
	if n := e.do("GET", "/api/bots", devTok, nil, nil); n != 403 {
		t.Fatalf("expected 403 when cli_enabled=false, got %d", n)
	}
}
