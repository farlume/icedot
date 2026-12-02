package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/nightlume/icedot/server/internal/store"
)

// Interjections: the user sends another message while the agent is still
// working on the last one. The message is held by the turn and delivered to
// the device as soon as the current provider turn completes.

// ErrNotRunning means there is no turn that can take the message any more;
// send it as a new turn.
var ErrNotRunning = errors.New("no running turn")

type queued struct {
	id  string
	msg *store.Message
}

// Interject queues a message for the agent's running turn and returns its
// queue id; the turn emits user_message with that queue_id once the message
// is stored.
func (r *Runner) Interject(ctx context.Context, userID string, bot *store.Bot, text string, attachmentIDs []string, clientID string) (string, error) {
	r.mu.Lock()
	t := r.turns[bot.ID]
	r.mu.Unlock()
	if t == nil {
		return "", ErrNotRunning
	}
	var atts []store.Attachment
	for _, id := range attachmentIDs {
		f, err := r.store.File(ctx, userID, id)
		if err != nil {
			return "", fmt.Errorf("attachment %s: %w", id, err)
		}
		atts = append(atts, f.Attachment())
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	q := queued{
		id: hex.EncodeToString(b),
		msg: &store.Message{
			BotID:       bot.ID,
			SessionID:   t.sessionID,
			Role:        "user",
			Text:        text,
			Attachments: atts,
			Status:      store.StatusComplete,
		},
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return "", ErrNotRunning
	}
	t.queue = append(t.queue, q)
	t.emitLocked(Event{"message_queued", map[string]any{"queue_id": q.id, "client_id": clientID, "message": snapshot(q.msg)}})
	return q.id, nil
}

// flushQueue writes the queued messages to the history and announces them.
func (r *Runner) flushQueue(ctx context.Context, t *turn) (int, error) {
	msgs, err := r.flushQueueMsgs(ctx, t)
	return len(msgs), err
}

// flushQueueMsgs is flushQueue returning the messages themselves.
func (r *Runner) flushQueueMsgs(ctx context.Context, t *turn) ([]*store.Message, error) {
	t.mu.Lock()
	qs := t.queue
	t.queue = nil
	t.mu.Unlock()
	var msgs []*store.Message
	for _, q := range qs {
		if err := r.store.InsertMessage(context.WithoutCancel(ctx), q.msg); err != nil {
			return nil, err
		}
		t.emit(Event{"user_message", map[string]any{"message": snapshot(q.msg), "queue_id": q.id}})
		msgs = append(msgs, q.msg)
	}
	return msgs, nil
}

// closeQueue stops the turn from taking messages, unless some are waiting:
// then it reports false and the turn has to go on and answer them.
func (t *turn) closeQueue() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.queue) > 0 {
		return false
	}
	t.closed = true
	return true
}

// closeQueueNow stops taking messages whatever is waiting (the turn failed
// or was stopped); the caller flushes what is left so nothing is lost.
func (t *turn) closeQueueNow() {
	t.mu.Lock()
	t.closed = true
	t.mu.Unlock()
}
