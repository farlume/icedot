package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

// BotSession represents one conversation thread belonging to an agent.
type BotSession struct {
	ID            string    `json:"id"`
	BotID         string    `json:"bot_id"`
	Title         string    `json:"title"`
	DeviceSession string    `json:"-"`
	MessageCount  int       `json:"message_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

const sessionCols = `s.id, s.bot_id, s.title, s.device_session,
	(SELECT COUNT(*) FROM messages m WHERE m.bot_id = s.bot_id AND m.session_id = s.id AND m.role IN ('user','assistant')),
	s.created_at, s.updated_at`

func scanBotSession(sc interface{ Scan(...any) error }) (*BotSession, error) {
	var bs BotSession
	var created, updated string
	if err := sc.Scan(&bs.ID, &bs.BotID, &bs.Title, &bs.DeviceSession, &bs.MessageCount, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	bs.CreatedAt = parseTime(created)
	bs.UpdatedAt = parseTime(updated)
	return &bs, nil
}

// EnsureDefaultSession guarantees botID has at least one session and a valid
// active_session_id. Any legacy messages with empty session_id are seamlessly
// attached to the default session so existing history is preserved.
func (s *Store) EnsureDefaultSession(ctx context.Context, botID string) (*BotSession, error) {
	var activeID, legacyDevSess string
	err := s.db.QueryRowContext(ctx, `SELECT active_session_id, device_session FROM bots WHERE id=?`, botID).Scan(&activeID, &legacyDevSess)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	if activeID != "" {
		if bs, err := s.BotSession(ctx, botID, activeID); err == nil {
			// Ensure any straggler legacy messages are attached.
			_, _ = s.db.ExecContext(ctx, `UPDATE messages SET session_id=? WHERE bot_id=? AND session_id=''`, bs.ID, botID)
			return bs, nil
		}
	}

	// Check if any session already exists for this bot.
	var existingID string
	err = s.db.QueryRowContext(ctx, `SELECT id FROM bot_sessions WHERE bot_id=? ORDER BY updated_at DESC LIMIT 1`, botID).Scan(&existingID)
	if err == nil && existingID != "" {
		_, _ = s.db.ExecContext(ctx, `UPDATE bots SET active_session_id=? WHERE id=?`, existingID, botID)
		_, _ = s.db.ExecContext(ctx, `UPDATE messages SET session_id=? WHERE bot_id=? AND session_id=''`, existingID, botID)
		return s.BotSession(ctx, botID, existingID)
	}

	// Create the default session and migrate legacy state into it.
	id := ids.New("s")
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bot_sessions(id,bot_id,title,device_session,created_at,updated_at) VALUES (?,?,?,?,?,?)`,
		id, botID, "默认对话", legacyDevSess, ts, ts); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE bots SET active_session_id=? WHERE id=?`, id, botID); err != nil {
		return nil, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE messages SET session_id=? WHERE bot_id=? AND session_id=''`, id, botID)
	return s.BotSession(ctx, botID, id)
}

func (s *Store) BotSession(ctx context.Context, botID, sessionID string) (*BotSession, error) {
	return scanBotSession(s.db.QueryRowContext(ctx, `SELECT `+sessionCols+` FROM bot_sessions s WHERE s.bot_id=? AND s.id=?`, botID, sessionID))
}

func (s *Store) BotSessions(ctx context.Context, botID string) ([]*BotSession, error) {
	if _, err := s.EnsureDefaultSession(ctx, botID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionCols+` FROM bot_sessions s WHERE s.bot_id=? ORDER BY s.updated_at DESC, s.id DESC`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BotSession{}
	for rows.Next() {
		bs, err := scanBotSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, bs)
	}
	return out, rows.Err()
}

