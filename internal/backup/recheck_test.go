package backup_test

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// holdScript is an rclone that runs the stand-in, and after each sync of
// the library says so on one named pipe and waits for a line on another
// before it exits. What a test does in between happens during the sync,
// after its last file has crossed.
const holdScript = `#!/bin/sh
"$DUBPLATE_HOLD_STANDIN" "$@"
code=$?
case "$1 $3" in
"sync "*/library)
	echo synced >"$DUBPLATE_HOLD_SYNCED"
	read -r _ <"$DUBPLATE_HOLD_RELEASE"
	;;
esac
exit $code
`

// A heldRun is one [backup.Job] run over a real local remote, whose
// library syncs each wait for the test before they end.
type heldRun struct {
	standin   standin
	job       backup.Job
	remoteDir string

	synced  chan struct{}
	release *os.File
	phases  chan string
	done    chan error
}

// runStamp is the stamp of a run whose clock reads runTime.
const runStamp = "20261230T120000.000000Z"

var runTime = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// newHeldRun prepares a run of h over the library tree lib. The run's
// clock is stopped at runTime. It holds the production body without a
// runner, because a runner's progress report is itself a store write,
// which waits for an open one.
func newHeldRun(t *testing.T, h *store.Handle, lib string) *heldRun {
	t.Helper()
	remote, remoteDir := localRemote(t)
	real, err := exec.LookPath("rclone")
	if err != nil {
		t.Fatalf("rclone is a prerequisite of this test: %v", err)
	}
	s := useStandin(t, standinConfig{})
	t.Setenv(standinExecEnv, real)
	t.Setenv("DUBPLATE_HOLD_STANDIN", filepath.Join(os.Getenv("PATH"), "rclone"))
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "rclone"), []byte(holdScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	kl, err := h.TakeKindLease("backup")
	if err != nil {
		t.Fatalf("take the backup lease: %v", err)
	}
	t.Cleanup(func() { _ = kl.Release() })

	synced := openPipe(t, "DUBPLATE_HOLD_SYNCED")
	r := &heldRun{
		standin:   s,
		remoteDir: remoteDir,
		job: backup.Job{
			Store: h, Lease: kl, Instance: id.New().String(), RunID: id.New().String(),
			Remote: remote, LibraryRoot: lib, PicturesDir: filepath.Join(t.TempDir(), "pictures"),
			Policy: defaultPolicy, Logger: slog.New(slog.DiscardHandler),
			Now: func() time.Time { return runTime },
		},
		synced:  make(chan struct{}, 8),
		release: openPipe(t, "DUBPLATE_HOLD_RELEASE"),
	}
	go func() {
		for sc := bufio.NewScanner(synced); sc.Scan(); {
			r.synced <- struct{}{}
		}
	}()
	return r
}

// openPipe makes a named pipe, names it in env, and opens both its ends,
// so that neither side's open waits for the other.
func openPipe(t *testing.T, env string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("make a pipe: %v", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open a pipe: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	t.Setenv(env, path)
	return f
}

// start starts r's job.
func (r *heldRun) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	phases, done := make(chan string, 64), make(chan error, 1)
	r.phases, r.done = phases, done
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_, err := r.job.Run(ctx, func(phase string) error { phases <- phase; return nil })
		done <- err
	}()
	t.Cleanup(func() { cancel(); <-stopped })
}

// duringSync runs act while the next library sync waits to end, and
// fails when the run ends without one.
func (r *heldRun) duringSync(t *testing.T, act func()) {
	t.Helper()
	select {
	case <-r.synced:
	case err := <-r.done:
		t.Fatalf("the run ended (%v) after %d library syncs, want another", err, len(r.libraryStamps(t)))
	}
	act()
	r.letGo(t)
}

func (r *heldRun) letGo(t *testing.T) {
	t.Helper()
	if _, err := r.release.WriteString("go\n"); err != nil {
		t.Fatalf("release the sync: %v", err)
	}
}

