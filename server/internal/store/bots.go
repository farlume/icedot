package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"icedot.local/server/internal/ids"
)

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
	// Skills is filled in by the API layer from EnabledSkills and the skill registry.
	Skills []string `json:"skills"`

	// EnabledSkills is the stored setting: nil = all skills, else these names.
	EnabledSkills *[]string `json:"-"`
	Summary       string    `json:"-"`
	SummaryUpto   string    `json:"-"`
	// LastAssistantID is the newest finished assistant message (for notifications).
	LastAssistantID string `json:"-"`
}

type BotInput struct {
	Name         string
	Shape        string
	Color        string
	Instructions string
	Skills       *[]string // nil = all skills
}

type BotPatch struct {
	Name         *string
	Shape        *string
	Color        *string
	Instructions *string
	// Skills: nil leaves the setting alone; AllSkills resets it to "every skill".
	Skills    *[]string
	AllSkills bool
}

func skillsJSON(v *[]string) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(*v)
	return string(b)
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
	_, err := db.ExecContext(ctx, `INSERT INTO bots(id,user_id,name,shape,color,instructions,skills,is_default,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, id, userID, in.Name, in.Shape, in.Color, in.Instructions, skillsJSON(in.Skills), def, ts, ts)
	return id, err
}

func (s *Store) CreateBot(ctx context.Context, userID string, in BotInput) (*Bot, error) {
	id, err := insertBot(ctx, s.db, userID, in, false)
	if err != nil {
		return nil, err
	}
	return s.Bot(ctx, userID, id)
}

const botCols = `id,user_id,name,shape,color,instructions,skills,is_default,summary,summary_upto,
	last_assistant_id > last_read_id, last_message_preview,last_message_at,created_at,updated_at,last_assistant_id`

func scanBot(sc interface{ Scan(...any) error }) (*Bot, error) {
	var b Bot
	var created, updated string
	var lastAt sql.NullString
	var preview, skills sql.NullString
	if err := sc.Scan(&b.ID, &b.UserID, &b.Name, &b.Shape, &b.Color, &b.Instructions, &skills, &b.IsDefault,
		&b.Summary, &b.SummaryUpto, &b.Unread, &preview, &lastAt, &created, &updated, &b.LastAssistantID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	b.CreatedAt, b.UpdatedAt = parseTime(created), parseTime(updated)
	if skills.Valid {
		list := []string{}
		if err := json.Unmarshal([]byte(skills.String), &list); err == nil {
			b.EnabledSkills = &list
		}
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

// Bot returns a bot owned by userID, or ErrNotFound.
func (s *Store) Bot(ctx context.Context, userID, id string) (*Bot, error) {
	return scanBot(s.db.QueryRowContext(ctx, `SELECT `+botCols+` FROM bots WHERE id=? AND user_id=?`, id, userID))
}

// Bots lists the user's bots: default first, then most recently active.
func (s *Store) Bots(ctx context.Context, userID string) ([]*Bot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+botCols+` FROM bots WHERE user_id=?
		ORDER BY is_default DESC, COALESCE(last_message_at, created_at) DESC`, userID)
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
		ORDER BY is_default DESC, COALESCE(last_message_at, created_at) DESC LIMIT 50`, userID, likePattern(q))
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
	res, err := s.db.ExecContext(ctx, `UPDATE bots SET
		name=COALESCE(?,name), shape=COALESCE(?,shape), color=COALESCE(?,color),
		instructions=COALESCE(?,instructions),
		skills=CASE WHEN ? THEN NULL ELSE COALESCE(?,skills) END,
		updated_at=? WHERE id=? AND user_id=?`,
		p.Name, p.Shape, p.Color, p.Instructions, p.AllSkills, skillsJSON(p.Skills), now(), id, userID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.Bot(ctx, userID, id)
}

// DeleteBot removes a non-default bot. Returns ErrConflict for the default bot.
func (s *Store) DeleteBot(ctx context.Context, userID, id string) error {
	b, err := s.Bot(ctx, userID, id)
	if err != nil {
		return err
	}
	if b.IsDefault {
		return ErrConflict
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM bots WHERE id=? AND user_id=?`, id, userID)
	return err
}

// MarkRead marks every assistant message so far as seen.
func (s *Store) MarkRead(ctx context.Context, botID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET last_read_id=last_assistant_id WHERE id=?`, botID)
	return err
}

func (s *Store) SetSummary(ctx context.Context, botID, summary, upto string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET summary=?, summary_upto=? WHERE id=?`, summary, upto, botID)
	return err
}

// Memory is a long-term note the bot keeps about the user.
type Memory struct {
	ID      string
	Content string
}

func (s *Store) Memories(ctx context.Context, botID string) ([]Memory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,content FROM memories WHERE bot_id=? ORDER BY id`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Content); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddMemory(ctx context.Context, botID, content string) (string, error) {
	id := ids.New("mem")
	_, err := s.db.ExecContext(ctx, `INSERT INTO memories(id,bot_id,content,created_at) VALUES (?,?,?,?)`, id, botID, content, now())
	return id, err
}

func (s *Store) DeleteMemory(ctx context.Context, botID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM memories WHERE id=? AND bot_id=?`, id, botID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
