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

// TestArtistAlbumsNoYearLast proves an artist's albums run by original
// year, then by the album's year where it has no original one, with an
// album that has neither last. Fixture state: one artist credited on
// four albums in a group collection, added out of year order, whose
// titles sort in none of the orders a wrong read gives.
//
// Mutation: zero-first, the order by coalesce(a.year, 0).
func TestArtistAlbumsNoYearLast(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{createdAt: 1})
	coll := plantCollection(t, h, owner, "group")

	var artist id.ID
	for i, a := range []struct {
		title              string
		year, originalYear *int
	}{
		{"B 1970", new(1970), nil},
		{"A no year", nil, nil},
		{"D 1965", new(1965), nil},
		{"C 1960, reissued 1990", new(1990), new(1960)},
	} {
		album := Album{ID: id.New(), Collection: coll, Submission: plantSubmission(t, h, owner, coll),
			User: identity.UserID(owner), Source: "bought", AlbumKey: bytes.Repeat([]byte{byte(i + 1)}, 32),
			RelDir: a.title, Title: a.title, TitleSortKey: SortKey(a.title, "", nil), Artist: "Artist",
			ArtistSortKey: SortKey("Artist", "", nil), Year: a.year, OriginalYear: a.originalYear, DiscTotal: 1}
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error { return AddAlbum(ctx, tx, album, 1) })
		if err != nil {
			t.Fatalf("add album %s: %v", a.title, err)
		}
		artist, _, _, _ = albumArtist(t, h, album.ID)
	}

	_, albums, err := ArtistAlbums(deadline(t), h, Viewer(id.ID(owner).String()), artist)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range albums {
		got = append(got, a.Title)
	}
	want := []string{"C 1960, reissued 1990", "D 1965", "B 1970", "A no year"}
	if !slices.Equal(got, want) {
		t.Errorf("ArtistAlbums = %q, want %q", got, want)
	}
}
