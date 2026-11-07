// Package store persists users, bots, the per-bot conversation, memories and
// uploaded files in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	// One connection serialises writes and avoids SQLITE_BUSY; queries are short.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

var migrations = []string{
	`CREATE TABLE users (
		id TEXT PRIMARY KEY,
		username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		display_name TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE TABLE sessions (
		token_hash TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		created_at TEXT NOT NULL
	);
	CREATE INDEX sessions_user ON sessions(user_id);
	CREATE TABLE bots (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		shape TEXT NOT NULL,
		color TEXT NOT NULL,
		instructions TEXT NOT NULL DEFAULT '',
		is_default INTEGER NOT NULL DEFAULT 0,
		summary TEXT NOT NULL DEFAULT '',
		summary_upto TEXT NOT NULL DEFAULT '',
		last_read_id TEXT NOT NULL DEFAULT '',
		last_assistant_id TEXT NOT NULL DEFAULT '',
		last_message_preview TEXT,
		last_message_at TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX bots_user ON bots(user_id);
	CREATE TABLE messages (
		id TEXT PRIMARY KEY,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		role TEXT NOT NULL,
		text TEXT NOT NULL DEFAULT '',
		reasoning TEXT NOT NULL DEFAULT '',
		attachments TEXT NOT NULL DEFAULT '[]',
		tool_calls TEXT NOT NULL DEFAULT '[]',
		tool_call_id TEXT NOT NULL DEFAULT '',
		tool_name TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE INDEX messages_bot ON messages(bot_id, id);
	CREATE TABLE memories (
		id TEXT PRIMARY KEY,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		content TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE INDEX memories_bot ON memories(bot_id, id);
	CREATE TABLE files (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		mime TEXT NOT NULL,
		path TEXT NOT NULL,
		size INTEGER NOT NULL,
		width INTEGER NOT NULL DEFAULT 0,
		height INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	);`,
	`ALTER TABLE files ADD COLUMN name TEXT NOT NULL DEFAULT '';`,
	// NULL = every skill on the server (the default); otherwise a JSON array of names.
	`ALTER TABLE bots ADD COLUMN skills TEXT;`,
	`ALTER TABLE messages ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;`,
	// JSON Approval on tool messages that wait for the user (e.g. installing a skill).
	`ALTER TABLE messages ADD COLUMN approval TEXT;`,
	// Values a user filled in for a skill's MCP connections, encrypted by the caller.
	`CREATE TABLE skill_credentials (
		user_id TEXT NOT NULL,
		skill TEXT NOT NULL,
		data BLOB NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (user_id, skill)
	);`,
	// Invite codes for registration; users remember which one they used.
	`CREATE TABLE invites (
		code TEXT PRIMARY KEY,
		note TEXT NOT NULL DEFAULT '',
		max_uses INTEGER NOT NULL DEFAULT 1,
		uses INTEGER NOT NULL DEFAULT 0,
		expires_at TEXT,
		revoked INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	);
	ALTER TABLE users ADD COLUMN invite_code TEXT;`,
	// Model usage per user, bot, local day and model; images and videos are counted per call.
	`CREATE TABLE usage (
		user_id TEXT NOT NULL,
		bot_id TEXT NOT NULL,
		day TEXT NOT NULL,
		model TEXT NOT NULL,
		calls INTEGER NOT NULL DEFAULT 0,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		completion_tokens INTEGER NOT NULL DEFAULT 0,
		cached_tokens INTEGER NOT NULL DEFAULT 0,
		images INTEGER NOT NULL DEFAULT 0,
		videos INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (user_id, bot_id, day, model)
	);
	CREATE INDEX usage_day ON usage(day);`,
	// Wake-ups a bot set for itself, and long commands it runs in the background.
	`CREATE TABLE schedules (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		prompt TEXT NOT NULL,
		next_at TEXT NOT NULL,
		every_minutes INTEGER NOT NULL DEFAULT 0,
		max_runs INTEGER NOT NULL DEFAULT 0,
		runs INTEGER NOT NULL DEFAULT 0,
		last_run_at TEXT,
		status TEXT NOT NULL DEFAULT 'active',
		created_at TEXT NOT NULL
	);
	CREATE INDEX schedules_due ON schedules(status, next_at);
	CREATE TABLE jobs (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		command TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		notify INTEGER NOT NULL DEFAULT 1,
		notified INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'running',
		exit_code INTEGER,
		started_at TEXT NOT NULL,
		ended_at TEXT
	);
	CREATE INDEX jobs_bot ON jobs(bot_id, started_at);`,
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version(version) VALUES (?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

// BackupTo writes a consistent copy of the database to path (which must not
// exist) while the server keeps running.
func (s *Store) BackupTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}
