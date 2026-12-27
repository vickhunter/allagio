package handlers

import (
	"hash/maphash"
	"sync"
)

const maxVisitors = 1 << 20

// visitorSet tells visitors of a tracked link apart. It keeps keyed hashes in
// memory only, because the protocol stores no address of a visitor (T5).
type visitorSet struct {
	mu   sync.Mutex
	seed maphash.Seed
	seen map[uint64]struct{}
}

func (v *visitorSet) first(token, address string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.seen == nil || len(v.seen) >= maxVisitors {
		v.seed, v.seen = maphash.MakeSeed(), map[uint64]struct{}{}
	}
	key := maphash.String(v.seed, token+" "+TruncateReaderIP(address))
	_, known := v.seen[key]
	v.seen[key] = struct{}{}
	return !known
}
