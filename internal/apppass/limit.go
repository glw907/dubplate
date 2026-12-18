package apppass

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// The sign-in limits: failed sign-ins per member and per client address
// over failureWindow. A limited sign-in is refused without its
// credential being checked. A bucket refills one token a window, so a
// member or address that spends its whole bucket stays refused until a
// window has passed since, rather than for the moment one token takes.
const (
	memberFailures  = 10
	addressFailures = 30
	failureWindow   = time.Minute
)

// maxAddressKeys bounds the per-address map. An entry is under a
// kilobyte, so a full map holds a few megabytes however many addresses
// a flood presents. The per-member map holds only members, so it needs
// no bound of its own.
const maxAddressKeys = 10_000

// Limits holds the sign-in limits of one server. It is safe for
// concurrent use.
type Limits struct {
	members   *failures
	addresses *failures
}

// NewLimits returns the sign-in limits, every bucket full.
func NewLimits() *Limits {
	return &Limits{
		members:   newFailures(memberFailures, 0),
		addresses: newFailures(addressFailures, maxAddressKeys),
	}
}

// failures maps a key to a token bucket of per tokens that one failed
// sign-in spends one of, refilling one a window.
type failures struct {
	every    rate.Limit
	burst    int
	capacity int // 0 is no bound

	mu    sync.Mutex
	byKey map[string]*rate.Limiter
}

func newFailures(per, capacity int) *failures {
	return &failures{
		every:    rate.Every(failureWindow),
		burst:    per,
		capacity: capacity,
		byKey:    make(map[string]*rate.Limiter),
	}
}

// A hold is a token a sign-in took from a bucket before its credential
// was checked. A failed sign-in keeps it; any other outcome returns it,
// so only failures count against the limit. Taking the token first
// keeps concurrent guesses within the limit, where reading the bucket
// and spending after the check would let every guess in flight through.
type hold struct {
	r *rate.Reservation
}

// release returns the token at now. The zero hold holds nothing.
func (h hold) release(now time.Time) {
	if h.r != nil {
		h.r.CancelAt(now)
	}
}

// take takes one token from key's bucket at now. It reports false, and
// holds nothing, when the bucket is empty. When the map is full and no
// bucket in it has refilled, the sign-in goes untracked, rather than
// reset a bucket a flood has spent.
func (f *failures) take(now time.Time, key string) (hold, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	lim, ok := f.byKey[key]
	if !ok {
		if f.capacity > 0 && len(f.byKey) >= f.capacity && !f.evictRefilled(now) {
			return hold{}, true
		}
		lim = rate.NewLimiter(f.every, f.burst)
		f.byKey[key] = lim
	}
	r := lim.ReserveN(now, 1)
	if r.DelayFrom(now) > 0 {
		r.CancelAt(now)
		return hold{}, false
	}
	return hold{r: r}, true
}

// evictRefilled deletes every bucket that has refilled, which a new
// bucket would equal, and reports whether it deleted one.
func (f *failures) evictRefilled(now time.Time) bool {
	evicted := false
	for key, lim := range f.byKey {
		if lim.TokensAt(now) >= float64(lim.Burst()) {
			delete(f.byKey, key)
			evicted = true
		}
	}
	return evicted
}

// unparsedAddress is the key every client address that does not parse
// shares, so malformed input cannot mint keys.
const unparsedAddress = "unparsed"

// addressKey is the key a client address is limited under: an IPv4
// address, unmapped when IPv6-wrapped, keys on itself, and an IPv6
// address on its /64, since one IPv6 host holds at least a /64 and
// would otherwise present 2^64 addresses.
func addressKey(address string) string {
	addr, err := netip.ParseAddr(address)
	if err != nil {
		return unparsedAddress
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	// Prefix fails only for a length outside 0 through 128.
	prefix, _ := addr.Prefix(64)
	return prefix.String()
}
