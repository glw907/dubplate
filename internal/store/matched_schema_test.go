package store

import (
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// TestSchemaOneAlbumForARelease proves migration 0013's release index: a
// second album of fixture album c2c2...'s release in its collection is
// refused, while one in another collection, and two with no release, are
// admitted. Each insert differs from the fixture album in its id, its
// submission, its directory, and its album key, so only the release
// index can refuse it.
//
// Mutation: the index drops collection_id (the other collection's album
// is refused).
func TestSchemaOneAlbumForARelease(t *testing.T) {
	const fixtureRelease = "'11111111-1111-4111-8111-111111111111'"
	tests := []struct {
		name, collection, release string
		ok                        bool
	}{
		{"the same release in the same collection", "x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1'", fixtureRelease, false},
		{"the same release in another collection", "x'b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2'", fixtureRelease, true},
		{"no release", "x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1'", "NULL", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			ctx := context.Background()
			if _, err := h.write.ExecContext(ctx, `INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (x'b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2', 'Other', CAST('other' AS BLOB),
				x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server')`); err != nil {
				t.Fatal(err)
			}
			insert := func() error {
				_, err := h.write.ExecContext(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source,
					album_key, rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at, mb_release_id)
					VALUES (?, `+tt.collection+`, x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', 'track', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1',
					'bought', randomblob(32), ?, 'T', 'A', 't', 'a', 1, 1, `+tt.release+`)`, id.New(), []byte("d/"+id.New().String()))
				return err
			}
			err := insert()
			if tt.ok {
				if err != nil {
					t.Fatalf("insert = %v, want it admitted", err)
				}
				if tt.release == "NULL" {
					if err := insert(); err != nil {
						t.Errorf("a second album with no release = %v, want it admitted", err)
					}
				}
				return
			}
			if code := sqliteCode(err); code != sqliteUniqueCode {
				t.Errorf("insert = %v, code %d, want refused with %d", err, code, sqliteUniqueCode)
			}
		})
	}
}
