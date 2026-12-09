package intake

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// abortMovesTo creates a trigger in h's store that aborts every move of
// a submission to one of to, as a store fault the write cannot get past.
func abortMovesTo(t *testing.T, h *store.Handle, to ...string) {
	t.Helper()
	quoted := make([]string, len(to))
	for i, st := range to {
		quoted[i] = "'" + st + "'"
	}
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `CREATE TRIGGER abort_move BEFORE UPDATE OF state ON submissions
			WHEN NEW.state IN (`+strings.Join(quoted, ", ")+`) BEGIN SELECT RAISE(ABORT, 'injected fault'); END`)
		return err
	})
	if err != nil {
		t.Fatalf("create the fault trigger: %v", err)
	}
}

// outcomes counts the final states of subs and the reasons of the
// rejected ones.
func outcomes(t *testing.T, h *store.Handle, subs ...id.ID) (accepted, rejected int, reasons []string) {
	t.Helper()
	for _, sub := range subs {
		switch stateOf(t, h, sub) {
		case "accepted":
			accepted++
		case "rejected":
			rejected++
			_, reason := lastEvent(t, h, sub)
			reasons = append(reasons, reason)
		}
	}
	return accepted, rejected, reasons
}

// TestRaceThroughMatching is AC 23's race through matching: two identical
// albums in one collection probe at once, each holding its first
// MusicBrainz request until the other's has arrived, so each scores a
// strong match before either commits. Exactly one is accepted and the
// other is refused as already in the library.
//
// Mutation: accept finds no twin album.
func TestRaceThroughMatching(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases(), arrive: newBarrier(2)})
	f, _ := probeFixture(t, fake)
	m := member(t, f.h)
	first := f.matchingAlbum(t, m, false, strongAlbum(t))
	second := f.matchingAlbum(t, m, false, strongAlbum(t))

	var wg sync.WaitGroup
	for _, sub := range []id.ID{first, second} {
		wg.Go(func() { f.in.probe(deadline(t), sub) })
	}
	wg.Wait()

	accepted, rejected, reasons := outcomes(t, f.h, first, second)
	if accepted != 1 || rejected != 1 || !slices.Equal(reasons, []string{"already_in_library"}) {
		t.Errorf("accepted %d, rejected %d %q; want one of each, the rejection already_in_library", accepted, rejected, reasons)
	}
	assertStatesMatchEvents(t, f.h)
}

// TestRaceThroughRouteUnlisted is AC 23's race through route_unlisted:
// two identical pushed-back albums are routed at once, both calls
// released by one barrier. Exactly one is accepted in "Unlisted music"
// and the other is refused as already in it.
//
// Mutation: route_unlisted moves to accepted without running accept.
func TestRaceThroughRouteUnlisted(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
	f, _ := probeFixture(t, fake)
	m := member(t, f.h)
	var subs []id.ID
	for range 2 {
		sub := f.matchingAlbum(t, m, false, weakAlbum(t))
		f.in.probe(deadline(t), sub)
		if got := stateOf(t, f.h, sub); got != "pushed_back" {
			t.Fatalf("fixture state %q, want pushed_back", got)
		}
		subs = append(subs, sub)
	}
	seam := f.in.Service()

	start := make(chan struct{})
	errs := make([]error, len(subs))
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Go(func() {
			<-start
			_, errs[i] = seam.RouteUnlisted(deadline(t), actorOf(m), ops.RouteUnlistedRequest{
				SubmissionID: sub, EnteredArtist: "Someone Else", EnteredAlbum: "Another Record",
			})
		})
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("route_unlisted %d: %v", i, err)
		}
	}
	accepted, rejected, reasons := outcomes(t, f.h, subs...)
	if accepted != 1 || rejected != 1 || !slices.Equal(reasons, []string{"already_in_library"}) {
		t.Errorf("accepted %d, rejected %d %q; want one of each, the rejection already_in_library", accepted, rejected, reasons)
	}
	for _, sub := range subs {
		if got := collectionNameOf(t, f.h, sub); got != "Unlisted music" {
			t.Errorf("collection = %q, want Unlisted music", got)
		}
	}
	assertStatesMatchEvents(t, f.h)
}

// collectionNameOf is the name of the collection holding submission sub.
func collectionNameOf(t *testing.T, h *store.Handle, sub id.ID) string {
	t.Helper()
	var name string
	if err := h.QueryRow(deadline(t), `SELECT c.name FROM submissions s JOIN collections c ON c.id = s.collection_id
		WHERE s.id = ?`, sub).Scan(&name); err != nil {
		t.Fatalf("read collection: %v", err)
	}
	return name
}

