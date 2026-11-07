package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/store"
)

func TestUpdateInstructionsNeedsApproval(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	old := "你是小冰。"
	st.UpdateBot(ctx, bot.UserID, bot.ID, store.BotPatch{Instructions: &old})

	var tl tool
	for _, x := range r.tools(bot) {
		if x.name == "update_instructions" {
			tl = x
		}
	}
	if tl.run == nil {
		t.Fatal("update_instructions missing")
	}
	env := toolEnv{userID: bot.UserID, bot: bot}
	propose := func(text string) *store.Message {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"instructions": text, "reason": "用户要求叫他老板"})
		res, err := tl.run(ctx, env, args)
		if err != nil || res.Approval == nil || res.Approval.Kind != "update_instructions" {
			t.Fatalf("propose: %+v %v", res, err)
		}
		m := &store.Message{BotID: bot.ID, Role: "tool", ToolCallID: "c", ToolName: tl.name, Text: res.Text, Status: "complete", Approval: res.Approval}
		if err := st.InsertMessage(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	instructions := func() string {
		b, _ := st.Bot(ctx, bot.UserID, bot.ID)
		return b.Instructions
	}

	if _, err := tl.run(ctx, env, json.RawMessage(`{"instructions":" 你是小冰。 ","reason":"x"}`)); err == nil {
		t.Fatal("unchanged text should be refused")
	}
	if _, err := tl.run(ctx, env, json.RawMessage(`{"instructions":"`+strings.Repeat("长", MaxInstructions+1)+`","reason":"x"}`)); err == nil {
		t.Fatal("too long should be refused")
	}

	// Nothing changes until approved.
	m := propose("你是小冰。称呼用户为老板。")
	if m.Approval.Instructions.Old != old || instructions() != old {
		t.Fatalf("changed before approval: %+v", m.Approval.Instructions)
	}
	got, err := r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, true)
	if err != nil || got.Approval.Status != store.ApprovalApproved || instructions() != "你是小冰。称呼用户为老板。" {
		t.Fatalf("approve: %+v %v %q", got, err, instructions())
	}

	// Rejecting keeps the current text.
	m = propose("你是小冰。")
	got, err = r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, false)
	if err != nil || got.Approval.Status != store.ApprovalRejected || instructions() != "你是小冰。称呼用户为老板。" {
		t.Fatalf("reject: %+v %v", got, err)
	}

	// A proposal made against text that has since changed is not applied.
	m = propose("新设定")
	edited := "用户自己改的"
	st.UpdateBot(ctx, bot.UserID, bot.ID, store.BotPatch{Instructions: &edited})
	got, err = r.ResolveApproval(ctx, bot.UserID, m.Approval.ID, true)
	if err != nil || got.Approval.Status != store.ApprovalFailed || instructions() != edited {
		t.Fatalf("stale: %+v %v", got, err)
	}
}
