package volume

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// errUnknownShare is an answer counted against a share the store does
// not hold.
var errUnknownShare = errors.New("no such share")

// CountShare returns w counting the body bytes written through it, for
// the answer to r that sends track through the share whose id is share.
// The bytes count against the member who made the share, under the
// share's id where an app password's would sit. The caller uses it as it
// uses the writer [Meter.Count] returns.
func (m *Meter) CountShare(w http.ResponseWriter, r *http.Request, share, track id.ID) *SharedCounted {
	return &SharedCounted{Counted: m.Count(w, r, Source{Track: track}), share: share}
}

// SharedCounted is a [Counted] whose answer went through a share.
type SharedCounted struct {
	*Counted
	share id.ID
}

// Done writes the answer's served row against the share, by the rules
// [Counted.Done] follows; its steps are that method's, and a change to
// one belongs in both. A share serves tracks only, so the ranged rule
// clears the track alone.
func (c *SharedCounted) Done() {
	if c.bytes == 0 {
		return
	}
	_ = http.NewResponseController(c.ResponseWriter).Flush()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.r.Context()), countWait)
	defer cancel()
	track := c.s.Track
	if c.ranged && !c.first.Load() {
		track = id.ID{}
	}
	if err := c.m.servedShare(ctx, c.share, track, c.bytes); err != nil {
		c.m.cfg.Logger.Error("volume: count a share's answer", "share", c.share.String(), "error", err)
	}
}

// servedShare writes one served row for an answer that sent n bytes of
// track through share, counted against the member who made it, and
// prunes the rows past retention. It checks no notice line: the notice
// names the app passwords that streamed, and a share's listeners are not
// the member. The row still counts in the member's tracks when one of
// their app passwords next moves the count.
func (m *Meter) servedShare(ctx context.Context, share, track id.ID, n int64) error {
	now := m.cfg.Now()
	return m.cfg.Store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.Exec(ctx, `INSERT INTO served (id, user_id, share_id, track_id, bytes, served_at)
			SELECT ?, user_id, id, ?, ?, ? FROM shares WHERE id = ?`,
			id.New(), nullable(track), n, now.UnixMicro(), share)
		if err != nil {
			return fmt.Errorf("write the served row: %w", err)
		}
		if wrote, err := store.Affected(res); err != nil || !wrote {
			return cmp.Or(err, errUnknownShare)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM served WHERE served_at < ?`, now.Add(-retention).UnixMicro()); err != nil {
			return fmt.Errorf("prune the served rows: %w", err)
		}
		return nil
	})
}
