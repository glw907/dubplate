package pictures

import (
	"crypto/rand"
	"slices"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The candidate cache's bound: the bytes it holds in all, and how long
// it holds each candidate after its last search.
const (
	candidateBytes = 64 << 20
	candidateLife  = 15 * time.Minute
)

// A rowKey names the cover or artist photo row a candidate may become.
type rowKey struct {
	cover bool
	row   id.ID
}

// A cached candidate is a picture a member's search found, normalized,
// with the source that answered it and that source's cleaned credit,
// license, and page. fallback marks the cover of the album that first
// carried an artist, offered as the artist's photo.
type cached struct {
	id     string
	owner  identity.UserID
	target rowKey
	pic    normalized
	source string
	cleaned
	fallback bool
	at       time.Time
}

// A candidateCache holds the candidates members' searches found, so a
// member's pick needs no second fetch, and so search stores nothing. It
// holds at most candidateBytes, putting out the oldest first, and each
// candidate for candidateLife. A candidate answers only the member whose
// search found it.
type candidateCache struct {
	now func() time.Time

	mu   sync.Mutex
	held []*cached // oldest first
	size int64
}

func newCandidateCache(now func() time.Time) *candidateCache {
	return &candidateCache{now: now}
}

// processCandidates is the process's one cache, which the operations
// and the candidates route share, so its bound is the process's. It is
// made on first use, on the clock of the Store that first asks.
var (
	processCandidatesMu sync.Mutex
	processCandidates   *candidateCache
)

// candidatesOf returns the cache s's operations and route use. A test
// replaces it to hold a cache of its own.
var candidatesOf = func(s *Store) *candidateCache {
	processCandidatesMu.Lock()
	defer processCandidatesMu.Unlock()
	if processCandidates == nil {
		processCandidates = newCandidateCache(s.now)
	}
	return processCandidates
}

// put holds c and returns its id. The same candidate held already, the
// same picture from the same source with the same credit for c's owner
// and row, answers the id it has, so a candidate offered again, as the
// fallback is in every photo search, keeps one id; it starts its life
// again either way. One picture from two sources is two candidates, so
// each pick stores the credit its own source gave.
func (cc *candidateCache) put(c cached) string {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	now := cc.now()
	cc.expire(now)
	if i := slices.IndexFunc(cc.held, func(h *cached) bool {
		return h.owner == c.owner && h.target == c.target && h.pic.hash == c.pic.hash &&
			h.source == c.source && h.cleaned == c.cleaned && h.fallback == c.fallback
	}); i >= 0 {
		h := cc.held[i]
		h.at = now
		cc.held = append(slices.Delete(cc.held, i, i+1), h)
		return h.id
	}
	c.id, c.at = rand.Text(), now
	cc.held = append(cc.held, &c)
	cc.size += int64(len(c.pic.jpeg))
	for cc.size > candidateBytes && len(cc.held) > 1 {
		cc.size -= int64(len(cc.held[0].pic.jpeg))
		cc.held = slices.Delete(cc.held, 0, 1)
	}
	return c.id
}

// get returns the candidate named cid when owner's search found it and
// it has not expired.
func (cc *candidateCache) get(cid string, owner identity.UserID) (cached, bool) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	cc.expire(cc.now())
	for _, h := range cc.held {
		if h.id == cid && h.owner == owner {
			return *h, true
		}
	}
	return cached{}, false
}

// expire puts out each candidate held candidateLife or longer. The
// slice is in the order each was last put, so the expired ones lead it.
func (cc *candidateCache) expire(now time.Time) {
	n := 0
	for n < len(cc.held) && !now.Before(cc.held[n].at.Add(candidateLife)) {
		cc.size -= int64(len(cc.held[n].pic.jpeg))
		n++
	}
	// slices.Delete clears the vacated tail, so a put-out picture's
	// bytes are not kept reachable from the backing array.
	cc.held = slices.Delete(cc.held, 0, n)
}
