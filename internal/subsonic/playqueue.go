package subsonic

import (
	"slices"
	"strconv"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/playqueue"
)

// playQueueEndpoints saves and restores a member's play queue.
var playQueueEndpoints = map[string]handler{
	"savePlayQueue": savePlayQueue,
	"getPlayQueue":  getPlayQueue,
}

func (c *call) playQueue() *playqueue.Service {
	return playqueue.New(playqueue.Config{Store: c.s.cfg.Store, Now: c.s.cfg.Now})
}

// savePlayQueue replaces the caller's saved queue, or clears it when the
// request names no song (ledger L-45). Every value is checked before the
// write, so a refused request leaves the saved queue as it was (L-46,
// L-47, L-49). The c value names the app that saved it.
func savePlayQueue(c *call) {
	var position int64
	if raw := c.query.Get("position"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			c.invalid("position")
			return
		}
		position = v
	}
	raw := c.query["id"]
	if !slices.ContainsFunc(raw, func(s string) bool { return s != "" }) {
		if err := c.playQueue().Clear(c.r.Context(), c.member.User); err != nil {
			c.queueFailed(err)
			return
		}
		c.reply(opensubsonic.Payload{})
		return
	}
	text := c.query.Get("current")
	if text == "" {
		c.missing("current")
		return
	}
	tracks, ok := c.visibleSongs(raw)
	if !ok {
		return
	}
	// A song named twice plays from its first place in the queue.
	current := -1
	if v, err := id.Parse(text); err == nil {
		current = slices.Index(tracks, v)
	}
	if current < 0 {
		c.invalid("current")
		return
	}
	if err := c.playQueue().Save(c.r.Context(), c.member.User, tracks, current, position, c.query.Get("c")); err != nil {
		c.queueFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// wirePlayQueue is a PlayQueue. With nothing saved it carries username,
// changed at the zero time, and an empty changedBy, as Navidrome answers
// (L-48): a client may read the element without a guard.
type wirePlayQueue struct {
	Current   string `json:"current,omitempty" xml:"current,attr,omitempty"`
	Position  int64  `json:"position,omitempty" xml:"position,attr,omitempty"`
	Username  string `json:"username" xml:"username,attr"`
	Changed   string `json:"changed" xml:"changed,attr"`
	ChangedBy string `json:"changedBy" xml:"changedBy,attr"`
	Entry     []song `json:"entry,omitempty" xml:"entry"`
}

// getPlayQueue answers the caller's own saved queue, with each song they
// can no longer see left out. When the current song is one of those, the
// first song left plays from its start.
func getPlayQueue(c *call) {
	q, err := c.playQueue().Get(c.r.Context(), c.member.User)
	if err != nil {
		c.queueFailed(err)
		return
	}
	out := wirePlayQueue{Username: c.member.Username, Changed: wireTime(q.Changed), ChangedBy: q.ChangedBy}
	seen, ok := c.songsSeen(q.Tracks)
	if !ok {
		return
	}
	current := -1
	for i, t := range q.Tracks {
		s, ok := seen[t]
		if !ok {
			continue
		}
		if i == q.Current {
			current = len(out.Entry)
		}
		out.Entry = append(out.Entry, wireSong(s))
	}
	switch {
	case current >= 0:
		out.Current, out.Position = out.Entry[current].ID, q.Position
	case len(out.Entry) > 0:
		out.Current = out.Entry[0].ID
	}
	if !c.annotate(new(annotation).songs(out.Entry)) {
		return
	}
	c.reply(opensubsonic.Payload{Name: "playQueue", Value: out})
}

// queueFailed answers err from the play queue service, logged, as error
// 0.
func (c *call) queueFailed(err error) {
	c.s.cfg.Logger.Error("subsonic: keep a play queue", "method", c.method, "error", err)
	c.fail(opensubsonic.CodeGeneric, "The server could not keep the play queue.")
}
