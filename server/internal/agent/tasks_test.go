package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"icedot.local/server/internal/llm"
	"icedot.local/server/internal/sandbox"
	"icedot.local/server/internal/store"
)

type jobSandbox struct {
	fakeSandbox
	mu      sync.Mutex
	state   map[string]sandbox.JobState
	stopped []string
}

func (j *jobSandbox) StartJob(ctx context.Context, userID, botID, id, command string, limit time.Duration) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state[id] = sandbox.JobState{Running: true}
	return nil
}
func (j *jobSandbox) JobState(ctx context.Context, botID, id string) (sandbox.JobState, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state[id], nil
}
func (j *jobSandbox) StopJob(ctx context.Context, id string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.stopped = append(j.stopped, id)
	j.state[id] = sandbox.JobState{}
	return nil
}
func (j *jobSandbox) StopBotJobs(ctx context.Context, botID string) {}
func (j *jobSandbox) JobLog(botID, id string, max int64) (string, error) {
	return "processed 1000 rows\ndone", nil
}

func toolByName(r *Runner, bot *store.Bot, name string) tool {
	for _, tl := range r.tools(bot) {
		if tl.name == name {
			return tl
		}
	}
	return tool{}
}

// waitIdle waits until the bot has no running turn.
func waitIdle(t *testing.T, r *Runner, botID string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		r.mu.Lock()
		_, busy := r.turns[botID]
		r.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("turn did not finish")
}

func lastUserText(t *testing.T, st *store.Store, botID string) string {
	t.Helper()
	msgs, _, _ := st.Messages(context.Background(), botID, "", 50)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Text
		}
	}
	return ""
}

