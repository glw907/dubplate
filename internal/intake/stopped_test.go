package intake

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// settling is an admitter with Mara's albums for June to settle.
type settling struct {
	*admitFixture
	mara, june identity.UserID
	// stale is set when June last signed in outside the window.
	stale bool
}

func newSettling(t *testing.T) *settling {
	t.Helper()
	f := newAdmitFixture(t)
	d := &settling{admitFixture: f, mara: person(t, f.h, "Mara", "mara.member", false),
		june: person(t, f.h, "June", "june.admin", true)}
	f.in.cfg.RequireFresh = func(context.Context, identity.Actor) error {
		if d.stale {
			return ops.NewError(ops.CodeReauthenticationRequired, "sign in again")
		}
		return nil
	}
	return d
}

// waiting is an accepted album of Mara's that waits for the admitter.
func (d *settling) waiting(t *testing.T) id.ID {
	t.Helper()
	return d.acceptedUnlisted(t, d.mara, []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...).id
}

// next is a second accepted album of Mara's, of other audio.
func (d *settling) next(t *testing.T) id.ID {
	t.Helper()
	return d.acceptedUnlisted(t, d.mara, []string{"Strangers", "It Could Be Sweet"},
		cdTrack(11, 1).encode(t), cdTrack(12, 2).encode(t)).id
}

// home is where sub's album lies in the library.
func (d *settling) home(t *testing.T, sub id.ID) string {
	t.Helper()
	return filepath.Join(d.rootOf(t, sub), "Portishead", "Dummy")
}

// stopped is an album that a pass can't finish and next, which it holds
// up: its files moved, the commit was lost, and a track then changed.
// It returns the files as they were when they moved.
func (d *settling) stopped(t *testing.T) (sub, next id.ID, whole map[string]string) {
	t.Helper()
	sub = d.waiting(t)
	next = d.next(t)
	interruptions[2].stop(t, d.admitFixture, sub)
	whole = fileSums(t, d.home(t, sub))
	if len(whole) != 2 {
		t.Fatalf("the moved album holds %v, want two tracks", whole)
	}
	d.damage(t, d.home(t, sub))
	d.assertStopped(t, sub, next)
	poked(d.s.admitWake)
	return sub, next, whole
}

// uploads names sub's two staged originals, which must be there.
func (d *settling) uploads(t *testing.T, sub id.ID) []string {
	t.Helper()
	files, err := store.QueryAll(deadline(t), d.h, scanID, `SELECT id FROM submission_files WHERE submission_id = ?`, sub)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		if d.exists(t, tusOf(file)) {
			names = append(names, tusOf(file))
		}
	}
	if len(names) != 2 {
		t.Fatalf("staging holds originals %v, want two", names)
	}
	return names
}

func (d *settling) assertStopped(t *testing.T, sub, next id.ID) {
	t.Helper()
	if _, _, err := d.in.admitPass(deadline(t)); err == nil {
		t.Fatal("a pass over a changed moved file reported no failure")
	}
	if got := stateOf(t, d.h, sub) + " " + stateOf(t, d.h, next); got != "accepted accepted" {
		t.Fatalf("the stopped album and the next are %q, want both accepted", got)
	}
	if got := openEntries(t, d.admitFixture); got != 1 {
		t.Fatalf("%d entries open, want the stopped album's", got)
	}
}

func (d *settling) retry(t *testing.T, sub id.ID, as identity.UserID) error {
	t.Helper()
	_, err := d.in.Service().RetryStopped(deadline(t), actorOf(as), ops.RetryStoppedRequest{SubmissionID: sub})
	return err
}

func (d *settling) drop(t *testing.T, sub id.ID, as identity.UserID) error {
	t.Helper()
	_, err := d.in.Service().DropStopped(deadline(t), actorOf(as), ops.DropStoppedRequest{SubmissionID: sub})
	return err
}

// assertRefused checks err's code and detail, and that no poke waits.
func (d *settling) assertRefused(t *testing.T, what string, err error, code ops.Code, detail ops.Detail) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s succeeded, want %s", what, code)
	}
	if e := opsError(t, err); e.Code != code || e.Detail != detail {
		t.Errorf("%s = %s %q, want %s %q", what, e.Code, e.Detail, code, detail)
	}
	if poked(d.s.admitWake) {
		t.Errorf("%s woke the admitter", what)
	}
}

