package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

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

	at := make(map[id.ID]int, len(albums))
	ids := make([]any, len(albums))
	for i, a := range albums {
		at[a.ID], ids[i] = i, a.ID
	}
	type albumTrack struct {
		album id.ID
		FoundTrack
	}
	tracks, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (albumTrack, error) {
		var t albumTrack
		return t, rows.Scan(&t.album, &t.ID, &t.Disc, &t.Track, &t.Title)
	}, `SELECT album_id, id, disc, track, title FROM tracks
		WHERE album_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`) ORDER BY disc, track, id`, ids...)
	if err != nil {
		return nil, fmt.Errorf("read the found albums' tracks: %w", err)
	}
	for _, t := range tracks {
		a := &albums[at[t.album]]
		a.Tracks = append(a.Tracks, t.FoundTrack)
	}
	return albums, nil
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
