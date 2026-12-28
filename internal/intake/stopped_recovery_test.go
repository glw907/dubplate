package intake

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// loseDrop runs a drop of sub whose commit is lost after its rename.
func (d *settling) loseDrop(t *testing.T, sub id.ID) {
	t.Helper()
	lib, err := os.OpenRoot(d.library)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lib.Close() }()
	err = d.s.update(deadline(t), func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := d.in.drop(ctx, tx, at, lib, sub, d.june, fsys.RenameNoReplace); err != nil {
			return err
		}
		return errCommitLost
	})
	if !errors.Is(err, errCommitLost) {
		t.Fatalf("drop = %v, want the injected lost commit", err)
	}
	if !d.exists(t, buildDir(sub)) {
		t.Fatal("the album is not in staging: the rename did not run")
	}
	if got := openEntries(t, d.admitFixture); got != 1 {
		t.Fatalf("%d entries open after a lost commit, want 1", got)
	}
}

// assertAdmittedWhole checks that sub is admitted with want as its files,
// that the library holds nothing else, and that no entry is open.
func (d *settling) assertAdmittedWhole(t *testing.T, sub id.ID, want map[string]string) {
	t.Helper()
	if got := stateOf(t, d.h, sub); got != "admitted" {
		t.Errorf("state %q, want admitted", got)
	}
	if got, want := fileSums(t, d.library), d.inLibrary(t, d.home(t, sub), want); !maps.Equal(got, want) {
		t.Errorf("the library holds %v, want %v", got, want)
	}
	if got := len(readTracks(t, d.admitFixture, sub)); got != 2 {
		t.Errorf("%d track rows, want 2", got)
	}
	if got := openEntries(t, d.admitFixture); got != 0 {
		t.Errorf("%d entries open, want none", got)
	}
	if d.exists(t, buildDir(sub)) {
		t.Error("the build is still in staging")
	}
}

