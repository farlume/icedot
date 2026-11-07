package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"icedot.local/server/internal/ids"
)

// Schedule statuses.
const (
	ScheduleActive    = "active"
	ScheduleDone      = "done"
	ScheduleCancelled = "cancelled"
)

// Schedule wakes a bot up at NextAt with Prompt, once or every EveryMinutes.
type Schedule struct {
	ID           string     `json:"id"`
	UserID       string     `json:"-"`
	BotID        string     `json:"bot_id"`
	Prompt       string     `json:"prompt"`
	NextAt       time.Time  `json:"next_at"`
	EveryMinutes int        `json:"every_minutes"` // 0 = once
	MaxRuns      int        `json:"max_runs"`      // 0 = until cancelled
	Runs         int        `json:"runs"`
	LastRunAt    *time.Time `json:"last_run_at,omitempty"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
}

const scheduleCols = `id, user_id, bot_id, prompt, next_at, every_minutes, max_runs, runs, last_run_at, status, created_at`

func scanSchedule(sc interface{ Scan(...any) error }) (*Schedule, error) {
	var s Schedule
	var next, created string
	var last sql.NullString
	if err := sc.Scan(&s.ID, &s.UserID, &s.BotID, &s.Prompt, &next, &s.EveryMinutes, &s.MaxRuns, &s.Runs, &last, &s.Status, &created); err != nil {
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
	_, err := s.db.ExecContext(ctx, `INSERT INTO schedules (`+scheduleCols+`) VALUES (?,?,?,?,?,?,?,0,NULL,?,?)`,
		sc.ID, sc.UserID, sc.BotID, sc.Prompt, sc.NextAt.UTC().Format(time.RFC3339Nano), sc.EveryMinutes, sc.MaxRuns,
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
	res, err := s.db.ExecContext(ctx, `UPDATE schedules SET status = 'cancelled' WHERE id = ? AND user_id = ? AND bot_id = ? AND status = 'active'`, id, userID, botID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Job statuses.
const (
	JobRunning = "running"
	JobDone    = "done"    // exit code 0
	JobFailed  = "failed"  // non-zero exit
	JobTimeout = "timeout" // hit the time limit
	JobStopped = "stopped" // stopped by the user or bot
	JobLost    = "lost"    // container vanished without an exit code
)

// Job is a long command running in its own sandbox container.
type Job struct {
	ID        string     `json:"id"`
	UserID    string     `json:"-"`
	BotID     string     `json:"bot_id"`
	Command   string     `json:"command"`
	Title     string     `json:"title"`
	Notify    bool       `json:"notify"`
	Notified  bool       `json:"-"`
	Status    string     `json:"status"`
	ExitCode  *int       `json:"exit_code,omitempty"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

const jobCols = `id, user_id, bot_id, command, title, notify, notified, status, exit_code, started_at, ended_at`

func scanJob(sc interface{ Scan(...any) error }) (*Job, error) {
	var j Job
	var started string
	var ended sql.NullString
	var code sql.NullInt64
	if err := sc.Scan(&j.ID, &j.UserID, &j.BotID, &j.Command, &j.Title, &j.Notify, &j.Notified, &j.Status, &code, &started, &ended); err != nil {
		return nil, err
	}
	j.StartedAt = parseTime(started)
	if code.Valid {
		c := int(code.Int64)
		j.ExitCode = &c
	}
	if ended.Valid {
		t := parseTime(ended.String)
		j.EndedAt = &t
	}
	return &j, nil
}

func (s *Store) CreateJob(ctx context.Context, j *Job) error {
	if j.ID == "" {
		j.ID = ids.New("job")
	}
	j.Status, j.StartedAt = JobRunning, time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO jobs (`+jobCols+`) VALUES (?,?,?,?,?,?,0,?,NULL,?,NULL)`,
		j.ID, j.UserID, j.BotID, j.Command, j.Title, j.Notify, j.Status, j.StartedAt.Format(time.RFC3339Nano))
	return err
}

func (s *Store) queryJobs(ctx context.Context, q string, args ...any) ([]*Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobCols+` FROM jobs `+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Jobs lists a bot's most recent jobs, newest first.
func (s *Store) Jobs(ctx context.Context, userID, botID string, limit int) ([]*Job, error) {
	return s.queryJobs(ctx, `WHERE user_id = ? AND bot_id = ? ORDER BY started_at DESC LIMIT ?`, userID, botID, limit)
}

func (s *Store) Job(ctx context.Context, userID, botID, id string) (*Job, error) {
	j, err := scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobCols+` FROM jobs WHERE id = ? AND user_id = ? AND bot_id = ?`, id, userID, botID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// PendingJobs lists jobs still running, and finished ones whose owner has
// not been told yet.
func (s *Store) PendingJobs(ctx context.Context) ([]*Job, error) {
	return s.queryJobs(ctx, `WHERE status = 'running' OR (notify = 1 AND notified = 0) ORDER BY started_at`)
}

// FinishJob records how a running job ended.
func (s *Store) FinishJob(ctx context.Context, id, status string, exitCode *int) error {
	var code any
	if exitCode != nil {
		code = *exitCode
	}
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET status = ?, exit_code = ?, ended_at = ? WHERE id = ? AND status = 'running'`,
		status, code, now(), id)
	return err
}

// MarkJobNotified records that the bot was told the job ended.
func (s *Store) MarkJobNotified(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET notified = 1 WHERE id = ?`, id)
	return err
}
