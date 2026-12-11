package musicbrainz

import (
	"context"
	"time"
)

// backgroundShare is how many foreground turns a background lookup
// yields to before it takes the next one, so steady intake leaves the
// background lane one turn in five (record 0067).
const backgroundShare = 4

// A backgroundTurn is one background attempt admitted to take the next
// turn. While the client holds one, no foreground caller takes a turn.
// spent is set, under the client's clock, once the attempt has taken
// its turn: a redirect's later hop then waits as a foreground request
// does. Turns are told apart by pointer, which the field also keeps
// sound, since pointers to distinct zero-size values may compare equal.
type backgroundTurn struct{ spent bool }

type backgroundKey struct{}

// withBackground marks ctx's requests as the background lane's.
func withBackground(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

func isBackground(ctx context.Context) bool {
	return ctx.Value(backgroundKey{}) != nil
}

type turnKey struct{}

// lane is the client's bookkeeping of the two lanes, held under the
// client's clock mutex.
type lane struct {
	// waiting counts the foreground callers in awaitTurn.
	waiting int
	// sinceBackground counts the foreground turns taken since the last
	// background one.
	sinceBackground int
	// queued counts the background lookups waiting to be admitted.
	queued int
	// admitted is the background attempt whose turn is next, or nil.
	admitted *backgroundTurn
}

// foregroundMayGo reports whether a foreground caller may take a due
// turn: not while a background attempt holds the next one, nor once a
// queued lookup has yielded its share.
func (l *lane) foregroundMayGo() bool {
	return l.admitted == nil && (l.queued == 0 || l.sinceBackground < backgroundShare)
}

// admitBackground waits until a background attempt may start its
// request, and returns the turn it then holds. It runs before the
// request is built, so its wait sits outside the client's timeout and
// is bounded only by ctx. An attempt goes ahead when no foreground
// caller waits, or when it has yielded backgroundShare foreground turns.
func (c *Client) admitBackground(ctx context.Context) (*backgroundTurn, error) {
	c.clock.Lock()
	c.lane.queued++
	c.clock.Unlock()
	for {
		c.clock.Lock()
		l := &c.lane
		if l.admitted == nil && (l.waiting == 0 || l.sinceBackground >= backgroundShare) {
			t := &backgroundTurn{}
			l.admitted = t
			l.queued--
			c.clock.Unlock()
			return t, nil
		}
		delay := c.untilNextTurn()
		c.clock.Unlock()
		if err := sleep(ctx, delay); err != nil {
			c.clock.Lock()
			c.lane.queued--
			c.clock.Unlock()
			return nil, err
		}
	}
}

// releaseTurn gives back t when its request never took it, as when the
// request failed before it was sent.
func (c *Client) releaseTurn(t *backgroundTurn) {
	if t == nil {
		return
	}
	c.clock.Lock()
	defer c.clock.Unlock()
	if c.lane.admitted == t {
		c.lane.admitted = nil
	}
}

// untilNextTurn is how long a caller that may not take a turn yet
// sleeps: until the pace's next turn is due, or one interval when it is
// due now, since the other lane takes that one. The caller holds clock.
func (c *Client) untilNextTurn() time.Duration {
	now := c.now()
	turn := c.pace.ReserveN(now, 1)
	delay := turn.DelayFrom(now)
	turn.CancelAt(now)
	if delay <= 0 {
		return c.interval
	}
	return delay
}
