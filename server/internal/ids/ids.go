// Package ids generates prefixed identifiers that sort lexicographically in
// creation order, so "id > x" doubles as "created after x".
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

var (
	mu     sync.Mutex
	lastMs int64
	seq    uint32
)

// New returns e.g. "m_019a5f3c2b1e0001a1b2c3d4".
func New(prefix string) string {
	mu.Lock()
	ms := time.Now().UnixMilli()
	if ms <= lastMs {
		ms = lastMs
		seq++
	} else {
		lastMs = ms
		seq = 0
	}
	s := seq
	mu.Unlock()
	var r [4]byte
	_, _ = rand.Read(r[:])
	return fmt.Sprintf("%s_%012x%04x%s", prefix, ms, s&0xffff, hex.EncodeToString(r[:]))
}

// Token returns a random 32-byte hex secret.
func Token() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
