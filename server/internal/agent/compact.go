package agent

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

// estimateTokens is a deliberately rough, provider-agnostic estimate:
// ~1 token per CJK rune or per 4 bytes of other text, plus a flat cost per image.
func estimateTokens(m *store.Message) int {
	n := 8
	for _, s := range []string{m.Text, m.Reasoning} {
		cjk := 0
		for _, r := range s {
			if r >= 0x2E80 {
				cjk++
			}
		}
		n += cjk + (len(s)-cjk*3)/4
	}
	for _, tc := range m.ToolCalls {
		n += utf8.RuneCountInString(tc.Arguments)/3 + 8
	}
	n += 800 * len(m.Attachments)
	return n
}

const summaryPrompt = `你在维护一段长期对话的记忆摘要。请把「已有摘要」和「新的对话片段」合并成一份更新后的摘要。
要求：
- 保留用户的身份信息、偏好、约定、做过的决定、提到的重要事实和尚未完成的事项。
- 保留 bot 承诺过要做的事。
- 删除寒暄和已经无关的细节。
- 用简洁的条目，使用对话所用的语言，不超过 1500 字。
只输出摘要本身。`

// compact folds the oldest part of the history into the bot's summary when
// the un-summarised history exceeds the context budget. It keeps roughly the
// newest third of the budget verbatim and always cuts right before a user
// message, so tool calls are never separated from their results.
func (r *Runner) compact(ctx context.Context, bot *store.Bot) error {
	_, err := r.compactTo(ctx, bot, r.opts.ContextTokens, false)
	return err
}

// shrink is compaction after the model refused the prompt as too long: the
// token estimate was off, so the budget is set to half of what the history
// is now estimated at, and if no cut fits the budget the history is cut
// before the latest user message (only the current turn stays verbatim).
// It reports whether anything was folded away.
func (r *Runner) shrink(ctx context.Context, bot *store.Bot) (bool, error) {
	hist, err := r.unsummarised(ctx, bot)
	if err != nil {
		return false, err
	}
	total := 0
	for _, m := range hist {
		total += estimateTokens(m)
	}
	return r.compactTo(ctx, bot, min(r.opts.ContextTokens, total/2), true)
}

func (r *Runner) unsummarised(ctx context.Context, bot *store.Bot) ([]*store.Message, error) {
	fresh, err := r.store.Bot(ctx, bot.UserID, bot.ID)
	if err != nil {
		return nil, err
	}
	return r.store.MessagesAfter(ctx, bot.ID, fresh.SummaryUpto)
}

func (r *Runner) compactTo(ctx context.Context, bot *store.Bot, budget int, force bool) (bool, error) {
	fresh, err := r.store.Bot(ctx, bot.UserID, bot.ID)
	if err != nil {
		return false, err
	}
	hist, err := r.store.MessagesAfter(ctx, bot.ID, fresh.SummaryUpto)
	if err != nil {
		return false, err
	}
	total := 0
	for _, m := range hist {
		total += estimateTokens(m)
	}
	if total <= budget && !force {
		return false, nil
	}

	keep := budget / 3
	cut := -1 // messages[:cut] get summarised
	latest := -1
	acc := 0
	for i := len(hist) - 1; i > 0; i-- {
		acc += estimateTokens(hist[i])
		if hist[i].Role != "user" {
			continue
		}
		if latest < 0 {
			latest = i
		}
		if acc >= keep {
			cut = i
			break
		}
	}
	if cut <= 0 && force {
		cut = latest
	}
	if cut <= 0 {
		return false, nil
	}

	var transcript strings.Builder
	for _, m := range hist[:cut] {
		switch m.Role {
		case "user":
			fmt.Fprintf(&transcript, "用户：%s", m.Text)
			if len(m.Attachments) > 0 {
				fmt.Fprintf(&transcript, "（附 %d 张图片）", len(m.Attachments))
			}
		case "assistant":
			if m.Text == "" {
				continue
			}
			fmt.Fprintf(&transcript, "Bot：%s", m.Text)
		case "tool":
			t := []rune(m.Text)
			if len(t) > 300 {
				t = append(t[:300], '…')
			}
			fmt.Fprintf(&transcript, "（工具 %s 返回：%s）", m.ToolName, string(t))
		}
		transcript.WriteString("\n")
	}
	prev := fresh.Summary
	if prev == "" {
		prev = "（无）"
	}
	resp, err := r.provider.Chat(ctx, llm.Request{Messages: []llm.Message{
		{Role: llm.System, Content: summaryPrompt},
		{Role: llm.User, Content: "# 已有摘要\n" + prev + "\n\n# 新的对话片段\n" + transcript.String()},
	}}, nil)
	if err != nil {
		return false, err
	}
	summary := strings.TrimSpace(resp.Text)
	if summary == "" {
		return false, fmt.Errorf("empty summary")
	}
	r.log.Info("compacted history", "bot", bot.ID, "messages", cut, "tokens_before", total, "forced", force)
	return true, r.store.SetSummary(ctx, bot.ID, summary, hist[cut-1].ID)
}
