package subsonic

import (
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// The limit on each member's stream and download requests together: a
// bucket of mediaBurst that refills mediaRate a second. An app that
// plays, seeks, and fetches ahead stays inside it, and one that asks in
// a loop is held to the refill.
const (
	mediaBurst = 60
	mediaRate  = 1
)

// mediaLimits holds each member's bucket of media requests. It keys on
// the member, so more app passwords buy no more requests, and it holds
// only members, so it needs no bound of its own. It is safe for
// concurrent use.
type mediaLimits struct {
	mu       sync.Mutex
	byMember map[identity.UserID]*rate.Limiter
}

func newMediaLimits() *mediaLimits {
	return &mediaLimits{byMember: make(map[identity.UserID]*rate.Limiter)}
}

// allow spends one of member's tokens at now and reports whether one was
// left.
func (l *mediaLimits) allow(now time.Time, member identity.UserID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lim, ok := l.byMember[member]
	if !ok {
		lim = rate.NewLimiter(mediaRate, mediaBurst)
		l.byMember[member] = lim
	}
	return lim.AllowN(now, 1)
}

// rateBound returns h answering only while the member's bucket holds a
// token. It refuses before h reads the request's id, so a refusal says
// nothing about whether the id names a row.
func rateBound(h handler) handler {
	return func(c *call) {
		if !c.s.media.allow(c.s.cfg.Now(), c.member.User) {
			c.s.cfg.Logger.Info("subsonic: media request refused over the member's limit", "method", c.method, "user_id", c.member.User)
			c.fail(opensubsonic.CodeGeneric, unreadableFile)
			return
		}
		h(c)
	}
}
