package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// The credit inserts, one for each table, spelled whole so the store's
// ownership scan reads the table each writes.
const (
	albumCredit = `INSERT INTO album_artists (id, album_id, artist_id, position) VALUES (?, ?, ?, ?)`
	trackCredit = `INSERT INTO track_artists (id, track_id, artist_id, position) VALUES (?, ?, ?, ?)`
)

// albumCredits is what a's album row credits: its credits, or, for an
// album that reaches admission with an artist name and none, as an
// unlisted album does, one credit of that name, so every album has an
// artist to browse by.
func albumCredits(a Album) []Credit {
	if len(a.Artists) > 0 || a.Artist == "" {
		return a.Artists
	}
	return []Credit{{Name: a.Artist, SortName: a.Artist, SortKey: a.ArtistSortKey}}
}

// addCredits writes credits in tx through insert, albumCredit or
// trackCredit, for owner, the album or track, each artist found or
// added by artistOf.
func addCredits(ctx context.Context, tx *store.Tx, insert string, owner id.ID, credits []Credit) error {
	for i, c := range credits {
		artist, err := artistOf(ctx, tx, c)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insert, id.New(), owner, artist, i); err != nil {
			return fmt.Errorf("write a credit of %s: %w", c.Name, err)
		}
	}
	return nil
}

// artistOf is the artists row of c: the one its MusicBrainz id names,
// or, for a credit with none, the earliest row with no MusicBrainz id
// under the same name and sort name, or else a new one.
func artistOf(ctx context.Context, tx *store.Tx, c Credit) (id.ID, error) {
	if c.MBID == "" {
		return namedArtist(ctx, tx, c)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (mb_artist_id) WHERE mb_artist_id IS NOT NULL DO NOTHING`,
		id.New(), c.MBID, c.Name, c.SortName, c.SortKey); err != nil {
		return id.ID{}, fmt.Errorf("write artist %s: %w", c.Name, err)
	}
	var artist id.ID
	if err := tx.QueryRow(ctx, `SELECT id FROM artists WHERE mb_artist_id = ?`, c.MBID).Scan(&artist); err != nil {
		return id.ID{}, fmt.Errorf("read artist %s: %w", c.MBID, err)
	}
	return artist, nil
}

// namedArtist is the artists row of c, which carries no MusicBrainz id:
// the earliest such row under its name and sort name, or a new one.
func namedArtist(ctx context.Context, tx *store.Tx, c Credit) (id.ID, error) {
	var artist id.ID
	err := tx.QueryRow(ctx, `SELECT id FROM artists WHERE mb_artist_id IS NULL AND name = ? AND sort_name = ?
		ORDER BY rowid LIMIT 1`, c.Name, c.SortName).Scan(&artist)
	if err == nil {
		return artist, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return id.ID{}, fmt.Errorf("read artist %s: %w", c.Name, err)
	}
	artist = id.New()
	if _, err := tx.Exec(ctx, `INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key) VALUES (?, NULL, ?, ?, ?)`,
		artist, c.Name, c.SortName, c.SortKey); err != nil {
		return id.ID{}, fmt.Errorf("write artist %s: %w", c.Name, err)
	}
	return artist, nil
}
