package store

import (
	"context"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

// QuickPrompt is a user-defined one-tap shortcut attached to an assistant.
type QuickPrompt struct {
	ID        string    `json:"id"`
	BotID     string    `json:"bot_id"`
	Label     string    `json:"label"`
	Prompt    string    `json:"prompt"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) QuickPrompts(ctx context.Context, botID string) ([]*QuickPrompt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,bot_id,label,prompt,created_at FROM quick_prompts WHERE bot_id=? ORDER BY created_at ASC LIMIT 50`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*QuickPrompt{}
	for rows.Next() {
		var p QuickPrompt
		var ts string
		if err := rows.Scan(&p.ID, &p.BotID, &p.Label, &p.Prompt, &ts); err != nil {
			return nil, err
		}
		p.CreatedAt = parseTime(ts)
		out = append(out, &p)
	}
	return out, rows.Err()
}

func (s *Store) AddQuickPrompt(ctx context.Context, botID, label, prompt string) (*QuickPrompt, error) {
	label = strings.TrimSpace(label)
	prompt = strings.TrimSpace(prompt)
	if label == "" {
		// Derive a short label from the prompt if omitted.
		r := []rune(prompt)
		if len(r) > 16 {
			label = string(r[:16]) + "…"
		} else {
			label = prompt
		}
	}
	id := ids.New("qpr")
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO quick_prompts(id,bot_id,label,prompt,created_at) VALUES (?,?,?,?,?)`, id, botID, label, prompt, ts); err != nil {
		return nil, err
	}
	return &QuickPrompt{ID: id, BotID: botID, Label: label, Prompt: prompt, CreatedAt: parseTime(ts)}, nil
}

func (s *Store) DeleteQuickPrompt(ctx context.Context, botID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM quick_prompts WHERE id=? AND bot_id=?`, id, botID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
