package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// VisibleAlbum is the condition, over an albums row a, that the viewer
// bound to its one parameter can see the album.
const VisibleAlbum = `a.collection_id IN (` + visible + `)`

// A FoundAlbum is one album with its tracks, in order. Cover is nil for
// an album with no cover, and Year for one with no year. AdderName is
// the display name of the member who added it, removed or not.
type FoundAlbum struct {
	ID             id.ID
	Title, Artist  string
	Cover          []byte
	Year           *int
	Collection     id.ID
	CollectionName string
	AdderName      string
	Admitted       time.Time
	Tracks         []FoundTrack
	// Repair and Release are nil until [ReadRepairs] sets them.
	Repair  *FoundRepair
	Release *FoundRelease
}

// A FoundRepair is how a [FoundAlbum]'s repairs stand: Done of its Total
// files while one is unfinished, or FailedAt, set only when the last
// release or move repair was refused.
type FoundRepair struct {
	Done, Total int
	FailedAt    *time.Time
}

// A FoundRelease is the MusicBrainz release a [FoundAlbum] is tagged
// from. Its Year is the one its files carry, the release group's first
// when MusicBrainz knows it.
type FoundRelease struct {
	ID, Title, Label string
	Year             int
	Country          string
}

// A FoundTrack is one track of a [FoundAlbum].
type FoundTrack struct {
	ID          id.ID
	Disc, Track int
	Title       string
}

// FindAlbums returns the first limit albums v can see that [Search]
// finds for text, in its order. Text that leaves nothing to search for
// finds none.
func FindAlbums(ctx context.Context, h *store.Handle, v Viewer, text string, limit int) ([]FoundAlbum, error) {
	hits, args := albumHits(text)
	if hits == "" {
		return nil, nil
	}
	return foundAlbums(ctx, h, join(hits, `a.id`)+` WHERE `+VisibleAlbum+` ORDER BY `+order(hits)+`a.title_sort_key, a.id LIMIT ?`,
		append(args, string(v), limit)...)
}

// FindAlbum returns the one album, or none when v cannot see it.
func FindAlbum(ctx context.Context, h *store.Handle, v Viewer, album id.ID) ([]FoundAlbum, error) {
	return foundAlbums(ctx, h, ` WHERE `+VisibleAlbum+` AND a.id = ?`, string(v), album)
}

// foundAlbums reads the albums a that which, the rest of the query from
// its joins on, selects.
func foundAlbums(ctx context.Context, h *store.Handle, which string, args ...any) ([]FoundAlbum, error) {
	albums, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (FoundAlbum, error) {
		var a FoundAlbum
		var admitted int64
		err := rows.Scan(&a.ID, &a.Title, &a.Artist, &a.Cover, &a.Year, &a.Collection, &a.CollectionName, &a.AdderName, &admitted)
		a.Admitted = store.TimeFromMicros(admitted)
		return a, err
	}, `SELECT a.id, a.title, a.artist, a.cover_hash, a.year, a.collection_id, c.name, u.display_name, a.admitted_at
		FROM albums a JOIN collections c ON c.id = a.collection_id JOIN users u ON u.id = a.user_id`+which, args...)
	if err != nil {
		return nil, fmt.Errorf("find albums: %w", err)
	}
	if len(albums) == 0 {
		return nil, nil
	}

	at, ids := places(albums)
	type albumTrack struct {
		album id.ID
		FoundTrack
	}
	tracks, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (albumTrack, error) {
		var t albumTrack
		return t, rows.Scan(&t.album, &t.ID, &t.Disc, &t.Track, &t.Title)
	}, `SELECT album_id, id, disc, track, title FROM tracks
		WHERE album_id IN (`+marks(ids)+`) ORDER BY disc, track, id`, ids...)
	if err != nil {
		return nil, fmt.Errorf("read the found albums' tracks: %w", err)
	}
	for _, t := range tracks {
		a := &albums[at[t.album]]
		a.Tracks = append(a.Tracks, t.FoundTrack)
	}
	return albums, nil
}

