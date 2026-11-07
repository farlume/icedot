package agent

import (
	"context"
	"errors"
	"fmt"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

// Limits caps what one user may consume per day; zero fields mean no limit.
type Limits struct {
	Tokens int // model tokens, cache hits not counted
	Images int
	Videos int
}

// Models names the models in usage records.
type Models struct{ Chat, Image, Video string }

// Limits returns the configured daily limits.
func (r *Runner) Limits() Limits { return r.opts.Limits }

// ErrQuota is returned when a user reached a daily limit.
var ErrQuota = errors.New("今天的用量已达上限，明天再来吧")

// chat calls the model and records the tokens it used against the bot's
// owner, also when the call fails part-way.
func (r *Runner) chat(ctx context.Context, bot *store.Bot, req llm.Request, onText func(string)) (llm.Response, error) {
	resp, err := r.provider.Chat(ctx, req, onText)
	if u := resp.Usage; u != (llm.Usage{}) || err == nil {
		r.addUsage(bot, store.Usage{Model: r.opts.Models.Chat, Calls: 1,
			PromptTokens: u.Prompt, CompletionTokens: u.Completion, CachedTokens: u.Cached})
	}
	return resp, err
}

func (r *Runner) addUsage(bot *store.Bot, u store.Usage) {
	u.UserID, u.BotID = bot.UserID, bot.ID
	if u.Model == "" {
		u.Model = "default"
	}
	// Counting must not fail a reply, nor be skipped when the turn was stopped.
	if err := r.store.AddUsage(context.WithoutCancel(context.Background()), u); err != nil {
		r.log.Warn("recording usage failed", "bot", bot.ID, "err", err)
	}
}

// checkTokens returns ErrQuota once the user used up today's tokens.
func (r *Runner) checkTokens(ctx context.Context, userID string) error {
	if r.opts.Limits.Tokens <= 0 {
		return nil
	}
	u, err := r.store.DayUsage(ctx, userID, store.Today())
	if err != nil {
		return err
	}
	if u.Billable() >= r.opts.Limits.Tokens {
		return ErrQuota
	}
	return nil
}

// checkMedia refuses another image or video once today's limit is reached.
func (r *Runner) checkMedia(ctx context.Context, userID string, video bool) error {
	limit, what := r.opts.Limits.Images, "图片"
	if video {
		limit, what = r.opts.Limits.Videos, "视频"
	}
	if limit <= 0 {
		return nil
	}
	u, err := r.store.DayUsage(ctx, userID, store.Today())
	if err != nil {
		return err
	}
	n := u.Images
	if video {
		n = u.Videos
	}
	if n >= limit {
		return fmt.Errorf("今天已经生成了 %d 个%s，达到每日上限，明天再试", n, what)
	}
	return nil
}
