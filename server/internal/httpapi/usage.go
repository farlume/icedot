package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"icedot.local/server/internal/store"
)

// usage reports the caller's consumption: today's totals with the daily
// limits (0 = none) and one row per day for the last ?days= days (default 30).
func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 || days > 366 {
		days = 30
	}
	uid := currentUser(r).ID
	since := time.Now().AddDate(0, 0, -(days - 1)).Format(time.DateOnly)
	rows, err := s.store.UserUsage(r.Context(), uid, since)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	today, err := s.store.DayUsage(r.Context(), uid, store.Today())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if rows == nil {
		rows = []store.Usage{}
	}
	l := s.runner.Limits()
	writeJSON(w, http.StatusOK, map[string]any{
		"today":  map[string]any{"tokens": today.Billable(), "images": today.Images, "videos": today.Videos},
		"limits": map[string]any{"tokens": l.Tokens, "images": l.Images, "videos": l.Videos},
		"days":   rows,
	})
}
