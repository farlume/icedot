package httpapi

import (
	"net/http"
)

// notification is something the user should hear about while the app is in
// the background. Key is stable, so a client shows each one once.
type notification struct {
	Key     string `json:"key"`
	BotID   string `json:"bot_id"`
	BotName string `json:"bot_name"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// notifications lists unread replies (of bots that finished their turn) and
// approvals waiting for the user. Clients poll it in the background.
func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	bots, err := s.store.Bots(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	items := []notification{}
	names := map[string]string{}
	for _, b := range bots {
		names[b.ID] = b.Name
		// A busy bot may still be mid-turn; tell the user once it is done.
		if !b.Unread || b.LastAssistantID == "" || s.runner.Busy(b.ID) {
			continue
		}
		text := ""
		if b.LastMessagePreview != nil {
			text = *b.LastMessagePreview
		}
		items = append(items, notification{Key: "reply:" + b.LastAssistantID, BotID: b.ID, BotName: b.Name, Title: b.Name, Text: text})
	}
	pending, err := s.store.PendingApprovals(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, p := range pending {
		what := "有一个操作需要你确认"
		switch {
		case p.Approval.Tool != nil:
			what = "想执行「" + firstNonEmpty(p.Approval.Tool.Title, p.Approval.Tool.Tool) + "」，需要你允许"
		case p.Approval.Skill != nil:
			what = "想安装技能「" + firstNonEmpty(p.Approval.Skill.Title, p.Approval.Skill.Name) + "」，需要你确认"
		case p.Approval.Instructions != nil:
			what = "想修改自己的设定，需要你确认"
		}
		items = append(items, notification{Key: "approval:" + p.Approval.ID, BotID: p.BotID, BotName: names[p.BotID],
			Title: names[p.BotID], Text: what})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
