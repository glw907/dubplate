package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A Credit is one artist an album or a track credits.
type Credit struct {
	// MBID is the MusicBrainz artist's id, empty for an artist with none.
	MBID string
	// Name and SortName are the artist's names; SortKey is the sort name
	// folded by [SortKey].
	Name, SortName, SortKey string
}

// A MissingTrack is one track of an album's release that no file paired
// with.
type MissingTrack struct {
	Disc     int     `json:"disc"`
	Position int     `json:"position"`
	Title    string  `json:"title"`
	Length   float64 `json:"length"`
}

// A Link is one of a release's URL relations, by its MusicBrainz type.
type Link struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// PurchaseLinks are the purchase relations among a release's links, the
// ones MusicBrainz types "purchase for download" or "purchase for
// mail-order", in their order (#86). Only an https address is kept,
// since a member follows it.
func PurchaseLinks(links []musicbrainz.ArtistLink) []Link {
	var out []Link
	for _, l := range links {
		if strings.HasPrefix(l.Type, "purchase for ") && strings.HasPrefix(l.URL, "https://") {
			out = append(out, Link{Type: l.Type, URL: l.URL})
		}
	}
	return out
}

// SortKey is the key a name sorts by (hook 2): its sort name when it has
// one, else the name, with each rune translit maps replaced by its ASCII
// and any other kept, then lowercased, its runs of white space made one
// space and its ends trimmed. translit is the matcher's transliteration
// table; a nil one maps nothing.
func SortKey(name, sortName string, translit func(rune) (string, bool)) string {
	var b strings.Builder
	for _, r := range cmp.Or(strings.TrimSpace(sortName), name) {
		if translit != nil && r > unicode.MaxASCII {
			if ascii, ok := translit(r); ok {
				b.WriteString(ascii)
				continue
			}
		}
		b.WriteRune(r)
	}
	return strings.ToLower(strings.Join(strings.Fields(b.String()), " "))
}

// The credit inserts, one for each table, spelled whole so the store's
// ownership scan reads the table each writes.
const (
	albumCredit = `INSERT INTO album_artists (id, album_id, artist_id, position) VALUES (?, ?, ?, ?)`
	trackCredit = `INSERT INTO track_artists (id, track_id, artist_id, position) VALUES (?, ?, ?, ?)`
)

// addCredits writes credits in tx through insert, albumCredit or
// trackCredit, for owner, the album or track, each artist found by its
// MusicBrainz id or added.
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
// or a new one.
func artistOf(ctx context.Context, tx *store.Tx, c Credit) (id.ID, error) {
	artist := id.New()
	if _, err := tx.Exec(ctx, `INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (mb_artist_id) WHERE mb_artist_id IS NOT NULL DO NOTHING`,
		artist, nullable(c.MBID), c.Name, c.SortName, c.SortKey); err != nil {
		return id.ID{}, fmt.Errorf("write artist %s: %w", c.Name, err)
	}
	if c.MBID == "" {
		return artist, nil
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM artists WHERE mb_artist_id = ?`, c.MBID).Scan(&artist); err != nil {
		return id.ID{}, fmt.Errorf("read artist %s: %w", c.MBID, err)
	}
	return artist, nil
}

// jsonList is list as the JSON text a column stores, or nil, which
// stores NULL, for an empty one.
func jsonList[T any](list []T) (any, error) {
	if len(list) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("encode %T: %w", list, err)
	}
	return string(b), nil
}
