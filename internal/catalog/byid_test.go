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

// plantPrivateCollection inserts a private collection at root that
// owner owns.
func plantPrivateCollection(t *testing.T, h *store.Handle, owner []byte, root string) id.ID {
	t.Helper()
	coll := id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, ?, ?, ?, 'private', 'server')`, coll, root, []byte(root), owner)
		return err
	})
	if err != nil {
		t.Fatalf("plant private collection: %v", err)
	}
	return coll
}

// plantCreditedTrack adds an album at dir in coll through AddAlbum,
// credited to one artist named artist, with one track through AddTrack,
// and returns the album, its track, and the artist's row.
func plantCreditedTrack(t *testing.T, h *store.Handle, owner []byte, coll id.ID, dir, artist string) (album, track, credited id.ID) {
	t.Helper()
	credit := Credit{Name: artist, SortName: artist, SortKey: SortKey(artist, "", nil)}
	album = addCredited(t, h, owner, coll, dir, artist, []Credit{credit})
	track = id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		return AddTrack(ctx, tx, Album{ID: album, Collection: coll, User: identity.UserID(owner)}, Track{
			ID: track, RelPath: dir + "/01.flac", Disc: 1, Track: 1, Title: dir, Artist: artist,
			TitleSortKey: SortKey(dir, "", nil), AudioKey: bytes.Repeat([]byte{track[0]}, 16),
			FileHash: bytes.Repeat([]byte{track[0]}, 32), Size: 1, SampleRate: 44100, BitsPerSample: 16,
			Channels: 2, Samples: 44100,
		})
	})
	if err != nil {
		t.Fatalf("add track %s: %v", dir, err)
	}
	credited, _, _, _ = albumArtist(t, h, album)
	return album, track, credited
}

// TestReadsByID proves SongsByID, AlbumsByID, and ArtistsByID answer in
// the order asked and leave out an id the viewer cannot see, or that
// names nothing. Fixture state: a viewer, and another member who owns a
// private collection; three albums of one track each, every album
// credited to an artist of its own: c and a in the group collection,
// and b in the other member's private one. Each read is asked for
// [c a b unknown].
//
// Mutation: visibility dropped from SongsByID.
func TestReadsByID(t *testing.T) {
	h := openStore(t)
	viewer := insertUser(t, h, userSpec{createdAt: 1})
	other := insertUser(t, h, userSpec{createdAt: 2})
	group := plantCollection(t, h, viewer, "group")
	private := plantPrivateCollection(t, h, other, "private")

	albumC, songC, artistC := plantCreditedTrack(t, h, viewer, group, "C", "Artist C")
	albumA, songA, artistA := plantCreditedTrack(t, h, other, group, "A", "Artist A")
	albumB, songB, artistB := plantCreditedTrack(t, h, other, private, "B", "Artist B")
	unknown := id.New()
	v := Viewer(id.ID(viewer).String())

	t.Run("songs", func(t *testing.T) {
		got, err := SongsByID(deadline(t), h, v, []id.ID{songC, songA, songB, unknown})
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]id.ID, len(got))
		for i, s := range got {
			ids[i] = s.ID
		}
		if want := []id.ID{songC, songA}; !slices.Equal(ids, want) {
			t.Errorf("SongsByID = %v, want %v", ids, want)
		}
		if len(got) == 2 && (got[0].Title != "C" || got[0].Album != albumC || got[1].Title != "A") {
			t.Errorf("songs read as %q on %v and %q, want C on %v and A", got[0].Title, got[0].Album, got[1].Title, albumC)
		}
	})

	t.Run("albums", func(t *testing.T) {
		got, err := AlbumsByID(deadline(t), h, v, []id.ID{albumC, albumA, albumB, unknown})
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]id.ID, len(got))
		for i, a := range got {
			ids[i] = a.ID
		}
		if want := []id.ID{albumC, albumA}; !slices.Equal(ids, want) {
			t.Errorf("AlbumsByID = %v, want %v", ids, want)
		}
		if len(got) == 2 && (got[0].Title != "C" || got[0].SongCount != 1 || got[1].Title != "A") {
			t.Errorf("albums read as %q with %d songs and %q, want C with 1 and A", got[0].Title, got[0].SongCount, got[1].Title)
		}
	})

	t.Run("artists", func(t *testing.T) {
		got, err := ArtistsByID(deadline(t), h, v, []id.ID{artistC, artistA, artistB, unknown})
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]id.ID, len(got))
		for i, a := range got {
			ids[i] = a.ID
		}
		if want := []id.ID{artistC, artistA}; !slices.Equal(ids, want) {
			t.Errorf("ArtistsByID = %v, want %v", ids, want)
		}
		if len(got) == 2 && (got[0].Name != "Artist C" || got[0].AlbumCount != 1 || got[1].Name != "Artist A") {
			t.Errorf("artists read as %q with %d albums and %q, want Artist C with 1 and Artist A",
				got[0].Name, got[0].AlbumCount, got[1].Name)
		}
	})

	t.Run("the owner of the private collection", func(t *testing.T) {
		got, err := SongsByID(deadline(t), h, Viewer(id.ID(other).String()), []id.ID{songB, songC})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != songB || got[1].ID != songC {
			t.Errorf("SongsByID for the owner = %d songs, want [B C]", len(got))
		}
	})

	t.Run("more ids than one statement binds", func(t *testing.T) {
		ids := []id.ID{songA}
		for range 1200 {
			ids = append(ids, id.New())
		}
		ids = append(ids, songB, songC)
		got, err := SongsByID(deadline(t), h, v, ids)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].ID != songA || got[1].ID != songC {
			t.Errorf("SongsByID over 1203 ids = %d songs, want [A C]", len(got))
		}
	})

	t.Run("no ids", func(t *testing.T) {
		got, err := SongsByID(deadline(t), h, v, nil)
		if err != nil || len(got) != 0 {
			t.Errorf("SongsByID(nil) = %d songs, %v; want none and no error", len(got), err)
		}
	})
}
