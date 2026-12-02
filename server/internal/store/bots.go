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

// Setup statuses for an agent's workspace provisioning (clone + init script).
const (
	SetupReady   = "ready"
	SetupPending = "pending"
	SetupRunning = "running"
	SetupFailed  = "failed"
)

// Bot represents an Agent bound to a user's device + provider + model + workspace.
type Bot struct {
	ID                 string     `json:"id"`
	UserID             string     `json:"-"`
	Name               string     `json:"name"`
	Shape              string     `json:"shape"`
	Color              string     `json:"color"`
	Instructions       string     `json:"instructions"`
	IsDefault          bool       `json:"is_default"`
	Unread             bool       `json:"unread"`
	Busy               bool       `json:"busy"`
	LastMessagePreview *string    `json:"last_message_preview"`
	LastMessageAt      *time.Time `json:"last_message_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	LastAssistantID    string     `json:"-"`

	// Device & provider execution configuration.
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name,omitempty"`
	DeviceDir      string `json:"device_dir,omitempty"`
	DeviceSession  string `json:"-"`
	DeviceOnline   *bool  `json:"device_online,omitempty"`
	Provider       string `json:"provider"`
	Model          string `json:"model,omitempty"`
	PermissionMode string `json:"permission_mode,omitempty"`
	GitHubRepo     string `json:"github_repo,omitempty"`
	GitHubBranch   string `json:"github_branch,omitempty"`
	InitScript     string `json:"init_script,omitempty"`
	// EnvEncrypted stores AES-256-GCM sealed JSON map[string]string.
	EnvEncrypted []byte `json:"-"`
	// EnvKeys (filled by API layer) lists configured env var names (values masked/hidden).
	EnvKeys []string `json:"env_keys,omitempty"`
	// Connectors lists connector IDs enabled for this assistant.
	Connectors []string `json:"connectors,omitempty"`

	// Setup lifecycle state.
	SetupStatus     string `json:"setup_status"`
	SetupLog        string `json:"setup_log,omitempty"`
	SetupError      string `json:"setup_error,omitempty"`
	ActiveSessionID string `json:"active_session_id,omitempty"`
}

type BotInput struct {
	Name           string
	Shape          string
	Color          string
	Instructions   string
	DeviceID       string
	DeviceDir      string
	Provider       string
	Model          string
	PermissionMode string
	GitHubRepo     string
	GitHubBranch   string
	InitScript     string
	EnvEncrypted   []byte
	Connectors     []string
	SetupStatus    string
}

