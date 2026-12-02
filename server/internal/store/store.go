// Package store persists users, devices, agents (bots), conversations,
// schedules, credentials and uploaded files in SQLite.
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
	`ALTER TABLE bots ADD COLUMN skills TEXT;`,
	`ALTER TABLE messages ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;`,
	`ALTER TABLE messages ADD COLUMN approval TEXT;`,
	`CREATE TABLE skill_credentials (
		user_id TEXT NOT NULL,
		skill TEXT NOT NULL,
		data BLOB NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY (user_id, skill)
	);`,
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
	`ALTER TABLE messages ADD COLUMN views TEXT NOT NULL DEFAULT '[]';`,
	`CREATE TABLE devices (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		platform TEXT NOT NULL DEFAULT '',
		token_hash TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL,
		last_seen_at TEXT
	);
	CREATE INDEX devices_user ON devices(user_id);
	ALTER TABLE bots ADD COLUMN device_id TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN device_dir TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN device_session TEXT NOT NULL DEFAULT '';`,
	// Ice extensions: one-time pairing tokens, device capabilities & CLI flag,
	// multi-provider agent configuration, GitHub binding, init script, encrypted
	// env vars, setup status/log, and cron schedules.
	`CREATE TABLE device_pairing_tokens (
		id TEXT PRIMARY KEY,
		token_hash TEXT NOT NULL UNIQUE,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		expires_at TEXT NOT NULL,
		used_at TEXT,
		device_id TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	);
	CREATE INDEX pairing_user ON device_pairing_tokens(user_id);
	ALTER TABLE devices ADD COLUMN hostname TEXT NOT NULL DEFAULT '';
	ALTER TABLE devices ADD COLUMN home_dir TEXT NOT NULL DEFAULT '';
	ALTER TABLE devices ADD COLUMN capabilities TEXT NOT NULL DEFAULT '{}';
	ALTER TABLE devices ADD COLUMN cli_enabled INTEGER NOT NULL DEFAULT 1;
	ALTER TABLE bots ADD COLUMN provider TEXT NOT NULL DEFAULT 'claude';
	ALTER TABLE bots ADD COLUMN model TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN permission_mode TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN github_repo TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN github_branch TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN init_script TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN env_encrypted BLOB;
	ALTER TABLE bots ADD COLUMN setup_status TEXT NOT NULL DEFAULT 'ready';
	ALTER TABLE bots ADD COLUMN setup_log TEXT NOT NULL DEFAULT '';
	ALTER TABLE bots ADD COLUMN setup_error TEXT NOT NULL DEFAULT '';
	ALTER TABLE schedules ADD COLUMN cron_expr TEXT NOT NULL DEFAULT '';
	ALTER TABLE schedules ADD COLUMN timezone TEXT NOT NULL DEFAULT '';`,
	// Multi-session (threads) per agent.
	`CREATE TABLE bot_sessions (
		id TEXT PRIMARY KEY,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		title TEXT NOT NULL DEFAULT '默认对话',
		device_session TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX bot_sessions_bot ON bot_sessions(bot_id, updated_at);
	ALTER TABLE bots ADD COLUMN active_session_id TEXT NOT NULL DEFAULT '';
	ALTER TABLE messages ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
	CREATE INDEX messages_bot_session ON messages(bot_id, session_id, id);`,
	// Connectors (remote MCP servers & external service integrations) + per-bot connector binding.
	`CREATE TABLE connectors (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		slug TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'mcp_http',
		url TEXT NOT NULL DEFAULT '',
		secret_encrypted BLOB,
		tools_json TEXT NOT NULL DEFAULT '[]',
		last_error TEXT NOT NULL DEFAULT '',
		last_tested_at TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(user_id, slug)
	);
	CREATE INDEX connectors_user ON connectors(user_id);
	ALTER TABLE bots ADD COLUMN connectors TEXT NOT NULL DEFAULT '[]';`,
	// Per-bot quick prompts (one-tap shortcuts above the chat input bar).
	`CREATE TABLE quick_prompts (
		id TEXT PRIMARY KEY,
		bot_id TEXT NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
		label TEXT NOT NULL,
		prompt TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE INDEX quick_prompts_bot ON quick_prompts(bot_id, created_at);`,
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

// Ping verifies the SQLite database connection is healthy.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// BackupTo writes a consistent copy of the database to path while the server keeps running.
func (s *Store) BackupTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}
