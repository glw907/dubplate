package store

import (
	"context"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// The ids below are migration 0010's fixture
// (testdata/fixtures/0010_picture_walks.sql).
const (
	walksFixtureMember = "x'7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c7c'"
	walksFixtureAlbum  = "x'9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c9c'"
)

// TestSchemaPictureWalksHoldTheirShape proves each picture table's walk
// record keeps its shape: a try is scheduled only for a row with failed
// walks, tries is never negative, and a plan is never empty. A row that
// used its tries and rests, with tries and no next try, is admitted.
//
// Mutation: next_try_at's CHECK is dropped, so the try with no failed
// walk is admitted and that subtest fails.
func TestSchemaPictureWalksHoldTheirShape(t *testing.T) {
	inserts := map[string]string{
		"covers": `INSERT INTO covers (id, mb_release_id, submission_id, user_id, state, tries, next_try_at, walked_plan, updated_at)
			VALUES (?, 'f0e1d2c3-b4a5-4697-8889-7a6b5c4d3e2f', ` + walksFixtureAlbum + `, ` + walksFixtureMember + `, 'none', ?, ?, ?, 1)`,
		"artist_photos": `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, tries, next_try_at, walked_plan, updated_at)
			VALUES (?, 'f0e1d2c3-b4a5-4697-8889-7a6b5c4d3e2f', 'Adrian Utley', ` + walksFixtureAlbum + `, ` + walksFixtureMember + `, 'none', ?, ?, ?, 1)`,
	}
	tests := []struct {
		name  string
		tries any
		next  any
		plan  any
		ok    bool
	}{
		{name: "a try with no failed walk", tries: 0, next: 5, plan: "abc"},
		{name: "negative tries", tries: -1, next: nil, plan: "abc"},
		{name: "an empty plan", tries: 0, next: nil, plan: ""},
		{name: "a scheduled try", tries: 3, next: 5, plan: "abc", ok: true},
		{name: "a resting row", tries: 9, next: nil, plan: "abc", ok: true},
		{name: "a row no walk has recorded", tries: 0, next: nil, plan: nil, ok: true},
	}
	for table, insert := range inserts {
		for _, tt := range tests {
			t.Run(table+"/"+tt.name, func(t *testing.T) {
				_, h := fullyMigratedStore(t)
				_, err := h.write.ExecContext(context.Background(), insert, id.New(), tt.tries, tt.next, tt.plan)
				if tt.ok {
					if err != nil {
						t.Fatalf("insert = %v, want it admitted", err)
					}
					return
				}
				assertErrNames(t, err, "CHECK constraint failed")
				if code := sqliteCode(err); code != sqliteCheckCode {
					t.Errorf("code = %d, want %d", code, sqliteCheckCode)
				}
			})
		}
	}
}