// finish lets every further sync end, and returns the run's error.
func (r *heldRun) finish(t *testing.T) error {
	t.Helper()
	for {
		select {
		case <-r.synced:
			r.letGo(t)
		case err := <-r.done:
			return err
		}
	}
}

// libraryStamps returns the stamp each library sync archived under, in
// order.
func (r *heldRun) libraryStamps(t *testing.T) []string {
	t.Helper()
	var stamps []string
	for _, argv := range r.syncs(t, "library") {
		stamps = append(stamps, filepath.Base(argv[slices.Index(argv, "--backup-dir")+1]))
	}
	return stamps
}

// syncs returns the arguments of each sync into the remote's leaf, in
// order.
func (r *heldRun) syncs(t *testing.T, leaf string) [][]string {
	t.Helper()
	var argvs [][]string
	for _, argv := range r.standin.invocations(t) {
		if argv[0] == "sync" && strings.HasSuffix(argv[2], "/"+leaf) {
			argvs = append(argvs, argv)
		}
	}
	return argvs
}

// snapshot opens the one snapshot the remote holds, which must carry the
// run's first stamp.
func (r *heldRun) snapshot(t *testing.T) *sql.DB {
	t.Helper()
	if got := snapshotStamps(t, r.remoteDir); !slices.Equal(got, []string{runStamp}) {
		t.Fatalf("snapshots/ holds %q, want one under the run's first stamp %s", got, runStamp)
	}
	return openCopy(t, filepath.Join(r.remoteDir, "snapshots", runStamp+".db"))
}

// wantCode fails unless err carries the failure code want, or is nil for
// an empty one.
func wantCode(t *testing.T, err error, want string) {
	t.Helper()
	got := ""
	if c, ok := errors.AsType[interface {
		error
		FailureCode() string
	}](err); ok {
		got = c.FailureCode()
	}
	if got != want || (want == "" && err != nil) {
		t.Fatalf("the run ended with code %q, error %v; want code %q", got, err, want)
	}
}

// update runs one write of several statements through h.
func update(t *testing.T, h *store.Handle, fn func(ctx context.Context, tx *store.Tx) error) {
	t.Helper()
	if err := h.Update(deadline(t), fn); err != nil {
		t.Fatalf("write to the store: %v", err)
	}
}

// plantOpenRepair records an open repair of the store's one album.
func plantOpenRepair(t *testing.T, h *store.Handle) {
	t.Helper()
	update(t, h, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO album_repairs (id, album_id, kind, cover_hash, state,
				from_dir, build_dir, final_dir, built, requested_at, at)
			SELECT ?, id, 'cover', zeroblob(32), 'open',
				CAST('Old' AS BLOB), CAST('build' AS BLOB), CAST('New' AS BLOB), '[]', 1, 1 FROM albums`, id.New())
		return err
	})
}

// closeRepair ends the open repair in tx, done or refused.
func closeRepair(ctx context.Context, tx *store.Tx, state string) error {
	_, err := tx.Exec(ctx, `UPDATE album_repairs SET state = ? WHERE state = 'open'`, state)
	return err
}

// plantLibrary plants a library of one album of two tracks, whose rows
// say they lie in main/Old, and returns its store and library root. The
// files are not written.
func plantLibrary(t *testing.T) (h *store.Handle, dir, lib string) {
	t.Helper()
	dir = newStateDir(t)
	h = openWrite(t, dir)
	plantTracks(t, h, 2)
	update(t, h, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE albums SET rel_dir = CAST('Old' AS BLOB), album_key = randomblob(32)`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE tracks SET rel_path = CAST('Old/' || CAST(rel_path AS TEXT) AS BLOB)`)
		return err
	})
	return h, dir, t.TempDir()
}

// moveRows says in tx that the album and its tracks lie in main/New.
func moveRows(ctx context.Context, tx *store.Tx) error {
	if _, err := tx.Exec(ctx, `UPDATE albums SET rel_dir = CAST('New' AS BLOB)`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE tracks SET rel_path = CAST('New/' || substr(CAST(rel_path AS TEXT), 5) AS BLOB)`)
	return err
}

