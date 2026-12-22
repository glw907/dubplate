package apppass

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/glw907/dubplate/internal/identity"
)

// The sign-in limits: failed sign-ins per member at one client address
// and per client address over failureWindow. A limited sign-in is refused
// without its credential being checked. A bucket refills one token a
// window, so a key that spends its whole bucket stays refused until a
// window has passed since, rather than for the moment one token takes.
const (
	memberFailures  = 10
	addressFailures = 30
	failureWindow   = time.Minute
)

// maxKeys bounds each map. Both keys carry the client address, and an
// entry is under a kilobyte, so a full map holds a few megabytes however
// many addresses a flood presents.
const maxKeys = 10_000

// Limits holds the sign-in limits of one server. It is safe for
// concurrent use.
type Limits struct {
	members   *failures
	addresses *failures
}

// NewLimits returns the sign-in limits, every bucket full.
func NewLimits() *Limits {
	return &Limits{
		members:   newFailures(memberFailures, maxKeys),
		addresses: newFailures(addressFailures, maxKeys),
	}
}

// failures maps a key to a token bucket of per tokens that one failed
// sign-in spends one of, refilling one a window.
type failures struct {
	every    rate.Limit
	burst    int
	capacity int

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

// spent reports whether key's bucket at now has no token left, so a
// sign-in under it is refused unchecked. A key with no bucket has spent
// nothing. Only a checked refusal spends a token (see fail): a sign-in
// in flight holds none, so a burst of right passwords, as a grid of
// covers sends, never refuses itself. Concurrent wrong guesses may
// overshoot the limit by as many as are in flight at once, which a
// 120-bit password leaves without use.
func (f *failures) spent(now time.Time, key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	lim, ok := f.byKey[key]
	return ok && lim.TokensAt(now) < 1
}

// fail spends one of key's tokens at now for a refused sign-in. When
// the map is full and no bucket in it has refilled, the failure goes
// untracked, rather than reset a bucket a flood has spent.
func (f *failures) fail(now time.Time, key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	lim, ok := f.byKey[key]
	if !ok {
		if len(f.byKey) >= f.capacity && !f.evictRefilled(now) {
			return
		}
		lim = rate.NewLimiter(f.every, f.burst)
		f.byKey[key] = lim
	}
	lim.AllowN(now, 1)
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

// memberKey is the key a member's token sign-ins are limited under at
// address, an [addressKey]. It carries the address so that a stale app
// locks its member out only where it runs, and the user id rather than
// the username sent, so that no spelling of the name mints a key.
func memberKey(user identity.UserID, address string) string {
	return string(user[:]) + "\n" + address
}
