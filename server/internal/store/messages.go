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

type Attachment struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Mime   string `json:"mime"`
	Size   int64  `json:"size"`
	URL    string `json:"url"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	// WorkspacePath is where an uploaded file was copied for the bot.
	WorkspacePath string `json:"workspace_path,omitempty"`
}

type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

const (
	StatusComplete  = "complete"
	StatusStreaming = "streaming"
	StatusError     = "error"
	StatusCancelled = "cancelled"
	StatusTimeout   = "timeout" // the turn hit its time limit
)

type Message struct {
	ID          string       `json:"id"`
	BotID       string       `json:"bot_id"`
	SessionID   string       `json:"session_id,omitempty"`
	Role        string       `json:"role"`
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments"`
	ToolCalls   []ToolCall   `json:"tool_calls"`
	ToolCallID  string       `json:"tool_call_id,omitempty"`
	ToolName    string       `json:"tool_name,omitempty"`
	Status      string       `json:"status"`
	CreatedAt   time.Time    `json:"created_at"`
	// DurationMs is how long the model call (assistant) or the tool run (tool) took.
	DurationMs int64 `json:"duration_ms,omitempty"`
	// Approval, on a tool message, is an action waiting for the user's OK.
	Approval *Approval `json:"approval,omitempty"`

	Reasoning string `json:"-"`
	// Views, on a tool message, are workspace images the tool showed the
	// model (view_image). Not sent to clients.
	Views []string `json:"-"`
}

const msgCols = `id,bot_id,session_id,role,text,reasoning,attachments,tool_calls,tool_call_id,tool_name,status,created_at,duration_ms,approval,views`

// Approval states.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
	ApprovalFailed   = "failed"
)

// Approval is something a bot asked to do that only the user can allow
// (today: installing a skill).
type Approval struct {
	ID     string     `json:"id"`
	Kind   string     `json:"kind"` // "install_skill", "mcp_call" or "update_instructions"
	Status string     `json:"status"`
	Skill  *SkillInfo `json:"skill,omitempty"`
	Tool   *ToolInfo  `json:"tool,omitempty"`
	// Instructions is the bot's proposed new setting (kind update_instructions).
	Instructions *InstructionsInfo `json:"instructions,omitempty"`
	Error        string            `json:"error,omitempty"`
}

// InstructionsInfo is a change to the bot's instructions it proposes itself;
// it applies only if the instructions are still Old when the user approves.
type InstructionsInfo struct {
	Old    string `json:"old"`
	New    string `json:"new"`
	Reason string `json:"reason,omitempty"`
}

// ToolInfo describes a connector tool call waiting for the user's OK.
type ToolInfo struct {
	Skill       string `json:"skill"`
	SkillTitle  string `json:"skill_title"`
	Server      string `json:"server"`
	Host        string `json:"host"`
	Tool        string `json:"tool"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Arguments   string `json:"arguments"` // pretty-printed JSON
}

// SkillInfo describes a skill waiting to be installed.
type SkillInfo struct {
	Name          string   `json:"name"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Compatibility string   `json:"compatibility,omitempty"`
	License       string   `json:"license,omitempty"`
	From          string   `json:"from"`
	Files         []string `json:"files"`
	Connects      []string `json:"connects,omitempty"` // hosts of the skill's MCP servers
	Replaces      bool     `json:"replaces"`           // an installed skill of this name will be replaced
}

func scanMessage(sc interface{ Scan(...any) error }) (*Message, error) {
	var m Message
	var att, calls, ts, views string
	var approval sql.NullString
	if err := sc.Scan(&m.ID, &m.BotID, &m.SessionID, &m.Role, &m.Text, &m.Reasoning, &att, &calls, &m.ToolCallID, &m.ToolName, &m.Status, &ts, &m.DurationMs, &approval, &views); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(att), &m.Attachments)
	_ = json.Unmarshal([]byte(calls), &m.ToolCalls)
	_ = json.Unmarshal([]byte(views), &m.Views)
	if approval.Valid && approval.String != "" {
		_ = json.Unmarshal([]byte(approval.String), &m.Approval)
	}
	if m.Attachments == nil {
		m.Attachments = []Attachment{}
	}
	if m.ToolCalls == nil {
		m.ToolCalls = []ToolCall{}
	}
	m.CreatedAt = parseTime(ts)
	return &m, nil
}

