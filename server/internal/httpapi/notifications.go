package httpapi

import (
	"net/http"
)

type notification struct {
	Key     string `json:"key"`
	BotID   string `json:"bot_id"`
	BotName string `json:"bot_name"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	bots, err := s.store.Bots(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	items := []notification{}
	for _, b := range bots {
		if !b.Unread || b.LastAssistantID == "" || s.runner.Busy(b.ID) {
			continue
		}
		text := ""
		if b.LastMessagePreview != nil {
			text = *b.LastMessagePreview
		}
		items = append(items, notification{
			Key:     "reply:" + b.LastAssistantID,
			BotID:   b.ID,
			BotName: b.Name,
			Title:   b.Name,
			Text:    text,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
