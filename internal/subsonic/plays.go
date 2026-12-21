package subsonic

import (
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/plays"
)

// playsEndpoints answers a member's plays and what they are playing now.
var playsEndpoints = map[string]handler{
	"scrobble":      scrobble,
	"getNowPlaying": getNowPlaying,
}

func (c *call) plays() *plays.Service {
	return plays.New(plays.Config{Store: c.s.cfg.Store, Now: c.s.cfg.Now})
}

// scrobble records a play of each song a request names, or, with
// submission=false, reports the first as playing now (ledger L-41). It
// checks the whole request before it writes, so a refusal records
// nothing (L-42 to L-44): play history is append-only, and a guess
// cannot be taken back.
func scrobble(c *call) {
	submission := true
	if raw := c.query.Get("submission"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			c.invalid("submission")
			return
		}
		submission = v
	}
	raw := c.query["id"]
	if len(raw) == 0 || slices.Contains(raw, "") {
		c.missing("id")
		return
	}
	times, ok := c.playTimes(len(raw))
	if !ok {
		return
	}
	tracks, ok := c.visibleSongs(raw)
	if !ok {
		return
	}
	svc, ctx, m := c.plays(), c.r.Context(), c.member
	var err error
	if submission {
		list := make([]plays.Play, len(tracks))
		for i, t := range tracks {
			list[i] = plays.Play{Track: t, At: times[i]}
		}
		err = svc.Record(ctx, m.User, m.AppPassword, list)
	} else {
		err = svc.Report(ctx, m.User, m.AppPassword, tracks[0], c.query.Get("c"))
	}
	if err != nil {
		c.playsFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// playTimes reads c's time values, one for each of n songs, in Unix
// milliseconds, or gives each song the time now when there are none. Any
// other count, or a value that is no time the store can hold, is
// answered as error 0, and reports false.
func (c *call) playTimes(n int) ([]time.Time, bool) {
	raw := c.query["time"]
	if len(raw) == 0 {
		now := c.s.cfg.Now()
		times := make([]time.Time, n)
		for i := range times {
			times[i] = now
		}
		return times, true
	}
	if len(raw) != n {
		c.invalid("time")
		return nil, false
	}
	times := make([]time.Time, n)
	for i, r := range raw {
		ms, err := strconv.ParseInt(r, 10, 64)
		// The store keeps microseconds in an int64.
		if err != nil || ms < 0 || ms > math.MaxInt64/1000 {
			c.invalid("time")
			return nil, false
		}
		times[i] = time.UnixMilli(ms)
	}
	return times, true
}

// playsFailed answers err from the plays service, logged, as error 0.
func (c *call) playsFailed(err error) {
	c.s.cfg.Logger.Error("subsonic: keep a play", "method", c.method, "error", err)
	c.fail(opensubsonic.CodeGeneric, "The server could not keep the play.")
}

// nowPlayingEntry is a NowPlayingEntry. playerId numbers the member's
// entries in the answer from 1: an app password has no number of its
// own to send.
type nowPlayingEntry struct {
	song
	Username   string `json:"username" xml:"username,attr"`
	MinutesAgo int    `json:"minutesAgo" xml:"minutesAgo,attr"`
	PlayerID   int    `json:"playerId" xml:"playerId,attr"`
	PlayerName string `json:"playerName,omitempty" xml:"playerName,attr,omitempty"`
}

type nowPlaying struct {
	Entry []nowPlayingEntry `json:"entry" xml:"entry"`
}

// getNowPlaying answers the caller's own now-playing rows whose song has
// not run out since its report (record 0090). No member sees another's,
// so no answer tells one member what another streams.
func getNowPlaying(c *call) {
	rows, err := c.plays().NowPlaying(c.r.Context(), c.member.User)
	if err != nil {
		c.playsFailed(err)
		return
	}
	out := nowPlaying{Entry: []nowPlayingEntry{}}
	if len(rows) == 0 {
		c.reply(opensubsonic.Payload{Name: "nowPlaying", Value: out})
		return
	}
	tracks := make([]id.ID, len(rows))
	for i, r := range rows {
		tracks[i] = r.Track
	}
	seen, ok := c.songsSeen(tracks)
	if !ok {
		return
	}
	now := c.s.cfg.Now()
	for _, r := range rows {
		s, ok := seen[r.Track]
		if !ok || ranOut(s, r.Reported, now) {
			continue
		}
		out.Entry = append(out.Entry, nowPlayingEntry{
			song: wireSong(s), Username: c.member.Username, MinutesAgo: int(now.Sub(r.Reported) / time.Minute),
			PlayerID: len(out.Entry) + 1, PlayerName: r.Player,
		})
	}
	a := new(annotation)
	for i := range out.Entry {
		a.song(&out.Entry[i].song)
	}
	if !c.annotate(a) {
		return
	}
	c.reply(opensubsonic.Payload{Name: "nowPlaying", Value: out})
}

// ranOut reports whether s, reported playing at reported, has run out
// by now.
func ranOut(s catalog.SongView, reported, now time.Time) bool {
	return now.Sub(reported) > time.Duration(s.Duration)*time.Second
}

// memberPlays fills the playCount and played of a's songs and albums
// from the member's own plays. It fills nothing yet.
func memberPlays(*call, *annotation) error { return nil }

// playsAlbumList answers getAlbumList's frequent and recent types, kind
// naming which, as the page q's folder, size, and offset name, from the
// member's own plays. It answers no albums yet.
func playsAlbumList(*call, string, catalog.AlbumQuery) ([]catalog.AlbumView, error) { return nil, nil }
