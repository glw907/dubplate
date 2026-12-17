package musicbrainz

import (
	"context"
)

// backgroundShare is how many foreground turns a background lookup
// yields to before it takes the next one, so steady intake leaves the
// background lane one turn in five (record 0079).
const backgroundShare = 4

// A backgroundTurn is the pace turn one background attempt took when it
// was admitted. Its request's first awaitTurn spends it and waits no
// more; a redirect's later hop finds it spent and waits as a foreground
// request does. spent is read and set under the client's clock.
type backgroundTurn struct{ spent bool }

type backgroundKey struct{}

// WithBackground marks ctx's requests as the background lane's: each
// waits for its turn while a foreground caller waits and fewer than four
// foreground turns have passed since the last background one, bounded
// only by ctx and outside the client's timeout (record 0079). Bulk work,
// such as a folder-admit run's probe, takes it so that a member's
// request never waits behind it.
func WithBackground(ctx context.Context) context.Context {
	return withBackground(ctx)
}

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
}

// foregroundMayGo reports whether a foreground caller may take a due
// turn: not once a queued lookup has yielded its share.
func (l *lane) foregroundMayGo() bool {
	return l.queued == 0 || l.sinceBackground < backgroundShare
}

// admitBackground waits until a background attempt may take a turn,
// and takes it. It runs before the request is built, so its wait sits
// outside the client's timeout and is bounded only by ctx. An attempt
// goes ahead only at an instant the pace has a turn due, and then only
// when no foreground caller waits for it, or when it has yielded
// backgroundShare foreground turns. A foreground caller between two
// requests holds no turn, and the attempt takes none it will come for:
// one due at once, while it prepares its next request, it is not.
func (c *Client) admitBackground(ctx context.Context) (*backgroundTurn, error) {
	c.clock.Lock()
	c.lane.queued++
	c.clock.Unlock()
	for {
		c.clock.Lock()
		now := c.now()
		turn := c.pace.ReserveN(now, 1)
		delay := turn.DelayFrom(now)
		l := &c.lane
		if delay <= 0 && (l.waiting == 0 || l.sinceBackground >= backgroundShare) {
			l.queued--
			l.sinceBackground = 0
			c.clock.Unlock()
			return &backgroundTurn{}, nil
		}
		turn.CancelAt(now)
		if delay <= 0 {
			delay = c.interval
		}
		c.clock.Unlock()
		if err := sleep(ctx, delay); err != nil {
			c.clock.Lock()
			c.lane.queued--
			c.clock.Unlock()
			return nil, err
		}
	}
}
