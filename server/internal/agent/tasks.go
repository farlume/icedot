package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"icedot.local/server/internal/ids"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/store"
)

// Long-running work happens outside a turn: a bot sets schedules that wake it
// up later (scheduled turns start with SchedulePrefix), and runs long commands
// as background jobs whose end wakes it up again (JobPrefix). Both live in the
// database, and job containers outlive the server, so restarts don't lose them.

const (
	SchedulePrefix = "⏰ 定时任务："
	JobPrefix      = "⚙️ 后台任务结束："

	minEveryMinutes    = 30
	maxSchedulesPerBot = 20
	maxRunningJobs     = 3
	backgroundTick     = 15 * time.Second
)

// JobRunner is implemented by sandboxes that can run background jobs.
type JobRunner interface {
	StartJob(ctx context.Context, userID, botID, id, command string, limit time.Duration) error
	JobState(ctx context.Context, botID, id string) (sandbox.JobState, error)
	StopJob(ctx context.Context, id string) error
	StopBotJobs(ctx context.Context, botID string)
	JobLog(botID, id string, max int64) (string, error)
}

func (r *Runner) jobs() JobRunner {
	if r.opts.Sandbox == nil {
		return nil
	}
	jr, _ := r.opts.Sandbox.(JobRunner)
	return jr
}

const schedulePrompt = `- 用户要你以后某个时间做事、或定期做事（每天早上整理资讯、两小时后看看结果、每周一提醒…）时，用 schedule_task 设定时任务，用 list_tasks / cancel_task 查看和取消。到点后你会收到一条以「` + SchedulePrefix + `」开头的消息：那是你自己设的任务触发了，不是用户刚发的，直接执行并把结果告诉用户。`

func (r *Runner) jobsPrompt() string {
	return fmt.Sprintf(`- 预计超过 2 分钟的命令（批量下载/处理、爬取、训练、渲染、长测试）用 start_job 放到后台运行（最长 %s，结束后进程才停）。不要在 run_command 里用 nohup 或 & 放后台：命令返回后容器就被删除，进程会被杀掉。任务结束后你会收到以「%s」开头的消息，用 job_status 看结果和日志，再向用户汇报。日志在 /workspace/%s/<任务 id>.log。`,
		humanDuration(r.opts.JobLimit), JobPrefix, sandbox.JobsDir)
}

// parseLocal accepts "2006-01-02 15:04" (or with seconds, or RFC 3339) in
// the server's local time zone.
func parseLocal(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Parse(time.RFC3339, s)
}

func localTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04 Mon") }

