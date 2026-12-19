package catalog

import (
	"bytes"
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// addCredited adds an album through AddAlbum in coll, crediting
// credits, under the album artist name artist.
func addCredited(t *testing.T, h *store.Handle, owner []byte, coll id.ID, dir, artist string, credits []Credit) id.ID {
	t.Helper()
	album := id.New()
	sub := plantSubmission(t, h, owner, coll)
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		return AddAlbum(ctx, tx, Album{ID: album, Collection: coll, Submission: sub, User: identity.UserID(owner),
			Source: "bought", AlbumKey: bytes.Repeat([]byte{album[0], album[1]}, 16), RelDir: dir, Title: dir,
			Artist: artist, ArtistSortKey: SortKey(artist, "", nil), DiscTotal: 1, Artists: credits}, 1)
	})
	if err != nil {
		t.Fatalf("add album %s: %v", dir, err)
	}
	return album
}

// albumArtist reads the artist row album's first credit names, as its
// id, name, sort name, and sort key.
func albumArtist(t *testing.T, h *store.Handle, album id.ID) (artist id.ID, name, sortName, sortKey string) {
	t.Helper()
	err := h.QueryRow(deadline(t), `SELECT ar.id, ar.name, ar.sort_name, ar.sort_key FROM album_artists aa
		JOIN artists ar ON ar.id = aa.artist_id WHERE aa.album_id = ? AND aa.position = 0`, album).
		Scan(&artist, &name, &sortName, &sortKey)
	if err != nil {
		t.Fatalf("read album %s's artist: %v", album, err)
	}
	return artist, name, sortName, sortKey
}

func countArtists(t *testing.T, h *store.Handle) int {
	t.Helper()
	var n int
	if err := h.QueryRow(deadline(t), `SELECT count(*) FROM artists`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestArtistRows proves every album reaches an artist row, and that an
// artist with no MusicBrainz id is one row for one name and sort name
// (#367). Fixture states: two unlisted albums by one name and a third by
// another, each admitted with no credit; and two matched albums whose
// credit carries no MusicBrainz id, under one name and sort name, beside
// a third under the same name with another sort name.
func TestArtistRows(t *testing.T) {
	t.Run("unlisted albums", func(t *testing.T) {
		h := openStore(t)
		owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
		coll := plantCollection(t, h, owner, "unlisted")
		first := addCredited(t, h, owner, coll, "First", "Night Owls", nil)
		second := addCredited(t, h, owner, coll, "Second", "Night Owls", nil)
		other := addCredited(t, h, owner, coll, "Other", "Day Larks", nil)

		a1, name, sortName, sortKey := albumArtist(t, h, first)
		if name != "Night Owls" || sortName != "Night Owls" || sortKey != "night owls" {
			t.Errorf("the first album's artist = %q, %q, %q; want Night Owls, Night Owls, night owls", name, sortName, sortKey)
		}
		if a2, _, _, _ := albumArtist(t, h, second); a2 != a1 {
			t.Errorf("two unlisted albums by Night Owls credit two artist rows, %s and %s", a1, a2)
		}
		if a3, name, _, _ := albumArtist(t, h, other); a3 == a1 || name != "Day Larks" {
			t.Errorf("the Day Larks album credits %s, %q; want a row of its own", a3, name)
		}
		if n := countArtists(t, h); n != 2 {
			t.Errorf("artists = %d, want 2", n)
		}
	})

	t.Run("credits with no MusicBrainz id", func(t *testing.T) {
		h := openStore(t)
		owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
		coll := plantCollection(t, h, owner, "matched")
		local := Credit{Name: "Local Act", SortName: "Act, Local", SortKey: "act, local"}
		first := addCredited(t, h, owner, coll, "First", "Local Act", []Credit{local})
		second := addCredited(t, h, owner, coll, "Second", "Local Act", []Credit{local})
		resorted := addCredited(t, h, owner, coll, "Third", "Local Act",
			[]Credit{{Name: "Local Act", SortName: "Local Act", SortKey: "local act"}})

		a1, _, _, _ := albumArtist(t, h, first)
		if a2, _, _, _ := albumArtist(t, h, second); a2 != a1 {
			t.Errorf("two credits of Local Act, Act, Local are two rows, %s and %s", a1, a2)
		}
		if a3, _, sortName, _ := albumArtist(t, h, resorted); a3 == a1 || sortName != "Local Act" {
			t.Errorf("the credit sorted as Local Act reuses %s (sort name %q); want a row of its own", a3, sortName)
		}
		if n := countArtists(t, h); n != 2 {
			t.Errorf("artists = %d, want 2", n)
		}
	})
}
