// Package agent runs the per-agent lifecycle for Ice: every agent owns one
// persistent conversation forwarded to a local coding agent (Claude Code, Codex,
// or Pi) on the user's device, at most one turn runs per agent at a time, and
// workspace setups (git clone + init script) stream logs live to subscribers.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/device"
	"github.com/nightlume/icedot/server/internal/files"
	"github.com/nightlume/icedot/server/internal/secret"
	"github.com/nightlume/icedot/server/internal/store"
)

var (
	ErrBusy     = errors.New("agent is busy")
	ErrShutdown = errors.New("服务重启，这次回复被中断")
	ErrDraining = errors.New("服务正在重启，请稍后再发")
)

// Event is one SSE event of a turn or setup stream.
type Event struct {
	Name string
	Data any
}

type Options struct {
	Devices           *device.Hub
	DeviceTurnTimeout time.Duration // wall-clock limit of one turn; 0 = 1 hour
	SetupTimeout      time.Duration // wall-clock limit of one setup; 0 = 15 minutes
	Secret            *secret.Box
	// GitHubToken returns a decrypted GitHub access token for userID if connected.
	GitHubToken func(ctx context.Context, userID string) string
	// MCPServers resolves enabled remote MCP connector configs for a bot turn.
	MCPServers func(ctx context.Context, userID string, connectorIDs []string) []device.MCPServerConfig
	// OnBotEvent notifies real-time SSE listeners when a bot's busy/unread/setup state changes.
	OnBotEvent func(userID, botID, kind string)
}

type Runner struct {
	store *store.Store
	files *files.Service
	opts  Options
	log   *slog.Logger

	mu       sync.Mutex
	turns    map[string]*turn     // by bot id
	setups   map[string]*setupRun // by bot id
	wg       sync.WaitGroup
	draining bool
}

func NewRunner(st *store.Store, fs *files.Service, opts Options, log *slog.Logger) *Runner {
	if opts.DeviceTurnTimeout <= 0 {
		opts.DeviceTurnTimeout = time.Hour
	}
	if opts.SetupTimeout <= 0 {
		opts.SetupTimeout = 15 * time.Minute
	}
	if opts.Devices == nil {
		opts.Devices = device.NewHub()
	}
	return &Runner{
		store:  st,
		files:  fs,
		opts:   opts,
		log:    log,
		turns:  map[string]*turn{},
		setups: map[string]*setupRun{},
	}
}

func (r *Runner) Devices() *device.Hub { return r.opts.Devices }

// DecryptEnv opens an agent's AES-GCM encrypted env map, or returns nil if unset.
func (r *Runner) DecryptEnv(sealed []byte) (map[string]string, error) {
	if len(sealed) == 0 || r.opts.Secret == nil {
		return nil, nil
	}
	raw, err := r.opts.Secret.Open(sealed)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// EncryptEnv seals an agent's env map for storage.
func (r *Runner) EncryptEnv(m map[string]string) ([]byte, error) {
	if len(m) == 0 || r.opts.Secret == nil {
		return nil, nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return r.opts.Secret.Seal(raw), nil
}

// turn fans events out to any number of subscribers and keeps a replay log.
type turn struct {
	sessionID string
	cancel    context.CancelFunc // user pressed stop
	shutdown  context.CancelFunc // server is exiting
	mu        sync.Mutex
	events    []Event
	subs      map[chan Event]struct{}
	done      bool
	queue     []queued
	closed    bool
}

func (r *Runner) notifyBot(userID, botID, kind string) {
	if r.opts.OnBotEvent != nil {
		r.opts.OnBotEvent(userID, botID, kind)
	}
}

func (t *turn) emit(e Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.emitLocked(e)
}

func (t *turn) emitLocked(e Event) {
	t.events = append(t.events, e)
	for ch := range t.subs {
		select {
		case ch <- e:
		default:
			delete(t.subs, ch)
			close(ch)
		}
	}
}

func (t *turn) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.done = true
	for ch := range t.subs {
		close(ch)
	}
	t.subs = nil
}

func (t *turn) subscribe() (<-chan Event, func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	ch := make(chan Event, len(t.events)+1024)
	for _, e := range t.events {
		ch <- e
	}
	if t.done {
		close(ch)
		return ch, func() {}
	}
	t.subs[ch] = struct{}{}
	return ch, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if _, ok := t.subs[ch]; ok {
			delete(t.subs, ch)
			close(ch)
		}
	}
}

func (r *Runner) Busy(botID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.turns[botID]
	return ok
}

func (r *Runner) Attach(botID string) (events <-chan Event, unsub func(), ok bool) {
	r.mu.Lock()
	t := r.turns[botID]
	r.mu.Unlock()
	if t == nil {
		return nil, nil, false
	}
	ch, un := t.subscribe()
	return ch, un, true
}

func (r *Runner) Stop(botID string) {
	r.mu.Lock()
	t := r.turns[botID]
	r.mu.Unlock()
	if t != nil {
		t.cancel()
	}
}

func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) Shutdown(grace, timeout time.Duration) {
	r.mu.Lock()
	r.draining = true
	n := len(r.turns)
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	if n > 0 && grace > 0 {
		r.log.Info("waiting for running turns to finish", "turns", n, "grace", grace)
		select {
		case <-done:
			return
		case <-time.After(grace):
		}
	}
	r.mu.Lock()
	for _, t := range r.turns {
		t.shutdown()
	}
	r.mu.Unlock()
	select {
	case <-done:
	case <-time.After(timeout):
		r.log.Warn("turns still running at shutdown")
	}
}

