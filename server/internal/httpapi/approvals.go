package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
	"github.com/nightlume/icedot/server/internal/store"
)

// approvalHub coordinates in-flight Human-in-the-Loop approval requests
// so a tool or CLI call can pause until the user taps Approve/Deny on mobile or web.
type approvalHub struct {
	mu      sync.Mutex
	waiters map[string]chan string
}

func newApprovalHub() *approvalHub {
	return &approvalHub{waiters: make(map[string]chan string)}
}

func (h *approvalHub) register(id string) chan string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan string, 1)
	h.waiters[id] = ch
	return ch
}

func (h *approvalHub) resolve(id, status string) {
	h.mu.Lock()
	ch, ok := h.waiters[id]
	delete(h.waiters, id)
	h.mu.Unlock()
	if ok {
		select {
		case ch <- status:
		default:
		}
	}
}

func (h *approvalHub) cancel(id string) {
	h.mu.Lock()
	delete(h.waiters, id)
	h.mu.Unlock()
}

// requestApproval creates a pending interactive approval card in the assistant's chat.
// When wait=true, it blocks (up to timeout_seconds, max 120s) until the user decides.
func (s *Server) requestApproval(w http.ResponseWriter, r *http.Request) {
	b := s.loadBot(w, r)
	if b == nil {
		return
	}
	var req struct {
		Kind           string `json:"kind"`
		Summary        string `json:"summary"`
		Wait           bool   `json:"wait"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	if !decode(w, r, &req) {
		return
	}
	req.Kind = strings.TrimSpace(req.Kind)
	if req.Kind == "" {
		req.Kind = "action"
	}
	req.Summary = strings.TrimSpace(req.Summary)
	if req.Summary == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "请提供需要审批的操作说明")
		return
	}

	aid := ids.New("apr")
	msg := &store.Message{
		ID:        ids.New("msg"),
		BotID:     b.ID,
		SessionID: b.ActiveSessionID,
		Role:      "assistant",
		Text:      req.Summary,
		Status:    "complete",
		CreatedAt: time.Now().UTC(),
		Approval: &store.Approval{
			ID:     aid,
			Kind:   req.Kind,
			Status: "pending",
		},
	}
	if err := s.store.InsertMessage(r.Context(), msg); err != nil {
		s.internal(w, r, err)
		return
	}

	if !req.Wait {
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":         aid,
			"message_id": msg.ID,
			"status":     "pending",
		})
		return
	}

	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 || timeout > 120*time.Second {
		timeout = 90 * time.Second
	}
	ch := s.approvals.register(aid)
	defer s.approvals.cancel(aid)

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	select {
	case status := <-ch:
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         aid,
			"message_id": msg.ID,
			"status":     status,
		})
	case <-ctx.Done():
		// Mark expired so the card doesn't stay stuck pending forever.
		msg.Approval.Status = "expired"
		_ = s.store.UpdateMessage(context.Background(), msg)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         aid,
			"message_id": msg.ID,
			"status":     "expired",
		})
	}
}

func (s *Server) listPendingApprovals(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	items, err := s.store.PendingApprovals(r.Context(), u.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": items})
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	aid := r.PathValue("aid")
	var req struct {
		Decision string `json:"decision"` // "approved" | "denied"
		Approve  *bool  `json:"approve"`
	}
	if !decode(w, r, &req) {
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Decision))
	if status == "" && req.Approve != nil {
		if *req.Approve {
			status = "approved"
		} else {
			status = "denied"
		}
	}
	if status == "approve" {
		status = "approved"
	} else if status == "deny" || status == "reject" || status == "rejected" {
		status = "denied"
	}
	if status != "approved" && status != "denied" {
		writeError(w, http.StatusBadRequest, "invalid_request", "decision 必须是 approved 或 denied")
		return
	}

	msg, err := s.store.MessageByApproval(r.Context(), u.ID, aid)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "审批请求不存在")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if msg.Approval == nil || msg.Approval.Status != "pending" {
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     aid,
			"status": msg.Approval.Status,
		})
		return
	}
	msg.Approval.Status = status
	if err := s.store.UpdateMessage(r.Context(), msg); err != nil {
		s.internal(w, r, err)
		return
	}
	s.approvals.resolve(aid, status)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         aid,
		"message_id": msg.ID,
		"status":     status,
	})
}