// trackFiles lists where the rows of db say the tracks lie under the
// library root.
func trackFiles(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(deadline(t), `SELECT CAST(c.root_path AS TEXT) || '/' || CAST(t.rel_path AS TEXT)
		FROM tracks t JOIN collections c ON c.id = t.collection_id ORDER BY 1`)
	if err != nil {
		t.Fatalf("read the snapshot's tracks: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var files []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			t.Fatalf("read the snapshot's tracks: %v", err)
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the snapshot's tracks: %v", err)
	}
	return files
}

// TestBackup_RepairMidway: a repair that ends during the library's sync,
// after its files have crossed, makes the run sync the library again, so
// the remote's files are the ones its snapshot describes. Fixture state:
// one album whose repair is open. A repair that ends done moves the files
// and the rows; one that ends refused puts back files it had moved, and
// the rows never changed. The remote holds an older copy of one track, so
// both syncs archive a file at the same path.
func TestBackup_RepairMidway(t *testing.T) {
	_, picture := pictureHash(0xab)
	for _, tt := range []struct {
		state    string
		from, to string
	}{
		{state: "done", from: "main/Old", to: "main/New"},
		{state: "refused", from: "main/New", to: "main/Old"},
	} {
		t.Run(tt.state, func(t *testing.T) {
			h, _, lib := plantLibrary(t)
			writeTree(t, lib, tt.from+"/t0.flac", tt.from+"/t1.flac")
			plantOpenRepair(t, h)
			r := newHeldRun(t, h, lib)
			writeTree(t, r.job.PicturesDir, picture)
			older := filepath.Join(r.remoteDir, "library", tt.from, "t0.flac")
			writeTree(t, filepath.Join(r.remoteDir, "library"), tt.from+"/t0.flac")
			if err := os.WriteFile(older, []byte("older bytes"), 0o644); err != nil {
				t.Fatal(err)
			}

			r.start(t)
			r.duringSync(t, func() {
				update(t, h, func(ctx context.Context, tx *store.Tx) error {
					if tt.state == "done" {
						if err := moveRows(ctx, tx); err != nil {
							return err
						}
					}
					if err := closeRepair(ctx, tx, tt.state); err != nil {
						return err
					}
					return os.Rename(filepath.Join(lib, tt.from), filepath.Join(lib, tt.to))
				})
			})
			wantCode(t, r.finish(t), "")

			want := []string{tt.to + "/t0.flac", tt.to + "/t1.flac"}
			if got := trackFiles(t, r.snapshot(t)); !slices.Equal(got, want) {
				t.Errorf("the snapshot's rows name %q, want %q", got, want)
			}
			if got := treeFiles(t, filepath.Join(r.remoteDir, "library")); !slices.Equal(got, want) {
				t.Errorf("remote library/ holds %q, want the snapshot's %q", got, want)
			}
			if got := treeFiles(t, filepath.Join(r.remoteDir, "pictures")); !slices.Equal(got, []string{picture}) {
				t.Errorf("remote pictures/ holds %q, want %q", got, picture)
			}
			if got := len(r.syncs(t, "pictures")); got != 1 {
				t.Errorf("the run synced the pictures %d times, want once", got)
			}

			stamps := r.libraryStamps(t)
			if len(stamps) != 2 {
				t.Fatalf("the library synced under %q, want two syncs", stamps)
			}
			if stamps[0] != runStamp || stamps[1] <= stamps[0] {
				t.Errorf("the library synced under %q, want %s and then a later stamp", stamps, runStamp)
			}
			archive := filepath.Join(r.remoteDir, "archive")
			wantArchive := []string{
				stamps[0] + "/" + tt.from + "/t0.flac",
				stamps[1] + "/" + tt.from + "/t0.flac",
				stamps[1] + "/" + tt.from + "/t1.flac",
			}
			if got := treeFiles(t, archive); !slices.Equal(got, wantArchive) {
				t.Errorf("remote archive/ holds %q, want %q", got, wantArchive)
			}
			got, err := os.ReadFile(filepath.Join(archive, wantArchive[0]))
			if err != nil || string(got) != "older bytes" {
				t.Errorf("the first sync's archived file reads %q, %v; want the older bytes", got, err)
			}
		})
	}
}

// TestBackup_RepairEveryTime: a run whose every library sync meets a
// repair that ends gives up after the third, sends no snapshot, and
// leaves no copy behind. The next run, which meets none, succeeds.
func TestBackup_RepairEveryTime(t *testing.T) {
	h, dir, lib := plantLibrary(t)
	writeTree(t, lib, "main/Old/t0.flac", "main/Old/t1.flac")
	r := newHeldRun(t, h, lib)

	r.start(t)
	for range 3 {
		plantOpenRepair(t, h)
		r.duringSync(t, func() {
			update(t, h, func(ctx context.Context, tx *store.Tx) error { return closeRepair(ctx, tx, "done") })
		})
	}
	wantCode(t, r.finish(t), "library_changing")
	if got := r.libraryStamps(t); len(got) != 3 {
		t.Errorf("the library synced under %q, want three syncs", got)
	}
	if got := treeFiles(t, filepath.Join(r.remoteDir, "snapshots")); len(got) != 0 {
		t.Errorf("snapshots/ holds %q, want nothing", got)
	}
	if got := backupStages(t, dir); len(got) != 0 {
		t.Errorf("staging/ holds %q, want no copy", got)
	}

	r.start(t)
	wantCode(t, r.finish(t), "")
	if got := r.libraryStamps(t); len(got) != 4 {
		t.Errorf("both runs synced the library under %q, want one sync more", got)
	}
	r.snapshot(t)
}

// TestBackup_OpenRepairAndAddition: a repair that opens during the
// library's sync and stays open, and an album added during it, each leave
// the run at one sync.
func TestBackup_OpenRepairAndAddition(t *testing.T) {
	for _, tt := range []struct {
		name string
		act  func(t *testing.T, h *store.Handle, lib string)
	}{
		{
			name: "a repair opens",
			act:  func(t *testing.T, h *store.Handle, _ string) { plantOpenRepair(t, h) },
		},
		{
			name: "an album is added",
			act: func(t *testing.T, h *store.Handle, lib string) {
				writeTree(t, lib, "main/Artist/Album/t0.flac")
				update(t, h, func(ctx context.Context, tx *store.Tx) error {
					var user, coll id.ID
					if err := tx.QueryRow(ctx, `SELECT user_id, id FROM collections`).Scan(&user, &coll); err != nil {
						return err
					}
					album := id.New()
					if err := plantAlbum(ctx, tx, user, coll, album); err != nil {
						return err
					}
					_, err := tx.Exec(ctx, plantTrackSQL, id.New(), album, coll, []byte("Artist/Album/t0.flac"))
					return err
				})
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _, lib := plantLibrary(t)
			writeTree(t, lib, "main/Old/t0.flac", "main/Old/t1.flac")
			r := newHeldRun(t, h, lib)

			r.start(t)
			r.duringSync(t, func() { tt.act(t, h, lib) })
			wantCode(t, r.finish(t), "")
			if got := r.libraryStamps(t); !slices.Equal(got, []string{runStamp}) {
				t.Errorf("the library synced under %q, want one sync under %s", got, runStamp)
			}
			r.snapshot(t)
		})
	}
}

// TestBackup_WaitsForAWrite: a repair that has moved its files and not
// committed when the library's sync ends is closed in the rows the run
// copies, and the library syncs again.
func TestBackup_WaitsForAWrite(t *testing.T) {
	h, _, lib := plantLibrary(t)
	writeTree(t, lib, "main/Old/t0.flac", "main/Old/t1.flac")
	plantOpenRepair(t, h)
	r := newHeldRun(t, h, lib)

	moved, commit, committed := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	ctx := deadline(t)
	r.start(t)
	r.duringSync(t, func() {
		go func() {
			committed <- h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
				if err := moveRows(ctx, tx); err != nil {
					return err
				}
				if err := closeRepair(ctx, tx, "done"); err != nil {
					return err
				}
				if err := os.Rename(filepath.Join(lib, "main/Old"), filepath.Join(lib, "main/New")); err != nil {
					return err
				}
				close(moved)
				<-commit
				return nil
			})
		}()
		select {
		case <-moved:
		case err := <-committed:
			t.Fatalf("the repair ended early: %v", err)
		}
	})
	// A run that doesn't wait reaches the send within this second.
	hold := time.After(time.Second)
	for holding := true; holding; {
		select {
		case phase := <-r.phases:
			holding = phase != "sending the store"
		case <-hold:
			holding = false
		}
	}
	close(commit)
	if err := <-committed; err != nil {
		t.Fatalf("commit the repair: %v", err)
	}
	wantCode(t, r.finish(t), "")

	db := r.snapshot(t)
	var state string
	if err := db.QueryRowContext(deadline(t), `SELECT state FROM album_repairs`).Scan(&state); err != nil || state != "done" {
		t.Errorf("the snapshot's repair is %q, %v; want done", state, err)
	}
	want := []string{"main/New/t0.flac", "main/New/t1.flac"}
	if got := trackFiles(t, db); !slices.Equal(got, want) {
		t.Errorf("the snapshot's rows name %q, want %q", got, want)
	}
	if got := treeFiles(t, filepath.Join(r.remoteDir, "library")); !slices.Equal(got, want) {
		t.Errorf("remote library/ holds %q, want the snapshot's %q", got, want)
	}
	if got := r.libraryStamps(t); len(got) != 2 {
		t.Errorf("the library synced under %q, want two syncs", got)
	}
}

