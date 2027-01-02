package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// The most genres and styles one album takes.
const (
	maxAlbumGenres = 3
	maxAlbumStyles = 6
)

// A listedGenre is one row of the genre list, a genre or a style.
type listedGenre struct {
	id  int64
	key string
	// genreID and genreKey are the genre a style is under, and a genre's
	// own id and key.
	genreID  int64
	genreKey string
}

func (g listedGenre) isStyle() bool { return g.id != g.genreID }

// genre is the genre g is under, or g itself when it is one.
func (g listedGenre) genre() listedGenre {
	return listedGenre{id: g.genreID, key: g.genreKey, genreID: g.genreID, genreKey: g.genreKey}
}

// lookupGenre returns the genres and styles that name leads to, none
// for a name the list does not hold.
func lookupGenre(ctx context.Context, tx *store.Tx, name string) ([]listedGenre, error) {
	rows, err := tx.Query(ctx, `SELECT g.id, g.name_key, top.id, top.name_key
		FROM genre_names n
		JOIN genres g ON g.id = n.genre_id
		JOIN genres top ON top.id = COALESCE(g.style_of_genre_id, g.id)
		WHERE n.name_key = ?`, GenreKey(name))
	if err != nil {
		return nil, fmt.Errorf("look up genre %q: %w", name, err)
	}
	defer func() { _ = rows.Close() }()
	var out []listedGenre
	for rows.Next() {
		var g listedGenre
		if err := rows.Scan(&g.id, &g.key, &g.genreID, &g.genreKey); err != nil {
			return nil, fmt.Errorf("look up genre %q: %w", name, err)
		}
		out = append(out, g)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("look up genre %q: %w", name, err)
	}
	return out, nil
}

// pickGenres returns the ids of the genres that names vote for, the main
// one first, and then of their styles. It returns none only when no name
// is on the list.
func pickGenres(ctx context.Context, tx *store.Tx, names []musicbrainz.GenreCount) ([]int64, error) {
	genreVotes, styleVotes := map[listedGenre]int{}, map[listedGenre]int{}
	for _, n := range names {
		listed, err := lookupGenre(ctx, tx, n.Name)
		if err != nil {
			return nil, err
		}
		// A name votes once for a genre, however many of its styles the
		// name leads to.
		voted := map[listedGenre]bool{}
		for _, g := range listed {
			if g.isStyle() {
				styleVotes[g] += n.Count
			}
			if top := g.genre(); !voted[top] {
				voted[top] = true
				genreVotes[top] += n.Count
			}
		}
	}

	// A genre needs half the first genre's votes, and a style a third of
	// the first style's.
	genres := topVoted(genreVotes, 2, maxAlbumGenres)
	maps.DeleteFunc(styleVotes, func(style listedGenre, _ int) bool {
		return !slices.Contains(genres, style.genre())
	})
	var ids []int64
	for _, g := range slices.Concat(genres, topVoted(styleVotes, 3, maxAlbumStyles)) {
		ids = append(ids, g.id)
	}
	return ids, nil
}

// topVoted returns up to limit of the rows in votes, the most votes
// first and then by key. It leaves out any row with less than 1/share of
// the first row's votes.
func topVoted(votes map[listedGenre]int, share, limit int) []listedGenre {
	var top []listedGenre
	most := 0
	for _, n := range votes {
		most = max(most, n)
	}
	for g, n := range votes {
		if share*n >= most {
			top = append(top, g)
		}
	}
	slices.SortFunc(top, func(a, b listedGenre) int {
		return cmp.Or(cmp.Compare(votes[b], votes[a]), cmp.Compare(a.key, b.key))
	})
	return top[:min(len(top), limit)]
}

// FillGenres picks album's genres and styles again and writes them in
// place of the ones it has. The names MusicBrainz gave the album decide,
// then its artist's, then its files' tags, and the first of the three
// with a name on the list decides alone. An album being admitted has no
// tags to read until its tracks are in, so it is filled again after them.
func FillGenres(ctx context.Context, tx *store.Tx, album id.ID) error {
	ids, err := albumPick(ctx, tx, album)
	if err != nil {
		return err
	}
	return writeAlbumGenres(ctx, tx, album, ids)
}

// writeAlbumGenres puts ids, in their order, in place of the genres and
// styles album has.
func writeAlbumGenres(ctx context.Context, tx *store.Tx, album id.ID, ids []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM album_genres WHERE album_id = ?`, album); err != nil {
		return fmt.Errorf("clear the genres of album %s: %w", album, err)
	}
	for i, genre := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO album_genres (album_id, genre_id, position) VALUES (?, ?, ?)`,
			album, genre, i+1); err != nil {
			return fmt.Errorf("write album genre %d: %w", genre, err)
		}
	}
	return nil
}

// albumPick returns what [pickGenres] makes of the first source of album
// that has a name on the list.
func albumPick(ctx context.Context, tx *store.Tx, album id.ID) ([]int64, error) {
	var stored sql.NullString
	if err := tx.QueryRow(ctx, `SELECT mb_genres FROM albums WHERE id = ?`, album).Scan(&stored); err != nil {
		return nil, fmt.Errorf("read the genre names of album %s: %w", album, err)
	}
	var names musicbrainz.Genres
	if stored.Valid {
		if err := json.Unmarshal([]byte(stored.String), &names); err != nil {
			return nil, fmt.Errorf("decode the genre names of album %s: %w", album, err)
		}
	}
	for _, source := range [][]musicbrainz.GenreCount{names.Album, names.Artist} {
		if ids, err := pickGenres(ctx, tx, source); err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	tags, err := genreTags(ctx, tx, album)
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		if ids, err := pickGenres(ctx, tx, []musicbrainz.GenreCount{{Name: tag, Count: 1}}); err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return nil, nil
}

// genreTags returns the genre tags of album's tracks, each once, the
// commonest first. Of two as common, the one on the earlier track leads.
func genreTags(ctx context.Context, tx *store.Tx, album id.ID) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT genre FROM (
			SELECT genre, row_number() OVER (ORDER BY disc, track, id) AS place
			FROM tracks WHERE album_id = ? AND genre IS NOT NULL)
		GROUP BY genre ORDER BY count(*) DESC, min(place)`, album)
	if err != nil {
		return nil, fmt.Errorf("read the genre tags of album %s: %w", album, err)
	}
	defer func() { _ = rows.Close() }()
	var tags []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, fmt.Errorf("scan a genre tag of album %s: %w", album, err)
		}
		tags = append(tags, tag)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("finish the genre tags of album %s: %w", album, err)
	}
	return tags, nil
}

// genresColumn is g as the JSON text albums.mb_genres stores, or nil,
// which stores NULL, for an album with no release. An empty list is
// written [] and never null. A match stored before matches carried genres
// has two empty lists, as a release with no names has.
func genresColumn(g *musicbrainz.Genres) (any, error) {
	if g == nil {
		return nil, nil
	}
	b, err := json.Marshal(musicbrainz.Genres{
		Album:  append([]musicbrainz.GenreCount{}, g.Album...),
		Artist: append([]musicbrainz.GenreCount{}, g.Artist...),
	})
	if err != nil {
		return nil, fmt.Errorf("encode genres: %w", err)
	}
	return string(b), nil
}