func (s *Store) CreateBotSession(ctx context.Context, botID, title string, activate bool) (*BotSession, error) {
	if _, err := s.EnsureDefaultSession(ctx, botID); err != nil {
		return nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "新对话"
	}
	id := ids.New("s")
	ts := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bot_sessions(id,bot_id,title,device_session,created_at,updated_at) VALUES (?,?,?,?,?,?)`,
		id, botID, title, "", ts, ts); err != nil {
		return nil, err
	}
	if activate {
		if _, err := s.db.ExecContext(ctx, `UPDATE bots SET active_session_id=?, device_session='' WHERE id=?`, id, botID); err != nil {
			return nil, err
		}
	}
	return s.BotSession(ctx, botID, id)
}

func (s *Store) UpdateBotSession(ctx context.Context, botID, sessionID string, title *string, activate bool) (*BotSession, error) {
	bs, err := s.BotSession(ctx, botID, sessionID)
	if err != nil {
		return nil, err
	}
	if title != nil {
		t := strings.TrimSpace(*title)
		if t != "" {
			if _, err := s.db.ExecContext(ctx, `UPDATE bot_sessions SET title=?, updated_at=? WHERE id=? AND bot_id=?`, t, now(), sessionID, botID); err != nil {
				return nil, err
			}
		}
	}
	if activate {
		if _, err := s.db.ExecContext(ctx, `UPDATE bots SET active_session_id=?, device_session=? WHERE id=?`, sessionID, bs.DeviceSession, botID); err != nil {
			return nil, err
		}
	}
	return s.BotSession(ctx, botID, sessionID)
}

// SetSessionDeviceSession updates the provider session ID for a specific thread (and bots.device_session if active).
func (s *Store) SetSessionDeviceSession(ctx context.Context, botID, sessionID, deviceSession string) error {
	if sessionID != "" {
		if _, err := s.db.ExecContext(ctx, `UPDATE bot_sessions SET device_session=?, updated_at=? WHERE id=? AND bot_id=?`,
			deviceSession, now(), sessionID, botID); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `UPDATE bots SET device_session=? WHERE id=? AND active_session_id=?`,
			deviceSession, botID, sessionID)
		return err
	}
	return s.SetDeviceSession(ctx, botID, deviceSession)
}

// TouchBotSession bumps updated_at and auto-titles a new session from its first prompt.
func (s *Store) TouchBotSession(ctx context.Context, botID, sessionID, autoTitle string) error {
	if sessionID == "" {
		return nil
	}
	ts := now()
	autoTitle = strings.TrimSpace(autoTitle)
	if autoTitle != "" {
		_, err := s.db.ExecContext(ctx, `UPDATE bot_sessions SET
			title=CASE WHEN title IN ('新对话','') THEN ? ELSE title END,
			updated_at=? WHERE id=? AND bot_id=?`, autoTitle, ts, sessionID, botID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE bot_sessions SET updated_at=? WHERE id=? AND bot_id=?`, ts, sessionID, botID)
	return err
}

// DeleteBotSession removes a session and its messages, switching active_session_id if needed.
func (s *Store) DeleteBotSession(ctx context.Context, botID, sessionID string) (string, error) {
	if _, err := s.BotSession(ctx, botID, sessionID); err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE bot_id=? AND session_id=?`, botID, sessionID); err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM bot_sessions WHERE id=? AND bot_id=?`, sessionID, botID); err != nil {
		return "", err
	}
	var activeID string
	_ = s.db.QueryRowContext(ctx, `SELECT active_session_id FROM bots WHERE id=?`, botID).Scan(&activeID)
	if activeID == sessionID || activeID == "" {
		_, _ = s.db.ExecContext(ctx, `UPDATE bots SET active_session_id='', device_session='' WHERE id=?`, botID)
		bs, err := s.EnsureDefaultSession(ctx, botID)
		if err != nil {
			return "", err
		}
		_, _ = s.db.ExecContext(ctx, `UPDATE bots SET device_session=? WHERE id=?`, bs.DeviceSession, botID)
		return bs.ID, nil
	}
	return activeID, nil
}