// TestBackup_WriteNeverEnds: a write that another process holds past the
// store's busy timeout fails the run before it copies the store.
func TestBackup_WriteNeverEnds(t *testing.T) {
	_, dir, lib := plantLibrary(t)
	writeTree(t, lib, "main/Old/t0.flac", "main/Old/t1.flac")
	h, err := store.OpenWrite(deadline(t), dir, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	other := openWrite(t, dir)
	r := newHeldRun(t, h, lib)

	r.start(t)
	r.duringSync(t, func() {
		held, end, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
		ctx := deadline(t)
		go func() {
			defer close(ended)
			_ = other.Update(ctx, func(context.Context, *store.Tx) error {
				close(held)
				<-end
				return nil
			})
		}()
		<-held
		t.Cleanup(func() { close(end); <-ended })
	})
	wantCode(t, r.finish(t), "snapshot_failed")
	if got := treeFiles(t, filepath.Join(r.remoteDir, "snapshots")); len(got) != 0 {
		t.Errorf("snapshots/ holds %q, want nothing", got)
	}
	if got := backupStages(t, dir); len(got) != 0 {
		t.Errorf("staging/ holds %q, want no copy", got)
	}
}

// TestBackup_RepeatChecksTheLibrary: a repeated sync runs the library's
// guard again, so a library that was lost during the first sync never
// moves the remote's files into the archive.
func TestBackup_RepeatChecksTheLibrary(t *testing.T) {
	h, _, lib := plantLibrary(t)
	writeTree(t, lib, "main/Old/t0.flac", "main/Old/t1.flac")
	plantOpenRepair(t, h)
	r := newHeldRun(t, h, lib)

	r.start(t)
	r.duringSync(t, func() {
		update(t, h, func(ctx context.Context, tx *store.Tx) error { return closeRepair(ctx, tx, "done") })
		if err := os.RemoveAll(filepath.Join(lib, "main")); err != nil {
			t.Fatal(err)
		}
	})
	wantCode(t, r.finish(t), "library_short")
	want := []string{"main/Old/t0.flac", "main/Old/t1.flac"}
	if got := treeFiles(t, filepath.Join(r.remoteDir, "library")); !slices.Equal(got, want) {
		t.Errorf("remote library/ holds %q, want %q", got, want)
	}
}
