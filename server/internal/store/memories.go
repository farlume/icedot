package store

import (
	"context"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

// Memory is a persistent cross-session fact or preference remembered for an assistant.
type Memory struct {
	ID        string    `json:"id"`
	BotID     string    `json:"bot_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) Memories(ctx context.Context, botID string) ([]*Memory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,bot_id,content,created_at FROM memories WHERE bot_id=? ORDER BY created_at DESC LIMIT 100`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Memory{}
	for rows.Next() {
		var m Memory
		var ts string
		if err := rows.Scan(&m.ID, &m.BotID, &m.Content, &ts); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTime(ts)
		out = append(out, &m)
	}
	return out, rows.Err()
}

func (s *Store) AddMemory(ctx context.Context, botID, content string) (*Memory, error) {
	content = strings.TrimSpace(content)
	id := ids.New("mem")
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO memories(id,bot_id,content,created_at) VALUES (?,?,?,?)`, id, botID, content, ts); err != nil {
		return nil, err
	}
	return &Memory{ID: id, BotID: botID, Content: content, CreatedAt: parseTime(ts)}, nil
}

func (s *Store) DeleteMemory(ctx context.Context, botID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM memories WHERE id=? AND bot_id=?`, id, botID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
