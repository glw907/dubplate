package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// TestPickAgainForEveryAlbum: a changed list reaches every album, and
// only an album whose pick changed is written. Fixture state: a style
// added to the list after the albums took their genres, which an album's
// names reach, and the tag of another in a private collection.
//
// Mutation: write-every-album, an album whose pick is the same is
// written too.
func TestPickAgainForEveryAlbum(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	library, shelf := plantCollection(t, h, owner, "library"), plantCollection(t, h, owner, "shelf")
	albums := []struct {
		id         id.ID
		coll       id.ID
		names      []string
		tag        string
		start, end []string
	}{
		{id.ID{15: 1}, library, []string{"zamrock", "rock"}, "", []string{"Rock"}, []string{"Rock", "Zamrock"}},
		{id.ID{15: 2}, library, []string{"jazz"}, "Zamrock", []string{"Jazz"}, []string{"Jazz"}},
		{id.ID{15: 3}, shelf, nil, "Zamrock", nil, []string{"Rock", "Zamrock"}},
		{id.ID{15: 4}, library, nil, "", nil, nil},
		{id.ID{15: 5}, library, []string{"trip hop"}, "", []string{"Electronic", "Trip Hop"}, []string{"Electronic", "Trip Hop"}},
	}
	for i, al := range albums {
		dir := fmt.Sprintf("Album %d", i)
		names := &musicbrainz.Genres{}
		for _, name := range al.names {
			names.Album = append(names.Album, musicbrainz.GenreCount{Name: name, Count: 1})
		}
		a := Album{ID: al.id, Collection: al.coll, Submission: plantSubmission(t, h, owner, al.coll), User: identity.UserID(owner),
			Source: "bought", AlbumKey: bytes.Repeat([]byte{byte(i + 1)}, 32), RelDir: dir, Title: dir, Artist: "Artist",
			DiscTotal: 1, Genres: names}
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			if err := AddAlbum(ctx, tx, a, 1); err != nil {
				return err
			}
			if err := AddTrack(ctx, tx, a, Track{ID: id.New(), RelPath: dir + "/1.flac", Disc: 1, Track: 1, Title: "Track", Artist: "Artist",
				Genre: al.tag, AudioKey: bytes.Repeat([]byte{1}, 16), FileHash: bytes.Repeat([]byte{1}, 32)}); err != nil {
				return err
			}
			return FillGenres(ctx, tx, a.ID)
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := albumGenres(t, h, al.id); !slices.Equal(got, al.start) {
			t.Fatalf("%s starts with %q, want %q", dir, got, al.start)
		}
	}

	var changed []id.ID
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, stmt := range []string{
			`UPDATE collections SET visibility = 'private' WHERE name = 'shelf'`,
			`INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked) VALUES (768, 'Zamrock', 'zamrock', 14, 1)`,
			`INSERT INTO genre_names (name_key, genre_id) VALUES ('zamrock', 768)`,
			`CREATE TABLE written (album_id BLOB)`,
			`CREATE TRIGGER note_insert AFTER INSERT ON album_genres BEGIN INSERT INTO written VALUES (NEW.album_id); END`,
			`CREATE TRIGGER note_delete AFTER DELETE ON album_genres BEGIN INSERT INTO written VALUES (OLD.album_id); END`,
		} {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
		var err error
		changed, err = refillEveryAlbum(ctx, tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []id.ID{{15: 1}, {15: 3}}
	if !slices.Equal(changed, want) {
		t.Errorf("the albums changed are %v, want %v", changed, want)
	}
	written, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (id.ID, error) {
		var album id.ID
		return album, rows.Scan(&album)
	}, `SELECT DISTINCT album_id FROM written ORDER BY album_id`)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(written, want) {
		t.Errorf("the albums written are %v, want %v", written, want)
	}
	for _, al := range albums {
		if got := albumGenres(t, h, al.id); !slices.Equal(got, al.end) {
			t.Errorf("album %v ends with %q, want %q", al.id, got, al.end)
		}
	}
}
