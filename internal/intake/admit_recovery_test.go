package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// errCommitLost is what a test's Update returns after the admit function
// to fail the commit once the rename has run: the files have moved and no
// row commits, as when the disk under the store fills during the syncs.
var errCommitLost = errors.New("injected: the commit after the rename was lost")

// interruption is a point at which admission stops: stop runs admission's
// steps over sub up to that point and returns.
type interruption struct {
	name string
	stop func(t *testing.T, f *admitFixture, sub id.ID)
	// open is whether the stop leaves a journal entry open, so the
	// startup pass alone finishes the admission.
	open bool
}

var interruptions = []interruption{
	{name: "during the build", stop: func(t *testing.T, f *admitFixture, sub id.ID) {
		if _, err := f.in.build(deadline(t), sub); err != nil {
			t.Fatalf("build: %v", err)
		}
		// A build cut short leaves its directory part written.
		if err := os.Remove(f.path(buildDir(sub) + "/02 Sour Times.flac")); err != nil {
			t.Fatalf("cut the build short: %v", err)
		}
	}},
	{name: "after the plan", open: true, stop: func(t *testing.T, f *admitFixture, sub id.ID) {
		f.planned(t, sub)
	}},
	{name: "after the rename with the commit lost", open: true, stop: func(t *testing.T, f *admitFixture, sub id.ID) {
		lib, p := f.planned(t, sub)
		err := f.s.update(deadline(t), func(ctx context.Context, tx *store.Tx, at int64) error {
			if err := f.in.admit(ctx, tx, at, lib, p); err != nil {
				return err
			}
			return errCommitLost
		})
		if !errors.Is(err, errCommitLost) {
			t.Fatalf("admit = %v, want the injected lost commit", err)
		}
		// What admitPlanned runs after a failed admit: with the build
		// gone, the entry stays open for recovery.
		if err := f.in.abandon(deadline(t), lib, p); err != nil {
			t.Fatalf("abandon: %v", err)
		}
		if got := openEntries(t, f); got != 1 {
			t.Fatalf("%d journal entries open after a lost commit, want 1", got)
		}
		if f.exists(t, buildDir(sub)) {
			t.Fatal("the build directory is still in staging: the rename did not run")
		}
	}},
	{name: "after the commit", stop: func(t *testing.T, f *admitFixture, sub id.ID) {
		lib, p := f.planned(t, sub)
		if err := f.s.update(deadline(t), func(ctx context.Context, tx *store.Tx, at int64) error {
			return f.in.admit(ctx, tx, at, lib, p)
		}); err != nil {
			t.Fatalf("admit: %v", err)
		}
	}},
}

// planned builds sub and records its plan, the first two steps, and
// returns the library handle and the plan the admit step takes.
func (f *admitFixture) planned(t *testing.T, sub id.ID) (*os.Root, *planned) {
	t.Helper()
	b, err := f.in.build(deadline(t), sub)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	lib, err := os.OpenRoot(f.library)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	p, err := f.in.plan(deadline(t), lib, b)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return lib, p
}

// restartAdmit closes f's Intake and builds a fresh one over the same
// store, staging, library, and clock, as a new process does.
func (f *admitFixture) restartAdmit(t *testing.T) {
	t.Helper()
	f.intakeFixture = f.restart(t)
	f.in.cfg.Library = f.library
}