// under lists every directory and file under dir, by its path there.
func under(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(name string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != dir {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// TestSettleStopped: an admin settles an album that holds up every
// other. Fixture state for each: an accepted album whose files moved into
// the library with their rows lost and a track then changed on disk, so
// the pass can't finish it, and a second album accepted after it.
//
// Mutation: entry-left-open, a drop doesn't close the journal entry.
func TestSettleStopped(t *testing.T) {
	t.Run("retry", func(t *testing.T) {
		d := newSettling(t)
		sub, next, whole := d.stopped(t)

		if err := d.retry(t, sub, d.june); err != nil {
			t.Fatalf("retry_stopped: %v", err)
		}
		if got := eventsNamed(t, d.admitFixture, sub, "admission_retried"); got != 1 {
			t.Errorf("%d admission_retried events, want 1", got)
		}
		if !poked(d.s.admitWake) {
			t.Error("a retry didn't wake the admitter")
		}
		d.assertStopped(t, sub, next)

		d.damage(t, d.home(t, sub)) // The second flip puts the byte back.
		if err := d.retry(t, sub, d.june); err != nil {
			t.Fatalf("retry_stopped with the file put back: %v", err)
		}
		d.admitAll(t)
		if got := stateOf(t, d.h, sub) + " " + stateOf(t, d.h, next); got != "admitted admitted" {
			t.Errorf("the two albums are %q, want both admitted", got)
		}
		if got := fileSums(t, d.home(t, sub)); !maps.Equal(got, whole) {
			t.Errorf("the album holds %v, want %v", got, whole)
		}
		if got := len(readTracks(t, d.admitFixture, sub)); got != 2 {
			t.Errorf("%d track rows, want 2", got)
		}
		assertStatesMatchEvents(t, d.h)
	})

	t.Run("drop", func(t *testing.T) {
		d := newSettling(t)
		sub, next, _ := d.stopped(t)
		if got := reservedBytes(t, d.h, sub); got == 0 {
			t.Fatal("fixture: the stopped album holds no reservation")
		}
		staged := d.uploads(t, sub)

		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		if !poked(d.s.admitWake) {
			t.Error("a drop didn't wake the admitter")
		}
		if got := under(t, d.rootOf(t, sub)); len(got) != 0 {
			t.Errorf("the library still holds %v", got)
		}
		for _, name := range append(staged, "admit/"+sub.String(), "submissions/"+sub.String()) {
			if d.exists(t, name) {
				t.Errorf("staging still holds %s", name)
			}
		}
		if got := journal(t, d.admitFixture, sub); len(got) != 1 || got["refused"] != 1 {
			t.Errorf("journal = %v, want one refused entry", got)
		}
		if got := stateOf(t, d.h, sub); got != "rejected" {
			t.Errorf("state %q, want rejected", got)
		}
		if got := reservedBytes(t, d.h, sub); got != 0 {
			t.Errorf("%d bytes still reserved", got)
		}
		var kind, reason, detail string
		if err := d.h.QueryRow(deadline(t), `SELECT kind, reason, detail FROM submission_events
			WHERE submission_id = ? ORDER BY seq DESC LIMIT 1`, sub).Scan(&kind, &reason, &detail); err != nil {
			t.Fatal(err)
		}
		if kind != "rejected" || reason != "could_not_check" || detail != id.ID(d.june).String() {
			t.Errorf("last event = %s %s by %s, want rejected could_not_check by June, %s", kind, reason, detail, id.ID(d.june))
		}

		d.assertRefused(t, "a second drop", d.drop(t, sub, d.june), "conflict", "not_waiting")
		d.assertRefused(t, "a retry after a drop", d.retry(t, sub, d.june), "conflict", "not_waiting")

		d.admitAll(t)
		if got := stateOf(t, d.h, next); got != "admitted" {
			t.Errorf("the next album is %q, want admitted", got)
		}
		assertStatesMatchEvents(t, d.h)
	})

	t.Run("refused", func(t *testing.T) {
		d := newSettling(t)
		sub, next, _ := d.stopped(t)
		before := fileSums(t, d.library)

		unknown := id.New()
		d.assertRefused(t, "a retry of an unknown submission", d.retry(t, unknown, d.june), "not_found", "")
		d.assertRefused(t, "a drop of an unknown submission", d.drop(t, unknown, d.june), "not_found", "")
		d.assertRefused(t, "a retry of an album with no entry", d.retry(t, next, d.june), "conflict", "not_waiting")
		d.assertRefused(t, "a drop of an album with no entry", d.drop(t, next, d.june), "conflict", "not_waiting")
		d.assertRefused(t, "a retry by no admin", d.retry(t, sub, d.mara), "forbidden", "")
		d.assertRefused(t, "a drop by no admin", d.drop(t, sub, d.mara), "forbidden", "")
		d.stale = true
		d.assertRefused(t, "a drop past the window", d.drop(t, sub, d.june), "reauthentication_required", "")

		if got := fileSums(t, d.library); !maps.Equal(got, before) {
			t.Errorf("the library holds %v, want %v", got, before)
		}
		if got := eventsNamed(t, d.admitFixture, sub, "admission_retried"); got != 0 {
			t.Errorf("refused retries recorded %d events", got)
		}
		d.assertStopped(t, sub, next)
	})
}