// TestCheckUnfinishesAfterThreeFailedCommits is #87's backstop. A verdict
// whose commit a store fault refuses three times moves the submission to
// check_unfinished, with its bytes kept for a retry, and a probe whose
// commit is refused three times moves the album to match_unavailable,
// whose retry probes again over the same kept bytes. A busy store counts
// for nothing: any number of busy failures leaves the count where it was,
// whether the store reports the lock held or the write's wait for the
// connection runs out.
//
// Mutations: the count takes a busy failure as any other; the count takes
// a write wait that ran out as any other; the count takes a shutdown as
// any other.
func TestCheckUnfinishesAfterThreeFailedCommits(t *testing.T) {
	busies := []error{
		fmt.Errorf("commit a verdict: %w", store.ErrWriteBusy),
		fmt.Errorf("commit a verdict: %w", context.DeadlineExceeded),
		fmt.Errorf("commit a verdict: %w", context.Canceled),
	}

	t.Run("verdict", func(t *testing.T) {
		f := newIntakeFixture(t)
		m := member(t, f.h)
		tracks := twoTrackAlbum(t)
		c := f.checkingWith(t, m, albumOf(tracks...), tracks...)
		for range 5 {
			for _, busy := range busies {
				if f.in.failures.failed(c.id, busy) {
					t.Fatalf("a busy store (%v) tripped the backstop", busy)
				}
			}
		}
		abortMovesTo(t, f.h, "matching")

		for n := 1; n <= 3; n++ {
			f.in.check(deadline(t), c.id)
			want := "checking"
			if n == 3 {
				want = "check_unfinished"
			}
			if got := stateOf(t, f.h, c.id); got != want {
				t.Fatalf("state after failed commit %d = %q (%s), want %q", n, got, eventKinds(t, f.h, c.id), want)
			}
		}
		if _, reason := lastEvent(t, f.h, c.id); reason != "could_not_check" {
			t.Errorf("reason = %q, want could_not_check", reason)
		}
		for i, file := range c.files {
			if !slices.Equal(f.read(t, tusOf(file.id)), tracks[i]) {
				t.Errorf("%s: staged bytes changed or gone", file.path)
			}
		}
		assertStatesMatchEvents(t, f.h)
	})

	t.Run("probe", func(t *testing.T) {
		containers(t, func(t *testing.T, zip bool) {
			fake := newMBFake(t, &mbFake{releases: probeReleases()})
			f, _ := probeFixture(t, fake)
			sub := f.matchingAlbum(t, member(t, f.h), zip, strongAlbum(t))
			for range 5 {
				for _, busy := range busies {
					if f.in.failures.failed(sub, busy) {
						t.Fatalf("a busy store (%v) tripped the backstop", busy)
					}
				}
			}
			abortMovesTo(t, f.h, "accepted", "rejected", "pushed_back")

			for n := 1; n <= 3; n++ {
				f.in.probe(deadline(t), sub)
				want := "matching"
				if n == 3 {
					want = "match_unavailable"
				}
				if got := stateOf(t, f.h, sub); got != want {
					t.Fatalf("state after failed commit %d = %q (%s), want %q", n, got, eventKinds(t, f.h, sub), want)
				}
			}
			if err := f.in.startup(deadline(t)); err != nil {
				t.Fatalf("startup: %v", err)
			}
			if got := stateOf(t, f.h, sub); got != "match_unavailable" {
				t.Errorf("state after a restart's reconcile = %q, want match_unavailable with its bytes kept", got)
			}
			assertStatesMatchEvents(t, f.h)
		})
	})
}

// TestBackstopForgetsASubmissionThatMovedOn: a check or probe that finds
// its submission already moved on drops the failures counted against it,
// so a count of two left from before cannot trip the backstop on the
// next single failure.
//
// Mutations: check keeps the count when judge finds the submission moved
// on; probe keeps it when match does.
func TestBackstopForgetsASubmissionThatMovedOn(t *testing.T) {
	fault := errors.New("injected fault")
	seed := func(f *intakeFixture, sub id.ID) {
		for range maxCommitFailures - 1 {
			if f.in.failures.failed(sub, fault) {
				t.Fatal("the seed tripped the backstop")
			}
		}
	}

	t.Run("check", func(t *testing.T) {
		f := newIntakeFixture(t)
		tracks := twoTrackAlbum(t)
		c := f.checkingWith(t, member(t, f.h), albumOf(tracks...), tracks...)
		seed(f, c.id)
		if err := f.in.unfinish(deadline(t), c.id); err != nil {
			t.Fatalf("move the check on: %v", err)
		}

		f.in.check(deadline(t), c.id)

		if f.in.failures.failed(c.id, fault) {
			t.Error("one failure tripped the backstop: the count outlived the move")
		}
	})

	t.Run("probe", func(t *testing.T) {
		f := newIntakeFixture(t)
		sub := f.matchingAlbum(t, member(t, f.h), false, twoTrackAlbum(t))
		seed(f, sub)
		if err := f.s.commitProbe(deadline(t), sub, probeOutcome{to: statePushedBack}); err != nil {
			t.Fatalf("move the probe on: %v", err)
		}

		f.in.probe(deadline(t), sub)

		if f.in.failures.failed(sub, fault) {
			t.Error("one failure tripped the backstop: the count outlived the move")
		}
	})
}