// TestAdmissionInterrupted stops admission at each of the design's four
// points and resumes it twice: with a fresh Intake on the same store and
// directories, whose startup pass runs first, and with the same Intake's
// next sweep and admitter pass. Fixture state: an accepted unlisted album
// of two tracks and its twin, the same audio accepted after it, so the
// album can sit in the library only once.
//
// Mutations: the journal read skipped at start; the rename moved ahead of
// the row writes' checks; debris cleanup widened to an open row.
func TestAdmissionInterrupted(t *testing.T) {
	for _, stop := range interruptions {
		for _, resume := range []string{"restarted", "next sweep"} {
			t.Run(stop.name+", "+resume, func(t *testing.T) {
				f := newAdmitFixture(t)
				m := member(t, f.h)
				tracks := meteredAlbum(t)
				titles := []string{"Mysterons", "Sour Times"}
				subject := f.acceptedUnlisted(t, m, titles, tracks...)
				f.hold(t, subject.id, func() { f.acceptedUnlisted(t, m, titles, tracks...) })
				var twin id.ID
				if err := f.h.QueryRow(deadline(t), `SELECT id FROM submissions WHERE state = 'accepted' AND id != ?`,
					subject.id).Scan(&twin); err != nil {
					t.Fatalf("find the twin: %v", err)
				}

				stop.stop(t, f, subject.id)
				// The debris of a build whose submission is gone, which
				// no journal entry names.
				f.write(t, buildDir(id.New())+"/01 Gone.flac", []byte("debris"))

				if resume == "restarted" {
					f.restartAdmit(t)
					if err := f.in.startup(deadline(t)); err != nil {
						t.Fatalf("startup: %v", err)
					}
					if stop.open {
						if got := stateOf(t, f.h, subject.id); got != "admitted" {
							t.Fatalf("after the startup pass the album is %q (%s), want admitted: the open entry was not finished at start",
								got, eventKinds(t, f.h, subject.id))
						}
					}
				} else {
					f.in.sweep(deadline(t))
				}
				f.admitAll(t)

				assertAdmittedOnce(t, f, subject.id, twin)
			})
		}
	}
}

