package share

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// The share route's limit on each client address: a bucket of
// addressBurst requests that refills addressRate a second. An album
// page's metadata, cover, and a track's opening and seeks spend a few
// dozen, so a household behind one address plays freely, and a client
// that pulls the route in a loop is held to the refill.
const (
	addressBurst = 300
	addressRate  = 5
)

// maxLimitedAddresses bounds the per-address map. An entry is under a
// kilobyte, so a full map holds a few megabytes however many addresses
// a flood presents.
const maxLimitedAddresses = 10_000

// addressLimits holds a token bucket for each client address the route
// has answered. It is safe for concurrent use.
type addressLimits struct {
	mu    sync.Mutex
	byKey map[string]*rate.Limiter
}

func newAddressLimits() *addressLimits {
	return &addressLimits{byKey: make(map[string]*rate.Limiter)}
}

// allow spends one of address's tokens at now and reports whether one
// was left. When the map is full and no bucket in it has refilled, the
// request goes untracked and is allowed, rather than reset a bucket a
// flood has spent.
func (l *addressLimits) allow(now time.Time, address string) bool {
	key := addressKey(address)
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.byKey[key]
	if !ok {
		if len(l.byKey) >= maxLimitedAddresses && !l.evictRefilled(now) {
			return true
		}
		lim = rate.NewLimiter(addressRate, addressBurst)
		l.byKey[key] = lim
	}
	return lim.AllowN(now, 1)
}

// evictRefilled deletes every bucket that has refilled, which a new
// bucket would equal, and reports whether it deleted one.
func (l *addressLimits) evictRefilled(now time.Time) bool {
	evicted := false
	for key, lim := range l.byKey {
		if lim.TokensAt(now) >= float64(lim.Burst()) {
			delete(l.byKey, key)
			evicted = true
		}
	}
	return evicted
}

// addressKey is the key a client address is limited under: an IPv4
// address, unmapped when IPv6-wrapped, keys on itself, and an IPv6
// address on its /64, since one IPv6 host holds at least a /64. Every
// address that does not parse shares one key, so malformed input cannot
// mint keys.
func addressKey(address string) string {
	addr, err := netip.ParseAddr(address)
	if err != nil {
		return "unparsed"
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, _ := addr.Prefix(64) // a /64 is valid for every IPv6 address
	return prefix.String()
}
