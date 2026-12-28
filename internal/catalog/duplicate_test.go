package catalog

import (
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

func TestReleaseHeld(t *testing.T) {
	const (
		held     = "aaaaaaaa-0000-4000-8000-000000000001"
		coming   = "aaaaaaaa-0000-4000-8000-000000000002"
		unlisted = "aaaaaaaa-0000-4000-8000-000000000003"
		absent   = "aaaaaaaa-0000-4000-8000-000000000004"
	)
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	route := func(r Route) id.ID {
		coll, err := routeCollectionOnce(t, h, r)
		if err != nil {
			t.Fatal(err)
		}
		return coll
	}
	library, apart := route(RouteDefault), route(RouteUnlisted)
	album, apartAlbum := id.New(), id.New()
	plantAlbumAt(t, h, owner, library, album, "Artist/Held")
	plantAlbumAt(t, h, owner, apart, apartAlbum, "Artist/Unlisted")
	upload := plantSubmission(t, h, owner, library)
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE albums SET mb_release_id = CASE id WHEN ? THEN ? ELSE ? END`, album, held, unlisted); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE submissions SET mb_release_id = ? WHERE id = ?`, coming, upload)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		collection id.ID
		release    string
		except     id.ID
		states     []string
		want       bool
	}{
		{name: "an album of the Library's", collection: library, release: held, want: true},
		{name: "the album passed over", collection: library, release: held, except: album},
		{name: "another album passed over", collection: library, release: held, except: apartAlbum, want: true},
		{name: "a release nothing holds", collection: library, release: absent, states: []string{"accepted"}},
		{name: "an upload in a state asked for", collection: library, release: coming, states: []string{"admitted", "accepted"}, want: true},
		{name: "an upload in another state", collection: library, release: coming, states: []string{"admitted"}},
		{name: "an upload with no state asked for", collection: library, release: coming},
		{name: "Unlisted counts the Library's albums", collection: apart, release: held, want: true},
		{name: "the Library leaves Unlisted's out", collection: library, release: unlisted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReleaseHeld(deadline(t), h, tt.collection, tt.release, tt.except, tt.states...)
			if err != nil || got != tt.want {
				t.Errorf("ReleaseHeld = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}