// assertAdmittedOnce checks the end of an interrupted admission: subject
// is admitted and in the library once, twin is refused, every file under
// the library has a track row whose hash and size it matches, the bytes
// are counted once, no reservation or open journal entry is left, and
// staging holds no build directory and neither upload's originals.
func assertAdmittedOnce(t *testing.T, f *admitFixture, subject, twin id.ID) {
	t.Helper()
	if got := stateOf(t, f.h, subject); got != "admitted" {
		t.Fatalf("the album is %q (%s), want admitted", got, eventKinds(t, f.h, subject))
	}
	if got := stateOf(t, f.h, twin); got != "rejected" {
		t.Errorf("the twin is %q (%s), want rejected", got, eventKinds(t, f.h, twin))
	}
	if kind, reason := lastEvent(t, f.h, twin); kind != "rejected" || reason != "already_in_library" {
		t.Errorf("the twin's last event = %s %q, want rejected already_in_library", kind, reason)
	}
	var albums int
	if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM albums`).Scan(&albums); err != nil {
		t.Fatal(err)
	}
	if albums != 1 {
		t.Errorf("%d album rows, want 1", albums)
	}

	rows := readTracks(t, f, subject)
	if len(rows) != 2 {
		t.Fatalf("%d track rows for the album, want 2", len(rows))
	}
	root := f.rootOf(t, subject)
	byPath := map[string]trackRow{}
	var rowBytes int64
	for _, r := range rows {
		byPath[string(r.relPath)] = r
		rowBytes += r.size
	}
	var fileBytes int64
	walked := 0
	err := filepath.WalkDir(f.library, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		r, ok := byPath[filepath.ToSlash(rel)]
		if !ok {
			t.Errorf("%s is in the library with no track row", p)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if sum := sha256.Sum256(data); !bytes.Equal(sum[:], r.fileHash) || int64(len(data)) != r.size {
			t.Errorf("%s hashes to %x (%d bytes), its row says %x (%d)", rel, sum, len(data), r.fileHash, r.size)
		}
		fileBytes += int64(len(data))
		walked++
		return nil
	})
	if err != nil {
		t.Fatalf("walk the library: %v", err)
	}
	if walked != 2 {
		t.Errorf("%d files in the library, want the album's 2", walked)
	}
	var counted int64
	if err := f.h.QueryRow(deadline(t), `SELECT coalesce(sum(size), 0) FROM tracks`).Scan(&counted); err != nil {
		t.Fatal(err)
	}
	if counted != rowBytes || counted != fileBytes {
		t.Errorf("the library counts %d bytes, the album's rows hold %d and its files %d", counted, rowBytes, fileBytes)
	}

	for _, sub := range []id.ID{subject, twin} {
		if got := reservedBytes(t, f.h, sub); got != 0 {
			t.Errorf("%s's reservation = %d, want 0", sub, got)
		}
	}
	if got := journal(t, f, subject); len(got) != 1 || got["done"] != 1 {
		t.Errorf("the album's journal rows = %v, want one done", got)
	}
	if got := openEntries(t, f); got != 0 {
		t.Errorf("%d journal entries open, want 0", got)
	}
	if entries, err := os.ReadDir(f.path(admitDir)); err == nil && len(entries) > 0 {
		t.Errorf("staging still holds build directories: %v", entries)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, sub := range []id.ID{subject, twin} {
		files, err := store.QueryAll(deadline(t), f.h, scanID, `SELECT id FROM submission_files WHERE submission_id = ?`, sub)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if f.exists(t, tusOf(file)) {
				t.Errorf("%s's staged original %s is still in staging", sub, file)
			}
		}
	}
	assertStatesMatchEvents(t, f.h)
}

// openEntries counts the journal entries left open.
func openEntries(t *testing.T, f *admitFixture) int {
	t.Helper()
	var n int
	if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM admission_moves WHERE state = 'open'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// eventsNamed counts sub's events of kind.
func eventsNamed(t *testing.T, f *admitFixture, sub id.ID, kind string) int {
	t.Helper()
	var n int
	if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM submission_events WHERE submission_id = ? AND kind = ?`,
		sub, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAdmissionWaitsOutAFailure: a failure that says nothing about the
// album leaves it accepted, records the cause once, and is tried again at
// each sweep until it clears.
func TestAdmissionWaitsOutAFailure(t *testing.T) {
	// Fixture state: one accepted unlisted album and a build area staging
	// refuses to write in.
	t.Run("a read-only build area", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		sub := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
		area := f.path(admitDir)
		if err := os.MkdirAll(area, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(area, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(area, 0o750) })

		for n := 1; n <= 3; n++ {
			f.clock.advance(testWindows.stallAfter*2/3 + time.Second)
			f.in.sweep(deadline(t))
			if _, _, err := f.in.admitPass(deadline(t)); err == nil {
				t.Fatalf("sweep %d: admission into a read-only build area reported no failure", n)
			}
			if got := stateOf(t, f.h, sub.id); got != "accepted" {
				t.Fatalf("sweep %d: state %q (%s), want accepted", n, got, eventKinds(t, f.h, sub.id))
			}
		}
		if got := eventsNamed(t, f, sub.id, eventAdmissionFailed); got != 1 {
			t.Errorf("%d admission_failed events over three sweeps, want 1 (%s)", got, eventKinds(t, f.h, sub.id))
		}
		if got := eventsNamed(t, f, sub.id, eventStalled); got != 1 {
			t.Errorf("%d stalled events, want 1 once past STALL_AFTER (%s)", got, eventKinds(t, f.h, sub.id))
		}
		var to []string
		for _, mail := range f.mail.mails() {
			to = append(to, mail.to)
			if !strings.Contains(mail.body, sub.id.String()) {
				t.Errorf("the stall mail to %s names no waiting upload: %q", mail.to, mail.body)
			}
		}
		if !slices.Equal(to, []string{"ann@example.invalid", "bo@example.invalid"}) {
			t.Errorf("mailed %q, want one stall mail to each live admin", to)
		}
		if got := reservedBytes(t, f.h, sub.id); got == 0 {
			t.Error("a waiting upload lost its reservation")
		}

		if err := os.Chmod(area, 0o750); err != nil {
			t.Fatal(err)
		}
		f.in.sweep(deadline(t))
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d once the area was writable, want 1", n)
		}
		if got := stateOf(t, f.h, sub.id); got != "admitted" {
			t.Errorf("state %q, want admitted once the area is writable", got)
		}
		assertStatesMatchEvents(t, f.h)
	})

	// Fixture state: one accepted unlisted album whose final directory,
	// Portishead/Dummy, already holds a file no row names.
	t.Run("an existing final directory", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		sub := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
		final := filepath.Join(f.rootOf(t, sub.id), "Portishead", "Dummy")
		if err := os.MkdirAll(final, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(final, "keep.txt"), []byte("an admin's file"), 0o640); err != nil {
			t.Fatal(err)
		}

		for n := 1; n <= 2; n++ {
			f.in.sweep(deadline(t))
			if _, _, err := f.in.admitPass(deadline(t)); err == nil {
				t.Fatalf("pass %d: admission over an existing directory reported no failure", n)
			}
		}
		if got := stateOf(t, f.h, sub.id); got != "accepted" {
			t.Errorf("state %q (%s), want accepted", got, eventKinds(t, f.h, sub.id))
		}
		if got := eventsNamed(t, f, sub.id, eventAdmissionFailed); got != 1 {
			t.Errorf("%d admission_failed events over two passes, want 1", got)
		}
		entries, err := os.ReadDir(final)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "keep.txt" {
			t.Errorf("the final directory holds %v, want only keep.txt", entries)
		}
		if got, err := os.ReadFile(filepath.Join(final, "keep.txt")); err != nil || string(got) != "an admin's file" {
			t.Errorf("keep.txt = %q (%v), want it as it was", got, err)
		}
		if f.exists(t, buildDir(sub.id)) {
			t.Error("the refused build is still in staging")
		}
		if got := openEntries(t, f); got != 0 {
			t.Errorf("%d journal entries open, want 0", got)
		}
		assertStatesMatchEvents(t, f.h)
	})
}

