package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// An AlbumOrder is the order an album list sorts in.
type AlbumOrder int

const (
	// ByName sorts by title.
	ByName AlbumOrder = iota
	// ByArtist sorts by album artist, then title.
	ByArtist
	// Newest sorts the most recently admitted first.
	Newest
	// ByYear keeps the albums from FromYear to ToYear, sorted by year,
	// descending when FromYear is the later year.
	ByYear
	// ByGenre keeps the albums with a track carrying Genre, by title.
	ByGenre
	// Random shuffles.
	Random
)

// albumOrders are the ORDER BY clauses over albums a. ByYear's is the
// ascending one.
var albumOrders = map[AlbumOrder]string{
	ByName:   `a.title_sort_key, a.artist_sort_key, a.id`,
	ByArtist: `a.artist_sort_key, a.title_sort_key, a.id`,
	Newest:   `a.admitted_at DESC, a.id`,
	ByYear:   `a.year, a.title_sort_key, a.id`,
	ByGenre:  `a.title_sort_key, a.artist_sort_key, a.id`,
	Random:   `random()`,
}

// An AlbumQuery names one page of an album list. Folder, when not 0,
// narrows the list to the collection with that wire id. Size 0 returns
// no albums, after the folder is checked.
type AlbumQuery struct {
	Order            AlbumOrder
	Folder           int64
	Size, Offset     int
	FromYear, ToYear int
	Genre            string
}

// AlbumList returns the page of albums v can see that q names. An album
// with no year is in no year range. A folder v cannot see, or none,
// returns [ErrNotFound].
func AlbumList(ctx context.Context, h *store.Handle, v Viewer, q AlbumQuery) ([]AlbumView, error) {
	order, ok := albumOrders[q.Order]
	if !ok {
		return nil, fmt.Errorf("album list order %d is unknown", q.Order)
	}
	scope, args, err := folderScope(ctx, h, v, q.Folder)
	if err != nil {
		return nil, err
	}
	where := `a.collection_id IN (` + scope + `)`
	switch q.Order {
	case ByYear:
		lo, hi := min(q.FromYear, q.ToYear), max(q.FromYear, q.ToYear)
		where += ` AND a.year BETWEEN ? AND ?`
		args = append(args, lo, hi)
		if q.FromYear > q.ToYear {
			order = `a.year DESC, a.title_sort_key, a.id`
		}
	case ByGenre:
		where += ` AND EXISTS (SELECT 1 FROM tracks t WHERE t.album_id = a.id AND t.genre = ?)`
		args = append(args, q.Genre)
	}
	albums, err := store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM albums a
		WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, q.Size, q.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("read an album list: %w", err)
	}
	return albums, nil
}

// A SongQuery names one page of a song list. Folder, when not 0, narrows
// the list to the collection with that wire id; Genre, when set, to the
// tracks carrying it; FromYear and ToYear, when set, to the tracks whose
// album's year is in the range they bound.
type SongQuery struct {
	Folder           int64
	Size, Offset     int
	Genre            string
	FromYear, ToYear *int
}

// RandomSongs returns q's page of the tracks v can see, shuffled.
func RandomSongs(ctx context.Context, h *store.Handle, v Viewer, q SongQuery) ([]SongView, error) {
	return songList(ctx, h, v, q, `random()`)
}

// SongsByGenre returns q's page of the tracks v can see, by album
// artist, album, disc, and track.
func SongsByGenre(ctx context.Context, h *store.Handle, v Viewer, q SongQuery) ([]SongView, error) {
	return songList(ctx, h, v, q, `a.artist_sort_key, a.title_sort_key, a.id, t.disc, t.track, t.id`)
}

func songList(ctx context.Context, h *store.Handle, v Viewer, q SongQuery, order string) ([]SongView, error) {
	scope, args, err := folderScope(ctx, h, v, q.Folder)
	if err != nil {
		return nil, err
	}
	where := `t.collection_id IN (` + scope + `)`
	if q.Genre != "" {
		where += ` AND t.genre = ?`
		args = append(args, q.Genre)
	}
	if q.FromYear != nil {
		where += ` AND a.year >= ?`
		args = append(args, *q.FromYear)
	}
	if q.ToYear != nil {
		where += ` AND a.year <= ?`
		args = append(args, *q.ToYear)
	}
	songs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (SongView, error) { return scanSong(rows) },
		`SELECT `+songColumns+` FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, q.Size, q.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("read a song list: %w", err)
	}
	return songs, nil
}

// folderScope returns the SQL that selects the collection ids a list
// reads, with its arguments: every collection v can see for folder 0,
// or the one with wire id folder when v can see it. A folder v cannot
// see, or none, returns [ErrNotFound].
func folderScope(ctx context.Context, h *store.Handle, v Viewer, folder int64) (string, []any, error) {
	if folder == 0 {
		return visible, []any{string(v)}, nil
	}
	var coll id.ID
	err := h.QueryRow(ctx, `SELECT id FROM collections WHERE wire_id = ? AND id IN (`+visible+`)`, folder, string(v)).Scan(&coll)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("read music folder %d: %w", folder, err)
	}
	return `?`, []any{coll}, nil
}
