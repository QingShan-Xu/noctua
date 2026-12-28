package sync

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/heartleo/zlib/core/model"
)

// Revision carries tombstones even for models without a DeletedAt field.
type Revision struct {
	model.SyncOp
	DeletedAt int64 `json:"deleted_at,omitempty"`
}

type entity struct{ kind, id string }

// Merger is an add-only set of immutable operations with an LWW view.
// The zero value is ready for use.
type Merger struct {
	mu       sync.RWMutex
	byID     map[string]Revision
	versions map[entity][]Revision
}

func compareOps(a, b model.SyncOp) int {
	return cmp.Or(cmp.Compare(a.HLCTS, b.HLCTS), cmp.Compare(a.OpID, b.OpID))
}

func revision(op model.SyncOp) (Revision, error) {
	ms, _, err := parseStamp(op.HLCTS)
	if err != nil {
		return Revision{}, err
	}
	if op.OpID == "" || op.EntityType == "" || op.EntityID == "" || (op.OpKind != model.SyncOpDelete && op.OpKind != model.SyncOpUpsert) {
		return Revision{}, errors.New("invalid sync operation")
	}
	var metadata struct {
		DeletedAt int64  `json:"deleted_at"`
		ID        string `json:"id"`
		BookID    string `json:"book_id"`
	}
	if op.PayloadJSON != "" || op.OpKind != model.SyncOpDelete {
		if !strings.HasPrefix(strings.TrimSpace(op.PayloadJSON), "{") || json.Unmarshal([]byte(op.PayloadJSON), &metadata) != nil {
			return Revision{}, errors.New("invalid entity payload")
		}
		if metadata.ID != "" && metadata.ID != op.EntityID || op.EntityType == "progress" && metadata.BookID != "" && metadata.BookID != op.EntityID {
			return Revision{}, errors.New("mismatched sync entity")
		}
	}
	if op.OpKind == model.SyncOpDelete && metadata.DeletedAt == 0 {
		metadata.DeletedAt = max(ms, 1)
	}
	// SyncedAt is a local delivery receipt, not part of the mutation identity.
	op.SyncedAt = 0
	return Revision{op, metadata.DeletedAt}, nil
}

// Merge validates the entire batch before publishing any changes. It returns
// newly seen operations in replay order, including losing concurrent edits.
func (m *Merger) Merge(ops []model.SyncOp) ([]model.SyncOp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID == nil {
		m.byID = make(map[string]Revision)
		m.versions = make(map[entity][]Revision)
	}
	pending := make(map[string]Revision)
	var fresh []model.SyncOp
	for _, op := range ops {
		r, err := revision(op)
		if err != nil {
			return nil, err
		}
		old, ok := m.byID[op.OpID]
		if !ok {
			old, ok = pending[op.OpID]
		}
		if ok {
			if old != r {
				return nil, errors.New("conflicting operation ID")
			}
			continue
		}
		pending[op.OpID] = r
		fresh = append(fresh, r.SyncOp)
	}
	slices.SortFunc(fresh, compareOps)
	for _, op := range fresh {
		r := pending[op.OpID]
		m.byID[op.OpID] = r
		k := entity{op.EntityType, op.EntityID}
		list := m.versions[k]
		i, _ := slices.BinarySearchFunc(list, op, func(a Revision, b model.SyncOp) int { return compareOps(a.SyncOp, b) })
		m.versions[k] = slices.Insert(list, i, r)
	}
	return fresh, nil
}

// Latest includes deleted records so stale offline edits cannot resurrect them.
func (m *Merger) Latest(kind, id string) (Revision, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	vs := m.versions[entity{kind, id}]
	if len(vs) == 0 {
		return Revision{}, false
	}
	return vs[len(vs)-1], true
}

// History returns prior revisions from newest to oldest for conflict review
// and progress rollback. Restore by issuing a new operation with a fresh HLC.
func (m *Merger) History(kind, id string) []Revision {
	m.mu.RLock()
	defer m.mu.RUnlock()
	vs := m.versions[entity{kind, id}]
	if len(vs) < 2 {
		return nil
	}
	out := slices.Clone(vs[:len(vs)-1])
	slices.Reverse(out)
	return out
}

// Snapshot retains every distinct revision, including progress history.
func (m *Merger) Snapshot() []model.SyncOp {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ops := make([]model.SyncOp, 0, len(m.byID))
	for _, r := range m.byID {
		ops = append(ops, r.SyncOp)
	}
	slices.SortFunc(ops, compareOps)
	return ops
}
