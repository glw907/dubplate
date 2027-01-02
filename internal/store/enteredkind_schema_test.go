package store

import (
	"context"
	"slices"
	"testing"
)

// TestEnteredKindSchema proves migration 0027's rules: a submission made
// before it has no entered kind, and the column takes the eleven kinds a
// member can give and no other value. Fixture state: a store at version
// 26 holding memberStateWorld, whose submission is 5f5f....
//
// Mutation: the check also takes song.
func TestEnteredKindSchema(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 26)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 26: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, memberStateWorld); err != nil {
		t.Fatalf("plant the world: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}

	stored := func() []string {
		t.Helper()
		return queryStrings(t, h.write, `SELECT coalesce(entered_kind, 'NULL') FROM submissions
			WHERE id = x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f'`)
	}
	if got := stored(); !slices.Equal(got, []string{"NULL"}) {
		t.Errorf("the submission held before the migration reads %q, want NULL", got)
	}

	const refused = "CHECK constraint failed: entered_kind"
	for _, tc := range []struct {
		value string
		// want is part of the refusal's text, empty when the value is
		// taken.
		want string
	}{
		{value: "album"}, {value: "ep"}, {value: "single"}, {value: "live"}, {value: "compilation"}, {value: "mixtape"},
		{value: "dj_mix"}, {value: "soundtrack"}, {value: "remixes"}, {value: "demo"}, {value: "spoken_word"},
		{value: "song", want: refused},
		{value: "polka", want: refused},
		{value: "", want: refused},
	} {
		t.Run("kind "+tc.value, func(t *testing.T) {
			before := stored()
			_, err := h.write.ExecContext(ctx, `UPDATE submissions SET entered_kind = ?
				WHERE id = x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f'`, tc.value)
			if tc.want != "" {
				assertErrNames(t, err, tc.want)
				if got := stored(); !slices.Equal(got, before) {
					t.Errorf("a refused kind left %q, want %q", got, before)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s is refused: %v", tc.value, err)
			}
			if got := stored(); !slices.Equal(got, []string{tc.value}) {
				t.Errorf("stored %q, want %s", got, tc.value)
			}
		})
	}
	if _, err := h.write.ExecContext(ctx, `UPDATE submissions SET entered_kind = NULL`); err != nil {
		t.Errorf("no kind is refused: %v", err)
	}
}
