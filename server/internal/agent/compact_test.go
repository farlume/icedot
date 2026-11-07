package agent

import (
	"context"
	"strings"
	"sync"
	"testing"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

// windowProvider refuses prompts with more than max messages the way DeepSeek
// does, and answers summary requests.
type windowProvider struct {
	max   int
	mu    sync.Mutex
	sizes []int
}

func (p *windowProvider) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	if req.Messages[0].Content == summaryPrompt {
		return llm.Response{Text: "- 用户之前聊了很多"}, nil
	}
	p.mu.Lock()
	p.sizes = append(p.sizes, len(req.Messages))
	p.mu.Unlock()
	if len(req.Messages) > p.max {
		return llm.Response{}, &llm.HTTPError{Status: 400, Body: `{"error":{"message":"This model's maximum context length is 131072 tokens. However, you requested 140000 tokens. Please reduce the length of the messages.","type":"invalid_request_error"}}`}
	}
	return llm.Response{Text: "好的"}, nil
}

func TestContextTooLong(t *testing.T) {
	if !llm.ContextTooLong(&llm.HTTPError{Status: 400, Body: "maximum context length is 131072 tokens"}) {
		t.Fatal("deepseek message not recognised")
	}
	if llm.ContextTooLong(&llm.HTTPError{Status: 401, Body: "context length"}) || llm.ContextTooLong(&llm.HTTPError{Status: 400, Body: "bad tool"}) {
		t.Fatal("false positive")
	}
}

// When the estimate lets through more than the model accepts, the turn folds
// the history into the summary and retries once instead of failing.
func TestTurnShrinksOnContextTooLong(t *testing.T) {
	p := &windowProvider{max: 10}
	r, st, bot := newRunner(t, p, Options{})
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "user", Text: "问", Status: store.StatusComplete})
		st.InsertMessage(ctx, &store.Message{BotID: bot.ID, Role: "assistant", Text: "答", Status: store.StatusComplete})
	}
	ch, _, err := r.Send(ctx, bot.UserID, bot, "继续", nil)
	if err != nil {
		t.Fatal(err)
	}
	for ev := range ch {
		if ev.Name == "error" {
			t.Fatalf("turn failed: %v", ev.Data)
		}
	}
	if len(p.sizes) != 2 || p.sizes[1] > p.max {
		t.Fatalf("calls: %v", p.sizes)
	}
	fresh, _ := st.Bot(ctx, bot.UserID, bot.ID)
	if !strings.Contains(fresh.Summary, "聊了很多") {
		t.Fatal("history not summarised")
	}
	msgs, _, _ := st.Messages(ctx, bot.ID, "", 5)
	if last := msgs[len(msgs)-1]; last.Text != "好的" || last.Status != store.StatusComplete {
		t.Fatalf("last: %+v", last)
	}

	// If even the current turn alone does not fit, the error says so.
	p.max = 1
	ch, _, _ = r.Send(ctx, bot.UserID, bot, "再来", nil)
	msg := ""
	for ev := range ch {
		if ev.Name == "error" {
			msg, _ = ev.Data.(map[string]any)["message"].(string)
		}
	}
	if !strings.Contains(msg, "超出了模型能处理的长度") {
		t.Fatalf("error: %q", msg)
	}
}
