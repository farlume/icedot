package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

const (
	ConnectorKindMCPHTTP = "mcp_http"
)

// Connector represents a user-configured external service or remote MCP server.
type Connector struct {
	ID              string     `json:"id"`
	UserID          string     `json:"-"`
	Slug            string     `json:"slug"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	URL             string     `json:"url"`
	SecretEncrypted []byte     `json:"-"`
	Tools           []string   `json:"tools"`
	LastError       string     `json:"last_error,omitempty"`
	LastTestedAt    *time.Time `json:"last_tested_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type ConnectorInput struct {
	Slug            string
	Name            string
	Kind            string
	URL             string
	SecretEncrypted []byte
	Tools           []string
	LastError       string
	LastTestedAt    *time.Time
}

const connectorCols = `id,user_id,slug,name,kind,url,secret_encrypted,tools_json,last_error,last_tested_at,created_at,updated_at`

func scanConnector(sc interface{ Scan(...any) error }) (*Connector, error) {
	var c Connector
	var toolsRaw, created, updated string
	var testedAt sql.NullString
	var secretEnc []byte
	if err := sc.Scan(&c.ID, &c.UserID, &c.Slug, &c.Name, &c.Kind, &c.URL, &secretEnc, &toolsRaw, &c.LastError, &testedAt, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.SecretEncrypted = secretEnc
	c.Tools = []string{}
	if toolsRaw != "" {
		_ = json.Unmarshal([]byte(toolsRaw), &c.Tools)
	}
	c.CreatedAt = parseTime(created)
	c.UpdatedAt = parseTime(updated)
	if testedAt.Valid && testedAt.String != "" {
		t := parseTime(testedAt.String)
		c.LastTestedAt = &t
	}
	return &c, nil
}

func (s *Store) Connectors(ctx context.Context, userID string) ([]*Connector, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+connectorCols+` FROM connectors WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Connector{}
	for rows.Next() {
		c, err := scanConnector(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Connector(ctx context.Context, userID, idOrSlug string) (*Connector, error) {
	ref := strings.TrimSpace(idOrSlug)
	c, err := scanConnector(s.db.QueryRowContext(ctx, `SELECT `+connectorCols+` FROM connectors WHERE user_id=? AND id=?`, userID, ref))
	if err == nil {
		return c, nil
	}
	return scanConnector(s.db.QueryRowContext(ctx, `SELECT `+connectorCols+` FROM connectors WHERE user_id=? AND slug=?`, userID, ref))
}

func (s *Store) CreateConnector(ctx context.Context, userID string, in ConnectorInput) (*Connector, error) {
	id := ids.New("c")
	ts := now()
	kind := in.Kind
	if kind == "" {
		kind = ConnectorKindMCPHTTP
	}
	tools := in.Tools
	if tools == nil {
		tools = []string{}
	}
	toolsJSON, _ := json.Marshal(tools)
	var tested any
	if in.LastTestedAt != nil {
		tested = in.LastTestedAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO connectors(
		id,user_id,slug,name,kind,url,secret_encrypted,tools_json,last_error,last_tested_at,created_at,updated_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, userID, in.Slug, in.Name, kind, in.URL, in.SecretEncrypted, string(toolsJSON), in.LastError, tested, ts, ts)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrConflict
		}
		return nil, err
	}
	return s.Connector(ctx, userID, id)
}

func (s *Store) UpdateConnector(ctx context.Context, userID, id string, name, urlStr string, setSecret bool, secretEnc []byte) (*Connector, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE connectors SET
		name=?, url=?,
		secret_encrypted=CASE WHEN ? THEN ? ELSE secret_encrypted END,
		updated_at=?
		WHERE id=? AND user_id=?`,
		name, urlStr, setSecret, secretEnc, now(), id, userID)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.Connector(ctx, userID, id)
}

func (s *Store) UpdateConnectorProbe(ctx context.Context, userID, id string, tools []string, lastErr string) (*Connector, error) {
	if tools == nil {
		tools = []string{}
	}
	toolsJSON, _ := json.Marshal(tools)
	ts := now()
	res, err := s.db.ExecContext(ctx, `UPDATE connectors SET tools_json=?, last_error=?, last_tested_at=?, updated_at=? WHERE id=? AND user_id=?`,
		string(toolsJSON), lastErr, ts, ts, id, userID)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.Connector(ctx, userID, id)
}

func (s *Store) DeleteConnector(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM connectors WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