// TestDropStoppedRecovery: a drop that fails loses nothing, and one that
// meets the admitter leaves one outcome. Fixture state: the stopped album
// of [TestSettleStopped], or an album stopped at the point its case names.
//
// Mutation: rename-before-writes, the album moves before the rows change.
// Mutation: open-unchecked, a drop doesn't look for an open entry.
// Mutation: build-removed-first, a pass removes the build of an entry it
// failed to close.
// Mutation: drop-unlocked, a drop doesn't hold off the admitter.
// Mutation: admit-unlocked, the admit step doesn't wait for a drop.
// Mutation: final-dir-assumed, a drop moves what lies at the final
// directory without looking for a build still in staging.
func TestDropStoppedRecovery(t *testing.T) {
	for _, tt := range []struct{ name, trigger string }{
		{"the reservation fails", `BEFORE UPDATE OF reserved_bytes ON submissions`},
		{"the rejection fails", `BEFORE UPDATE OF state ON submissions`},
		{"the admin's id fails", `BEFORE UPDATE OF detail ON submission_events`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := newSettling(t)
			sub, _, _ := d.stopped(t)
			before := fileSums(t, d.library)
			d.exec(t, `CREATE TRIGGER abort_drop `+tt.trigger+` BEGIN SELECT RAISE(ABORT, 'injected fault'); END`)

			if err := d.drop(t, sub, d.june); err == nil {
				t.Fatal("a drop whose write failed reported no failure")
			}
			if got := fileSums(t, d.library); !maps.Equal(got, before) {
				t.Errorf("the library holds %v, want %v", got, before)
			}
			if d.exists(t, buildDir(sub)) {
				t.Error("the album moved to staging")
			}
			if got := journal(t, d.admitFixture, sub); len(got) != 1 || got["open"] != 1 {
				t.Errorf("journal = %v, want the entry still open", got)
			}
			if got := stateOf(t, d.h, sub); got != "accepted" {
				t.Errorf("state %q, want accepted", got)
			}
		})
	}

	for _, tt := range []struct {
		name    string
		damaged bool
	}{{"commit lost, the album whole", false}, {"commit lost, a track changed", true}} {
		t.Run(tt.name, func(t *testing.T) {
			d := newSettling(t)
			sub := d.waiting(t)
			interruptions[2].stop(t, d.admitFixture, sub)
			whole := fileSums(t, d.home(t, sub))
			if tt.damaged {
				d.damage(t, d.home(t, sub))
			}
			d.loseDrop(t, sub)

			if _, _, err := d.in.admitPass(deadline(t)); err != nil {
				t.Fatalf("the next pass: %v", err)
			}
			d.assertAdmittedWhole(t, sub, whole)
			assertStatesMatchEvents(t, d.h)
		})
	}

	t.Run("a build still in staging", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		d.planned(t, sub)
		if err := os.MkdirAll(d.home(t, sub), 0o750); err != nil {
			t.Fatal(err)
		}
		d.overwrite(t, filepath.Join(d.home(t, sub), "theirs.flac"), []byte("another album"))
		before := fileSums(t, d.library)
		if len(before) != 1 {
			t.Fatalf("fixture: the library holds %v, want the other album's file", before)
		}
		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		if got := fileSums(t, d.library); !maps.Equal(got, before) {
			t.Errorf("the library holds %v, want %v", got, before)
		}
		if d.exists(t, buildDir(sub)) {
			t.Error("the build is still in staging")
		}
		if got := stateOf(t, d.h, sub); got != "rejected" {
			t.Errorf("state %q, want rejected", got)
		}
	})

	t.Run("another album's directory, and an entry that would not close", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		lib, p := d.planned(t, sub)
		if err := os.MkdirAll(d.home(t, sub), 0o750); err != nil {
			t.Fatal(err)
		}
		d.overwrite(t, filepath.Join(d.home(t, sub), "theirs.flac"), []byte("another album"))
		before := fileSums(t, d.library)
		stopping, cancel := context.WithCancel(deadline(t))
		cancel()
		if err := d.in.admitPlanned(stopping, lib, p); err == nil {
			t.Fatal("fixture: an admit under a canceled context succeeded")
		}
		if got := openEntries(t, d.admitFixture); got != 1 {
			t.Fatalf("fixture: %d entries open, want 1", got)
		}

		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		if got := fileSums(t, d.library); len(before) != 1 || !maps.Equal(got, before) {
			t.Errorf("the library holds %v, want the other album's file, %v", got, before)
		}
		if got := stateOf(t, d.h, sub); got != "rejected" {
			t.Errorf("state %q, want rejected", got)
		}
	})

	t.Run("canceled before its rename, a pass waiting", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		interruptions[2].stop(t, d.admitFixture, sub)
		whole := fileSums(t, d.home(t, sub))
		ctx, cancel := context.WithCancel(deadline(t))
		defer cancel()
		passed := make(chan struct{})
		// The canceled write rolls back while the rename is still to come.
		// A pass the drop doesn't hold off ends well inside the wait.
		late := func(from *os.File, name string, to *os.File, target string) error {
			cancel()
			go func() {
				defer close(passed)
				_, _, _ = d.in.admitPass(deadline(t))
			}()
			select {
			case <-passed:
			case <-time.After(time.Second):
			}
			return fsys.RenameNoReplace(from, name, to, target)
		}

		if err := d.in.dropStopped(ctx, sub, d.june, late); err == nil {
			t.Fatal("a canceled drop reported no failure")
		}
		<-passed
		if !poked(d.s.admitWake) {
			t.Error("a failed drop did not wake the admitter")
		}
		if _, _, err := d.in.admitPass(deadline(t)); err != nil {
			t.Fatalf("the next pass: %v", err)
		}
		d.assertAdmittedWhole(t, sub, whole)
	})

	t.Run("no build, a file at the artist's path", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		d.planned(t, sub)
		artist := filepath.Dir(d.home(t, sub))
		if err := errors.Join(d.in.root.RemoveAll(buildDir(sub)), os.Remove(artist), os.WriteFile(artist, []byte("a file"), 0o600)); err != nil {
			t.Fatal(err)
		}

		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		if _, err := os.Lstat(artist); err != nil {
			t.Errorf("what lay at the artist's path is gone: %v", err)
		}
	})

	for _, tt := range []struct {
		name  string
		place func(artist string) error
	}{
		{"a file at the artist's path", func(artist string) error { return os.WriteFile(artist, []byte("a file"), 0o600) }},
		{"a link at the artist's path", func(artist string) error { return os.Symlink("Elsewhere", artist) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := newSettling(t)
			sub := d.waiting(t)
			d.planned(t, sub)
			artist := filepath.Dir(d.home(t, sub))
			if err := errors.Join(os.Mkdir(filepath.Join(d.rootOf(t, sub), "Elsewhere"), 0o750), os.Remove(artist), tt.place(artist)); err != nil {
				t.Fatal(err)
			}

			if err := d.drop(t, sub, d.june); err != nil {
				t.Fatalf("drop_stopped: %v", err)
			}
			if _, err := os.Lstat(artist); err != nil {
				t.Errorf("what lay at the artist's path is gone: %v", err)
			}
			if got := stateOf(t, d.h, sub); got != "rejected" {
				t.Errorf("state %q, want rejected", got)
			}
		})
	}

	t.Run("a pass finished first", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		interruptions[2].stop(t, d.admitFixture, sub)
		whole := fileSums(t, d.home(t, sub))
		d.admitAll(t)
		poked(d.s.admitWake)

		d.assertRefused(t, "a drop after the pass", d.drop(t, sub, d.june), "conflict", "not_waiting")
		d.assertAdmittedWhole(t, sub, whole)
	})
}

// TestPassMeetsDrop: a pass whose album a drop took from under it admits
// no rows and records no failure on the rejected upload.
//
// Mutation: moved-assumed, admission trusts recovery's earlier look at
// the final directory.
// Mutation: failure-after-end, a failure is recorded on an ended upload.
func TestPassMeetsDrop(t *testing.T) {
	t.Run("the drop's commit lost after the pass looked", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		lib, p := d.planned(t, sub)
		if err := d.in.renameIn(lib, p); err != nil {
			t.Fatal(err)
		}
		whole := fileSums(t, d.home(t, sub))
		p.moved = true
		d.loseDrop(t, sub)

		if err := d.in.admitPlanned(deadline(t), lib, p); err == nil {
			t.Fatal("a pass admitted an album whose files had left the library")
		}
		if got := stateOf(t, d.h, sub); got != "accepted" {
			t.Fatalf("state %q, want accepted", got)
		}
		d.admitAll(t)
		d.assertAdmittedWhole(t, sub, whole)
	})

	t.Run("dropped between the plan and the admit", func(t *testing.T) {
		d := newSettling(t)
		sub := d.waiting(t)
		lib, p := d.planned(t, sub)
		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		err := d.in.admitPlanned(deadline(t), lib, p)
		if err == nil {
			t.Fatal("a pass admitted a dropped album")
		}
		if err := d.in.recordFailure(deadline(t), sub, err); err != nil {
			t.Fatal(err)
		}
		if kind, _ := lastEvent(t, d.h, sub); kind != "rejected" {
			t.Errorf("last event %s, want rejected", kind)
		}
		if got := fileSums(t, d.library); len(got) != 0 {
			t.Errorf("the library holds %v, want nothing", got)
		}
	})
}
