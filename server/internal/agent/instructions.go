package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"icedot.local/server/internal/ids"
	"icedot.local/server/internal/store"
)

// MaxInstructions matches the limit the API puts on a bot's instructions.
const MaxInstructions = 4000

// instructionsTool lets the bot propose a new version of its own
// instructions. Nothing changes until the user approves the card, which shows
// the old and new text; like install_skill, the turn does not wait for it.
func (r *Runner) instructionsTool() tool {
	return tool{
		name: "update_instructions",
		description: "提议修改你自己的设定（用户在 Bot 资料里写给你的指令）。传修改后的完整设定（不是增量），会以卡片形式给用户看改前改后，用户点「确认」后才生效。" +
			"只在用户要你以后一直怎样时使用：改称呼、语气、角色、长期遵守的规则等。一次性的要求直接照做，不要改设定；关于用户本人的事实和偏好用 remember。" +
			"保留原设定里仍然有效的内容，不要擅自删掉用户写的东西。",
		params: `{"type":"object","properties":{` +
			`"instructions":{"type":"string","description":"修改后的完整设定，最多 4000 字"},` +
			`"reason":{"type":"string","description":"一句话说明为什么改、改了什么，给用户看"}},` +
			`"required":["instructions","reason"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct{ Instructions, Reason string }
			if err := json.Unmarshal(args, &a); err != nil {
				return ToolResult{}, errors.New("参数格式错误")
			}
			next := strings.TrimSpace(a.Instructions)
			if n := utf8.RuneCountInString(next); n > MaxInstructions {
				return ToolResult{}, fmt.Errorf("设定太长（%d 字，上限 %d），请精简后再提", n, MaxInstructions)
			}
			fresh, err := r.store.Bot(ctx, env.bot.UserID, env.bot.ID)
			if err != nil {
				return ToolResult{}, err
			}
			cur := strings.TrimSpace(fresh.Instructions)
			if next == cur {
				return ToolResult{}, errors.New("和现在的设定完全一样，不需要修改")
			}
			ap := &store.Approval{ID: ids.New("ap"), Kind: "update_instructions", Status: store.ApprovalPending,
				Instructions: &store.InstructionsInfo{Old: cur, New: next, Reason: strings.TrimSpace(a.Reason)}}
			return ToolResult{
				Text:     "已把新设定提交给用户确认。用户点「确认」后才会生效（下一次回复起使用）；不要重复提交，请告诉用户在上方卡片里确认。",
				Approval: ap,
			}, nil
		},
	}
}

// resolveInstructions applies or drops a proposed change of instructions.
func (r *Runner) resolveInstructions(ctx context.Context, userID string, m *store.Message, approve bool) (*store.Message, error) {
	ap := m.Approval
	info := ap.Instructions
	switch {
	case info == nil:
		ap.Status, ap.Error = store.ApprovalFailed, "缺少设定内容"
	case !approve:
		ap.Status = store.ApprovalRejected
		m.Text = "用户拒绝修改设定，设定保持不变。"
	default:
		b, err := r.store.Bot(ctx, userID, m.BotID)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(b.Instructions) != info.Old {
			ap.Status, ap.Error = store.ApprovalFailed, "设定在这期间被改过了，这个提议已作废"
			m.Text = "设定在提议之后被改过，没有应用。如仍需修改，请基于当前设定重新提议。"
			break
		}
		next := info.New
		if _, err := r.store.UpdateBot(ctx, userID, b.ID, store.BotPatch{Instructions: &next}); err != nil {
			return nil, err
		}
		ap.Status = store.ApprovalApproved
		m.Text = "用户已确认，新设定已生效。"
	}
	if err := r.store.UpdateMessage(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}
