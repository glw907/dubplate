package catalog

import (
	"context"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// plantDoneRepair records a done repair of the album in the collection at
// root, whose journal names another directory than the album's row.
func plantDoneRepair(t *testing.T, h *store.Handle, root string) id.ID {
	t.Helper()
	repair := id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		return updateOne(ctx, tx, `INSERT INTO album_repairs (id, album_id, kind, cover_hash, state, from_dir, final_dir, requested_at, at)
			SELECT ?, a.id, 'cover', zeroblob(32), 'done', CAST('Before' AS BLOB), CAST('Then' AS BLOB), 1, 1
			FROM albums a JOIN collections c ON c.id = a.collection_id WHERE c.root_path = ?`, repair, []byte(root))
	})
	if err != nil {
		t.Fatalf("plant a repair: %v", err)
	}
	return repair
}

// TestRepairPlace: a repair's album is where its row says now, with no
// other album's tracks. Fixture state: two collections of one album
// each, under the same directory name.
func TestRepairPlace(t *testing.T) {
	for _, tt := range []struct {
		name       string
		rels, want []string
	}{
		{name: "no tracks"},
		{
			name: "two tracks, one name not UTF-8",
			rels: []string{"Artist/Album/02 caf\xe9.flac", "Artist/Album/CD 1/01 One.flac"},
			want: []string{"lib/Artist/Album/02 caf\xe9.flac", "lib/Artist/Album/CD 1/01 One.flac"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := openStore(t)
			plantTracks(t, h, "lib", tt.rels...)
			plantTracks(t, h, "other", "Artist/Album/01 Another.flac")

			got, err := RepairPlace(deadline(t), h, plantDoneRepair(t, h, "lib"))
			if err != nil {
				t.Fatal(err)
			}
			if got.State != "done" || got.Dir != "lib/Artist/Album" {
				t.Errorf("the repair is %q and its album at %q, want %q at %q", got.State, got.Dir, "done", "lib/Artist/Album")
			}
			if !slices.Equal(got.Tracks, tt.want) {
				t.Errorf("its tracks = %q, want %q", got.Tracks, tt.want)
			}
		})
	}

	t.Run("no such repair", func(t *testing.T) {
		if _, err := RepairPlace(deadline(t), openStore(t), id.New()); err == nil {
			t.Error("a repair the journal doesn't hold has a place, want an error")
		}
	})
}
