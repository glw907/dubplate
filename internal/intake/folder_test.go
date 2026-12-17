package intake

import (
	"context"
	"errors"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/reject"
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

// TestRunReservationHoldsTheFloor proves a run album's space check
// reserves its bytes before the copy, so the floor counts an album whose
// copy has not ended (record 0074). Fixture state: 1000 free bytes, a
// floor of 0, and one 600-byte album reserved and not yet written. A
// second run album and a member's create of 600 bytes each answer
// no_space; the reserved album's own create passes, counting its
// reservation once, and leaves no reservation; then a third album that
// fits the free space left passes.
//
// Mutations: the floor's sum leaves run_reservations out (the second
// album and the member's create pass); createRun counts the album's own
// reservation (its create answers no_space).
func TestRunReservationHoldsTheFloor(t *testing.T) {
	h, s := newTestSubmissions(t)
	m := member(t, h)
	s.freeBytes = func(string) (uint64, error) { return 1000, nil }
	lim := testLimits()
	run := FolderRun{Job: id.New(), Member: m, Folder: "/srv/incoming"}
	first := FolderAlbum{Dir: "A", Files: []FolderFile{{Name: "01.flac", Size: 600}}}
	second := FolderAlbum{Dir: "B", Files: []FolderFile{{Name: "01.flac", Size: 600}}}

	c := createdSubmission{id: id.New(), files: []createdFile{{id: id.New(), path: "01.flac"}}}
	if err := s.reserveRun(deadline(t), run, first, c.id, lim, s.readFree()); err != nil {
		t.Fatalf("reserve the first album: %v", err)
	}
	if n := reservations(t, h); n != 1 {
		t.Fatalf("%d reservations after the first album's check, want 1", n)
	}
	err := s.reserveRun(deadline(t), run, second, id.New(), lim, s.readFree())
	if fr, ok := errors.AsType[*FolderRefusal](refusalOf(err)); !ok || fr.Code != reject.NoSpace {
		t.Errorf("the second album's check = %v, want no_space", err)
	}
	_, err = s.create(deadline(t), m, album(600), lim)
	if lr, ok := errors.AsType[*limitError](err); !ok || lr.code != reject.NoSpace {
		t.Errorf("a member's create = %v, want no_space", err)
	}

	if err := s.createRun(deadline(t), run, first, c, lim, s.readFree()); err != nil {
		t.Fatalf("the first album's create: %v", err)
	}
	if n := reservations(t, h); n != 0 {
		t.Errorf("%d reservations after the first album's create, want 0", n)
	}
	// The written album is in staging now, which the free read shows.
	s.freeBytes = func(string) (uint64, error) { return 400, nil }
	small := FolderAlbum{Dir: "C", Files: []FolderFile{{Name: "01.flac", Size: 300}}}
	if err := s.reserveRun(deadline(t), run, small, id.New(), lim, s.readFree()); err != nil {
		t.Errorf("a third album that fits = %v, want it reserved", err)
	}
}

// reservations counts the run reservations in h.
func reservations(t *testing.T, h *store.Handle) int {
	t.Helper()
	var n int
	if err := h.QueryRow(deadline(t), `SELECT count(*) FROM run_reservations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestClearRunReservations proves a run starting clears what a dead run
// reserved. Fixture state: two reservations no live run holds. After the
// clear none is left, and an album their bytes had refused passes.
//
// Mutation: ClearRunReservations deletes nothing (two are left, and the
// album answers no_space).
func TestClearRunReservations(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	f.s.freeBytes = func(string) (uint64, error) { return 1000, nil }
	run := FolderRun{Job: id.New(), Member: m, Folder: "/srv/incoming"}
	for _, dir := range []string{"A", "B"} {
		a := FolderAlbum{Dir: dir, Files: []FolderFile{{Name: "01.flac", Size: 400}}}
		if err := f.s.reserveRun(deadline(t), run, a, id.New(), testLimits(), f.s.readFree()); err != nil {
			t.Fatalf("reserve %s: %v", dir, err)
		}
	}
	if err := f.in.ClearRunReservations(deadline(t)); err != nil {
		t.Fatal(err)
	}
	if n := reservations(t, f.h); n != 0 {
		t.Errorf("%d reservations after the clear, want 0", n)
	}
	big := FolderAlbum{Dir: "C", Files: []FolderFile{{Name: "01.flac", Size: 900}}}
	if err := f.s.reserveRun(deadline(t), run, big, id.New(), testLimits(), f.s.readFree()); err != nil {
		t.Errorf("an album the dead run's bytes had refused = %v, want it reserved", err)
	}
}
