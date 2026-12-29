package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The three bodies of a stopped album's mail, as the admins read them.
const (
	changedBody = `One of the files in Mile High changed on the server, so dubplate stopped adding the album. No other uploads can be added until you settle this one.

Try again, or choose not to add it:

https://music.example.org/waiting
`
	heldBody = `Wright Family already has Mile High or one of its tracks, so dubplate stopped adding the album. No other uploads can be added until you settle this one.

Try again, or choose not to add it:

https://music.example.org/waiting
`
	otherBody = `dubplate couldn’t finish adding Mile High, and the server’s log has the error. No other uploads can be added until you settle this one.

Try again, or choose not to add it:

https://music.example.org/waiting
`
)

// newNoticed is a settling whose mail names the group and the page.
func newNoticed(t *testing.T) *settling {
	t.Helper()
	d := newSettling(t)
	d.in.cfg.SiteName = "Wright Family"
	d.in.SetWaitingURL("https://music.example.org/waiting")
	return d
}

// moved is Mara's album Mile High with its files in the library and the
// commit that adds its rows lost, and the directory the files are in.
func (d *settling) moved(t *testing.T) (sub id.ID, home string) {
	t.Helper()
	data := meteredAlbum(t)
	n := enteredAlbum([]string{"Mysterons", "Sour Times"}, data...)
	n.entered.album = "Mile High"
	sub = d.accepted(t, d.mara, n, data...).id
	interruptions[2].stop(t, d.admitFixture, sub)
	return sub, filepath.Join(d.rootOf(t, sub), "Portishead", "Mile High")
}

// pass runs one admitter pass that must fail, and a second of clock.
func (d *settling) pass(t *testing.T) {
	t.Helper()
	if _, _, err := d.in.admitPass(deadline(t)); err == nil {
		t.Fatal("a pass over an album it can't finish reported no failure")
	}
	d.clock.advance(time.Second)
}

// stops reads the reasons of sub's admission_failed events, in order.
func (d *settling) stops(t *testing.T, sub id.ID) []string {
	t.Helper()
	var reasons string
	if err := d.h.QueryRow(deadline(t), `SELECT coalesce(group_concat(reason, ' ' ORDER BY seq), '') FROM submission_events
		WHERE submission_id = ? AND kind = 'admission_failed'`, sub).Scan(&reasons); err != nil {
		t.Fatal(err)
	}
	return strings.Fields(reasons)
}

// assertNotice checks that the only mails sent are one to each live
// admin about a stopped Mile High, outside any write.
func (d *settling) assertNotice(t *testing.T, body string) {
	t.Helper()
	const subject = "Mile High stopped on its way into Wright Family"
	want := []sentMail{
		{to: "ann@example.invalid", subject: subject, body: body},
		{to: "bo@example.invalid", subject: subject, body: body},
	}
	if got := d.mail.mails(); !slices.Equal(got, want) {
		t.Errorf("mails = %+v, want %+v", got, want)
	}
}

