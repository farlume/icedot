package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
)

// Schedule statuses.
const (
	ScheduleActive    = "active"
	ScheduleDone      = "done"
	ScheduleCancelled = "cancelled"
)

// Schedule wakes an agent up at NextAt with Prompt, once, every EveryMinutes, or via CronExpr.
type Schedule struct {
	ID           string     `json:"id"`
	UserID       string     `json:"-"`
	BotID        string     `json:"bot_id"`
	Prompt       string     `json:"prompt"`
	NextAt       time.Time  `json:"next_at"`
	EveryMinutes int        `json:"every_minutes"` // 0 = once (unless CronExpr is set)
	CronExpr     string     `json:"cron_expr,omitempty"`
	Timezone     string     `json:"timezone,omitempty"`
	MaxRuns      int        `json:"max_runs"` // 0 = until cancelled
	Runs         int        `json:"runs"`
	LastRunAt    *time.Time `json:"last_run_at,omitempty"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
}

const scheduleCols = `id, user_id, bot_id, prompt, next_at, every_minutes, cron_expr, timezone, max_runs, runs, last_run_at, status, created_at`

func scanSchedule(sc interface{ Scan(...any) error }) (*Schedule, error) {
	var s Schedule
	var next, created string
	var last sql.NullString
	if err := sc.Scan(&s.ID, &s.UserID, &s.BotID, &s.Prompt, &next, &s.EveryMinutes, &s.CronExpr, &s.Timezone, &s.MaxRuns, &s.Runs, &last, &s.Status, &created); err != nil {
		return nil, err
	}
	s.NextAt, s.CreatedAt = parseTime(next), parseTime(created)
	if last.Valid {
		t := parseTime(last.String)
		s.LastRunAt = &t
	}
	return &s, nil
}

func (s *Store) CreateSchedule(ctx context.Context, sc *Schedule) error {
	sc.ID, sc.Status, sc.CreatedAt = ids.New("sch"), ScheduleActive, time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO schedules (`+scheduleCols+`) VALUES (?,?,?,?,?,?,?,?,?,0,NULL,?,?)`,
		sc.ID, sc.UserID, sc.BotID, sc.Prompt, sc.NextAt.UTC().Format(time.RFC3339Nano), sc.EveryMinutes, sc.CronExpr, sc.Timezone, sc.MaxRuns,
		sc.Status, sc.CreatedAt.Format(time.RFC3339Nano))
	return err
}

func (s *Store) querySchedules(ctx context.Context, q string, args ...any) ([]*Schedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+scheduleCols+` FROM schedules `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Schedule{}
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// Schedules lists a bot's active schedules, soonest first.
func (s *Store) Schedules(ctx context.Context, userID, botID string) ([]*Schedule, error) {
	return s.querySchedules(ctx, `WHERE user_id = ? AND bot_id = ? AND status = 'active' ORDER BY next_at`, userID, botID)
}

// UserSchedules lists all active schedules for a user across all agents.
func (s *Store) UserSchedules(ctx context.Context, userID string) ([]*Schedule, error) {
	return s.querySchedules(ctx, `WHERE user_id = ? AND status = 'active' ORDER BY next_at`, userID)
}

// DueSchedules lists active schedules whose time has come.
func (s *Store) DueSchedules(ctx context.Context, now time.Time) ([]*Schedule, error) {
	return s.querySchedules(ctx, `WHERE status = 'active' AND next_at <= ? ORDER BY next_at LIMIT 50`, now.UTC().Format(time.RFC3339Nano))
}

// SaveScheduleRun records a run and the next time (or the final status).
func (s *Store) SaveScheduleRun(ctx context.Context, sc *Schedule) error {
	var last any
	if sc.LastRunAt != nil {
		last = sc.LastRunAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE schedules SET next_at = ?, runs = ?, last_run_at = ?, status = ? WHERE id = ? AND status = 'active'`,
		sc.NextAt.UTC().Format(time.RFC3339Nano), sc.Runs, last, sc.Status, sc.ID)
	return err
}

// CancelSchedule stops an active schedule of the user's bot.
func (s *Store) CancelSchedule(ctx context.Context, userID, botID, id string) error {
	var res sql.Result
	var err error
	if botID != "" {
		res, err = s.db.ExecContext(ctx, `UPDATE schedules SET status = 'cancelled' WHERE id = ? AND user_id = ? AND bot_id = ? AND status = 'active'`, id, userID, botID)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE schedules SET status = 'cancelled' WHERE id = ? AND user_id = ? AND status = 'active'`, id, userID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CancelScheduleByID cancels any active schedule belonging to userID.
func (s *Store) CancelScheduleByID(ctx context.Context, userID, id string) error {
	return s.CancelSchedule(ctx, userID, "", id)
}

// ErrNotFound re-exported check helper for schedules.
var _ = errors.Is
