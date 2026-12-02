package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nightlume/icedot/server/internal/store"
)

func TestQuickPromptsApprovalsAndWebPWA(t *testing.T) {
	e := newEnv(t)
	tok := e.register("alice")

	// 1. Web PWA served at / and /manifest.json
	res, err := http.Get(e.srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("expected 200 text/html at /, got %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res, err = http.Get(e.srv.URL + "/manifest.json")
	if err != nil {
		t.Fatalf("GET /manifest.json: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 at /manifest.json, got %d", res.StatusCode)
	}

	// Create a bot directly in store to test prompts & approvals.
	var me struct {
		ID string `json:"id"`
	}
	if code := e.do("GET", "/api/me", tok, nil, &me); code != http.StatusOK {
		t.Fatalf("get me: %d", code)
	}
	bot, err := e.st.CreateBot(context.Background(), me.ID, store.BotInput{Name: "helper"})
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}

	// 2. Quick Prompts CRUD
	var qp struct {
		ID string `json:"id"`
	}
	if code := e.do("POST", "/api/bots/"+bot.ID+"/prompts", tok, map[string]any{
		"label":  "每日简报",
		"prompt": "汇总今天的未读邮件和日程",
	}, &qp); code != http.StatusCreated {
		t.Fatalf("add prompt: %d", code)
	}

	var list struct {
		Prompts []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"prompts"`
	}
	if code := e.do("GET", "/api/bots/"+bot.ID+"/prompts", tok, nil, &list); code != http.StatusOK {
		t.Fatalf("list prompts: %d", code)
	}
	if len(list.Prompts) != 1 || list.Prompts[0].Label != "每日简报" {
		t.Fatalf("unexpected prompts list: %+v", list.Prompts)
	}

	if code := e.do("DELETE", "/api/bots/"+bot.ID+"/prompts/"+qp.ID, tok, nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete prompt: %d", code)
	}

	// 3. Interactive Approval (non-blocking + decision)
	var apr struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if code := e.do("POST", "/api/bots/"+bot.ID+"/approvals", tok, map[string]any{
		"kind":    "gmail_send",
		"summary": "发送周报邮件给 team@example.com",
		"wait":    false,
	}, &apr); code != http.StatusCreated {
		t.Fatalf("request approval: %d", code)
	}
	if apr.Status != "pending" || apr.ID == "" {
		t.Fatalf("unexpected approval: %+v", apr)
	}

	var dec struct {
		Status string `json:"status"`
	}
	if code := e.do("POST", "/api/approvals/"+apr.ID+"/decision", tok, map[string]any{"approve": true}, &dec); code != http.StatusOK || dec.Status != "approved" {
		t.Fatalf("expected approved, got %d %+v", code, dec)
	}

	// 4. Blocking approval waiter unblocks on decision
	done := make(chan string, 1)
	go func() {
		var out struct {
			Status string `json:"status"`
		}
		_ = e.do("POST", "/api/bots/"+bot.ID+"/approvals", tok, map[string]any{
			"kind":            "shell",
			"summary":         "rm -rf ./tmp",
			"wait":            true,
			"timeout_seconds": 5,
		}, &out)
		done <- out.Status
	}()

	var pendingID string
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var p struct {
			Approvals []struct {
				Approval struct {
					ID string `json:"id"`
				} `json:"approval"`
			} `json:"approvals"`
		}
		_ = e.do("GET", "/api/approvals/pending", tok, nil, &p)
		if len(p.Approvals) > 0 {
			pendingID = p.Approvals[0].Approval.ID
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if pendingID == "" {
		t.Fatal("timed out waiting for pending approval")
	}
	if code := e.do("POST", "/api/approvals/"+pendingID+"/decision", tok, map[string]any{"approve": false}, nil); code != http.StatusOK {
		t.Fatalf("deny approval: %d", code)
	}

	select {
	case st := <-done:
		if st != "denied" {
			t.Fatalf("expected waiter status denied, got %q", st)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocking approval waiter did not unblock")
	}
}
