package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ErrInvalidInvite: the code is unknown, used up, expired or revoked.
var ErrInvalidInvite = errors.New("invalid invite code")

// Invite is a registration code.
type Invite struct {
	Code      string     `json:"code"` // normalized: 8 characters, no dash
	Note      string     `json:"note"`
	MaxUses   int        `json:"max_uses"`
	Uses      int        `json:"uses"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Revoked   bool       `json:"revoked"`
	CreatedAt time.Time  `json:"created_at"`
}

// Display formats the code for people: ABCD-EFGH.
func (i *Invite) Display() string { return i.Code[:4] + "-" + i.Code[4:] }

// Usable reports whether the code can still register someone.
func (i *Invite) Usable(now time.Time) bool {
	return !i.Revoked && i.Uses < i.MaxUses && (i.ExpiresAt == nil || now.Before(*i.ExpiresAt))
}

// fixedTime sorts correctly as text (RFC3339Nano drops trailing zeros).
const fixedTime = "2006-01-02T15:04:05.000000000Z07:00"

// Without 0/O, 1/I/L: easy to read out and type on a phone.
const inviteAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NormalizeInvite uppercases a code and drops spaces and dashes.
func NormalizeInvite(s string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(s) {
		if c != '-' && c != ' ' && c != '\t' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// CreateInvite makes a new code good for maxUses registrations (at least 1);
// ttl 0 means it does not expire.
func (s *Store) CreateInvite(ctx context.Context, maxUses int, ttl time.Duration, note string) (*Invite, error) {
	if maxUses < 1 {
		maxUses = 1
	}
	inv := &Invite{Note: strings.TrimSpace(note), MaxUses: maxUses, CreatedAt: time.Now().UTC()}
	var exp any
	if ttl > 0 {
		t := inv.CreatedAt.Add(ttl)
		inv.ExpiresAt = &t
		exp = t.Format(fixedTime)
	}
	for attempt := 0; attempt < 5; attempt++ {
		buf := make([]byte, 8)
		rand.Read(buf)
		code := make([]byte, 8)
		for i, b := range buf {
			code[i] = inviteAlphabet[int(b)%len(inviteAlphabet)]
		}
		inv.Code = string(code)
		_, err := s.db.ExecContext(ctx, `INSERT INTO invites(code,note,max_uses,expires_at,created_at) VALUES (?,?,?,?,?)`,
			inv.Code, inv.Note, inv.MaxUses, exp, inv.CreatedAt.Format(time.RFC3339Nano))
		if err == nil {
			return inv, nil
		}
		if !strings.Contains(err.Error(), "UNIQUE") {
			return nil, err
		}
	}
	return nil, errors.New("could not pick a unique invite code")
}

// Invites lists every code, newest first.
func (s *Store) Invites(ctx context.Context) ([]*Invite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT code,note,max_uses,uses,expires_at,revoked,created_at FROM invites ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Invite
	for rows.Next() {
		var (
			inv     Invite
			exp     sql.NullString
			created string
		)
		if err := rows.Scan(&inv.Code, &inv.Note, &inv.MaxUses, &inv.Uses, &exp, &inv.Revoked, &created); err != nil {
			return nil, err
		}
		inv.CreatedAt = parseTime(created)
		if exp.Valid {
			t := parseTime(exp.String)
			inv.ExpiresAt = &t
		}
		out = append(out, &inv)
	}
	return out, rows.Err()
}

// RevokeInvite stops a code from being used again.
func (s *Store) RevokeInvite(ctx context.Context, code string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE invites SET revoked=1 WHERE code=?`, NormalizeInvite(code))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// useInvite spends one use of code inside tx.
func useInvite(ctx context.Context, tx *sql.Tx, code string) error {
	res, err := tx.ExecContext(ctx, `UPDATE invites SET uses=uses+1
		WHERE code=? AND revoked=0 AND uses<max_uses AND (expires_at IS NULL OR expires_at>?)`,
		NormalizeInvite(code), time.Now().UTC().Format(fixedTime))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInvalidInvite
	}
	return nil
}
