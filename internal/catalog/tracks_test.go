package catalog

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// plantTracks inserts a collection at root holding one album with a
// track at each of rels, each bound as the bytes it holds.
func plantTracks(t *testing.T, h *store.Handle, root string, rels ...string) {
	t.Helper()
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		coll, album := id.New(), id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, ?, ?, ?, 'group', 'server')`, coll, root, []byte(root), owner); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, created_at, updated_at) VALUES (?, ?, 1, 1)`, album, coll); err != nil {
			return err
		}
		for _, rel := range rels {
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, created_at, updated_at)
				VALUES (?, ?, ?, ?, 1, 1)`, id.New(), album, coll, []byte(rel)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant tracks: %v", err)
	}
}

func TestTrackReads(t *testing.T) {
	tests := []struct {
		name      string
		rels      []string
		wantPaths []string
	}{
		{name: "no tracks"},
		{
			name:      "two tracks, one name not UTF-8",
			rels:      []string{"Artist/Album/01 One.flac", "Artist/Album/02 caf\xe9.flac"},
			wantPaths: []string{"lib/Artist/Album/01 One.flac", "lib/Artist/Album/02 caf\xe9.flac"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openStore(t)
			plantTracks(t, h, "lib", tt.rels...)

			paths, err := TrackPaths(deadline(t), h)
			if err != nil {
				t.Fatalf("TrackPaths: %v", err)
			}
			if got := slices.Sorted(maps.Keys(paths)); !slices.Equal(got, tt.wantPaths) {
				t.Errorf("TrackPaths = %q, want %q", got, tt.wantPaths)
			}
			n, err := TrackCount(deadline(t), h)
			if err != nil {
				t.Fatalf("TrackCount: %v", err)
			}
			if n != len(tt.wantPaths) {
				t.Errorf("TrackCount = %d, want %d", n, len(tt.wantPaths))
			}
		})
	}
}