type BotPatch struct {
	Name           *string
	Shape          *string
	Color          *string
	Instructions   *string
	DeviceID       *string
	DeviceDir      *string
	Provider       *string
	Model          *string
	PermissionMode *string
	GitHubRepo     *string
	GitHubBranch   *string
	InitScript     *string
	// SetEnv when true replaces EnvEncrypted (nil clears it).
	SetEnv        bool
	EnvEncrypted  []byte
	SetConnectors bool
	Connectors    []string
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func insertBot(ctx context.Context, db execer, userID string, in BotInput, isDefault bool) (string, error) {
	id := ids.New("b")
	ts := now()
	def := 0
	if isDefault {
		def = 1
	}
	prov := in.Provider
	if prov == "" {
		prov = "claude"
	}
	status := in.SetupStatus
	if status == "" {
		status = SetupReady
	}
	conns := in.Connectors
	if conns == nil {
		conns = []string{}
	}
	connsJSON, _ := json.Marshal(conns)
	_, err := db.ExecContext(ctx, `INSERT INTO bots(
		id,user_id,name,shape,color,instructions,is_default,created_at,updated_at,
		device_id,device_dir,provider,model,permission_mode,github_repo,github_branch,init_script,env_encrypted,connectors,setup_status
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, userID, in.Name, in.Shape, in.Color, in.Instructions, def, ts, ts,
		in.DeviceID, in.DeviceDir, prov, in.Model, in.PermissionMode, in.GitHubRepo, in.GitHubBranch, in.InitScript, in.EnvEncrypted, string(connsJSON), status)
	return id, err
}

func (s *Store) CreateBot(ctx context.Context, userID string, in BotInput) (*Bot, error) {
	id, err := insertBot(ctx, s.db, userID, in, false)
	if err != nil {
		return nil, err
	}
	return s.Bot(ctx, userID, id)
}

const botCols = `id,user_id,name,shape,color,instructions,is_default,
	last_assistant_id > last_read_id, last_message_preview,last_message_at,created_at,updated_at,last_assistant_id,
	device_id,device_dir,device_session,provider,model,permission_mode,github_repo,github_branch,init_script,env_encrypted,
	connectors,setup_status,setup_log,setup_error,active_session_id`

func scanBot(sc interface{ Scan(...any) error }) (*Bot, error) {
	var b Bot
	var created, updated, connsRaw string
	var lastAt, preview sql.NullString
	var envEnc []byte
	if err := sc.Scan(&b.ID, &b.UserID, &b.Name, &b.Shape, &b.Color, &b.Instructions, &b.IsDefault,
		&b.Unread, &preview, &lastAt, &created, &updated, &b.LastAssistantID,
		&b.DeviceID, &b.DeviceDir, &b.DeviceSession, &b.Provider, &b.Model, &b.PermissionMode,
		&b.GitHubRepo, &b.GitHubBranch, &b.InitScript, &envEnc,
		&connsRaw, &b.SetupStatus, &b.SetupLog, &b.SetupError, &b.ActiveSessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	b.EnvEncrypted = envEnc
	if connsRaw != "" {
		_ = json.Unmarshal([]byte(connsRaw), &b.Connectors)
	}
	b.CreatedAt, b.UpdatedAt = parseTime(created), parseTime(updated)
	if b.Provider == "" {
		b.Provider = "claude"
	}
	if b.SetupStatus == "" {
		b.SetupStatus = SetupReady
	}
	if preview.Valid {
		b.LastMessagePreview = &preview.String
	}
	if lastAt.Valid {
		t := parseTime(lastAt.String)
		b.LastMessageAt = &t
	}
	return &b, nil
}

// Bot returns an agent owned by userID, or ErrNotFound.
func (s *Store) Bot(ctx context.Context, userID, id string) (*Bot, error) {
	return scanBot(s.db.QueryRowContext(ctx, `SELECT `+botCols+` FROM bots WHERE id=? AND user_id=?`, id, userID))
}

// BotByIDOrName finds an agent by exact ID first, then case-insensitive name (handy for the `ice` CLI).
func (s *Store) BotByIDOrName(ctx context.Context, userID, ref string) (*Bot, error) {
	ref = strings.TrimSpace(ref)
	if b, err := s.Bot(ctx, userID, ref); err == nil {
		return b, nil
	}
	return scanBot(s.db.QueryRowContext(ctx, `SELECT `+botCols+` FROM bots WHERE user_id=? AND lower(name)=lower(?) ORDER BY created_at DESC LIMIT 1`, userID, ref))
}

// Bots lists the user's agents, most recently active first.
func (s *Store) Bots(ctx context.Context, userID string) ([]*Bot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+botCols+` FROM bots WHERE user_id=?
		ORDER BY COALESCE(last_message_at, created_at) DESC`, userID)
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

func (s *Store) SearchBots(ctx context.Context, userID, q string) ([]*Bot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+botCols+` FROM bots WHERE user_id=? AND name LIKE ? ESCAPE '\'
		ORDER BY COALESCE(last_message_at, created_at) DESC LIMIT 50`, userID, likePattern(q))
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

func (s *Store) UpdateBot(ctx context.Context, userID, id string, p BotPatch) (*Bot, error) {
	var connsJSON string
	if p.SetConnectors {
		conns := p.Connectors
		if conns == nil {
			conns = []string{}
		}
		b, _ := json.Marshal(conns)
		connsJSON = string(b)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE bots SET
		name=COALESCE(?,name),
		shape=COALESCE(?,shape),
		color=COALESCE(?,color),
		instructions=COALESCE(?,instructions),
		device_id=COALESCE(?,device_id),
		device_dir=COALESCE(?,device_dir),
		provider=COALESCE(?,provider),
		model=COALESCE(?,model),
		permission_mode=COALESCE(?,permission_mode),
		github_repo=COALESCE(?,github_repo),
		github_branch=COALESCE(?,github_branch),
		init_script=COALESCE(?,init_script),
		env_encrypted=CASE WHEN ? THEN ? ELSE env_encrypted END,
		connectors=CASE WHEN ? THEN ? ELSE connectors END,
		updated_at=? WHERE id=? AND user_id=?`,
		p.Name, p.Shape, p.Color, p.Instructions,
		p.DeviceID, p.DeviceDir, p.Provider, p.Model, p.PermissionMode,
		p.GitHubRepo, p.GitHubBranch, p.InitScript,
		p.SetEnv, p.EnvEncrypted,
		p.SetConnectors, connsJSON,
		now(), id, userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.Bot(ctx, userID, id)
}

// SetBotSetup updates setup status, log, error, and optionally resolved working dir.
func (s *Store) SetBotSetup(ctx context.Context, botID, status, logText, errText, resolvedDir string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET
		setup_status=?,
		setup_log=?,
		setup_error=?,
		device_dir=CASE WHEN ? != '' THEN ? ELSE device_dir END,
		updated_at=? WHERE id=?`,
		status, logText, errText, resolvedDir, resolvedDir, now(), botID)
	return err
}

// DeleteBot removes an agent.
func (s *Store) DeleteBot(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM bots WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkRead marks every assistant message so far as seen.
func (s *Store) MarkRead(ctx context.Context, botID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET last_read_id=last_assistant_id WHERE id=?`, botID)
	return err
}
