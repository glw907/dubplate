package catalog

import (
	"cmp"
	"context"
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

// addAlbumGenres writes the genres and styles of an album that
// MusicBrainz gave the names g. The artist's names speak for the album
// only when none of the album's is on the list.
func addAlbumGenres(ctx context.Context, tx *store.Tx, album id.ID, g musicbrainz.Genres) error {
	ids, err := pickGenres(ctx, tx, g.Album)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		if ids, err = pickGenres(ctx, tx, g.Artist); err != nil {
			return err
		}
	}
	for i, genre := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO album_genres (album_id, genre_id, position) VALUES (?, ?, ?)`,
			album, genre, i+1); err != nil {
			return fmt.Errorf("write album genre %d: %w", genre, err)
		}
	}
	return nil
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
