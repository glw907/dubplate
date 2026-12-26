package catalog

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// TestSearchFollowsRename proves the search index follows a changed
// album title, track title, and artist name: a search for the old name
// finds nothing, and one for the new name finds the row once. Fixture
// states: one album with one track by one artist, each found by its
// name, then the same three rows renamed in place, then the two titles'
// sort keys changed alone. A second album is never renamed, and its
// entry must not move.
//
// Mutation: search_index triggers that fire on an insert alone.
func TestSearchFollowsRename(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "library")
	album, track, kept := id.New(), id.New(), id.New()
	artist := Credit{Name: "The Upsetters", SortName: "Upsetters, The", SortKey: "upsetters, the"}
	admit := func(albumID id.ID, title, key string, tracks ...Track) {
		t.Helper()
		sub := plantSubmission(t, h, owner, coll)
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			a := Album{ID: albumID, Collection: coll, Submission: sub, User: identity.UserID(owner), Source: "bought",
				AlbumKey: bytes.Repeat([]byte{albumID[15]}, 32), RelDir: title, Title: title, Artist: "The Upsetters",
				TitleSortKey: key, ArtistSortKey: "upsetters, the", DiscTotal: 1, Artists: []Credit{artist}}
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
	admit(album, "Super Ape", "super ape", Track{ID: track, RelPath: "Super Ape/01.flac", Disc: 1, Track: 1,
		Title: "Zion's Blood", Artist: "The Upsetters", TitleSortKey: "zion's blood", Artists: []Credit{artist},
		AudioKey: bytes.Repeat([]byte{1}, 16), FileHash: bytes.Repeat([]byte{1}, 32), Size: 1, SampleRate: 44100,
		BitsPerSample: 16, Channels: 2, Samples: 44100})
	admit(kept, "Blackboard Jungle", "blackboard jungle")

	exec := func(query string, args ...any) {
		t.Helper()
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, query, args...)
			return err
		})
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	find := func(text string) (albums, songs, artists []string) {
		t.Helper()
		page := Page{Count: 10}
		found, err := Search(deadline(t), h, Viewer(""), SearchQuery{Text: text, Artists: page, Albums: page, Songs: page})
		if err != nil {
			t.Fatalf("search %q: %v", text, err)
		}
		for _, a := range found.Albums {
			albums = append(albums, a.ID.String())
		}
		for _, s := range found.Songs {
			songs = append(songs, s.ID.String())
		}
		for _, a := range found.Artists {
			artists = append(artists, a.Name)
		}
		return albums, songs, artists
	}
	check := func(text string, wantAlbums, wantSongs []string) {
		t.Helper()
		albums, songs, _ := find(text)
		if !slices.Equal(albums, wantAlbums) || !slices.Equal(songs, wantSongs) {
			t.Errorf("search %q = albums %q, songs %q; want albums %q, songs %q", text, albums, songs, wantAlbums, wantSongs)
		}
	}
	// An artist's name also finds the albums that credit them, so this
	// reads the artists alone.
	checkArtists := func(text string, want []string) {
		t.Helper()
		if _, _, artists := find(text); !slices.Equal(artists, want) {
			t.Errorf("search %q = artists %q, want %q", text, artists, want)
		}
	}
	oneAlbum, oneSong := []string{album.String()}, []string{track.String()}

	check("super", oneAlbum, nil)
	check("zion", nil, oneSong)
	checkArtists("upsetters", []string{"The Upsetters"})
	if t.Failed() {
		t.Fatal("the names as admitted are not found, so no rename can be read")
	}

	exec(`UPDATE albums SET title = 'Scratch the Magnificent', title_sort_key = 'scratch the magnificent' WHERE id = ?`, album)
	exec(`UPDATE tracks SET title = 'Croaking Lizard', title_sort_key = 'croaking lizard' WHERE id = ?`, track)
	exec(`UPDATE artists SET name = 'Lee Perry', sort_name = 'Perry, Lee', sort_key = 'perry, lee' WHERE name = 'The Upsetters'`)

	check("super", nil, nil)
	check("zion", nil, nil)
	checkArtists("upsetters", nil)
	check("magnificent", oneAlbum, nil)
	check("lizard", nil, oneSong)
	checkArtists("perry", []string{"Lee Perry"})
	check("jungle", []string{kept.String()}, nil)

	// The sort key alone changes: the index holds the new one.
	exec(`UPDATE albums SET title_sort_key = 'magnificent scratch' WHERE id = ?`, album)
	exec(`UPDATE tracks SET title_sort_key = 'lizard croaking' WHERE id = ?`, track)
	var artistID id.ID
	if err := h.QueryRow(deadline(t), `SELECT id FROM artists`).Scan(&artistID); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"album " + kept.String() + " blackboard jungle | Blackboard Jungle",
		"album " + album.String() + " magnificent scratch | Scratch the Magnificent",
		"artist " + artistID.String() + " perry, lee | Lee Perry",
		"track " + track.String() + " lizard croaking | Croaking Lizard",
	}
	if got := indexEntries(t, h); !slices.Equal(got, want) {
		t.Errorf("index after the renames =\n%q\nwant\n%q", got, want)
	}
}