// TestStoppedAlbum: an album the admitter can't finish is recorded and
// mailed once for each cause. Fixture state for each: Mara's album Mile
// High with its files in the library, its rows lost, and its journal
// entry open, and two live admins.
//
// Mutations: mail-each-pass records and mails a stop at every pass;
// retry-unrecorded skips a stop with the last one's reason after a retry.
func TestStoppedAlbum(t *testing.T) {
	t.Run("a changed file", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		d.damage(t, home)
		for range 3 {
			d.pass(t)
		}
		if got := openEntries(t, d.admitFixture); got != 1 {
			t.Errorf("%d entries open, want 1", got)
		}
		d.assertStops(t, sub, "stopped_changed")
		d.assertNotice(t, changedBody)
	})

	t.Run("a cover no track carries", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		if err := os.WriteFile(filepath.Join(home, "cover.jpg"), []byte("not the plan's"), 0o600); err != nil {
			t.Fatal(err)
		}
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed")
		d.assertNotice(t, changedBody)
	})

	t.Run("a held album", func(t *testing.T) {
		d := newNoticed(t)
		sub, _ := d.moved(t)
		d.holdAlbum(t, sub)
		d.pass(t)
		d.pass(t)
		d.assertStops(t, sub, "stopped_held")
		d.assertNotice(t, heldBody)
	})

	t.Run("a held track", func(t *testing.T) {
		d := newNoticed(t)
		sub := d.acceptedTracks(t, d.mara, []string{"Mysterons", "Sour Times"},
			cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t)).id
		interruptions[2].stop(t, d.admitFixture, sub)
		d.plantLibraryTrack(t, d.june, gateAudioKey(t, d.admitFixture, sub, "01.flac"))
		d.pass(t)
		d.pass(t)
		d.assertStops(t, sub, "stopped_held")
		// Separate tracks have no album name.
		mails := d.mail.mails()
		if len(mails) != 2 {
			t.Fatalf("%d mails, want one to each admin", len(mails))
		}
		if got, want := mails[0].subject, "An album stopped on its way into Wright Family"; got != want {
			t.Errorf("subject = %q, want %q", got, want)
		}
		if want := "Wright Family already has an album or one of its tracks, so"; !strings.HasPrefix(mails[0].body, want) {
			t.Errorf("body = %q, want it to open %q", mails[0].body, want)
		}
	})

	t.Run("an unreadable directory", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		if err := os.Chmod(home, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(home, 0o750) }) //nolint:gosec // As the server makes it.
		d.pass(t)
		d.pass(t)
		d.assertStops(t, sub, "stopped")
		d.assertNotice(t, otherBody)
	})

	t.Run("a missing library", func(t *testing.T) {
		d := newNoticed(t)
		sub, _ := d.moved(t)
		d.in.cfg.Library = filepath.Join(t.TempDir(), "unmounted")
		d.pass(t)
		d.assertStops(t, sub, "stopped")
		d.assertNotice(t, otherBody)
	})

	t.Run("a retry that stops again", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		d.damage(t, home)
		d.pass(t)
		if err := d.retry(t, sub, d.june); err != nil {
			t.Fatalf("retry_stopped: %v", err)
		}
		d.pass(t)
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed", "stopped_changed")
		d.assertNotice(t, changedBody)
	})

	t.Run("another cause", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		d.damage(t, home)
		d.pass(t)
		if err := os.Chmod(home, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(home, 0o750) }) //nolint:gosec // As the server makes it.
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed", "stopped")
		if got := len(d.mail.mails()); got != 4 {
			t.Errorf("%d mails, want one to each admin for each cause", got)
		}
	})

	t.Run("no failure of the album's", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		m := d.openMove(t)
		for _, cause := range []error{
			fmt.Errorf("finish: %w", context.Canceled),
			fmt.Errorf("finish: %w", store.ErrWriteBusy),
			fmt.Errorf("finish: %w", context.DeadlineExceeded),
			fmt.Errorf("commit: %w", sql.ErrTxDone),
		} {
			if err := d.in.recordStop(deadline(t), m, cause); err != nil {
				t.Errorf("recordStop(%v) = %v", cause, err)
			}
		}
		canceled, cancel := context.WithCancel(deadline(t))
		cancel()
		if err := d.in.recordStop(canceled, m, errors.New("interrupted")); err != nil {
			t.Errorf("recordStop under a canceled context = %v", err)
		}
		d.assertStops(t, sub)
		if got := d.mail.mails(); len(got) != 0 {
			t.Errorf("mails = %+v, want none", got)
		}
		// The same entry stops once a pass meets a failure of its own.
		d.damage(t, home)
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed")
	})

	t.Run("a start", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		d.damage(t, home)
		if err := d.in.startup(deadline(t)); err != nil {
			t.Fatal(err)
		}
		// The listeners wait on the startup pass, so it mails no one.
		d.assertStops(t, sub)
		if got := d.mail.mails(); len(got) != 0 {
			t.Errorf("mails from the startup pass = %+v, want none", got)
		}
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed")
		d.assertNotice(t, changedBody)
	})

	t.Run("a build it can't remove", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		d.damage(t, home)
		stray := filepath.Join(d.in.root.Name(), buildDir(id.New()))
		if err := os.MkdirAll(filepath.Join(stray, "disc"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(stray, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(stray, 0o750) }) //nolint:gosec // As the server makes it.
		d.pass(t)
		d.assertStops(t, sub, "stopped_changed")
		d.assertNotice(t, changedBody)
	})

	t.Run("a closed entry", func(t *testing.T) {
		d := newNoticed(t)
		sub, _ := d.moved(t)
		m := d.openMove(t)
		if err := d.drop(t, sub, d.june); err != nil {
			t.Fatalf("drop_stopped: %v", err)
		}
		if err := d.in.recordStop(deadline(t), m, errors.New("the files are gone")); err != nil {
			t.Fatal(err)
		}
		d.assertStops(t, sub)
		if got := d.mail.mails(); len(got) != 0 {
			t.Errorf("mails = %+v, want none", got)
		}
	})

	t.Run("a sweep past the stall limit", func(t *testing.T) {
		d := newNoticed(t)
		sub, home := d.moved(t)
		next := d.next(t)
		d.damage(t, home)
		d.pass(t)
		d.clock.advance(testWindows.stallAfter + time.Minute)
		d.in.sweep(deadline(t))
		if got := eventsNamed(t, d.admitFixture, sub, "stalled"); got != 0 {
			t.Errorf("the stopped album has %d stalled events, want 0", got)
		}
		// The album behind it did stall, so the sweep reached the check.
		if got := eventsNamed(t, d.admitFixture, next, "stalled"); got != 1 {
			t.Errorf("the next album has %d stalled events, want 1", got)
		}
		for _, m := range d.mail.mails()[2:] {
			if strings.Contains(m.body, sub.String()) {
				t.Errorf("a stall mail names the stopped album: %q", m.body)
			}
		}
	})
}

