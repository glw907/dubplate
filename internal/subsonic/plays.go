package subsonic

import (
	"context"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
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
// from the member's own plays, an album's summed over its songs.
func memberPlays(c *call, a *annotation) error {
	svc, ctx, m := c.plays(), c.r.Context(), c.member.User
	if err := fillPlays(ctx, m, a.songItems, svc.SongTallies); err != nil {
		return err
	}
	return fillPlays(ctx, m, a.albumItems, svc.AlbumTallies)
}

// tallyRead is one of [plays.Service]'s reads of a member's tallies.
type tallyRead func(context.Context, identity.UserID, []id.ID) (map[id.ID]plays.Tally, error)

// fillPlays sets the playCount and played of each of items that read
// tallies for member.
func fillPlays(ctx context.Context, member identity.UserID, items []*memberFields, read tallyRead) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]id.ID, len(items))
	for i, f := range items {
		ids[i] = f.item
	}
	tallies, err := read(ctx, member, ids)
	if err != nil {
		return err
	}
	for _, f := range items {
		if t, ok := tallies[f.item]; ok {
			f.PlayCount, f.Played = t.Count, wireTime(t.Last)
		}
	}
	return nil
}

// playsAlbumList answers getAlbumList's frequent and recent types, kind
// naming which, as the page q's folder, size, and offset name, from the
// member's own plays. It reads the ranked albums under the member's
// catalog viewer, no more at a time than the page still lacks, so an
// album they can no longer see takes no place on it.
func playsAlbumList(c *call, kind string, q catalog.AlbumQuery) ([]catalog.AlbumView, error) {
	order := plays.MostPlayed
	if kind == "recent" {
		order = plays.LastPlayed
	}
	ctx := c.r.Context()
	ranked, err := c.plays().Albums(ctx, c.member.User, order, q.Folder)
	if err != nil {
		return nil, err
	}
	if q.Offset >= len(ranked) {
		return nil, nil
	}
	end := q.Offset + q.Size
	var seen []catalog.AlbumView
	for rest := ranked; len(seen) < end && len(rest) > 0; {
		n := min(len(rest), end-len(seen), maxListSize)
		albums, err := catalog.AlbumsByID(ctx, c.s.cfg.Store, c.viewer(), rest[:n])
		if err != nil {
			return nil, err
		}
		seen, rest = append(seen, albums...), rest[n:]
	}
	return seen[min(q.Offset, len(seen)):min(end, len(seen))], nil
}
