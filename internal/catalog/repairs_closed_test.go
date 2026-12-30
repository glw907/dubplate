package catalog

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// TestClosedRepairs: the done and refused repairs are listed in order of
// id, and one in any other state is not. Fixture state: two done repairs,
// two refused, and one that moves through each unfinished state.
func TestClosedRepairs(t *testing.T) {
	h := openStore(t)
	plantTracks(t, h, "lib", "Artist/Album/01 One.flac")
	if got, err := ClosedRepairs(deadline(t), h); err != nil || len(got) != 0 {
		t.Fatalf("with no repair, ClosedRepairs = %v, %v; want none", got, err)
	}

	setState := func(repair id.ID, state string) {
		t.Helper()
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			return updateOne(ctx, tx, `UPDATE album_repairs
				SET state = ?, build_dir = CAST('Build' AS BLOB), built = '[]' WHERE id = ?`, state, repair)
		})
		if err != nil {
			t.Fatalf("set a repair %s: %v", state, err)
		}
	}
	want := []id.ID{plantDoneRepair(t, h), plantDoneRepair(t, h), plantDoneRepair(t, h), plantDoneRepair(t, h)}
	setState(want[1], "refused")
	setState(want[3], "refused")
	slices.SortFunc(want, func(a, b id.ID) int { return bytes.Compare(a[:], b[:]) })

	unfinished := plantDoneRepair(t, h)
	for _, state := range []string{"waiting", "building", "open"} {
		setState(unfinished, state)
		got, err := ClosedRepairs(deadline(t), h)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("beside a repair that is %s, ClosedRepairs = %v, want %v", state, got, want)
		}
	}
}