// places maps each album's id to its place in albums, and lists the ids
// as a query's arguments.
func places(albums []FoundAlbum) (map[id.ID]int, []any) {
	at := make(map[id.ID]int, len(albums))
	ids := make([]any, len(albums))
	for i, a := range albums {
		at[a.ID], ids[i] = i, a.ID
	}
	return at, ids
}

// marks is one bound parameter for each of args.
func marks(args []any) string {
	return strings.TrimPrefix(strings.Repeat(", ?", len(args)), ", ")
}

// ReadRepairs sets the Repair and Release of each of albums. A refused
// cover repair is left out: the server asked for it, so no admin waits
// for how it went. The release is the last done release repair's, else the one the
// upload was accepted as.
func ReadRepairs(ctx context.Context, h *store.Handle, albums []FoundAlbum) error {
	if len(albums) == 0 {
		return nil
	}
	at, ids := places(albums)
	type albumRepair struct {
		album       id.ID
		state       string
		done, total int
		at          int64
		candidate   string
	}
	repairs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (albumRepair, error) {
		var r albumRepair
		return r, rows.Scan(&r.album, &r.state, &r.done, &r.total, &r.at, &r.candidate)
	}, `SELECT a.id, coalesce(r.state, ''), coalesce(r.files_done, 0), coalesce(r.files_total, 0), coalesce(r.at, 0),
			coalesce((SELECT d.release_candidate FROM album_repairs d
				WHERE d.album_id = a.id AND d.kind = 'release' AND d.state = 'done'
				ORDER BY d.requested_at DESC, d.rowid DESC LIMIT 1),
				CASE WHEN a.mb_release_id IS NOT NULL THEN s.match_candidate END, '')
		FROM albums a JOIN submissions s ON s.id = a.submission_id
		LEFT JOIN album_repairs r ON r.id = (SELECT l.id FROM album_repairs l
			WHERE l.album_id = a.id AND (l.kind IN ('release', 'move') OR l.state IN ('waiting', 'building', 'open'))
			ORDER BY l.state IN ('waiting', 'building', 'open') DESC, l.requested_at DESC, l.rowid DESC LIMIT 1)
		WHERE a.id IN (`+marks(ids)+`)`, ids...)
	if err != nil {
		return fmt.Errorf("read the found albums' repairs: %w", err)
	}
	for _, r := range repairs {
		a := &albums[at[r.album]]
		a.Release = releaseIn(r.candidate)
		switch r.state {
		case "", "done":
		case "refused":
			failed := store.TimeFromMicros(r.at)
			a.Repair = &FoundRepair{FailedAt: &failed}
		default:
			a.Repair = &FoundRepair{Done: r.done, Total: r.total}
		}
	}
	return nil
}

// releaseIn is the release a stored match tags from, and nil for a match
// that is absent, does not decode, or stores none: the album is still
// found. The stored text is as MusicBrainz sent it, so the control and
// bidi characters come out here.
func releaseIn(match string) *FoundRelease {
	var stored struct {
		ReleaseID string `json:"release_id"`
		Release   *struct {
			Album   string `json:"album"`
			Label   string `json:"label"`
			Year    int    `json:"year"`
			Country string `json:"country"`
		} `json:"release"`
	}
	if json.Unmarshal([]byte(match), &stored) != nil || stored.Release == nil {
		return nil
	}
	clean := func(name string) string {
		return strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
				return -1
			}
			return r
		}, name))
	}
	r := stored.Release
	return &FoundRelease{ID: stored.ReleaseID, Title: clean(r.Album), Label: clean(r.Label), Year: r.Year, Country: clean(r.Country)}
}

// A RoutedCollection is the collection that holds a route.
type RoutedCollection struct {
	ID    id.ID
	Route Route
	Name  string
}

// RoutedCollections returns the collection of each route that has one,
// the main route's first.
func RoutedCollections(ctx context.Context, h *store.Handle) ([]RoutedCollection, error) {
	routed, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (RoutedCollection, error) {
		var c RoutedCollection
		return c, rows.Scan(&c.ID, &c.Route, &c.Name)
	}, `SELECT id, intake_route, name FROM collections WHERE intake_route IS NOT NULL ORDER BY intake_route`)
	if err != nil {
		return nil, fmt.Errorf("list the route collections: %w", err)
	}
	return routed, nil
}
