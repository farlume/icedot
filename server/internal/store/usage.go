package store

import (
	"context"
	"time"
)

// Usage is what a user's bots consumed: model tokens, generated images and
// videos. Rows are per user, bot, local day and model.
type Usage struct {
	UserID           string `json:"-"`
	BotID            string `json:"-"`
	Day              string `json:"day"` // YYYY-MM-DD, server local time
	Model            string `json:"-"`
	Calls            int    `json:"calls"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	CachedTokens     int    `json:"cached_tokens"`
	Images           int    `json:"images"`
	Videos           int    `json:"videos"`
}

// Billable leaves out cache hits, which cost a fraction of normal input.
func (u Usage) Billable() int {
	return max(u.PromptTokens-u.CachedTokens, 0) + u.CompletionTokens
}

// Today is the day key for now.
func Today() string { return time.Now().Format(time.DateOnly) }

// AddUsage adds u to its row (day defaults to today).
func (s *Store) AddUsage(ctx context.Context, u Usage) error {
	if u.Day == "" {
		u.Day = Today()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO usage
		(user_id, bot_id, day, model, calls, prompt_tokens, completion_tokens, cached_tokens, images, videos)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id, bot_id, day, model) DO UPDATE SET
		calls = calls + excluded.calls,
		prompt_tokens = prompt_tokens + excluded.prompt_tokens,
		completion_tokens = completion_tokens + excluded.completion_tokens,
		cached_tokens = cached_tokens + excluded.cached_tokens,
		images = images + excluded.images,
		videos = videos + excluded.videos`,
		u.UserID, u.BotID, u.Day, u.Model, u.Calls, u.PromptTokens, u.CompletionTokens, u.CachedTokens, u.Images, u.Videos)
	return err
}

// UserUsage sums a user's usage per day from since (inclusive), newest first.
func (s *Store) UserUsage(ctx context.Context, userID, since string) ([]Usage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, SUM(calls), SUM(prompt_tokens), SUM(completion_tokens),
		SUM(cached_tokens), SUM(images), SUM(videos) FROM usage WHERE user_id = ? AND day >= ?
		GROUP BY day ORDER BY day DESC`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Usage
	for rows.Next() {
		u := Usage{UserID: userID}
		if err := rows.Scan(&u.Day, &u.Calls, &u.PromptTokens, &u.CompletionTokens, &u.CachedTokens, &u.Images, &u.Videos); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DayUsage is a user's total for one day.
func (s *Store) DayUsage(ctx context.Context, userID, day string) (Usage, error) {
	u := Usage{UserID: userID, Day: day}
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(calls),0), COALESCE(SUM(prompt_tokens),0),
		COALESCE(SUM(completion_tokens),0), COALESCE(SUM(cached_tokens),0), COALESCE(SUM(images),0), COALESCE(SUM(videos),0)
		FROM usage WHERE user_id = ? AND day = ?`, userID, day).
		Scan(&u.Calls, &u.PromptTokens, &u.CompletionTokens, &u.CachedTokens, &u.Images, &u.Videos)
	return u, err
}

// UsageByUser sums everyone's usage from since (inclusive), for the
// operator; Usage.UserID holds the username.
func (s *Store) UsageByUser(ctx context.Context, since string) ([]Usage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(u.username, x.user_id), SUM(calls), SUM(prompt_tokens),
		SUM(completion_tokens), SUM(cached_tokens), SUM(images), SUM(videos)
		FROM usage x LEFT JOIN users u ON u.id = x.user_id WHERE day >= ?
		GROUP BY x.user_id ORDER BY SUM(prompt_tokens) + SUM(completion_tokens) DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Usage
	for rows.Next() {
		var u Usage
		if err := rows.Scan(&u.UserID, &u.Calls, &u.PromptTokens, &u.CompletionTokens, &u.CachedTokens, &u.Images, &u.Videos); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
