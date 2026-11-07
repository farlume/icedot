package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Background jobs: a long command in its own detached container with the same
// isolation as Run. The container outlives the server process, so jobs keep
// running across restarts. Output goes to /workspace/.jobs/<id>.log and the
// exit code to /workspace/.jobs/<id>.exit when the command ends.

// JobsDir is the workspace folder holding job logs and exit codes.
const JobsDir = ".jobs"

// JobState is what is known about a job's container.
type JobState struct {
	Running  bool
	Exited   bool // an exit code was written
	ExitCode int  // 124 when the time limit killed it
}

func jobName(id string) string { return "icedot-job-" + id }

func validJobID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// StartJob starts command in the background; it is killed after limit.
func (d *Docker) StartJob(ctx context.Context, userID, botID, id, command string, limit time.Duration) error {
	if !validJobID(id) {
		return errors.New("bad job id")
	}
	ws, err := d.Workspace(botID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(ws, JobsDir), 0o777); err != nil {
		return err
	}
	os.Chmod(filepath.Join(ws, JobsDir), 0o777) // the container's uid 1000 writes here
	secs := int(limit / time.Second)
	if secs <= 0 {
		secs = 3600
	}
	// The command travels in an environment variable, so no quoting issues.
	wrapper := fmt.Sprintf(`timeout -k 30 %d bash -lc "$ICEDOT_JOB_CMD" > /workspace/%s/%s.log 2>&1; echo $? > /workspace/%s/%s.exit`,
		secs, JobsDir, id, JobsDir, id)
	args := append([]string{"run", "-d", "--rm", "--name", jobName(id),
		"--label", "icedot.job=" + id, "--label", "icedot.bot=" + botID},
		d.containerArgs(userID, ws)...)
	args = append(args, "-e", "ICEDOT_JOB_CMD="+command, d.cfg.Image, "bash", "-c", wrapper)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, d.cfg.Docker, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("sandbox: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// JobState reports whether the job is still running and how it ended.
func (d *Docker) JobState(ctx context.Context, botID, id string) (JobState, error) {
	if !validJobID(id) {
		return JobState{}, errors.New("bad job id")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, d.cfg.Docker, "ps", "-q", "--filter", "label=icedot.job="+id).Output()
	if err != nil {
		return JobState{}, fmt.Errorf("docker ps: %w", err)
	}
	var st JobState
	st.Running = strings.TrimSpace(string(out)) != ""
	ws, err := d.Workspace(botID)
	if err != nil {
		return st, err
	}
	if b, err := os.ReadFile(filepath.Join(ws, JobsDir, id+".exit")); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			st.Exited, st.ExitCode = true, n
		}
	}
	if st.Exited {
		st.Running = false
	}
	return st, nil
}

// StopJob kills the job's container.
func (d *Docker) StopJob(ctx context.Context, id string) error {
	if !validJobID(id) {
		return errors.New("bad job id")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, d.cfg.Docker, "rm", "-f", jobName(id)).Run()
}

// StopBotJobs kills every job of a bot (when the bot is deleted).
func (d *Docker) StopBotJobs(ctx context.Context, botID string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, d.cfg.Docker, "ps", "-q", "--filter", "label=icedot.bot="+botID).Output()
	if ids := strings.Fields(string(out)); len(ids) > 0 {
		exec.CommandContext(ctx, d.cfg.Docker, append([]string{"rm", "-f"}, ids...)...).Run()
	}
}

// JobLog returns the last max bytes of the job's output.
func (d *Docker) JobLog(botID, id string, max int64) (string, error) {
	if !validJobID(id) {
		return "", errors.New("bad job id")
	}
	ws, err := d.Workspace(botID)
	if err != nil {
		return "", err
	}
	f, err := os.Open(filepath.Join(ws, JobsDir, id+".log"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	off := int64(0)
	if fi.Size() > max {
		off = fi.Size() - max
	}
	b := make([]byte, fi.Size()-off)
	if _, err := f.ReadAt(b, off); err != nil {
		return "", err
	}
	s := string(b)
	if off > 0 {
		if i := strings.IndexByte(s, '\n'); i >= 0 && i < len(s)-1 {
			s = s[i+1:]
		}
		s = "…（前面省略）\n" + s
	}
	return s, nil
}
