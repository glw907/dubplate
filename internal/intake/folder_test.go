package intake

import (
	"context"
	"errors"
	"testing"

	"github.com/glw907/dubplate/internal/store"
)

// TestRunRowsAreNoMembersToActOn proves the member a folder-admit run
// names cannot retry, cancel, or route to Unlisted music a run's
// submission held for a member, though its row names them (record
// 0074). Fixture state: one pushed-back submission of member m, marked
// as a run's by its job id.
//
// Mutation: ownedState reads a run's row (each action succeeds).
func TestRunRowsAreNoMembersToActOn(t *testing.T) {
	h, s := newTestSubmissions(t)
	m := member(t, h)
	pushed := inState(t, s, m, statePushedBack, 10, 20)
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET job_id = x'90909090909090909090909090909090' WHERE id = ?`, pushed.id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for name, act := range map[string]func() error{
		"retry":          func() error { return s.retry(deadline(t), m, pushed.id) },
		"cancel":         func() error { return s.cancel(deadline(t), m, pushed.id) },
		"route_unlisted": func() error { return s.routeUnlisted(deadline(t), m, pushed.id, entered{artist: "A", album: "B"}) },
	} {
		if err := act(); !errors.Is(err, errNotFound) {
			t.Errorf("%s of a run's row = %v, want errNotFound", name, err)
		}
	}
	if got := stateOf(t, h, pushed.id); got != "pushed_back" {
		t.Errorf("the run's row = %q, want it left pushed_back", got)
	}
}