// Send stores the user's message and starts a device turn in the background.
func (r *Runner) Send(ctx context.Context, userID string, bot *store.Bot, text string, attachmentIDs []string) (<-chan Event, func(), error) {
	return r.SendInSession(ctx, userID, bot, "", text, attachmentIDs)
}

// SendInSession stores the user's message in the given session (or the bot's active session if empty)
// and starts a device turn in the background.
func (r *Runner) SendInSession(ctx context.Context, userID string, bot *store.Bot, sessionID, text string, attachmentIDs []string) (<-chan Event, func(), error) {
	var atts []store.Attachment
	for _, id := range attachmentIDs {
		f, err := r.store.File(ctx, userID, id)
		if err != nil {
			return nil, nil, fmt.Errorf("attachment %s: %w", id, err)
		}
		atts = append(atts, f.Attachment())
	}

	// Resolve target session (always ensures default session & legacy migration).
	var sess *store.BotSession
	var err error
	if sessionID != "" {
		sess, err = r.store.BotSession(ctx, bot.ID, sessionID)
		if err != nil {
			return nil, nil, err
		}
		_, _ = r.store.UpdateBotSession(ctx, bot.ID, sess.ID, nil, true)
	} else {
		sess, err = r.store.EnsureDefaultSession(ctx, bot.ID)
		if err != nil {
			return nil, nil, err
		}
	}

	r.mu.Lock()
	if r.draining {
		r.mu.Unlock()
		return nil, nil, ErrDraining
	}
	if _, busy := r.turns[bot.ID]; busy {
		r.mu.Unlock()
		return nil, nil, ErrBusy
	}
	turnCtx, shutdownCancel := context.WithCancelCause(context.Background())
	turnCtx, timeoutCancel := context.WithTimeout(turnCtx, r.opts.DeviceTurnTimeout)
	turnCtx, userCancel := context.WithCancel(turnCtx)
	t := &turn{
		sessionID: sess.ID,
		cancel:    userCancel,
		shutdown:  func() { shutdownCancel(ErrShutdown) },
		subs:      map[chan Event]struct{}{},
	}
	r.turns[bot.ID] = t
	r.wg.Add(1)
	r.mu.Unlock()

	userMsg := &store.Message{
		BotID:       bot.ID,
		SessionID:   sess.ID,
		Role:        "user",
		Text:        text,
		Attachments: atts,
		Status:      store.StatusComplete,
	}
	if err := r.store.InsertMessage(context.WithoutCancel(ctx), userMsg); err != nil {
		r.mu.Lock()
		delete(r.turns, bot.ID)
		r.mu.Unlock()
		r.wg.Done()
		userCancel()
		timeoutCancel()
		shutdownCancel(nil)
		return nil, nil, err
	}
	_ = r.store.TouchBotSession(context.WithoutCancel(ctx), bot.ID, sess.ID, truncateRunes(strings.TrimSpace(text), 24))
	r.notifyBot(userID, bot.ID, "turn_start")
	t.emit(Event{"user_message", map[string]any{"message": snapshot(userMsg)}})
	events, unsub := t.subscribe()

	go func() {
		defer func() {
			userCancel()
			timeoutCancel()
			shutdownCancel(nil)
			t.finish()
			r.mu.Lock()
			delete(r.turns, bot.ID)
			r.mu.Unlock()
			r.notifyBot(userID, bot.ID, "turn_end")
			r.wg.Done()
		}()
		err := r.runDevice(turnCtx, t, userID, bot, userMsg)
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			var de deviceError
			if !errors.As(err, &de) {
				r.log.Error("turn failed", "bot", bot.ID, "err", err)
			}
			t.emit(Event{"error", map[string]string{"code": "device_error", "message": err.Error()}})
		}
		t.emit(Event{"done", map[string]any{}})
	}()
	return events, unsub, nil
}

// wake starts a background turn triggered by a scheduled task.
func (r *Runner) wake(ctx context.Context, userID, botID, prompt string) error {
	bot, err := r.store.Bot(ctx, userID, botID)
	if err != nil {
		return err
	}
	_, unsub, err := r.Send(ctx, userID, bot, prompt, nil)
	if err != nil {
		return err
	}
	unsub()
	return nil
}

func snapshot(m *store.Message) store.Message {
	cp := *m
	cp.Attachments = append([]store.Attachment{}, m.Attachments...)
	cp.ToolCalls = append([]store.ToolCall{}, m.ToolCalls...)
	return cp
}

func interruptedStatus(ctx context.Context, fallback string) string {
	switch {
	case errors.Is(context.Cause(ctx), ErrShutdown):
		return store.StatusError
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return store.StatusTimeout
	default:
		return fallback
	}
}

func mergeDeliverables(dst, add []store.Attachment) []store.Attachment {
	for _, a := range add {
		replaced := false
		for i, existing := range dst {
			if existing.Name != "" && existing.Name == a.Name {
				dst[i] = a
				replaced = true
				break
			}
		}
		if !replaced {
			dst = append(dst, a)
		}
	}
	return dst
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	var out []rune
	for _, r := range s {
		if len(out) >= max {
			break
		}
		out = append(out, r)
	}
	return string(out) + "…"
}
