package pictures

import (
	"crypto/sha256"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// bulky is a normalized picture of n bytes whose hash is seed's, so a
// test sizes the cache with no decode.
func bulky(seed string, n int) normalized {
	return normalized{jpeg: make([]byte, n), hash: sha256.Sum256([]byte(seed)), width: 1000, height: 1000}
}

// TestCandidateCacheEvicts proves the cache holds at most 64 MB, putting
// out the oldest first, and holds each candidate 15 minutes, on a fake
// Now. Fixture: an empty cache and four 20 MB candidates of one member.
func TestCandidateCacheEvicts(t *testing.T) {
	now := testNow
	c := newCandidateCache(func() time.Time { return now })
	owner, other := identity.UserID(id.New()), identity.UserID(id.New())
	row := rowKey{cover: true, row: id.New()}
	var ids []string
	for i, seed := range []string{"one", "two", "three", "four"} {
		now = testNow.Add(time.Duration(i) * time.Minute)
		ids = append(ids, c.put(cached{owner: owner, target: row, pic: bulky(seed, 20<<20), source: "files"}))
	}
	if _, ok := c.get(ids[0], owner); ok {
		t.Error("the oldest candidate is held past 64 MB, want it put out")
	}
	for _, cid := range ids[1:] {
		if _, ok := c.get(cid, owner); !ok {
			t.Errorf("candidate %s is gone with 60 MB held, want it kept", cid)
		}
		if _, ok := c.get(cid, other); ok {
			t.Errorf("candidate %s answers another member", cid)
		}
	}

	// ids[3] was put at 3 minutes, so it lives until 18.
	now = testNow.Add(18*time.Minute - time.Second)
	if _, ok := c.get(ids[3], owner); !ok {
		t.Error("the newest candidate is gone a second before 15 minutes, want it kept")
	}
	now = testNow.Add(18 * time.Minute)
	if _, ok := c.get(ids[3], owner); ok {
		t.Error("the newest candidate is held at 15 minutes, want it gone")
	}

	// A put of the same picture for the same member and row answers the
	// id it already holds, and starts its 15 minutes again.
	now = testNow.Add(20 * time.Minute)
	first := c.put(cached{owner: owner, target: row, pic: bulky("five", 1), source: "files"})
	now = testNow.Add(30 * time.Minute)
	if again := c.put(cached{owner: owner, target: row, pic: bulky("five", 1), source: "files"}); again != first {
		t.Errorf("a second put = %s, want the held id %s", again, first)
	}
	now = testNow.Add(40 * time.Minute)
	if _, ok := c.get(first, owner); !ok {
		t.Error("a candidate put again at 30 minutes is gone at 40")
	}
	if c.size != 1 {
		t.Errorf("size = %d with one 1-byte candidate held, want 1", c.size)
	}
}
