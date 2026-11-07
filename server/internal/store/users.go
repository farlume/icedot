package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"icedot.local/server/internal/ids"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	CreatedAt    time.Time `json:"created_at"`
	PasswordHash string    `json:"-"`
}

// DefaultBot is created for every new account.
var DefaultBot = BotInput{Name: "Ice", Shape: "round", Color: "#111111"}

// CreateUser inserts the user and their default bot atomically.
// Returns ErrConflict when the username is taken.
func (s *Store) CreateUser(ctx context.Context, username, displayName, passwordHash string) (*User, error) {
	return s.CreateUserWithInvite(ctx, username, displayName, passwordHash, "")
}

// CreateUserWithInvite is CreateUser that also spends one use of an invite
// code (when invite is not empty), in the same transaction: a taken username
// does not burn the code. Returns ErrInvalidInvite for an unknown, used-up,
// expired or revoked code.
func (s *Store) CreateUserWithInvite(ctx context.Context, username, displayName, passwordHash, invite string) (*User, error) {
	u := &User{ID: ids.New("u"), Username: username, DisplayName: displayName, PasswordHash: passwordHash}
	ts := now()
	u.CreatedAt = parseTime(ts)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var code any
	if invite != "" {
		code = invite
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO users(id,username,display_name,password_hash,created_at,invite_code) VALUES (?,?,?,?,?,?)`,
		u.ID, u.Username, u.DisplayName, u.PasswordHash, ts, code)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrConflict
		}
		return nil, err
	}
	if invite != "" {
		if err := useInvite(ctx, tx, invite); err != nil {
			return nil, err
		}
	}
	if _, err := insertBot(ctx, tx, u.ID, DefaultBot, true); err != nil {
		return nil, err
	}
	return u, tx.Commit()
}

func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `SELECT id,username,display_name,password_hash,created_at FROM users WHERE username=?`, username))
}

func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `SELECT id,username,display_name,password_hash,created_at FROM users WHERE id=?`, id))
}

func (s *Store) scanUser(row *sql.Row) (*User, error) {
	var u User
	var ts string
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &ts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.CreatedAt = parseTime(ts)
	return &u, nil
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// CreateSession returns a new bearer token for the user.
func (s *Store) CreateSession(ctx context.Context, userID string) (string, error) {
	tok := ids.Token()
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,created_at) VALUES (?,?,?)`, hashToken(tok), userID, now())
	return tok, err
}

func (s *Store) UserByToken(ctx context.Context, token string) (*User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `SELECT u.id,u.username,u.display_name,u.password_hash,u.created_at
		FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, hashToken(token)))
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hashToken(token))
	return err
}