func (s *Store) queryMessages(ctx context.Context, q string, args ...any) ([]*Message, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// InsertMessage assigns ID and CreatedAt and stores m.
func (s *Store) InsertMessage(ctx context.Context, m *Message) error {
	m.ID = ids.New("m")
	ts := now()
	m.CreatedAt = parseTime(ts)
	if m.Attachments == nil {
		m.Attachments = []Attachment{}
	}
	if m.ToolCalls == nil {
		m.ToolCalls = []ToolCall{}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO messages(`+msgCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.BotID, m.SessionID, m.Role, m.Text, m.Reasoning, jsonText(m.Attachments), jsonText(m.ToolCalls), m.ToolCallID, m.ToolName, m.Status, ts, m.DurationMs, approvalJSON(m.Approval), viewsJSON(m.Views))
	if err != nil {
		return err
	}
	return s.touchBot(ctx, m)
}

// UpdateMessage rewrites the mutable fields of an existing message.
func (s *Store) UpdateMessage(ctx context.Context, m *Message) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET text=?, reasoning=?, attachments=?, tool_calls=?, status=?, duration_ms=?, approval=?, views=? WHERE id=?`,
		m.Text, m.Reasoning, jsonText(m.Attachments), jsonText(m.ToolCalls), m.Status, m.DurationMs, approvalJSON(m.Approval), viewsJSON(m.Views), m.ID)
	if err != nil {
		return err
	}
	return s.touchBot(ctx, m)
}

// DeleteMessage removes a message that turned out to hold nothing.
func (s *Store) DeleteMessage(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM messages WHERE id=?`, id)
	return err
}

// touchBot refreshes the bot's preview and unread marker after a write.
func (s *Store) touchBot(ctx context.Context, m *Message) error {
	preview := previewOf(m)
	if preview == "" || m.Status == StatusStreaming {
		return nil
	}
	ts := m.CreatedAt.UTC().Format(time.RFC3339Nano)
	if m.Role == "assistant" {
		_, err := s.db.ExecContext(ctx, `UPDATE bots SET last_message_preview=?, last_message_at=?,
			last_assistant_id=MAX(last_assistant_id, ?) WHERE id=?`, preview, ts, m.ID, m.BotID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE bots SET last_message_preview=?, last_message_at=? WHERE id=?`, preview, ts, m.BotID)
	return err
}

func previewOf(m *Message) string {
	if m.Role == "tool" {
		return ""
	}
	t := strings.Join(strings.Fields(m.Text), " ")
	if t == "" && len(m.Attachments) > 0 {
		a := m.Attachments[len(m.Attachments)-1]
		if strings.HasPrefix(a.Mime, "image/") {
			return "[图片]"
		}
		return "[文件] " + a.Name
	}
	r := []rune(t)
	if len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return t
}

// Messages returns up to limit messages before `before` (exclusive), oldest
// first, and whether older ones exist.
func (s *Store) Messages(ctx context.Context, botID, before string, limit int) ([]*Message, bool, error) {
	return s.MessagesInSession(ctx, botID, "", before, limit)
}

// MessagesInSession returns messages scoped to sessionID (or all messages of botID if sessionID is empty).
func (s *Store) MessagesInSession(ctx context.Context, botID, sessionID, before string, limit int) ([]*Message, bool, error) {
	q := `SELECT ` + msgCols + ` FROM messages WHERE bot_id=?`
	args := []any{botID}
	if sessionID != "" {
		q += ` AND session_id=?`
		args = append(args, sessionID)
	}
	if before != "" {
		q += ` AND id < ?`
		args = append(args, before)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit+1)
	ms, err := s.queryMessages(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	more := len(ms) > limit
	if more {
		ms = ms[:limit]
	}
	for i, j := 0, len(ms)-1; i < j; i, j = i+1, j-1 {
		ms[i], ms[j] = ms[j], ms[i]
	}
	return ms, more, nil
}

// MessagesAfter returns every message with id > after, oldest first.
func (s *Store) MessagesAfter(ctx context.Context, botID, after string) ([]*Message, error) {
	return s.queryMessages(ctx, `SELECT `+msgCols+` FROM messages WHERE bot_id=? AND id > ? ORDER BY id`, botID, after)
}

func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// SearchMessages finds user/assistant messages containing q. botID may be
// empty to search all of the user's bots.
func (s *Store) SearchMessages(ctx context.Context, userID, botID, q string) ([]*Message, error) {
	query := `SELECT ` + prefixed("m.", msgCols) + `
		FROM messages m JOIN bots b ON b.id=m.bot_id
		WHERE b.user_id=? AND m.role IN ('user','assistant') AND m.text LIKE ? ESCAPE '\'`
	args := []any{userID, likePattern(q)}
	if botID != "" {
		query += ` AND m.bot_id=?`
		args = append(args, botID)
	}
	query += ` ORDER BY m.id DESC LIMIT 50`
	return s.queryMessages(ctx, query, args...)
}

func approvalJSON(a *Approval) any {
	if a == nil {
		return nil
	}
	return jsonText(a)
}

// MessageByApproval finds the user's message carrying approval id.
func (s *Store) MessageByApproval(ctx context.Context, userID, id string) (*Message, error) {
	ms, err := s.queryMessages(ctx, `SELECT `+prefixed("m.", msgCols)+` FROM messages m JOIN bots b ON b.id=m.bot_id
		WHERE b.user_id=? AND m.approval IS NOT NULL AND json_extract(m.approval,'$.id')=?`, userID, id)
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return nil, ErrNotFound
	}
	return ms[0], nil
}

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i := range parts {
		parts[i] = p + parts[i]
	}
	return strings.Join(parts, ",")
}

