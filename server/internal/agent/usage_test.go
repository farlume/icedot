package agent

import (
	"context"
	"errors"
	"testing"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

type usageProvider struct{}

func (usageProvider) Chat(ctx context.Context, req llm.Request, onText func(string)) (llm.Response, error) {
	return llm.Response{Text: "好", Usage: llm.Usage{Prompt: 1000, Completion: 200, Cached: 600}}, nil
}

func drain(ch <-chan Event) {
	for range ch {
	}
}

func TestUsageAndDailyLimit(t *testing.T) {
	r, st, bot := newRunner(t, usageProvider{}, Options{Limits: Limits{Tokens: 1000}, Models: Models{Chat: "m1"}})
	ctx := context.Background()

	ch, _, err := r.Send(ctx, bot.UserID, bot, "一", nil)
	if err != nil {
		t.Fatal(err)
	}
	drain(ch)
	u, _ := st.DayUsage(ctx, bot.UserID, store.Today())
	if u.Calls != 1 || u.PromptTokens != 1000 || u.CachedTokens != 600 || u.Billable() != 600 {
		t.Fatalf("usage: %+v", u)
	}

	ch, _, err = r.Send(ctx, bot.UserID, bot, "二", nil)
	if err != nil {
		t.Fatal(err)
	}
	drain(ch)
	// 1200 billable tokens now: the next message is refused.
	if _, _, err := r.Send(ctx, bot.UserID, bot, "三", nil); !errors.Is(err, ErrQuota) {
		t.Fatalf("want ErrQuota, got %v", err)
	}
	rows, _ := st.UserUsage(ctx, bot.UserID, "2000-01-01")
	if len(rows) != 1 || rows[0].Calls != 2 {
		t.Fatalf("rows: %+v", rows)
	}
	all, _ := st.UsageByUser(ctx, "2000-01-01")
	if len(all) != 1 || all[0].UserID != "u1" {
		t.Fatalf("by user: %+v", all)
	}

	// Media limits.
	r.opts.Limits.Videos = 1
	if err := r.checkMedia(ctx, bot.UserID, true); err != nil {
		t.Fatal(err)
	}
	r.addUsage(bot, store.Usage{Model: "v", Videos: 1})
	if err := r.checkMedia(ctx, bot.UserID, true); err == nil {
		t.Fatal("video limit not enforced")
	}
}
