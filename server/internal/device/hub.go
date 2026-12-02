package device

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

var (
	// ErrOffline means the device has no stream open to this server.
	ErrOffline = errors.New("device offline")
	// ErrNoTurn means the turn or setup is unknown or already over.
	ErrNoTurn = errors.New("no such turn")
)

// Outbound is one SSE event for a device.
type Outbound struct {
	Name string
	Data any
}

type rpcWaiter struct {
	deviceID string
	ch       chan json.RawMessage
}

// Hub tracks which devices are connected and routes turns, setups, and RPCs to them.
type Hub struct {
	mu     sync.Mutex
	conns  map[string]*conn
	turns  map[string]*Turn
	setups map[string]*Setup
	rpcs   map[string]rpcWaiter
}

type conn struct {
	out chan Outbound
}

func NewHub() *Hub {
	return &Hub{
		conns:  map[string]*conn{},
		turns:  map[string]*Turn{},
		setups: map[string]*Setup{},
		rpcs:   map[string]rpcWaiter{},
	}
}

// Connect registers the device's stream. A newer stream of the same device
// replaces the old one, whose channel is then closed.
func (h *Hub) Connect(deviceID string) (<-chan Outbound, func()) {
	c := &conn{out: make(chan Outbound, 64)}
	h.mu.Lock()
	if old := h.conns[deviceID]; old != nil {
		close(old.out)
	}
	h.conns[deviceID] = c
	h.mu.Unlock()
	return c.out, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.conns[deviceID] == c {
			delete(h.conns, deviceID)
			close(c.out)
		}
	}
}

// Disconnect drops the device's stream, if any (the device was removed).
func (h *Hub) Disconnect(deviceID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.conns[deviceID]; c != nil {
		delete(h.conns, deviceID)
		close(c.out)
	}
}

func (h *Hub) Online(deviceID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[deviceID] != nil
}

// OnlineCount returns the number of currently connected devices.
func (h *Hub) OnlineCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// send queues an event for the device; false when offline or full. Callers hold h.mu.
func (h *Hub) send(deviceID string, o Outbound) bool {
	c := h.conns[deviceID]
	if c == nil {
		return false
	}
	select {
	case c.out <- o:
		return true
	default:
		return false
	}
}

// Probe asks an online device to re-detect installed providers & models.
func (h *Hub) Probe(deviceID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.send(deviceID, Outbound{OutProbe, map[string]any{}}) {
		return ErrOffline
	}
	return nil
}

// Turn is a running turn on a device, seen from the server.
type Turn struct {
	ID       string
	DeviceID string
	Events   chan Event

	hub      *Hub
	done     chan struct{}
	once     sync.Once
	finished bool
}

// Start hands a turn to the device. The caller reads Events and must Close it.
func (h *Hub) Start(deviceID string, req TurnRequest) (*Turn, error) {
	t := &Turn{ID: req.TurnID, DeviceID: deviceID, Events: make(chan Event, 256), hub: h, done: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.send(deviceID, Outbound{OutTurn, req}) {
		return nil, ErrOffline
	}
	h.turns[t.ID] = t
	return t, nil
}

func (t *Turn) Finished() { t.finished = true }

func (t *Turn) Close() {
	t.once.Do(func() {
		close(t.done)
		t.hub.mu.Lock()
		delete(t.hub.turns, t.ID)
		if !t.finished {
			t.hub.send(t.DeviceID, Outbound{OutStop, map[string]string{"turn_id": t.ID}})
		}
		t.hub.mu.Unlock()
	})
}

// Deliver passes turn events reported by the device to the turn's reader.
func (h *Hub) Deliver(deviceID, turnID string, evs []Event) error {
	h.mu.Lock()
	t := h.turns[turnID]
	h.mu.Unlock()
	if t == nil || t.DeviceID != deviceID {
		return ErrNoTurn
	}
	for _, e := range evs {
		select {
		case t.Events <- e:
		case <-t.done:
			return ErrNoTurn
		}
	}
	return nil
}

// Setup is a running workspace provisioning task on a device.
type Setup struct {
	ID       string
	DeviceID string
	Events   chan SetupEvent

	hub  *Hub
	done chan struct{}
	once sync.Once
}

func (h *Hub) StartSetup(deviceID string, req SetupRequest) (*Setup, error) {
	st := &Setup{ID: req.SetupID, DeviceID: deviceID, Events: make(chan SetupEvent, 256), hub: h, done: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.send(deviceID, Outbound{OutSetup, req}) {
		return nil, ErrOffline
	}
	h.setups[st.ID] = st
	return st, nil
}

func (s *Setup) Close() {
	s.once.Do(func() {
		close(s.done)
		s.hub.mu.Lock()
		delete(s.hub.setups, s.ID)
		s.hub.mu.Unlock()
	})
}

func (h *Hub) DeliverSetup(deviceID, setupID string, evs []SetupEvent) error {
	h.mu.Lock()
	st := h.setups[setupID]
	h.mu.Unlock()
	if st == nil || st.DeviceID != deviceID {
		return ErrNoTurn
	}
	for _, e := range evs {
		select {
		case st.Events <- e:
		case <-st.done:
			return ErrNoTurn
		}
	}
	return nil
}

// callRPC sends a synchronous RPC request over the device SSE stream and awaits its reply.
func (h *Hub) callRPC(ctx context.Context, deviceID, reqID, eventName string, payload any, out any) error {
	ch := make(chan json.RawMessage, 1)
	h.mu.Lock()
	if !h.send(deviceID, Outbound{eventName, payload}) {
		h.mu.Unlock()
		return ErrOffline
	}
	h.rpcs[reqID] = rpcWaiter{deviceID: deviceID, ch: ch}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.rpcs, reqID)
		h.mu.Unlock()
	}()
	select {
	case raw := <-ch:
		return json.Unmarshal(raw, out)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ListDirs sends a synchronous RPC to list directories on an online device.
func (h *Hub) ListDirs(ctx context.Context, deviceID, reqID, path string) (*ListDirsResponse, error) {
	var resp ListDirsResponse
	if err := h.callRPC(ctx, deviceID, reqID, OutListDirs, ListDirsRequest{RequestID: reqID, Path: path}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetLogs fetches recent daemon log lines from an online device.
func (h *Hub) GetLogs(ctx context.Context, deviceID, reqID string, lines int) (*GetLogsResponse, error) {
	var resp GetLogsResponse
	if err := h.callRPC(ctx, deviceID, reqID, OutGetLogs, GetLogsRequest{RequestID: reqID, Lines: lines}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GitStatus inspects git status of a workspace directory on an online device.
func (h *Hub) GitStatus(ctx context.Context, deviceID, reqID, dir string) (*GitStatusResponse, error) {
	var resp GitStatusResponse
	if err := h.callRPC(ctx, deviceID, reqID, OutGitStatus, GitStatusRequest{RequestID: reqID, Dir: dir}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ResolveRPC delivers a response payload for a pending synchronous device RPC,
// verifying the replying device owns the request.
func (h *Hub) ResolveRPC(deviceID, reqID string, payload json.RawMessage) bool {
	h.mu.Lock()
	w, ok := h.rpcs[reqID]
	if ok && w.deviceID == deviceID {
		delete(h.rpcs, reqID)
	} else {
		ok = false
	}
	h.mu.Unlock()
	if !ok {
		return false
	}
	w.ch <- payload
	return true
}