// FailStreaming marks messages left mid-stream by a previous process as errors.
func (s *Store) FailStreaming(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET status=? WHERE status=?`, StatusError, StatusStreaming)
	return err
}

// PendingApproval is a tool message still waiting for the user's decision.
type PendingApproval struct {
	BotID    string
	Approval Approval
}

// PendingApprovals lists the user's undecided approvals, newest first.
func (s *Store) PendingApprovals(ctx context.Context, userID string) ([]PendingApproval, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.bot_id, m.approval FROM messages m JOIN bots b ON b.id = m.bot_id
		WHERE b.user_id = ? AND m.approval IS NOT NULL AND json_extract(m.approval, '$.status') = 'pending'
		ORDER BY m.created_at DESC LIMIT 20`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingApproval
	for rows.Next() {
		var p PendingApproval
		var raw string
		if err := rows.Scan(&p.BotID, &raw); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(raw), &p.Approval) == nil {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// MessagesAround returns up to n user/assistant messages with text on each
// side of id (and the message itself), oldest first.
func (s *Store) MessagesAround(ctx context.Context, botID, id string, n int) ([]*Message, error) {
	const cond = ` AND role IN ('user','assistant') AND text != ''`
	before, err := s.queryMessages(ctx, `SELECT `+msgCols+` FROM messages WHERE bot_id=? AND id < ?`+cond+` ORDER BY id DESC LIMIT ?`, botID, id, n)
	if err != nil {
		return nil, err
	}
	rest, err := s.queryMessages(ctx, `SELECT `+msgCols+` FROM messages WHERE bot_id=? AND id >= ?`+cond+` ORDER BY id LIMIT ?`, botID, id, n+1)
	if err != nil {
		return nil, err
	}
	out := make([]*Message, 0, len(before)+len(rest))
	for i := len(before) - 1; i >= 0; i-- {
		out = append(out, before[i])
	}
	return append(out, rest...), nil
}

func viewsJSON(v []string) string {
	if len(v) == 0 {
		return "[]"
	}
	return jsonText(v)
}