// TestAdmissionRefusesAChangedFile: a staged track whose bytes changed
// after the gate read them ends the upload rejected as could_not_check.
// Fixture state: one accepted unlisted album whose second staged track
// had one byte changed after its check.
func TestAdmissionRefusesAChangedFile(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	sub := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
	staged := f.path(tusOf(sub.files[1].id))
	data, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(staged, data, 0o640); err != nil {
		t.Fatal(err)
	}
	root := f.rootOf(t, sub.id)

	if _, _, err := f.in.admitPass(deadline(t)); err != nil {
		t.Fatalf("admit: %v", err)
	}

	t.Run("the submission is rejected as could_not_check", func(t *testing.T) {
		if got := stateOf(t, f.h, sub.id); got != "rejected" {
			t.Errorf("state %q (%s), want rejected", got, eventKinds(t, f.h, sub.id))
		}
		if kind, reason := lastEvent(t, f.h, sub.id); kind != "rejected" || reason != "could_not_check" {
			t.Errorf("last event %s %q, want rejected could_not_check", kind, reason)
		}
	})
	t.Run("no album or track row exists", func(t *testing.T) {
		var albums, tracks int
		if err := f.h.QueryRow(deadline(t), `SELECT (SELECT count(*) FROM albums), (SELECT count(*) FROM tracks)`).
			Scan(&albums, &tracks); err != nil {
			t.Fatal(err)
		}
		if albums != 0 || tracks != 0 {
			t.Errorf("%d album and %d track rows, want none", albums, tracks)
		}
	})
	t.Run("no file is under the collection's root", func(t *testing.T) {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err == nil && !d.IsDir() {
				t.Errorf("%s is under the collection's root", p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the build directory is gone", func(t *testing.T) {
		if f.exists(t, buildDir(sub.id)) {
			t.Error("the build directory is still in staging")
		}
	})
	t.Run("the reservation is 0", func(t *testing.T) {
		if got := reservedBytes(t, f.h, sub.id); got != 0 {
			t.Errorf("reservation = %d, want 0", got)
		}
	})
	t.Run("no open journal row remains", func(t *testing.T) {
		if got := openEntries(t, f); got != 0 {
			t.Errorf("%d journal entries open, want 0", got)
		}
	})
	assertStatesMatchEvents(t, f.h)
}

// TestBackstopBoundsABusyStore is #219: a verdict commit that finds the
// store busy ten times in a row gives up as a check that could not run,
// and the error a write whose wait ran out returns is what the count
// reads as busy. Fixture state: one checking album, and the store's write
// connection held by another write while a short one waits.
//
// Mutations: the busy run never trips; a busy failure counted as any
// other.
func TestBackstopBoundsABusyStore(t *testing.T) {
	f := newIntakeFixture(t)
	c := f.checkingWith(t, member(t, f.h), albumOf(twoTrackAlbum(t)...), twoTrackAlbum(t)...)
	log := slog.New(slog.DiscardHandler)

	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- f.h.Update(deadline(t), func(context.Context, *store.Tx) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	busy := f.h.Update(short, func(context.Context, *store.Tx) error { return nil })
	cancel()
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("the holding write: %v", err)
	}
	if !errors.Is(busy, store.ErrWriteBusy) {
		t.Fatalf("a write whose wait ran out returned %v, want it to wrap store.ErrWriteBusy", busy)
	}

	for n := 1; n < maxBusyFailures; n++ {
		f.in.backstop(deadline(t), c.id, busy, log, f.in.unfinish)
		if got := stateOf(t, f.h, c.id); got != "checking" {
			t.Fatalf("after %d busy failures the state is %q, want checking", n, got)
		}
	}
	// A failure of another kind breaks the run: the busy count starts
	// again after it.
	f.in.backstop(deadline(t), c.id, errors.New("injected fault"), log, f.in.unfinish)
	for n := 1; n < maxBusyFailures; n++ {
		f.in.backstop(deadline(t), c.id, busy, log, f.in.unfinish)
		if got := stateOf(t, f.h, c.id); got != "checking" {
			t.Fatalf("after another fault and %d busy failures the state is %q, want checking", n, got)
		}
	}
	f.in.backstop(deadline(t), c.id, busy, log, f.in.unfinish)
	if got := stateOf(t, f.h, c.id); got != "check_unfinished" {
		t.Fatalf("after %d busy failures in a row the state is %q, want check_unfinished", maxBusyFailures, got)
	}
	if _, reason := lastEvent(t, f.h, c.id); reason != "could_not_check" {
		t.Errorf("reason = %q, want could_not_check", reason)
	}
	if maxBusyFailures != 10 {
		t.Errorf("maxBusyFailures = %d, want 10", maxBusyFailures)
	}
	assertStatesMatchEvents(t, f.h)
}

// TestAdmitTransactionTime times the admit transaction alone, the write
// lock's hold, for a 20-track album: the row writes, the rename, and the
// two directory syncs, with the build and the plan outside the timer. Run
// with -v, it logs the time the pull request's Speed line quotes.
// Fixture state: one accepted unlisted album of 20 tracks, built and
// planned.
func TestAdmitTransactionTime(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	var titles []string
	var data [][]byte
	for i := range 20 {
		s := cdTrack(uint64(i+1), i+1)
		s.blocks = 20
		data = append(data, s.encode(t))
		titles = append(titles, "Track "+string(rune('A'+i)))
	}
	sub := f.acceptedUnlisted(t, m, titles, data...)
	lib, p := f.planned(t, sub.id)

	start := time.Now()
	err := f.s.update(deadline(t), func(ctx context.Context, tx *store.Tx, at int64) error {
		return f.in.admit(ctx, tx, at, lib, p)
	})
	took := time.Since(start)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if got := readTracks(t, f, sub.id); len(got) != 20 {
		t.Fatalf("%d track rows, want 20", len(got))
	}
	t.Logf("the admit transaction held the write lock %s for a 20-track album", took.Round(time.Microsecond))
}

// TestAdmissionRecoveryChecksTheBuild: recovery writes no row for a file
// that differs from the plan's record. Fixture state: an accepted
// unlisted album stopped after its plan, then one byte of a built track
// flipped; and the same album stopped after a rename whose commit was
// lost, then one byte of a moved track flipped.
//
// Mutation: recovery admits the build or the moved files unchecked.
func TestAdmissionRecoveryChecksTheBuild(t *testing.T) {
	flip := func(t *testing.T, p string) {
		t.Helper()
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		data[len(data)/2] ^= 0xff
		if err := os.WriteFile(p, data, 0o640); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a changed build is built again", func(t *testing.T) {
		f := newAdmitFixture(t)
		sub := f.acceptedUnlisted(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
		interruptions[1].stop(t, f, sub.id)
		flip(t, f.path(buildDir(sub.id)+"/02 Sour Times.flac"))

		f.restartAdmit(t)
		if err := f.in.startup(deadline(t)); err != nil {
			t.Fatalf("startup: %v", err)
		}
		if got := stateOf(t, f.h, sub.id); got != "accepted" {
			t.Fatalf("a changed build was admitted: state %q", got)
		}
		if got := journal(t, f, sub.id); len(got) != 1 || got["refused"] != 1 {
			t.Errorf("journal after the check = %v, want one refused row", got)
		}
		f.admitAll(t)
		if got := stateOf(t, f.h, sub.id); got != "admitted" {
			t.Fatalf("state %q, want admitted from a fresh build", got)
		}
		for _, r := range readTracks(t, f, sub.id) {
			data, err := os.ReadFile(filepath.Join(f.rootOf(t, sub.id), string(r.relPath)))
			if err != nil {
				t.Fatal(err)
			}
			if sum := sha256.Sum256(data); !bytes.Equal(sum[:], r.fileHash) {
				t.Errorf("%s hashes to %x, its row says %x", r.relPath, sum, r.fileHash)
			}
		}
	})

	t.Run("a changed moved file stops recovery", func(t *testing.T) {
		f := newAdmitFixture(t)
		sub := f.acceptedUnlisted(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
		interruptions[2].stop(t, f, sub.id)
		flip(t, filepath.Join(f.rootOf(t, sub.id), "Portishead", "Dummy", "01 Mysterons.flac"))

		if _, _, err := f.in.admitPass(deadline(t)); err == nil {
			t.Fatal("recovery over a changed moved file reported no failure")
		}
		if got := stateOf(t, f.h, sub.id); got != "accepted" {
			t.Errorf("state %q, want accepted", got)
		}
		if got := openEntries(t, f); got != 1 {
			t.Errorf("%d journal entries open, want 1 left for an admin", got)
		}
		var tracks int
		if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM tracks`).Scan(&tracks); err != nil {
			t.Fatal(err)
		}
		if tracks != 0 {
			t.Errorf("%d track rows, want none over a changed file", tracks)
		}
	})
}

// TestArtistFolderIsSynced: each directory from the library's root down to
// an album's parent is synced, a parent before its child, whether or not
// this call made it, since a crash may have come between an earlier call's
// mkdir and its sync. A failed sync is returned, and nothing below it is
// synced. Fixture state: a library whose collection unlisted has Portishead
// and no other artist.
//
// Mutation: direct-parent-only, only the album's parent is synced.
func TestArtistFolderIsSynced(t *testing.T) {
	broken := errors.New("injected: the sync failed")
	for _, tc := range []struct {
		name, home string
		// fail is the directory whose sync fails, or empty.
		fail string
		want []string
	}{
		{"a new artist", "Portishead/Dummy", "", []string{".", "Portishead"}},
		{"a new artist in a collection with its own folder", "unlisted/Beth Gibbons/Dummy", "",
			[]string{".", "unlisted", "unlisted/Beth Gibbons"}},
		{"an artist already there", "unlisted/Portishead/Dummy", "",
			[]string{".", "unlisted", "unlisted/Portishead"}},
		{"a failed sync", "unlisted/Beth Gibbons/Dummy", "unlisted", []string{".", "unlisted"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "unlisted", "Portishead"), 0o750); err != nil {
				t.Fatal(err)
			}
			lib, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = lib.Close() }()

			var synced []string
			err = makeParent(lib, tc.home, func(root *os.Root, name string) error {
				if info, err := root.Stat(name); err != nil || !info.IsDir() {
					t.Errorf("synced %s, which is no directory: %v", name, err)
				}
				synced = append(synced, name)
				if name == tc.fail {
					return broken
				}
				return nil
			})
			if tc.fail == "" && err != nil {
				t.Errorf("makeParent: %v", err)
			}
			if tc.fail != "" && !errors.Is(err, broken) {
				t.Errorf("makeParent = %v, want the failed sync", err)
			}
			if !slices.Equal(synced, tc.want) {
				t.Errorf("synced %q, want %q", synced, tc.want)
			}
		})
	}
}

// TestRefusedAddLeavesNoArtistFolder: an add or a repair that moves nothing
// into the library removes the artist's directory made for it, and leaves
// one that holds another album. Each case runs once with no other album
// there and once with one, and checks that the directory was there before
// the refusal. Fixture states: an upload planned under an artist the library
// doesn't hold, whose audio another artist's album has, or whose submission
// left accepted; a move to a collection without the artist; and a repair cut
// short after its build's artist changed, its build unfit or lost.
//
// Mutation: no-remove, the empty directory stays.
func TestRefusedAddLeavesNoArtistFolder(t *testing.T) {
	titles := []string{"Mysterons", "Sour Times"}
	isDir := func(t *testing.T, dir string) {
		t.Helper()
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("%s is no directory before the refusal: %v", dir, err)
		}
	}
	// undone cuts a repair short with the album's old directory set aside,
	// has spoil lose or damage its build, and recovers it.
	undone := func(spoil func(t *testing.T, f *admitFixture, c *cutRepair)) func(*testing.T, func(string)) string {
		return func(t *testing.T, before func(string)) string {
			f, shelf, m := coverFixture(t)
			cover, _ := keptPicture(t, 40)
			c := cutShort(t, f, shelf, f.admittedWith(t, shelf, m, 1, cover), true)
			artist := filepath.Dir(c.final)
			before(artist)
			rename(t, c.from, c.old)
			spoil(t, f, c)
			f.pass(t)
			assertRepairs(t, f, c.sub, repairLine("cover", "refused", c.cover.Hash))
			return artist
		}
	}
	const other = "Out of Season/01 Mysteries.flac"
	for _, tc := range []struct {
		name string
		// refuse runs the add or repair to its refusal. It returns the
		// artist's directory, and calls before with it first.
		refuse func(t *testing.T, before func(artist string)) (artist string)
	}{
		{"an album already held", func(t *testing.T, before func(string)) string {
			f := newAdmitFixture(t)
			m := member(t, f.h)
			tracks := meteredAlbum(t)
			first := f.acceptedUnlisted(t, m, titles, tracks...)
			twin := enteredAlbum(titles, tracks...)
			twin.entered.artist = "Beth Gibbons"
			var second id.ID
			f.hold(t, first.id, func() { second = f.accepted(t, m, twin, tracks...).id })
			artist := filepath.Join(f.rootOf(t, second), "Beth Gibbons")
			before(artist)
			f.hold(t, second, func() { f.admitAll(t) })
			if got := stateOf(t, f.h, first.id); got != "admitted" {
				t.Fatalf("the first upload = %q, want admitted", got)
			}
			lib, p := f.planned(t, second)
			isDir(t, artist)
			if err := f.in.admitPlanned(deadline(t), lib, p); err != nil {
				t.Fatalf("admit: %v", err)
			}
			if kind, reason := lastEvent(t, f.h, second); kind != "rejected" || reason != "already_in_library" {
				t.Fatalf("the last event = %s %q, want rejected already_in_library", kind, reason)
			}
			return artist
		}},
		{"an admission that failed", func(t *testing.T, before func(string)) string {
			f := newAdmitFixture(t)
			sub := f.acceptedUnlisted(t, member(t, f.h), titles, meteredAlbum(t)...).id
			artist := filepath.Join(f.rootOf(t, sub), "Portishead")
			before(artist)
			lib, p := f.planned(t, sub)
			isDir(t, artist)
			f.exec(t, `UPDATE submissions SET state = 'matching' WHERE id = ?`, sub)
			if err := f.in.admitPlanned(deadline(t), lib, p); !errors.Is(err, errWrongState) {
				t.Fatalf("admit = %v, want errWrongState", err)
			}
			if got := openEntries(t, f); got != 0 {
				t.Fatalf("%d journal entries open, want none", got)
			}
			return artist
		}},
		{"a repair that moved nothing", func(t *testing.T, before func(string)) string {
			m := newMoving(t)
			sub, album := m.album(t, 1, dummyRelease)
			m.mustMove(t, album, m.main)
			artist := filepath.Join(m.collectionRoot(t, m.main), "Portishead")
			before(artist)
			m.in.repairPass(deadline(t), func(*os.File, string, *os.File, string) error {
				isDir(t, artist)
				return errors.New("the disk is away")
			})
			assertRepairs(t, m.admitFixture, sub, repairLine("move", "refused", nil))
			return artist
		}},
		{"a repair undone with its build in the library", undone(func(t *testing.T, f *admitFixture, c *cutRepair) {
			rename(t, c.build, c.final)
			f.damage(t, c.final)
		})},
		{"a repair undone with its build lost", undone(func(t *testing.T, _ *admitFixture, c *cutRepair) {
			removeAll(t, c.build)
			if err := os.MkdirAll(filepath.Dir(c.final), 0o750); err != nil {
				t.Fatal(err)
			}
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			artist := tc.refuse(t, func(artist string) {
				if _, err := os.Stat(artist); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("the fixture's library has %s, want no such artist: %v", artist, err)
				}
			})
			if _, err := os.Stat(artist); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s is still there, empty: %v", artist, err)
			}
			if _, err := os.Stat(filepath.Dir(artist)); err != nil {
				t.Errorf("the collection's directory: %v", err)
			}
		})
		t.Run(tc.name+", beside another album", func(t *testing.T) {
			artist := tc.refuse(t, func(artist string) {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(artist, other)), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(artist, other), []byte("another album"), 0o600); err != nil {
					t.Fatal(err)
				}
			})
			data, err := os.ReadFile(filepath.Join(artist, other)) //nolint:gosec // The path is the test's file.
			if err != nil || string(data) != "another album" {
				t.Errorf("the other album's file holds %q, %v, want it untouched", data, err)
			}
			entries, err := os.ReadDir(artist)
			if err != nil || len(entries) != 1 {
				t.Errorf("the artist's directory holds %v, %v, want the other album alone", entries, err)
			}
		})
	}
}
