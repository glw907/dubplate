package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// The bounds of the genre list.
const (
	maxGenreName  = 64 // bytes
	maxGenres     = 1000
	maxGenreNames = 5000
)

// A refused change to the genre list is one of these.
var (
	// ErrGenreName reports a name that no new row can take: one that is
	// empty, too long, or unreadable, or that is already a row's.
	ErrGenreName = errors.New("genre name can't be used")
	// ErrGenreListFull reports a list at its bound of rows or names.
	ErrGenreListFull = errors.New("genre list is full")
	// ErrNotGenre reports an id that is not a genre's.
	ErrNotGenre = errors.New("not a genre")
	// ErrNotStyle reports an id that is not a style's.
	ErrNotStyle = errors.New("not a style")
)

// A GenreRow is one row of the genre list, a genre or a style.
type GenreRow struct {
	ID   int64
	Name string
	// GenreID is the genre a style is under, and nil for a genre.
	GenreID *int64
	// Ticked is always true of a genre.
	Ticked bool
	// Albums is how many albums the viewer can see that have it.
	Albums int
}

// listedGenres reads the genre list for a viewer, whose username is its
// one parameter, in the columns scanGenre takes.
const listedGenres = `SELECT g.id, g.name, g.style_of_genre_id, g.ticked, count(a.id)
	FROM genres g
	LEFT JOIN album_genres ag ON ag.genre_id = g.id
	LEFT JOIN albums a ON a.id = ag.album_id AND ` + VisibleAlbum

func scanGenre(scan func(...any) error) (GenreRow, error) {
	var g GenreRow
	err := scan(&g.ID, &g.Name, &g.GenreID, &g.Ticked, &g.Albums)
	return g, err
}

// ListGenres returns every row of the genre list by id, ticked or not,
// with the albums v can see counted.
func ListGenres(ctx context.Context, h *store.Handle, v Viewer) ([]GenreRow, error) {
	genres, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (GenreRow, error) {
		return scanGenre(rows.Scan)
	}, listedGenres+` GROUP BY g.id ORDER BY g.id`, string(v))
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", err)
	}
	return genres, nil
}

// AddGenre adds name to the genre list, as a ticked style of genre or,
// when genre is nil, as a genre, then picks every album's genres again.
// A name that already led to other rows leads to the new one too. The
// answer counts the albums v can see. A refusal is [ErrGenreName],
// [ErrNotGenre], or [ErrGenreListFull].
func AddGenre(ctx context.Context, tx *store.Tx, v Viewer, name string, genre *int64) (GenreRow, error) {
	name = strings.TrimSpace(name)
	key := GenreKey(name)
	if key == "" || len(name) > maxGenreName || !utf8.ValidString(name) || strings.ContainsFunc(name, hiddenRune) {
		return GenreRow{}, ErrGenreName
	}
	var taken, isGenre bool
	var rows, names int
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM genres WHERE name_key = ?),
			EXISTS (SELECT 1 FROM genres WHERE id = ? AND style_of_genre_id IS NULL),
			(SELECT count(*) FROM genres), (SELECT count(*) FROM genre_names)`,
		key, genre).Scan(&taken, &isGenre, &rows, &names); err != nil {
		return GenreRow{}, fmt.Errorf("read the genre list: %w", err)
	}
	switch {
	case taken:
		return GenreRow{}, ErrGenreName
	case genre != nil && !isGenre:
		return GenreRow{}, ErrNotGenre
	case rows >= maxGenres || names >= maxGenreNames:
		return GenreRow{}, ErrGenreListFull
	}

	var added int64
	if err := tx.QueryRow(ctx, `INSERT INTO genres (name, name_key, style_of_genre_id, ticked) VALUES (?, ?, ?, 1) RETURNING id`,
		name, key, genre).Scan(&added); err != nil {
		return GenreRow{}, fmt.Errorf("add genre %q: %w", name, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO genre_names (name_key, genre_id) VALUES (?, ?)`, key, added); err != nil {
		return GenreRow{}, fmt.Errorf("lead %q to its genre: %w", key, err)
	}
	if _, err := refillEveryAlbum(ctx, tx); err != nil {
		return GenreRow{}, err
	}
	g, err := scanGenre(tx.QueryRow(ctx, listedGenres+` WHERE g.id = ? GROUP BY g.id`, string(v), added).Scan)
	if err != nil {
		return GenreRow{}, fmt.Errorf("read genre %d: %w", added, err)
	}
	return g, nil
}

// hiddenRune reports whether r is a control or direction character.
func hiddenRune(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
}

// SetStyleTicked ticks or unticks style. Albums keep an unticked style,
// so no album is written. An id that is not a style's is [ErrNotStyle].
func SetStyleTicked(ctx context.Context, tx *store.Tx, style int64, ticked bool) error {
	res, err := tx.Exec(ctx, `UPDATE genres SET ticked = ? WHERE id = ? AND style_of_genre_id IS NOT NULL`, ticked, style)
	if err != nil {
		return fmt.Errorf("tick style %d: %w", style, err)
	}
	found, err := store.Affected(res)
	if err != nil {
		return fmt.Errorf("tick style %d: %w", style, err)
	}
	if !found {
		return ErrNotStyle
	}
	return nil
}

// refillEveryAlbum picks the genres of every album again, seen by the
// caller or not, and returns the albums whose rows it changed, by id. It
// writes no other album.
func refillEveryAlbum(ctx context.Context, tx *store.Tx) ([]id.ID, error) {
	had, err := everyAlbumGenres(ctx, tx)
	if err != nil {
		return nil, err
	}
	var changed []id.ID
	for _, al := range had {
		pick, err := albumPick(ctx, tx, al.album)
		if err != nil {
			return nil, err
		}
		if slices.Equal(pick, al.genres) {
			continue
		}
		if err := writeAlbumGenres(ctx, tx, al.album, pick); err != nil {
			return nil, err
		}
		changed = append(changed, al.album)
	}
	return changed, nil
}

// An albumGenreIDs is an album and the genres and styles it has, in
// their order.
type albumGenreIDs struct {
	album  id.ID
	genres []int64
}

// everyAlbumGenres returns every album by id, one with no genres
// included.
func everyAlbumGenres(ctx context.Context, tx *store.Tx) ([]albumGenreIDs, error) {
	rows, err := tx.Query(ctx, `SELECT a.id, ag.genre_id FROM albums a
		LEFT JOIN album_genres ag ON ag.album_id = a.id ORDER BY a.id, ag.position`)
	if err != nil {
		return nil, fmt.Errorf("read every album's genres: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []albumGenreIDs
	for rows.Next() {
		var album id.ID
		var genre sql.NullInt64
		if err := rows.Scan(&album, &genre); err != nil {
			return nil, fmt.Errorf("scan an album's genre: %w", err)
		}
		if len(out) == 0 || out[len(out)-1].album != album {
			out = append(out, albumGenreIDs{album: album})
		}
		if last := &out[len(out)-1]; genre.Valid {
			last.genres = append(last.genres, genre.Int64)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("finish every album's genres: %w", err)
	}
	return out, nil
}