// assertStops checks the reasons of sub's stops, oldest first.
func (d *settling) assertStops(t *testing.T, sub id.ID, want ...string) {
	t.Helper()
	if got := d.stops(t, sub); !slices.Equal(got, want) {
		t.Errorf("stops = %q, want %q", got, want)
	}
}

// openMove is the one open journal entry.
func (d *settling) openMove(t *testing.T) catalog.Move {
	t.Helper()
	moves, err := catalog.OpenMoves(deadline(t), d.h)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 1 {
		t.Fatalf("%d open entries, want 1", len(moves))
	}
	return moves[0]
}

// holdAlbum adds an album of June's with sub's audio to the collection
// sub's album is on its way into.
func (d *settling) holdAlbum(t *testing.T, sub id.ID) {
	t.Helper()
	err := d.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		a := catalog.Album{ID: id.New(), Submission: id.New(), User: d.june, Source: "bought",
			RelDir: "Portishead/Held", Title: "Held", Artist: "Portishead", DiscTotal: 1}
		if err := tx.QueryRow(ctx, `SELECT collection_id, album_key FROM submissions WHERE id = ?`, sub).
			Scan(&a.Collection, &a.AlbumKey); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, a.Submission, d.june, a.Collection); err != nil {
			return err
		}
		return catalog.AddAlbum(ctx, tx, a, 1)
	})
	if err != nil {
		t.Fatalf("hold the album: %v", err)
	}
}

// TestNotAddedBy: a member reads who dropped their stopped album.
// Fixture state: Mara's album, stopped and dropped by June, whose
// username differs from the display name, and an upload of Mara's that
// the check rejected as already in the library.
//
// Mutation: username-shown answers the admin's username.
func TestNotAddedBy(t *testing.T) {
	d := newNoticed(t)
	dropped, home := d.moved(t)
	d.damage(t, home)
	d.pass(t)
	if err := d.drop(t, dropped, d.june); err != nil {
		t.Fatalf("drop_stopped: %v", err)
	}
	kept := d.next(t)
	d.admitAll(t)
	again := [][]byte{cdTrack(11, 1).encode(t), cdTrack(12, 2).encode(t)}
	twin := d.checkingWith(t, d.mara, enteredAlbum([]string{"Strangers", "It Could Be Sweet"}, again...), again...).id
	d.in.check(deadline(t), twin)
	if got := stateOf(t, d.h, dropped) + " " + stateOf(t, d.h, twin); got != "rejected rejected" {
		t.Fatalf("fixture: the dropped upload and the twin are %q, want both rejected", got)
	}

	want := map[id.ID]string{dropped: "June", kept: "", twin: ""}
	list, err := d.in.Service().ListSubmissions(deadline(t), actorOf(d.mara), ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Submissions) != len(want) {
		t.Fatalf("%d submissions listed, want %d", len(list.Submissions), len(want))
	}
	for _, s := range list.Submissions {
		if s.NotAddedBy != want[s.SubmissionID] {
			t.Errorf("list_submissions: %s not added by %q, want %q", s.State, s.NotAddedBy, want[s.SubmissionID])
		}
	}
	answers := []any{list}
	for sub, by := range want {
		got, err := d.in.Service().GetSubmission(deadline(t), actorOf(d.mara), ops.GetSubmissionRequest{SubmissionID: sub})
		if err != nil {
			t.Fatal(err)
		}
		if got.NotAddedBy != by {
			t.Errorf("get_submission: %s not added by %q, want %q", got.State, got.NotAddedBy, by)
		}
		answers = append(answers, got)
	}
	body, err := json.Marshal(answers)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "june.admin") {
		t.Errorf("an answer holds the admin's username: %s", body)
	}
}
