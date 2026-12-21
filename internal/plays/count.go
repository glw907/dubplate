package plays

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// idsPerQuery bounds the ids one statement binds, well under SQLite's
// limit on bound parameters.
const idsPerQuery = 500

// A Tally is a member's plays of one song or album: how many, and the
// time of the latest.
type Tally struct {
	Count int
	Last  time.Time
}

// SongTallies returns the member's own tally of each of tracks they
// have played. A track they never played has no entry.
func (s *Service) SongTallies(ctx context.Context, member identity.UserID, tracks []id.ID) (map[id.ID]Tally, error) {
	t, err := s.tallies(ctx, member, tracks, `SELECT track_id, count(*), max(played_at) FROM plays
		WHERE user_id = ? AND track_id IN `, ` GROUP BY track_id`)
	if err != nil {
		return nil, fmt.Errorf("count plays of %d songs: %w", len(tracks), err)
	}
	return t, nil
}

// AlbumTallies returns the member's own tally of each of albums they
// have played, summed over the album's songs. An album they never
// played has no entry.
func (s *Service) AlbumTallies(ctx context.Context, member identity.UserID, albums []id.ID) (map[id.ID]Tally, error) {
	// CROSS JOIN fixes SQLite's join order: the albums' tracks first,
	// then each track's plays by plays_by_track. Left to choose, the
	// planner reads every play the member has through plays_by_time.
	t, err := s.tallies(ctx, member, albums, `SELECT t.album_id, count(*), max(p.played_at)
		FROM tracks t CROSS JOIN plays p ON p.track_id = t.id AND p.user_id = ?
		WHERE t.album_id IN `, ` GROUP BY t.album_id`)
	if err != nil {
		return nil, fmt.Errorf("count plays of %d albums: %w", len(albums), err)
	}
	return t, nil
}

// tallies runs head, which binds the member and ends in "IN ", then the
// ids, then tail, over ids at most idsPerQuery at a time.
func (s *Service) tallies(ctx context.Context, member identity.UserID, ids []id.ID, head, tail string) (map[id.ID]Tally, error) {
	out := make(map[id.ID]Tally)
	for chunk := range slices.Chunk(ids, idsPerQuery) {
		args := make([]any, 0, 1+len(chunk))
		args = append(args, member)
		for _, i := range chunk {
			args = append(args, i)
		}
		type row struct {
			item id.ID
			t    Tally
		}
		rows, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (row, error) {
			var r row
			var last int64
			err := rows.Scan(&r.item, &r.t.Count, &last)
			r.t.Last = store.TimeFromMicros(last)
			return r, err
		}, head+`(?`+strings.Repeat(", ?", len(chunk)-1)+`)`+tail, args...)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.item] = r.t
		}
	}
	return out, nil
}

// An Order is how [Service.Albums] ranks the albums a member has
// played.
type Order int

const (
	// MostPlayed ranks by the count of plays, most first.
	MostPlayed Order = iota
	// LastPlayed ranks by the latest play, latest first.
	LastPlayed
)

// Albums returns the id of every album the member has played, ranked
// by order, a tie going to the later last play and then the lower id.
// folder, when not 0, narrows them to the collection with that wire id.
// The list may name albums the member can no longer see: the caller
// reads each album under the member's catalog viewer, which leaves
// those out.
func (s *Service) Albums(ctx context.Context, member identity.UserID, order Order, folder int64) ([]id.ID, error) {
	rank := `max(p.played_at) DESC, t.album_id`
	if order == MostPlayed {
		rank = `count(*) DESC, ` + rank
	}
	where, args := `p.user_id = ?`, []any{member}
	if folder != 0 {
		where += ` AND t.collection_id IN (SELECT id FROM collections WHERE wire_id = ?)`
		args = append(args, folder)
	}
	albums, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (id.ID, error) {
		var a id.ID
		return a, rows.Scan(&a)
	}, `SELECT t.album_id FROM plays p JOIN tracks t ON t.id = p.track_id
		WHERE `+where+` GROUP BY t.album_id ORDER BY `+rank, args...)
	if err != nil {
		return nil, fmt.Errorf("rank the albums played: %w", err)
	}
	return albums, nil
}
