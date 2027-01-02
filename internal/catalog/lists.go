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
	// ByGenre keeps the albums that have Genre, by title.
	ByGenre
	// Random shuffles.
	Random
)

// albumOrders are the ORDER BY clauses over albums a, each but
// Random's ending on the id so a page boundary is stable. ByYear's %s
// is its direction.
var albumOrders = map[AlbumOrder]string{
	ByName:   `a.title_sort_key, a.artist_sort_key, a.id`,
	ByArtist: `a.artist_sort_key, a.title_sort_key, a.id`,
	Newest:   `a.admitted_at DESC, a.id`,
	ByYear:   `a.year %s, a.title_sort_key, a.id`,
	ByGenre:  `a.title_sort_key, a.artist_sort_key, a.id`,
	Random:   `random()`,
}

// hasGenre keeps the albums a that have the genre or ticked style whose
// [GenreKey] is its one parameter, whichever of the album's it is.
const hasGenre = `EXISTS (SELECT 1 FROM album_genres ag JOIN genres g ON g.id = ag.genre_id
	WHERE ag.album_id = a.id AND g.ticked = 1 AND g.name_key = ?)`

// An AlbumQuery names one page of an album list. Folder, when not 0,
// narrows the list to the collection with that wire id. Genre is a genre
// or ticked style by name, in any spelling with the same [GenreKey].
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
		dir := "ASC"
		if q.FromYear > q.ToYear {
			dir = "DESC"
		}
		order = fmt.Sprintf(order, dir)
		where += ` AND a.year BETWEEN ? AND ?`
		args = append(args, min(q.FromYear, q.ToYear), max(q.FromYear, q.ToYear))
	case ByGenre:
		where += ` AND ` + hasGenre
		args = append(args, GenreKey(q.Genre))
	}
	albums, err := store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+`
		FROM (`+page(`a.id`, `albums a`, where, order)+`) p JOIN albums a ON a.id = p.id ORDER BY p.n`,
		append(args, q.Size, q.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("read an album list: %w", err)
	}
	return albums, nil
}

// A SongQuery names one page of a song list. Folder, when not 0, narrows
// the list to the collection with that wire id; Genre, when set, to the
// tracks of the albums that have it, as in an [AlbumQuery]; FromYear and
// ToYear, when set, to the tracks whose album's year is in the range they
// bound.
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
		where += ` AND ` + hasGenre
		args = append(args, GenreKey(q.Genre))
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
		`SELECT `+songColumns+` FROM (`+page(`t.id`, `tracks t JOIN albums a ON a.id = t.album_id`, where, order)+`) p
		JOIN tracks t ON t.id = p.id JOIN albums a ON a.id = t.album_id ORDER BY p.n`, append(args, q.Size, q.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("read a song list: %w", err)
	}
	return songs, nil
}

// page is a query for one page of the ids key names, from the rows of
// from that pass where, numbered n in order. Its last two parameters
// are the page's size and offset. A list sorts and skips bare ids, so
// the subqueries in a row's columns run only for the rows the page
// keeps.
func page(key, from, where, order string) string {
	return `SELECT ` + key + ` AS id, row_number() OVER (ORDER BY ` + order + `) AS n FROM ` + from +
		` WHERE ` + where + ` ORDER BY n LIMIT ? OFFSET ?`
}

// CheckFolder reports whether v can see the collection with wire id
// folder: nil for folder 0 or a visible one, and [ErrNotFound] for one
// v cannot see, or none. A list that reads nothing still checks its
// folder, so it answers a hidden folder as an unknown one.
func CheckFolder(ctx context.Context, h *store.Handle, v Viewer, folder int64) error {
	_, _, err := folderScope(ctx, h, v, folder)
	return err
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
