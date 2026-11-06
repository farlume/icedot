package store

import (
	"context"
	"database/sql"
	"errors"
)

// Credentials returns the sealed credential blob a user saved for a skill,
// or ErrNotFound.
func (s *Store) Credentials(ctx context.Context, userID, skill string) ([]byte, error) {
	var b []byte
	err := s.db.QueryRowContext(ctx, `SELECT data FROM skill_credentials WHERE user_id=? AND skill=?`, userID, skill).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

// SetCredentials stores a sealed credential blob.
func (s *Store) SetCredentials(ctx context.Context, userID, skill string, data []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO skill_credentials(user_id,skill,data,updated_at) VALUES (?,?,?,?)
		ON CONFLICT(user_id,skill) DO UPDATE SET data=excluded.data, updated_at=excluded.updated_at`, userID, skill, data, now())
	return err
}

// DeleteCredentials forgets a user's credentials for a skill.
func (s *Store) DeleteCredentials(ctx context.Context, userID, skill string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM skill_credentials WHERE user_id=? AND skill=?`, userID, skill)
	return err
}
