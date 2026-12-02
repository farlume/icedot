package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/cron"
	"github.com/nightlume/icedot/server/internal/store"
)

const (
	SchedulePrefix     = "⏰ 定时任务："
	minEveryMinutes    = 5
	maxSchedulesPerBot = 30
	backgroundTick     = 15 * time.Second
)

// ScheduleInput defines parameters for creating a scheduled task (from App or `ice` CLI).
type ScheduleInput struct {
	Prompt       string `json:"prompt"`
	At           string `json:"at,omitempty"`
	InMinutes    int    `json:"in_minutes,omitempty"`
	EveryMinutes int    `json:"every_minutes,omitempty"`
	CronExpr     string `json:"cron_expr,omitempty"`
	Timezone     string `json:"timezone,omitempty"`
	MaxRuns      int    `json:"max_runs,omitempty"`
}

// ScheduleView is a schedule with human-readable display texts, for the API & CLI.
type ScheduleView struct {
	*store.Schedule
	BotName    string `json:"bot_name,omitempty"`
	NextText   string `json:"next_text"`
	RepeatText string `json:"repeat_text"`
}

func parseLocation(tz string) *time.Location {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Local
	}
	return loc
}

func parseLocal(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(l, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Parse(time.RFC3339, s)
}

func localTime(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02 15:04 Mon")
}

// CreateSchedule validates and persists a new schedule for botID.
func (r *Runner) CreateSchedule(ctx context.Context, userID, botID string, in ScheduleInput) (*store.Schedule, error) {
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.CronExpr = strings.TrimSpace(in.CronExpr)
	in.Timezone = strings.TrimSpace(in.Timezone)
	if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 2000 {
		return nil, errors.New("prompt 不能为空，且不超过 2000 字")
	}
	if in.MaxRuns < 0 {
		return nil, errors.New("max_runs 不能为负数")
	}
	loc := parseLocation(in.Timezone)
	now := time.Now().In(loc)

	var next time.Time
	switch {
	case in.CronExpr != "":
		sp, err := cron.Parse(in.CronExpr)
		if err != nil {
			return nil, err
		}
		next, err = sp.Next(now)
		if err != nil {
			return nil, err
		}
		in.EveryMinutes = 0
	case in.At != "":
		t, err := parseLocal(in.At, loc)
		if err != nil {
			return nil, errors.New("at 格式应为 2006-01-02 15:04 或 RFC3339")
		}
		if t.Before(now.Add(-time.Minute)) {
			return nil, fmt.Errorf("时间 %s 已经过去了", localTime(t, loc))
		}
		if t.After(now.AddDate(1, 0, 0)) {
			return nil, errors.New("第一次运行不能晚于一年以后")
		}
		next = t
	case in.InMinutes > 0:
		next = now.Add(time.Duration(in.InMinutes) * time.Minute)
	case in.EveryMinutes >= minEveryMinutes:
		next = now.Add(time.Duration(in.EveryMinutes) * time.Minute)
	default:
		return nil, errors.New("请指定 cron_expr、at、in_minutes 或 every_minutes")
	}

	if in.EveryMinutes < 0 || (in.EveryMinutes > 0 && in.EveryMinutes < minEveryMinutes) {
		return nil, fmt.Errorf("重复间隔最短 %d 分钟", minEveryMinutes)
	}

	existing, err := r.store.Schedules(ctx, userID, botID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= maxSchedulesPerBot {
		return nil, fmt.Errorf("单个智能体最多 %d 个生效中的定时任务", maxSchedulesPerBot)
	}

	sc := &store.Schedule{
		UserID:       userID,
		BotID:        botID,
		Prompt:       in.Prompt,
		NextAt:       next.UTC(),
		EveryMinutes: in.EveryMinutes,
		CronExpr:     in.CronExpr,
		Timezone:     in.Timezone,
		MaxRuns:      in.MaxRuns,
	}
	if err := r.store.CreateSchedule(ctx, sc); err != nil {
		return nil, err
	}
	return sc, nil
}

func ViewSchedule(sc *store.Schedule, botName string) ScheduleView {
	loc := parseLocation(sc.Timezone)
	return ScheduleView{
		Schedule:   sc,
		BotName:    botName,
		NextText:   localTime(sc.NextAt, loc),
		RepeatText: describeRepeat(sc),
	}
}

func describeRepeat(sc *store.Schedule) string {
	var base string
	switch {
	case sc.CronExpr != "":
		base = "cron: " + sc.CronExpr
	case sc.EveryMinutes <= 0:
		return "仅一次"
	case sc.EveryMinutes%(7*1440) == 0:
		base = fmt.Sprintf("每 %d 周", sc.EveryMinutes/(7*1440))
	case sc.EveryMinutes%1440 == 0:
		base = fmt.Sprintf("每 %d 天", sc.EveryMinutes/1440)
	case sc.EveryMinutes%60 == 0:
		base = fmt.Sprintf("每 %d 小时", sc.EveryMinutes/60)
	default:
		base = fmt.Sprintf("每 %d 分钟", sc.EveryMinutes)
	}
	if sc.MaxRuns > 0 {
		base += fmt.Sprintf("（最多 %d 次）", sc.MaxRuns)
	}
	return base
}

// RunBackground fires due schedules and runs periodic hygiene cleanup until ctx is cancelled.
func (r *Runner) RunBackground(ctx context.Context) {
	t := time.NewTicker(backgroundTick)
	cleanup := time.NewTicker(time.Hour)
	defer t.Stop()
	defer cleanup.Stop()
	// Run an initial light cleanup shortly after boot.
	r.runCleanup(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.tickSchedules(ctx)
		case <-cleanup.C:
			r.runCleanup(ctx)
		}
	}
}

func (r *Runner) runCleanup(ctx context.Context) {
	if n, err := r.store.CleanupExpiredPairings(ctx); err == nil && n > 0 {
		r.log.Info("cleaned expired pairing tokens", "count", n)
	}
	if paths, err := r.store.CleanupOrphanedFiles(ctx, 24*time.Hour); err == nil && len(paths) > 0 {
		removed := 0
		for _, p := range paths {
			if p != "" && os.Remove(p) == nil {
				removed++
			}
		}
		r.log.Info("cleaned orphaned files", "rows", len(paths), "files_removed", removed)
	}
}

func (r *Runner) tickSchedules(ctx context.Context) {
	due, err := r.store.DueSchedules(ctx, time.Now())
	if err != nil {
		return
	}
	for _, sc := range due {
		r.fireSchedule(ctx, sc)
	}
}

func (r *Runner) fireSchedule(ctx context.Context, sc *store.Schedule) {
	err := r.wake(ctx, sc.UserID, sc.BotID, SchedulePrefix+sc.Prompt)
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrDraining) {
		return // retry on next tick
	}
	if errors.Is(err, store.ErrNotFound) {
		_ = r.store.CancelSchedule(ctx, sc.UserID, sc.BotID, sc.ID)
		return
	}
	now := time.Now().UTC()
	sc.Runs++
	sc.LastRunAt = &now
	switch {
	case sc.MaxRuns > 0 && sc.Runs >= sc.MaxRuns:
		sc.Status = store.ScheduleDone
	case sc.CronExpr != "":
		loc := parseLocation(sc.Timezone)
		sp, perr := cron.Parse(sc.CronExpr)
		if perr != nil {
			sc.Status = store.ScheduleDone
		} else if next, nerr := sp.Next(now.In(loc)); nerr != nil {
			sc.Status = store.ScheduleDone
		} else {
			sc.NextAt = next.UTC()
		}
	case sc.EveryMinutes > 0:
		step := time.Duration(sc.EveryMinutes) * time.Minute
		for !sc.NextAt.After(now) {
			sc.NextAt = sc.NextAt.Add(step)
		}
	default:
		sc.Status = store.ScheduleDone
	}
	if err := r.store.SaveScheduleRun(ctx, sc); err != nil {
		r.log.Warn("save schedule run", "id", sc.ID, "err", err)
	}
}
