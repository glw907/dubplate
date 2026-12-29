package pictures

import (
	"bytes"
	"context"
	"encoding/hex"
	"image/color"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// storeSolid stores a solid picture of color c and returns its hash.
func (f *fillFixture) storeSolid(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	n, err := normalize(t.Context(), solid(t, 800, 800, c))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.writeFile(n); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err = f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := f.s.insertPicture(ctx, tx, n)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n.hash[:]
}

// admitted plants one album row in collection coll, added by member,
// whose files carry the picture cover names. n tells its key and its
// folder from every other's.
func (f *fillFixture) admitted(t *testing.T, coll, member id.ID, n byte, cover []byte) {
	t.Helper()
	sub := id.New()
	exec(t, f.h, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		declared_bytes, reserved_bytes, created_at, updated_at)
		VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 1, 1, 1, 1)`, sub, member, coll)
	f.albumRow(t, coll, sub, member, n, cover)
}

// albumRow plants the album row of submission sub, as admitted does.
func (f *fillFixture) albumRow(t *testing.T, coll, sub, member id.ID, n byte, cover []byte) id.ID {
	t.Helper()
	album := id.New()
	exec(t, f.h, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
		title_sort_key, artist_sort_key, disc_total, admitted_at, cover_hash)
		VALUES (?, ?, ?, 'album', ?, 'own_recording', ?, ?, 'Album', 'Artist', 'album', 'artist', 1, 1, ?)`,
		album, coll, sub, member, bytes.Repeat([]byte{n}, 32), []byte{'a' + n}, cover)
	return album
}

// TestCoverVisibility proves the stored-picture route refuses a cover
// whose albums all sit in collections the viewer cannot see, an admin
// included, and answers every other picture as before. Fixture state:
// member a's private collection and the group library, and five stored
// pictures: the cover of one album on a's shelf, a cover an album on
// a's shelf and one in the library share, the cover of an album on a's
// shelf that is also an artist's kept photo, an artist's kept photo
// alone, and a picture no row names.
func TestCoverVisibility(t *testing.T) {
	f := newFillFixture(t)
	shelf := id.New()
	exec(t, f.h, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'Shelf', ?, ?, 'private', 'server')`, shelf, []byte("shelf"), f.a)
	private, shared := f.storeSolid(t, red), f.storeSolid(t, blue)
	both, photo, loose := f.storeSolid(t, green), f.storeSolid(t, yellow), f.storeSolid(t, color.RGBA{R: 120, B: 120, A: 255})
	f.admitted(t, shelf, f.a, 1, private)
	f.admitted(t, shelf, f.a, 2, shared)
	f.admitted(t, f.collection, f.b, 3, shared)
	f.admitted(t, shelf, f.a, 4, both)
	for i, hash := range [][]byte{both, photo} {
		exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, picture_id, state, source, updated_at)
			SELECT ?, ?, 'Artist', (SELECT id FROM submissions LIMIT 1), p.id, 'found', 'upload', 1 FROM pictures p WHERE p.hash = ?`,
			id.New(), trackArtist(i+1), hash)
	}

	get := func(ctx context.Context, hash []byte) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f.s.Handler("/dubplate").ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet,
			"/dubplate/pictures/"+hex.EncodeToString(hash)+".jpg", nil))
		return rec
	}
	owner := WithViewer(t.Context(), Viewer{UserID: identity.UserID(f.a)})
	other := WithViewer(t.Context(), Viewer{UserID: identity.UserID(f.b)})
	admin := WithViewer(t.Context(), Viewer{UserID: identity.UserID(f.b), Admin: true})
	for _, tt := range []struct {
		name string
		ctx  context.Context
		hash []byte
		want int
	}{
		{"a private album's cover to its owner", owner, private, http.StatusOK},
		{"a private album's cover to another member", other, private, http.StatusNotFound},
		{"a private album's cover to an admin", admin, private, http.StatusNotFound},
		{"a private album's cover to no viewer", t.Context(), private, http.StatusNotFound},
		{"a cover a library album shares", other, shared, http.StatusOK},
		{"a private album's cover that is an artist's photo", other, both, http.StatusOK},
		{"an artist's photo", other, photo, http.StatusOK},
		{"a picture no album carries", other, loose, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(tt.ctx, tt.hash)
			if rec.Code != tt.want {
				t.Errorf("GET = %d, want %d", rec.Code, tt.want)
			}
			// A kept 404 would hide the cover from its owner.
			if cache := rec.Header().Get("Cache-Control"); rec.Code == http.StatusNotFound && cache != "no-store" {
				t.Errorf("Cache-Control of the 404 = %q, want no-store", cache)
			}
		})
	}
}
