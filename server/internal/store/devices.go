package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

// Device is a user's computer or dev machine running the `ice` daemon/CLI.
type Device struct {
	ID           string          `json:"id"`
	UserID       string          `json:"-"`
	Name         string          `json:"name"`
	Platform     string          `json:"platform"`
	Hostname     string          `json:"hostname,omitempty"`
	HomeDir      string          `json:"home_dir,omitempty"`
	Capabilities json.RawMessage `json:"capabilities"`
	CLIEnabled   bool            `json:"cli_enabled"`
	CreatedAt    time.Time       `json:"created_at"`
	LastSeenAt   *time.Time      `json:"last_seen_at"`
	// Online is filled in by the API layer from the Hub.
	Online bool `json:"online"`
}

// PairingToken is a one-time short-lived token used by the one-line install script.
type PairingToken struct {
	ID        string     `json:"id"`
	UserID    string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	DeviceID  string     `json:"device_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

var ErrPairingExpired = errors.New("pairing token expired or used")

const deviceCols = `id,user_id,name,platform,hostname,home_dir,capabilities,cli_enabled,created_at,last_seen_at`

func scanDevice(sc interface{ Scan(...any) error }) (*Device, error) {
	var d Device
	var created, caps string
	var seen sql.NullString
	var cliEnabled int
	if err := sc.Scan(&d.ID, &d.UserID, &d.Name, &d.Platform, &d.Hostname, &d.HomeDir, &caps, &cliEnabled, &created, &seen); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	d.CLIEnabled = cliEnabled != 0
	if caps == "" || !json.Valid([]byte(caps)) {
		caps = "{}"
	}
	d.Capabilities = json.RawMessage(caps)
	d.CreatedAt = parseTime(created)
	if seen.Valid {
		t := parseTime(seen.String)
		d.LastSeenAt = &t
	}
	return &d, nil
}

// CreateDevice registers a computer and returns it with the bearer token
// `ice` signs in with. Only the token's hash is kept.
func (s *Store) CreateDevice(ctx context.Context, userID, name, platform, hostname, homeDir string) (*Device, string, error) {
	id, tok := ids.New("d"), "dev_"+ids.Token()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO devices(id,user_id,name,platform,hostname,home_dir,capabilities,cli_enabled,token_hash,created_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		id, userID, name, platform, hostname, homeDir, "{}", 1, hashToken(tok), now()); err != nil {
		return nil, "", err
	}
	d, err := s.Device(ctx, userID, id)
	return d, tok, err
}

// Device returns a device owned by userID, or ErrNotFound.
func (s *Store) Device(ctx context.Context, userID, id string) (*Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE id=? AND user_id=?`, id, userID))
}

func (s *Store) DeviceByToken(ctx context.Context, token string) (*Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE token_hash=?`, hashToken(token)))
}

func (s *Store) Devices(ctx context.Context, userID string) ([]*Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE user_id=? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type DevicePatch struct {
	Name       *string
	CLIEnabled *bool
}

func (s *Store) UpdateDevice(ctx context.Context, userID, id string, p DevicePatch) (*Device, error) {
	var cli any
	if p.CLIEnabled != nil {
		if *p.CLIEnabled {
			cli = 1
		} else {
			cli = 0
		}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE devices SET name=COALESCE(?,name), cli_enabled=COALESCE(?,cli_enabled) WHERE id=? AND user_id=?`,
		p.Name, cli, id, userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.Device(ctx, userID, id)
}

// UpdateDeviceCapabilities saves probed providers/models and host metadata reported by the daemon.
func (s *Store) UpdateDeviceCapabilities(ctx context.Context, id, platform, hostname, homeDir string, caps json.RawMessage) error {
	if len(caps) == 0 || !json.Valid(caps) {
		caps = json.RawMessage("{}")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE devices SET
		platform=CASE WHEN ? != '' THEN ? ELSE platform END,
		hostname=CASE WHEN ? != '' THEN ? ELSE hostname END,
		home_dir=CASE WHEN ? != '' THEN ? ELSE home_dir END,
		capabilities=?, last_seen_at=? WHERE id=?`,
		platform, platform, hostname, hostname, homeDir, homeDir, string(caps), now(), id)
	return err
}

// DeleteDevice revokes the device. Its agents keep their history but can no longer reach it.
func (s *Store) DeleteDevice(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM devices WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TouchDevice(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE devices SET last_seen_at=? WHERE id=?`, now(), id)
	return err
}