func (r *Runner) taskTools() []tool {
	ts := []tool{{
		name: "schedule_task",
		description: "设一个定时任务：到点后你会自动收到这条任务说明并执行（不需要用户在线）。可以一次性，也可以每隔一段时间重复。" +
			"时间用 at（本地时间，如 2026-11-08 09:00，先用 get_current_time 确认现在的时间）或 in_minutes 指定第一次运行；重复用 every_minutes（每天 = 1440，每周 = 10080，最短 30）。",
		params: `{"type":"object","properties":{` +
			`"prompt":{"type":"string","description":"到点后要做什么，写清楚具体任务和要交付的结果，像写给未来的自己"},` +
			`"at":{"type":"string","description":"第一次运行的本地时间，格式 2006-01-02 15:04"},` +
			`"in_minutes":{"type":"integer","description":"多少分钟后第一次运行（不填 at 时使用）"},` +
			`"every_minutes":{"type":"integer","description":"重复间隔分钟数；不填或 0 表示只运行一次"},` +
			`"max_runs":{"type":"integer","description":"最多运行几次；不填表示一直重复直到取消"}},` +
			`"required":["prompt"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct {
				Prompt       string `json:"prompt"`
				At           string `json:"at"`
				InMinutes    int    `json:"in_minutes"`
				EveryMinutes int    `json:"every_minutes"`
				MaxRuns      int    `json:"max_runs"`
			}
			if err := json.Unmarshal(args, &a); err != nil {
				return ToolResult{}, errors.New("参数格式错误")
			}
			a.Prompt = strings.TrimSpace(a.Prompt)
			if a.Prompt == "" || utf8.RuneCountInString(a.Prompt) > 2000 {
				return ToolResult{}, errors.New("prompt 不能为空，且不超过 2000 字")
			}
			now := time.Now()
			var next time.Time
			switch {
			case a.At != "":
				t, err := parseLocal(a.At)
				if err != nil {
					return ToolResult{}, errors.New("at 的格式应为 2006-01-02 15:04")
				}
				next = t
			case a.InMinutes > 0:
				next = now.Add(time.Duration(a.InMinutes) * time.Minute)
			default:
				return ToolResult{}, errors.New("需要 at 或 in_minutes")
			}
			if next.Before(now.Add(-time.Minute)) {
				return ToolResult{}, fmt.Errorf("时间 %s 已经过去了（现在是 %s）", localTime(next), localTime(now))
			}
			if next.After(now.AddDate(1, 0, 0)) {
				return ToolResult{}, errors.New("第一次运行不能晚于一年以后")
			}
			if a.EveryMinutes < 0 || (a.EveryMinutes > 0 && a.EveryMinutes < minEveryMinutes) {
				return ToolResult{}, fmt.Errorf("重复间隔最短 %d 分钟", minEveryMinutes)
			}
			if a.MaxRuns < 0 {
				a.MaxRuns = 0
			}
			list, err := r.store.Schedules(ctx, env.bot.UserID, env.bot.ID)
			if err != nil {
				return ToolResult{}, err
			}
			if len(list) >= maxSchedulesPerBot {
				return ToolResult{}, fmt.Errorf("已经有 %d 个定时任务了，先取消不需要的", len(list))
			}
			sc := &store.Schedule{UserID: env.bot.UserID, BotID: env.bot.ID, Prompt: a.Prompt, NextAt: next,
				EveryMinutes: a.EveryMinutes, MaxRuns: a.MaxRuns}
			if err := r.store.CreateSchedule(ctx, sc); err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Text: fmt.Sprintf("已设定时任务 %s：%s第一次运行，%s。告诉用户设好了，以及什么时候会执行。",
				sc.ID, localTime(next), describeRepeat(sc))}, nil
		},
	}, {
		name:        "list_tasks",
		description: "列出你的定时任务和最近的后台任务。",
		params:      `{"type":"object","properties":{}}`,
		run: func(ctx context.Context, env toolEnv, _ json.RawMessage) (ToolResult, error) {
			return ToolResult{Text: r.describeTasks(ctx, env.bot)}, nil
		},
	}, {
		name:        "cancel_task",
		description: "取消一个定时任务（sch_ 开头），或停止一个后台任务（job_ 开头）。",
		params:      `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct{ ID string }
			json.Unmarshal(args, &a)
			if err := r.CancelTask(ctx, env.bot.UserID, env.bot.ID, strings.TrimSpace(a.ID)); err != nil {
				return ToolResult{}, err
			}
			return ToolResult{Text: "已取消 " + a.ID}, nil
		},
	}}
	if r.jobs() == nil {
		return ts
	}
	return append(ts, tool{
		name:        "start_job",
		description: "在后台运行一个长时间的命令（独立容器，环境和 run_command 相同，工作目录 /workspace）。立即返回任务 id；命令结束后你会自动收到通知。",
		params: `{"type":"object","properties":{` +
			`"command":{"type":"string","description":"bash 命令"},` +
			`"title":{"type":"string","description":"一句话说明这个任务在做什么，给用户看"},` +
			`"notify":{"type":"boolean","description":"结束后是否叫醒你汇报，默认 true"}},` +
			`"required":["command","title"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct {
				Command string `json:"command"`
				Title   string `json:"title"`
				Notify  *bool  `json:"notify"`
			}
			if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Command) == "" {
				return ToolResult{}, errors.New("command 不能为空")
			}
			jobs, err := r.store.Jobs(ctx, env.bot.UserID, env.bot.ID, 50)
			if err != nil {
				return ToolResult{}, err
			}
			running := 0
			for _, j := range jobs {
				if j.Status == store.JobRunning {
					running++
				}
			}
			if running >= maxRunningJobs {
				return ToolResult{}, fmt.Errorf("已经有 %d 个后台任务在运行，等它们结束或先停掉一个", running)
			}
			j := &store.Job{ID: ids.New("job"), UserID: env.bot.UserID, BotID: env.bot.ID, Command: a.Command,
				Title: truncateRunes(strings.TrimSpace(a.Title), 80), Notify: a.Notify == nil || *a.Notify}
			if err := r.jobs().StartJob(ctx, env.bot.UserID, env.bot.ID, j.ID, a.Command, r.opts.JobLimit); err != nil {
				return ToolResult{}, err
			}
			if err := r.store.CreateJob(ctx, j); err != nil {
				r.jobs().StopJob(context.WithoutCancel(ctx), j.ID)
				return ToolResult{}, err
			}
			text := fmt.Sprintf("后台任务 %s 已启动（最长 %s），日志：/workspace/%s/%s.log。", j.ID, humanDuration(r.opts.JobLimit), sandbox.JobsDir, j.ID)
			if j.Notify {
				text += "结束后你会收到通知；现在告诉用户任务已在后台运行，不用等待，也不要反复查看。"
			}
			return ToolResult{Text: text}, nil
		},
	}, tool{
		name:        "job_status",
		description: "查看一个后台任务的状态和日志末尾。",
		params:      `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`,
		run: func(ctx context.Context, env toolEnv, args json.RawMessage) (ToolResult, error) {
			var a struct{ ID string }
			json.Unmarshal(args, &a)
			j, err := r.store.Job(ctx, env.bot.UserID, env.bot.ID, strings.TrimSpace(a.ID))
			if err != nil {
				return ToolResult{}, errors.New("没有这个后台任务")
			}
			r.refreshJob(ctx, j)
			log, _ := r.jobs().JobLog(env.bot.ID, j.ID, 4<<10)
			if log == "" {
				log = "（暂无输出）"
			}
			return ToolResult{Text: describeJob(j) + "\n命令：" + j.Command + "\n日志末尾：\n" + log}, nil
		},
	})
}

func describeRepeat(sc *store.Schedule) string {
	if sc.EveryMinutes == 0 {
		return "只运行一次"
	}
	s := "之后每 " + humanDuration(time.Duration(sc.EveryMinutes)*time.Minute) + "运行一次"
	switch sc.EveryMinutes {
	case 1440:
		s = "之后每天这个时间运行"
	case 10080:
		s = "之后每周这个时间运行"
	}
	if sc.MaxRuns > 0 {
		s += fmt.Sprintf("，共 %d 次", sc.MaxRuns)
	} else {
		s += "，直到取消"
	}
	return s
}

var jobStatusText = map[string]string{
	store.JobRunning: "运行中", store.JobDone: "已完成", store.JobFailed: "失败",
	store.JobTimeout: "超时被停止", store.JobStopped: "已停止", store.JobLost: "意外中断",
}

func describeJob(j *store.Job) string {
	end := time.Now()
	if j.EndedAt != nil {
		end = *j.EndedAt
	}
	s := fmt.Sprintf("%s「%s」%s，已用 %s", j.ID, j.Title, jobStatusText[j.Status], roughDuration(end.Sub(j.StartedAt)))
	if j.ExitCode != nil {
		s += fmt.Sprintf("，退出码 %d", *j.ExitCode)
	}
	return s
}

func roughDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d 小时 %d 分", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d 天 %d 小时", int(d.Hours())/24, int(d.Hours())%24)
}

func (r *Runner) describeTasks(ctx context.Context, bot *store.Bot) string {
	var b strings.Builder
	scs, _ := r.store.Schedules(ctx, bot.UserID, bot.ID)
	if len(scs) == 0 {
		b.WriteString("没有定时任务。\n")
	}
	for _, sc := range scs {
		fmt.Fprintf(&b, "- %s 下次 %s，%s，已运行 %d 次：%s\n", sc.ID, localTime(sc.NextAt), describeRepeat(sc), sc.Runs, truncateRunes(sc.Prompt, 200))
	}
	if r.jobs() != nil {
		jobs, _ := r.store.Jobs(ctx, bot.UserID, bot.ID, 10)
		if len(jobs) == 0 {
			b.WriteString("没有后台任务。\n")
		}
		for _, j := range jobs {
			b.WriteString("- " + describeJob(j) + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// CancelTask cancels a schedule or stops a job of the user's bot.
func (r *Runner) CancelTask(ctx context.Context, userID, botID, id string) error {
	switch {
	case strings.HasPrefix(id, "sch_"):
		if err := r.store.CancelSchedule(ctx, userID, botID, id); err != nil {
			return errors.New("没有这个定时任务，或已经结束")
		}
		return nil
	case strings.HasPrefix(id, "job_") && r.jobs() != nil:
		j, err := r.store.Job(ctx, userID, botID, id)
		if err != nil || j.Status != store.JobRunning {
			return errors.New("没有这个正在运行的后台任务")
		}
		if err := r.jobs().StopJob(ctx, id); err != nil {
			return err
		}
		r.store.FinishJob(ctx, id, store.JobStopped, nil)
		return r.store.MarkJobNotified(ctx, id) // whoever stopped it knows
	}
	return errors.New("id 应以 sch_ 或 job_ 开头")
}

// refreshJob updates a running job from its container.
func (r *Runner) refreshJob(ctx context.Context, j *store.Job) {
	if j.Status != store.JobRunning || r.jobs() == nil {
		return
	}
	st, err := r.jobs().JobState(ctx, j.BotID, j.ID)
	if err != nil || st.Running {
		return
	}
	status := store.JobLost
	var code *int
	if st.Exited {
		c := st.ExitCode
		code = &c
		switch {
		case c == 0:
			status = store.JobDone
		case c == 124 || c == 137:
			status = store.JobTimeout
		default:
			status = store.JobFailed
		}
	} else if time.Since(j.StartedAt) < 30*time.Second {
		return // the container may not be listed yet
	}
	if r.store.FinishJob(ctx, j.ID, status, code) == nil {
		now := time.Now()
		j.Status, j.ExitCode, j.EndedAt = status, code, &now
	}
}

// RunBackground fires due schedules and reports finished jobs until ctx is
// done.
func (r *Runner) RunBackground(ctx context.Context) {
	t := time.NewTicker(backgroundTick)
	defer t.Stop()
	for {
		r.backgroundTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (r *Runner) backgroundTick(ctx context.Context) {
	if due, err := r.store.DueSchedules(ctx, time.Now()); err == nil {
		for _, sc := range due {
			r.fireSchedule(ctx, sc)
		}
	}
	if r.jobs() == nil {
		return
	}
	if pending, err := r.store.PendingJobs(ctx); err == nil {
		for _, j := range pending {
			r.refreshJob(ctx, j)
			if j.Status == store.JobRunning || !j.Notify || j.Notified {
				continue
			}
			text := fmt.Sprintf("%s「%s」%s（%s）", JobPrefix, j.Title, jobStatusText[j.Status], j.ID)
			if r.wake(ctx, j.UserID, j.BotID, text) != ErrBusy {
				r.store.MarkJobNotified(ctx, j.ID)
			}
		}
	}
}

func (r *Runner) fireSchedule(ctx context.Context, sc *store.Schedule) {
	err := r.wake(ctx, sc.UserID, sc.BotID, SchedulePrefix+sc.Prompt)
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrDraining) {
		return // try again on a later tick
	}
	if err != nil {
		r.log.Warn("scheduled task skipped", "schedule", sc.ID, "err", err)
	}
	now := time.Now()
	sc.Runs++
	sc.LastRunAt = &now
	if sc.EveryMinutes == 0 || (sc.MaxRuns > 0 && sc.Runs >= sc.MaxRuns) {
		sc.Status = store.ScheduleDone
	} else {
		every := time.Duration(sc.EveryMinutes) * time.Minute
		for !sc.NextAt.After(now) { // skip runs missed while the server was down
			sc.NextAt = sc.NextAt.Add(every)
		}
	}
	if err := r.store.SaveScheduleRun(ctx, sc); err != nil {
		r.log.Warn("saving schedule run", "schedule", sc.ID, "err", err)
	}
}

// wake starts a turn on the bot with text as the incoming message; nobody
// watches it live, the user sees the result in the conversation.
func (r *Runner) wake(ctx context.Context, userID, botID, text string) error {
	bot, err := r.store.Bot(ctx, userID, botID)
	if err != nil {
		return err
	}
	ch, unsub, err := r.Send(ctx, userID, bot, text, nil)
	if err != nil {
		return err
	}
	r.log.Info("woke bot", "bot", botID, "text", truncateRunes(text, 60))
	go func() {
		defer unsub()
		for range ch {
		}
	}()
	return nil
}

// ScheduleView is a schedule with display texts, for the API.
type ScheduleView struct {
	*store.Schedule
	NextText   string `json:"next_text"`
	RepeatText string `json:"repeat_text"`
}

// JobView is a job with display texts, for the API.
type JobView struct {
	*store.Job
	StatusText string `json:"status_text"`
	Detail     string `json:"detail"`
}

func ViewSchedule(sc *store.Schedule) ScheduleView {
	return ScheduleView{Schedule: sc, NextText: localTime(sc.NextAt), RepeatText: strings.TrimPrefix(describeRepeat(sc), "之后")}
}

func ViewJob(j *store.Job) JobView {
	end := time.Now()
	if j.EndedAt != nil {
		end = *j.EndedAt
	}
	d := "已运行 " + roughDuration(end.Sub(j.StartedAt))
	if j.Status != store.JobRunning {
		d = "用时 " + roughDuration(end.Sub(j.StartedAt)) + " · " + localTime(end) + " 结束"
	}
	if j.ExitCode != nil && *j.ExitCode != 0 {
		d += fmt.Sprintf(" · 退出码 %d", *j.ExitCode)
	}
	return JobView{Job: j, StatusText: jobStatusText[j.Status], Detail: d}
}
