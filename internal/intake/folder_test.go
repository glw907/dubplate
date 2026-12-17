package intake

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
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

// TestRunReservationCountsInEveryLimit proves a run album's reservation
// counts in the group quota and in its member's use, as it does in the
// floor. Fixture state: plenty of free space and one 600-byte album
// reserved for member m. With a group quota of 1000, another member's
// 600-byte create answers over_quota; with m's own quota of 1000, m's
// 600-byte create answers over_quota.
//
// Mutations: the group sum leaves run_reservations out (the first create
// passes); memberUse leaves them out (the second passes).
func TestRunReservationCountsInEveryLimit(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, h *store.Handle, m identity.UserID, lim *limits) identity.UserID
	}{
		{name: "group quota", setup: func(t *testing.T, h *store.Handle, _ identity.UserID, lim *limits) identity.UserID {
			lim.groupQuotaBytes = 1000
			return member(t, h)
		}},
		{name: "member quota", setup: func(t *testing.T, h *store.Handle, m identity.UserID, _ *limits) identity.UserID {
			override(t, h, m, 1000, nil, nil)
			return m
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, s := newTestSubmissions(t)
			m := member(t, h)
			lim := testLimits()
			uploader := tt.setup(t, h, m, &lim)
			run := FolderRun{Job: id.New(), Member: m, Folder: "/srv/incoming"}
			a := FolderAlbum{Dir: "A", Files: []FolderFile{{Name: "01.flac", Size: 600}}}
			if err := s.reserveRun(deadline(t), run, a, id.New(), testLimits(), s.readFree()); err != nil {
				t.Fatalf("reserve: %v", err)
			}
			_, err := s.create(deadline(t), uploader, album(600), lim)
			if lr, ok := errors.AsType[*limitError](err); !ok || lr.code != reject.OverQuota {
				t.Errorf("a create past the reservation = %v, want over_quota", err)
			}
		})
	}
}

// TestWorkerExpiresDeadRunReservations proves the server's worker
// deletes a reservation older than the resume window, which only a dead
// run leaves, and keeps a young one, which a live run may still hold.
// Fixture state: one reservation eight days old against a seven-day
// window, and one made now.
//
// Mutation: the worker never calls expireRunReservations (the old one
// stays).
func TestWorkerExpiresDeadRunReservations(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	old, young := id.New(), id.New()
	err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, r := range []struct {
			id id.ID
			at int64
		}{{old, testNow - (8 * 24 * time.Hour).Microseconds()}, {young, testNow}} {
			if _, err := tx.Exec(ctx, `INSERT INTO run_reservations (id, user_id, bytes, created_at) VALUES (?, ?, 600, ?)`,
				r.id, m, r.at); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.in.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	gone := func(r id.ID) bool {
		var n int
		if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM run_reservations WHERE id = ?`, r).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 0
	}
	for end := time.Now().Add(10 * time.Second); !gone(old) && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if !gone(old) {
		t.Errorf("the eight-day-old reservation is still there")
	}
	if gone(young) {
		t.Errorf("the worker deleted the young reservation")
	}
}

// TestScanFolderKeepsOnlyRegularFiles proves the scan lists only the
// regular files of an album directory: it follows no link to a file or
// a directory outside the folder and skips a FIFO. Fixture state: album
// A holds 01.flac (4 bytes), a link 02.flac to a FLAC outside the
// folder, and a FIFO 03.flac; a link B points at an outside directory
// that holds a FLAC.
//
// Mutation: the scan keeps entries that are not regular files (02.flac
// and 03.flac appear).
func TestScanFolderKeepsOnlyRegularFiles(t *testing.T) {
	outside, folder := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "x.flac"), []byte("fLaC"), 0o644); err != nil {
		t.Fatal(err)
	}
	album := filepath.Join(folder, "A")
	if err := os.Mkdir(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "01.flac"), []byte("fLaC"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "x.flac"), filepath.Join(album, "02.flac")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(album, "03.flac"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(folder, "B")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	albums, left, err := ScanFolder(root)
	if err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	want := []FolderAlbum{{Dir: "A", Files: []FolderFile{{Name: "01.flac", Size: 4}}}}
	if !reflect.DeepEqual(albums, want) {
		t.Errorf("albums = %+v, want %+v", albums, want)
	}
	if len(left) != 0 {
		t.Errorf("left out = %+v, want none", left)
	}
}

// TestCopyInRefusesWhatIsNotTheScannedFile proves a run's copy refuses
// a file swapped since the scan: a FIFO, and a link to a file outside
// the folder. Each is named with size 0, so the size check cannot be
// what refuses it, and neither leaves a staged copy.
//
// Mutations: the copy skips its regular-file check (the FIFO copies);
// the copy opens by path, not through the folder's root (the link
// copies).
func TestCopyInRefusesWhatIsNotTheScannedFile(t *testing.T) {
	outside, folder := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.flac"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(folder, "fifo.flac"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.flac"), filepath.Join(folder, "link.flac")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	f := newIntakeFixture(t)

	for _, from := range []string{"fifo.flac", "link.flac"} {
		t.Run(from, func(t *testing.T) {
			name := "copy-of-" + from
			if err := f.in.copyIn(root, from, name, 0); err == nil {
				t.Errorf("copyIn(%s) = nil, want a refusal", from)
			}
			if _, err := os.Lstat(filepath.Join(f.in.cfg.Staging, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("staged copy of %s: Lstat error = %v, want it absent", from, err)
			}
		})
	}
}
