// Package sync replicates Noctua state and content-addressed book assets.
package sync

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/heartleo/zlib/core/model"
)

// HLC orders local mutations even if the wall clock moves backwards.
// Use a unique, stable node name. Observe the last persisted timestamp on restart.
type HLC struct {
	mu      sync.Mutex
	node    string
	now     func() time.Time
	ms      int64
	counter uint32
}

func NewHLC(node string) *HLC {
	if node == "" {
		node = model.NewID()
	}
	return &HLC{node: node, now: time.Now}
}

func parseStamp(s string) (int64, uint32, error) {
	fields := strings.SplitN(s, "-", 3)
	if len(fields) == 3 && len(fields[0]) == 16 && len(fields[1]) == 8 && fields[2] != "" {
		ms, e1 := strconv.ParseUint(fields[0], 16, 63)
		n, e2 := strconv.ParseUint(fields[1], 16, 32)
		if e1 == nil && e2 == nil && ms < math.MaxInt64 && s[:25] == strings.ToLower(s[:25]) {
			return int64(ms), uint32(n), nil
		}
	}
	return 0, 0, errors.New("invalid hybrid timestamp")
}

func (h *HLC) Tick() string { return h.advance(0, 0) }

// Observe advances past both the received event and the last local event.
func (h *HLC) Observe(remote string) (string, error) {
	ms, n, err := parseStamp(remote)
	if err != nil {
		return "", err
	}
	return h.advance(ms, n), nil
}

func (h *HLC) advance(ms int64, n uint32) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ms > h.ms || ms == h.ms && n > h.counter {
		h.ms, h.counter = ms, n
	}
	if now := h.now().UnixMilli(); now > h.ms {
		h.ms, h.counter = now, 0
	} else if h.counter == math.MaxUint32 {
		h.ms++
		h.counter = 0
	} else {
		h.counter++
	}
	return fmt.Sprintf("%016x-%08x-%s", h.ms, h.counter, h.node)
}