func TestScheduleFiresAndRepeats(t *testing.T) {
	r, st, bot := newRunner(t, llm.Fake{}, Options{})
	ctx := context.Background()
	env := toolEnv{userID: bot.UserID, bot: bot}
	sched := toolByName(r, bot, "schedule_task")

	if _, err := sched.run(ctx, env, json.RawMessage(`{"prompt":"整理新闻","in_minutes":5,"every_minutes":10}`)); err == nil {
		t.Fatal("interval under 30 minutes should be refused")
	}
	if _, err := sched.run(ctx, env, json.RawMessage(`{"prompt":"x","at":"2000-01-01 09:00"}`)); err == nil {
		t.Fatal("past time should be refused")
	}
	res, err := sched.run(ctx, env, json.RawMessage(`{"prompt":"整理今天的 AI 新闻","in_minutes":60,"every_minutes":1440,"max_runs":2}`))
	if err != nil || !strings.Contains(res.Text, "sch_") {
		t.Fatalf("schedule: %+v %v", res, err)
	}
	list, _ := st.Schedules(ctx, bot.UserID, bot.ID)
	if len(list) != 1 {
		t.Fatalf("schedules: %d", len(list))
	}
	sc := list[0]

	// Not due yet: nothing happens.
	r.backgroundTick(ctx)
	if lastUserText(t, st, bot.ID) != "" {
		t.Fatal("fired early")
	}

	// Due (as if the server was down for two days): one run, next time in the future.
	sc.NextAt = time.Now().Add(-49 * time.Hour)
	st.SaveScheduleRun(ctx, sc)
	r.backgroundTick(ctx)
	waitIdle(t, r, bot.ID)
	if got := lastUserText(t, st, bot.ID); got != SchedulePrefix+"整理今天的 AI 新闻" {
		t.Fatalf("scheduled message: %q", got)
	}
	list, _ = st.Schedules(ctx, bot.UserID, bot.ID)
	if len(list) != 1 || list[0].Runs != 1 || !list[0].NextAt.After(time.Now()) {
		t.Fatalf("after first run: %+v", list)
	}

	// Second run reaches max_runs and finishes the schedule.
	sc = list[0]
	sc.NextAt = time.Now().Add(-time.Minute)
	st.SaveScheduleRun(ctx, sc)
	r.backgroundTick(ctx)
	waitIdle(t, r, bot.ID)
	if list, _ = st.Schedules(ctx, bot.UserID, bot.ID); len(list) != 0 {
		t.Fatalf("schedule should be done: %+v", list[0])
	}

	// Cancelling.
	res, _ = sched.run(ctx, env, json.RawMessage(`{"prompt":"提醒喝水","at":"`+time.Now().Add(2*time.Hour).Format("2006-01-02 15:04")+`"}`))
	list, _ = st.Schedules(ctx, bot.UserID, bot.ID)
	if err := r.CancelTask(ctx, bot.UserID, bot.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = st.Schedules(ctx, bot.UserID, bot.ID); len(list) != 0 {
		t.Fatal("not cancelled")
	}
}

func TestBackgroundJobNotifies(t *testing.T) {
	sb := &jobSandbox{fakeSandbox: fakeSandbox{files: map[string][]byte{}}, state: map[string]sandbox.JobState{}}
	r, st, bot := newRunner(t, llm.Fake{}, Options{Sandbox: sb})
	ctx := context.Background()
	env := toolEnv{userID: bot.UserID, bot: bot}
	start := toolByName(r, bot, "start_job")
	if start.run == nil {
		t.Fatal("start_job missing")
	}
	res, err := start.run(ctx, env, json.RawMessage(`{"command":"python crawl.py","title":"抓取商品数据"}`))
	if err != nil || !strings.Contains(res.Text, "job_") {
		t.Fatalf("start: %+v %v", res, err)
	}
	jobs, _ := st.Jobs(ctx, bot.UserID, bot.ID, 10)
	j := jobs[0]

	r.backgroundTick(ctx) // still running
	if lastUserText(t, st, bot.ID) != "" {
		t.Fatal("notified while running")
	}

	sb.mu.Lock()
	sb.state[j.ID] = sandbox.JobState{Exited: true, ExitCode: 0}
	sb.mu.Unlock()
	r.backgroundTick(ctx)
	waitIdle(t, r, bot.ID)
	if got := lastUserText(t, st, bot.ID); !strings.HasPrefix(got, JobPrefix) || !strings.Contains(got, "抓取商品数据") || !strings.Contains(got, "已完成") {
		t.Fatalf("notification: %q", got)
	}
	j, _ = st.Job(ctx, bot.UserID, bot.ID, j.ID)
	if j.Status != store.JobDone || !j.Notified || j.ExitCode == nil || *j.ExitCode != 0 {
		t.Fatalf("job: %+v", j)
	}
	r.backgroundTick(ctx) // no second notification
	waitIdle(t, r, bot.ID)
	msgs, _, _ := st.Messages(ctx, bot.ID, "", 50)
	n := 0
	for _, m := range msgs {
		if strings.HasPrefix(m.Text, JobPrefix) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("notified %d times", n)
	}

	status := toolByName(r, bot, "job_status")
	out, err := status.run(ctx, env, json.RawMessage(`{"id":"`+j.ID+`"}`))
	if err != nil || !strings.Contains(out.Text, "processed 1000 rows") {
		t.Fatalf("status: %+v %v", out, err)
	}

	// Stopping a running job: no wake-up afterwards.
	res, _ = start.run(ctx, env, json.RawMessage(`{"command":"sleep 99999","title":"长任务"}`))
	jobs, _ = st.Jobs(ctx, bot.UserID, bot.ID, 10)
	if err := r.CancelTask(ctx, bot.UserID, bot.ID, jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	r.backgroundTick(ctx)
	waitIdle(t, r, bot.ID)
	if got := lastUserText(t, st, bot.ID); strings.Contains(got, "长任务") {
		t.Fatal("stopped job should not wake the bot")
	}
	if j, _ := st.Job(ctx, bot.UserID, bot.ID, jobs[0].ID); j.Status != store.JobStopped {
		t.Fatalf("status: %s", j.Status)
	}
}
