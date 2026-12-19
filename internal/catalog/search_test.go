package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// indexEntries reads the search index as "kind ref sort_key | name"
// lines, in that order.
func indexEntries(t *testing.T, h *store.Handle) []string {
	t.Helper()
	got, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (string, error) {
		var kind, key, name string
		var ref id.ID
		err := rows.Scan(&kind, &ref, &key, &name)
		return kind + " " + ref.String() + " " + key + " | " + name, err
	}, `SELECT kind, ref, sort_key, name FROM search_index ORDER BY kind, sort_key`)
	if err != nil {
		t.Fatalf("read the search index: %v", err)
	}
	return got
}

// TestSearchIndexFollowsAdmission proves admission enters every
// artist, album, and track it writes in the search index, in its own
// transaction, and that a search finds them by it. Fixture states: an
// empty store, then one matched album crediting John Coltrane with a
// track crediting Paul Chambers, then a second album crediting John
// Coltrane again, whose artist row is reused and so not entered twice.
//
// Mutation: the tracks trigger dropped from migration 0018.
func TestSearchIndexFollowsAdmission(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "library")
	if got := indexEntries(t, h); len(got) != 0 {
		t.Fatalf("an empty store's index = %q, want none", got)
	}

	coltrane := Credit{MBID: "b625448e-bf4a-41c3-a421-72ad46cdb831", Name: "John Coltrane",
		SortName: "Coltrane, John", SortKey: "coltrane, john"}
	chambers := Credit{Name: "Paul Chambers", SortName: "Chambers, Paul", SortKey: "chambers, paul"}
	album, track, second := id.New(), id.New(), id.New()
	admit := func(albumID id.ID, title string, tracks []Track) {
		t.Helper()
		sub := plantSubmission(t, h, owner, coll)
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			a := Album{ID: albumID, Collection: coll, Submission: sub, User: identity.UserID(owner), Source: "bought",
				AlbumKey: bytes.Repeat([]byte{albumID[0]}, 32), RelDir: title, Title: title, Artist: "John Coltrane",
				TitleSortKey: SortKey(title, "", nil), ArtistSortKey: "coltrane, john", DiscTotal: 1,
				Artists: []Credit{coltrane}}
			if err := AddAlbum(ctx, tx, a, 1); err != nil {
				return err
			}
			for _, tr := range tracks {
				if err := AddTrack(ctx, tx, a, tr); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("admit %s: %v", title, err)
		}
	}
	admit(album, "Blue Train", []Track{{ID: track, RelPath: "Blue Train/02.flac", Disc: 1, Track: 2,
		Title: "Moment's Notice", Artist: "Paul Chambers", TitleSortKey: "moment's notice",
		Artists: []Credit{chambers}, AudioKey: bytes.Repeat([]byte{1}, 16), FileHash: bytes.Repeat([]byte{1}, 32),
		Size: 1, SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 44100}})
	admit(second, "Giant Steps", nil)

	var coltraneID, chambersID id.ID
	if err := h.QueryRow(deadline(t), `SELECT id FROM artists WHERE name = 'John Coltrane'`).Scan(&coltraneID); err != nil {
		t.Fatal(err)
	}
	if err := h.QueryRow(deadline(t), `SELECT id FROM artists WHERE name = 'Paul Chambers'`).Scan(&chambersID); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"album " + album.String() + " blue train | Blue Train",
		"album " + second.String() + " giant steps | Giant Steps",
		"artist " + chambersID.String() + " chambers, paul | Paul Chambers",
		"artist " + coltraneID.String() + " coltrane, john | John Coltrane",
		"track " + track.String() + " moment's notice | Moment's Notice",
	}
	if got := indexEntries(t, h); !slices.Equal(got, want) {
		t.Errorf("index after admission =\n%q\nwant\n%q", got, want)
	}

	found, err := Search(deadline(t), h, Viewer(""), SearchQuery{Text: "notice", Songs: Page{Count: 10}})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(found.Songs) != 1 || found.Songs[0].ID != track {
		t.Errorf("a search for notice found %v, want the track %s", found.Songs, track)
	}
}