// DeviceBots lists the agents bound to a device.
func (s *Store) DeviceBots(ctx context.Context, userID, deviceID string) ([]*Bot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+botCols+` FROM bots WHERE user_id=? AND device_id=? ORDER BY created_at`, userID, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Bot{}
	for rows.Next() {
		b, err := scanBot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetDeviceSession remembers the provider session ID an agent continues.
func (s *Store) SetDeviceSession(ctx context.Context, botID, session string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET device_session=? WHERE id=?`, session, botID)
	return err
}

// CreatePairingToken creates a short-lived one-time pairing token for adding a device.
func (s *Store) CreatePairingToken(ctx context.Context, userID string, ttl time.Duration) (*PairingToken, string, error) {
	id := ids.New("pair")
	raw := "pair_" + ids.Token()
	nowT := time.Now().UTC()
	exp := nowT.Add(ttl)
	_, err := s.db.ExecContext(ctx, `INSERT INTO device_pairing_tokens(id,token_hash,user_id,expires_at,created_at) VALUES (?,?,?,?,?)`,
		id, hashToken(raw), userID, exp.Format(time.RFC3339Nano), nowT.Format(time.RFC3339Nano))
	if err != nil {
		return nil, "", err
	}
	return &PairingToken{ID: id, UserID: userID, ExpiresAt: exp, CreatedAt: nowT}, raw, nil
}

// PairingToken returns pairing status for the owning user.
func (s *Store) PairingToken(ctx context.Context, userID, id string) (*PairingToken, error) {
	var p PairingToken
	var exp, created string
	var used sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,user_id,expires_at,used_at,device_id,created_at FROM device_pairing_tokens WHERE id=? AND user_id=?`, id, userID).
		Scan(&p.ID, &p.UserID, &exp, &used, &p.DeviceID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ExpiresAt = parseTime(exp)
	p.CreatedAt = parseTime(created)
	if used.Valid {
		t := parseTime(used.String)
		p.UsedAt = &t
	}
	return &p, nil
}

// EnrollWithPairingToken atomically consumes a one-time pairing token and creates a device.
func (s *Store) EnrollWithPairingToken(ctx context.Context, rawToken, name, platform, hostname, homeDir string) (*Device, string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()

	var pid, userID, expStr string
	var used sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id,user_id,expires_at,used_at FROM device_pairing_tokens WHERE token_hash=?`, hashToken(rawToken)).
		Scan(&pid, &userID, &expStr, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrPairingExpired
	}
	if err != nil {
		return nil, "", err
	}
	if used.Valid || time.Now().UTC().After(parseTime(expStr)) {
		return nil, "", ErrPairingExpired
	}

	devID, devTok := ids.New("d"), "dev_"+ids.Token()
	ts := now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO devices(id,user_id,name,platform,hostname,home_dir,capabilities,cli_enabled,token_hash,created_at,last_seen_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		devID, userID, name, platform, hostname, homeDir, "{}", 1, hashToken(devTok), ts, ts); err != nil {
		return nil, "", err
	}
	res, err := tx.ExecContext(ctx, `UPDATE device_pairing_tokens SET used_at=?, device_id=? WHERE id=? AND used_at IS NULL`, ts, devID, pid)
	if err != nil {
		return nil, "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, "", ErrPairingExpired
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	d, err := s.Device(ctx, userID, devID)
	return d, devTok, err
}

// CleanupExpiredPairings removes expired unused pairing tokens older than 1 hour
// and used pairing tokens older than 7 days.
func (s *Store) CleanupExpiredPairings(ctx context.Context) (int64, error) {
	expCutoff := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	usedCutoff := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `DELETE FROM device_pairing_tokens
		WHERE (used_at IS NULL AND expires_at < ?) OR (used_at IS NOT NULL AND used_at < ?)`,
		expCutoff, usedCutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
