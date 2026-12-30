package intake

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// TestStartRefusedAtTheLease is AC 27's first clause: while another
// process holds the intake lease, Start refuses naming it, and no
// recovery runs: an orphaned submissions/ directory and a checking
// submission whose bytes are missing are both left as they were.
func TestStartRefusedAtTheLease(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	tracks := twoTrackAlbum(t)
	c := f.checkingWith(t, m, albumOf(tracks...), tracks...)
	if err := os.Remove(f.path(tusOf(c.files[0].id))); err != nil {
		t.Fatal(err)
	}
	orphan := "submissions/" + id.New().String() + "/x/leftover"
	f.write(t, orphan, []byte("bytes"))

	held, err := f.h.TakeKindLease("intake")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Release() }()

	err = f.in.Start(t.Context())
	if !errors.Is(err, store.ErrLeaseBusy) {
		t.Fatalf("Start under a held lease = %v, want ErrLeaseBusy", err)
	}
	if !f.exists(t, orphan) {
		t.Error("the orphaned directory was removed before the lease was taken")
	}
	if got := stateOf(t, f.h, c.id); got != "checking" {
		t.Errorf("state = %q, want checking: reconcile ran before the lease", got)
	}
}

// TestStartupExpiresWhatARestoreLeftWithoutBytes is AC 27's restored
// store: an accepted and a checking submission over empty staging both
// expire with a reason naming their files, which ends their
// reservations, and a re-upload of the accepted tracks is not refused
// as a twin.
func TestStartupExpiresWhatARestoreLeftWithoutBytes(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	track := cdTrack(7, 1).encode(t)
	accepted := f.checkingWith(t, m, tracksOf(track), track)
	f.in.check(deadline(t), accepted.id)
	if got := stateOf(t, f.h, accepted.id); got != "accepted" {
		t.Fatalf("fixture state %q, want accepted", got)
	}
	tracks := twoTrackAlbum(t)
	checking := f.checkingWith(t, m, albumOf(tracks...), tracks...)
	if err := os.RemoveAll(f.path("tus")); err != nil {
		t.Fatal(err)
	}

	if err := f.in.startup(deadline(t)); err != nil {
		t.Fatalf("startup: %v", err)
	}

	for _, c := range []createdSubmission{accepted, checking} {
		if got := stateOf(t, f.h, c.id); got != "expired" {
			t.Errorf("state = %q, want expired", got)
		}
		if _, reason := lastEvent(t, f.h, c.id); !strings.Contains(reason, c.files[0].path) {
			t.Errorf("expiry reason %q names no missing file", reason)
		}
	}
	if use, err := memberUseOf(t, f.h, m); err != nil || use != 0 {
		t.Errorf("member use = %d, %v after both expired, want 0", use, err)
	}

	again := f.checkingWith(t, m, tracksOf(track), track)
	f.in.check(deadline(t), again.id)
	if got := stateOf(t, f.h, again.id); got != "accepted" {
		t.Errorf("re-upload = %q with verdicts %v, want accepted", got, fileVerdicts(t, f.h, again.id))
	}
	assertStatesMatchEvents(t, f.h)
}

// TestStartupReconcilesArchivesByTheirStagedSet is AC 27's two ZIPs and
// the truncated member: a ZIP past its verdict is tested against its
// members and never its archive, by size as well as presence, and a ZIP
// in check_unfinished keeps its archive.
func TestStartupReconcilesArchivesByTheirStagedSet(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)

	accepted := twoTrackZIP(t)
	acc := f.checkingWith(t, m, zipped(gate.UnitTrack, accepted), accepted)
	f.in.check(deadline(t), acc.id)
	if got := stateOf(t, f.h, acc.id); got != "accepted" || f.exists(t, tusOf(acc.files[0].id)) {
		t.Fatalf("fixture: accepted ZIP in %q, archive still staged %v", got, f.exists(t, tusOf(acc.files[0].id)))
	}
	accMembers := membersOf(t, f.h, acc.id)

	truncated := twoTrackZIP(t)
	tr := f.checkingWith(t, m, zipped(gate.UnitAlbum, truncated), truncated)
	f.in.check(deadline(t), tr.id)
	if got := stateOf(t, f.h, tr.id); got != "matching" {
		t.Fatalf("fixture: ZIP album in %q, want matching", got)
	}
	member := xOf(tr.id, membersOf(t, f.h, tr.id)["02.flac"])
	whole := f.read(t, member)
	f.write(t, member, whole[:len(whole)-10])

	held := twoTrackZIP(t)
	cu := f.checkingWith(t, m, zipped(gate.UnitAlbum, held), held)
	f.s.freeBytes = func(string) (uint64, error) { return 0, errors.New("statfs: input/output error") }
	f.in.check(deadline(t), cu.id)
	f.s.freeBytes = func(string) (uint64, error) { return plentyFree, nil }
	if got := stateOf(t, f.h, cu.id); got != "check_unfinished" {
		t.Fatalf("fixture: ZIP in %q, want check_unfinished", got)
	}

	before := map[string][]byte{}
	for path, id := range accMembers {
		before[path] = f.read(t, xOf(acc.id, id))
	}

	if err := f.in.startup(deadline(t)); err != nil {
		t.Fatalf("startup: %v", err)
	}

	if got := stateOf(t, f.h, tr.id); got != "expired" {
		t.Errorf("a matching ZIP with a truncated member = %q, want expired", got)
	}
	if got := stateOf(t, f.h, acc.id); got != "accepted" {
		t.Errorf("an accepted ZIP whose archive is gone = %q, want accepted", got)
	}
	for path, id := range accMembers {
		if !bytes.Equal(f.read(t, xOf(acc.id, id)), before[path]) {
			t.Errorf("accepted member %s changed or gone", path)
		}
	}
	if got := stateOf(t, f.h, cu.id); got != "check_unfinished" {
		t.Errorf("a check_unfinished ZIP = %q, want check_unfinished", got)
	}
	if !bytes.Equal(f.read(t, tusOf(cu.files[0].id)), held) {
		t.Error("a check_unfinished ZIP's archive changed or gone")
	}
	assertStatesMatchEvents(t, f.h)
}

// TestStartupTreatsTheProbeStatesAsMatching: a ZIP album the probe left
// in pushed_back or match_unavailable is staged as matching staged it.
// A truncated member expires it, a whole one keeps it, and its archive,
// should it reappear, is not kept.
//
// Mutations: stagedSet's archive-member clause omits the two states, so
// the truncated album is not expired; kept keeps an archive in them.
func TestStartupTreatsTheProbeStatesAsMatching(t *testing.T) {
	for _, st := range []state{statePushedBack, stateMatchUnavailable} {
		t.Run(string(st), func(t *testing.T) {
			f := newIntakeFixture(t)
			m := member(t, f.h)
			probed := func(archive []byte) createdSubmission {
				return f.probedTo(t, m, st, zipped(gate.UnitAlbum, archive), archive)
			}
			whole, cut := twoTrackZIP(t), twoTrackZIP(t)
			kept, truncated := probed(whole), probed(cut)
			member := xOf(truncated.id, membersOf(t, f.h, truncated.id)["02.flac"])
			f.write(t, member, f.read(t, member)[:10])
			f.stageUpload(t, kept.files[0].id, whole)

			if err := f.in.startup(deadline(t)); err != nil {
				t.Fatalf("startup: %v", err)
			}

			if got := stateOf(t, f.h, truncated.id); got != "expired" {
				t.Errorf("a %s ZIP with a truncated member = %q, want expired", st, got)
			}
			if got := stateOf(t, f.h, kept.id); got != string(st) {
				t.Errorf("a whole %s ZIP = %q, want %s", st, got, st)
			}
			for path, id := range membersOf(t, f.h, kept.id) {
				if !f.exists(t, xOf(kept.id, id)) {
					t.Errorf("a whole %s ZIP lost member %s", st, path)
				}
			}
			if f.exists(t, tusOf(kept.files[0].id)) {
				t.Errorf("a %s ZIP's archive is still staged", st)
			}
			assertStatesMatchEvents(t, f.h)
		})
	}
}

// TestStartupCleansUpAndReceives covers the startup pass's other steps:
// a submissions/ directory with no row and a rejected submission's
// leftover bytes go; an unreceived upload whose .info is torn loses both
// files, so the client's HEAD gets 404 and creates it again; and an
// upload whose last byte landed with no receipt is received, moving its
// submission to checking (AC 11's restart clause).
func TestStartupCleansUpAndReceives(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)

	orphan := "submissions/" + id.New().String()
	f.write(t, orphan+"/x/leftover", []byte("bytes"))

	tracks := twoTrackAlbum(t)
	tracks[0] = flipped(tracks[0])
	rejected := f.checkingWith(t, m, albumOf(tracks...), tracks...)
	f.in.check(deadline(t), rejected.id)
	if got := stateOf(t, f.h, rejected.id); got != "rejected" {
		t.Fatalf("fixture state %q, want rejected", got)
	}
	f.stageUpload(t, rejected.files[0].id, tracks[0])

	torn := mustCreate(t, f.s, m, album(10), testLimits())
	f.write(t, tusOf(torn.files[0].id), []byte("abc"))
	f.write(t, tusOf(torn.files[0].id)+".info", nil)

	whole := mustCreate(t, f.s, m, album(5), testLimits())
	f.stageUpload(t, whole.files[0].id, []byte("abcde"))

	if err := f.in.startup(deadline(t)); err != nil {
		t.Fatalf("startup: %v", err)
	}

	if f.exists(t, orphan) {
		t.Error("a submissions/ directory with no row survived")
	}
	if f.exists(t, tusOf(rejected.files[0].id)) || f.exists(t, tusOf(rejected.files[0].id)+".info") {
		t.Error("a rejected submission's leftover bytes survived")
	}
	if f.exists(t, tusOf(torn.files[0].id)) || f.exists(t, tusOf(torn.files[0].id)+".info") {
		t.Error("an upload with a torn .info kept its files")
	}
	if got := stateOf(t, f.h, torn.id); got != "uploading" {
		t.Errorf("the torn upload's submission = %q, want uploading", got)
	}
	if at := receivedAt(t, f.s, whole.files[0].id); at == nil {
		t.Error("a whole upload with no receipt is still unreceived")
	}
	if got := stateOf(t, f.h, whole.id); got != "checking" {
		t.Errorf("its submission = %q, want checking", got)
	}
	assertStatesMatchEvents(t, f.h)
}

// TestStagedSetIsKept runs stagedSet over one file in every state, unit,
// container, role, verdict, and receipt, and holds that cleanup keeps
// every file it selects: a staged file the closed list took would be
// bytes reconcile then finds missing.
func TestStagedSetIsKept(t *testing.T) {
	h := openTestStore(t)
	owner, coll := seedOwnerAndCollection(t, h)
	type file struct {
		st        state
		unit      gate.Unit
		container gate.Container
		role      role
		failed    bool
		received  bool
	}
	files := map[id.ID]file{}
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, st := range states {
			for _, unit := range []gate.Unit{gate.UnitAlbum, gate.UnitTrack} {
				for _, c := range []gate.Container{gate.ContainerFiles, gate.ContainerZip} {
					roles := []role{roleAudio, roleExtra}
					if c == gate.ContainerZip {
						roles = append(roles, roleArchive)
					}
					for _, r := range roles {
						for _, failed := range []bool{false, true} {
							for _, received := range []bool{false, true} {
								sub, fid := id.New(), id.New()
								if _, err := tx.Exec(ctx, `INSERT INTO submissions
									(id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes, reserved_bytes, created_at, updated_at)
									VALUES (?, ?, ?, ?, ?, ?, 'bandcamp', 1, 1, 1, 1)`, sub, owner, coll, string(unit), string(c), string(st)); err != nil {
									return err
								}
								var verdict, receivedAt any
								if failed {
									verdict = "bad_extension"
								}
								if received {
									receivedAt = 1
								}
								if _, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, received_at, verdict)
									VALUES (?, ?, ?, 1, ?, ?, ?)`, fid, sub, []byte("a"), string(r), receivedAt, verdict); err != nil {
									return err
								}
								files[fid] = file{st, unit, c, r, failed, received}
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed files: %v", err)
	}

	staged, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (id.ID, error) {
		var sub, fid id.ID
		var path []byte
		var size int64
		var member bool
		return fid, rows.Scan(&sub, &fid, &path, &size, &member)
	}, stagedSet, stagedSetArgs...)
	if err != nil {
		t.Fatalf("run stagedSet: %v", err)
	}
	if len(staged) == 0 {
		t.Fatal("stagedSet selected no file")
	}
	for _, fid := range staged {
		f := files[fid]
		if !kept(f.st, f.unit, f.role, f.failed) {
			t.Errorf("stagedSet selects a file cleanup takes: %+v", f)
		}
	}
}

// TestRestartProbesAMatchingAlbum is AC 27's matching restart: an album
// left in matching when the process stopped is probed by the next start's
// workers and reaches its outcome.
//
// Mutation: the worker's queue reads checking alone.
func TestRestartProbesAMatchingAlbum(t *testing.T) {
	f := newIntakeFixture(t)
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	g := f.restart(t)
	g.in.cfg.Probe.Client = newMBFake(t, &mbFake{releases: probeReleases()}).client(t)
	if err := g.in.Start(deadline(t)); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if got := g.await(t, sub, "matching"); got != "accepted" {
		t.Fatalf("state after the restart = %q (%s), want accepted", got, eventKinds(t, g.h, sub))
	}
	assertStatesMatchEvents(t, g.h)
}

// movedAlbum accepts sub, stops its admission after the rename with the
// commit lost, and removes its staged files, as a restore of the library
// does: home, its album in the library, holds the only copy, and its
// journal entry is open.
func (f *admitFixture) movedAlbum(t *testing.T, m identity.UserID) (sub createdSubmission, home string) {
	t.Helper()
	sub = f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 21), scan(t))...)
	return sub, f.moved(t, sub.id)
}

func (f *admitFixture) moved(t *testing.T, sub id.ID) (home string) {
	t.Helper()
	interruptions[2].stop(t, f, sub)
	removeAll(t, f.path("tus"))
	home = filepath.Join(f.rootOf(t, sub), "Portishead", "Dummy")
	if n := len(fileSums(t, home)); n < 2 {
		t.Fatalf("the fixture's album holds %d files, want its tracks at least", n)
	}
	return home
}

// end expires accepted submission sub, as a startup before this one did
// when it found the staged files gone.
func (f *admitFixture) end(t *testing.T, sub id.ID) {
	t.Helper()
	if err := f.s.expire(deadline(t), sub, "its staged files are missing", stateAccepted); err != nil {
		t.Fatalf("end the upload: %v", err)
	}
}

// restarted runs a fresh Intake's startup pass and returns its log.
func (f *admitFixture) restarted(t *testing.T) string {
	t.Helper()
	var logged bytes.Buffer
	cover := f.in.cfg.Cover
	f.restartAdmit(t)
	f.in.cfg.Cover = cover
	f.in.cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))
	if err := f.in.startup(deadline(t)); err != nil {
		t.Fatalf("startup: %v", err)
	}
	return logged.String()
}

// TestStartupFinishesTheMoveBeforeItExpires: startup admits an album
// whose rename ran and whose commit was lost, though its staged files are
// gone, and never expires an upload whose entry it couldn't finish.
// Fixture state: an accepted album already in the library, its entry
// open, and staging empty of its files. In the second case a track in the
// library changed, which fails finishOpen.
//
// Mutation: expire-first, reconcile runs ahead of finishOpen and doesn't
// pass over an open entry.
func TestStartupFinishesTheMoveBeforeItExpires(t *testing.T) {
	t.Run("finished", func(t *testing.T) {
		f, _, m := coverFixture(t)
		sub, home := f.movedAlbum(t, m)
		want := fileSums(t, home)

		f.restarted(t)

		if got := stateOf(t, f.h, sub.id); got != "admitted" {
			t.Fatalf("state %q (%s), want admitted", got, eventKinds(t, f.h, sub.id))
		}
		if got := fileSums(t, home); !maps.Equal(got, want) {
			t.Errorf("the library holds %v, want %v", got, want)
		}
		if got := journal(t, f, sub.id); len(got) != 1 || got["done"] != 1 {
			t.Errorf("journal = %v, want one done row", got)
		}
		assertStatesMatchEvents(t, f.h)
	})

	t.Run("finishOpen failed", func(t *testing.T) {
		f, _, m := coverFixture(t)
		sub, home := f.movedAlbum(t, m)
		f.damage(t, home)

		log := f.restarted(t)

		if !strings.Contains(log, "startup admission") {
			t.Fatalf("finishOpen didn't fail, so the case proves nothing:\n%s", log)
		}
		if got := stateOf(t, f.h, sub.id); got != "accepted" {
			t.Errorf("state %q (%s), want accepted", got, eventKinds(t, f.h, sub.id))
		}
		if got := openEntries(t, f); got != 1 {
			t.Errorf("%d journal entries open, want 1", got)
		}
	})
}

// TestStartupKeepsAnEndedUploadsAlbum: startup moves the album of an
// upload that ended after its rename into kept/, whole, and closes the
// entry. Fixture state: an expired upload whose album is in the library
// with two tracks, a scan, and a cover.jpg no row records, and whose entry
// is open. In the second case an earlier pass moved the folder and lost
// its close. In the third the upload is separate tracks, and the Library
// took one between a first plan, which recorded its place, and the plan
// that ran.
//
// Mutation: the check reads a file with a verdict too, and misses the
// third case's held track.
func TestStartupKeepsAnEndedUploadsAlbum(t *testing.T) {
	ended := func(t *testing.T) (f *admitFixture, sub id.ID, home string) {
		t.Helper()
		f, shelf, m := coverFixture(t)
		c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 21), scan(t))...)
		cover, _ := keptPicture(t, 3)
		shelf.set(c.id, cover)
		home = f.moved(t, c.id)
		if _, ok := fileSums(t, home)["cover.jpg"]; !ok {
			t.Fatal("the fixture's album has no cover.jpg")
		}
		f.end(t, c.id)
		return f, c.id, home
	}
	assertKept := func(t *testing.T, f *admitFixture, sub id.ID, home string, want map[string]string) {
		t.Helper()
		if got := fileSums(t, f.path("kept/"+sub.String())); !maps.Equal(got, want) {
			t.Errorf("the kept folder holds %v, want %v", got, want)
		}
		if _, err := os.Lstat(home); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the library folder is still there: %v", err)
		}
		if _, err := os.Lstat(filepath.Dir(home)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the empty artist folder is still there: %v", err)
		}
		if got := journal(t, f, sub); len(got) != 1 || got["refused"] != 1 {
			t.Errorf("journal = %v, want one refused row", got)
		}
		if got := stateOf(t, f.h, sub); got != "expired" {
			t.Errorf("state %q, want expired", got)
		}
	}

	t.Run("in the library", func(t *testing.T) {
		f, sub, home := ended(t)
		want := fileSums(t, home)

		log := f.restarted(t)

		assertKept(t, f, sub, home, want)
		for _, place := range []string{"kept/" + sub.String(), home} {
			if !strings.Contains(log, place) {
				t.Errorf("the log doesn't name %s:\n%s", place, log)
			}
		}
	})

	t.Run("moved with its close lost", func(t *testing.T) {
		f, sub, home := ended(t)
		want := fileSums(t, home)
		rename(t, home, f.path("kept/"+sub.String()))

		f.restarted(t)

		assertKept(t, f, sub, home, want)
	})

	t.Run("separate tracks with one held", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		sub := f.acceptedTracks(t, m, []string{"Mysterons", "Sour Times"},
			cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t)).id
		lib, p := f.planned(t, sub)
		if err := f.in.abandon(deadline(t), lib, p); err != nil {
			t.Fatalf("abandon the first plan: %v", err)
		}
		f.plantLibraryTrack(t, m, gateAudioKey(t, f, sub, "01.flac"))
		interruptions[2].stop(t, f, sub)
		removeAll(t, f.path("tus"))
		if v := verdictOf(t, f, sub, "01.flac"); v != "already_in_library" {
			t.Fatalf("the held track's verdict = %q, want already_in_library", v)
		}
		home := filepath.Join(f.rootOf(t, sub), tracksDir(sub))
		want := fileSums(t, home)
		if _, ok := want["02 Sour Times.flac"]; !ok || len(want) != 1 {
			t.Fatalf("the fixture's folder holds %v, want the second track alone", want)
		}
		f.end(t, sub)

		f.restarted(t)

		if got := fileSums(t, f.path("kept/"+sub.String())); !maps.Equal(got, want) {
			t.Errorf("the kept folder holds %v, want %v", got, want)
		}
		if _, err := os.Lstat(home); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the library folder is still there: %v", err)
		}
		if got := openEntries(t, f); got != 0 {
			t.Errorf("%d journal entries open, want 0", got)
		}
	})
}

// TestStartupDiscardsAnEndedUploadsBuild: an upload that ended before its
// rename loses only its build, and its entry closes. Fixture state: an
// expired upload whose entry is open, its build whole in staging, and
// nothing at its place in the library.
//
// Mutation: finishEnded doesn't look for the build in staging.
func TestStartupDiscardsAnEndedUploadsBuild(t *testing.T) {
	f, _, m := coverFixture(t)
	sub := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 21), scan(t))...).id
	interruptions[1].stop(t, f, sub)
	f.end(t, sub)
	if !f.exists(t, buildDir(sub)) {
		t.Fatal("the fixture has no build in staging")
	}
	library := fileSums(t, f.library)

	f.restarted(t)

	if f.exists(t, buildDir(sub)) {
		t.Error("the build is still in staging")
	}
	if f.exists(t, "kept/"+sub.String()) {
		t.Error("a build that never reached the library was kept")
	}
	if got := fileSums(t, f.library); !maps.Equal(got, library) {
		t.Errorf("the library holds %v, want %v", got, library)
	}
	if got := journal(t, f, sub); len(got) != 1 || got["refused"] != 1 {
		t.Errorf("journal = %v, want one refused row", got)
	}
}

// TestStartupLeavesAnotherAlbumsFolder: an ended upload's entry closes
// over a library folder that may be another album's, and the library
// stays as it was. Fixture state: an expired upload whose album is in the
// library and whose entry is open, then one change a case. The row case
// is an admitted album's row moved to that place, with every file still
// the upload's own.
//
// Mutations: no-compare, the folder's files are not checked; no-row-check,
// the albums table is not read.
func TestStartupLeavesAnotherAlbumsFolder(t *testing.T) {
	type fixture struct {
		*admitFixture
		sub  id.ID
		home string
	}
	ended := func(t *testing.T) fixture {
		t.Helper()
		f, shelf, m := coverFixture(t)
		cover, _ := keptPicture(t, 3)
		dir := f.albumDir(t, f.admittedWith(t, shelf, m, 41, cover))
		// The first album gives up its place, so the upload takes it.
		rename(t, dir, filepath.Join(filepath.Dir(filepath.Dir(dir)), "Elsewhere", "Portishead", "Dummy"))
		f.exec(t, `UPDATE tracks SET rel_path = CAST('Elsewhere/' || CAST(rel_path AS TEXT) AS BLOB)`)
		f.exec(t, `UPDATE albums SET rel_dir = ?`, []byte("Elsewhere/Portishead/Dummy"))
		sub, home := f.movedAlbum(t, m)
		f.end(t, sub.id)
		return fixture{f, sub.id, home}
	}

	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f fixture)
		cause  string
	}{
		{"a changed file", func(t *testing.T, f fixture) { f.damage(t, f.home) }, "its record"},
		{"an extra file", func(t *testing.T, f fixture) {
			f.overwrite(t, filepath.Join(f.home, "03 Strangers.flac"), []byte("another album's"))
		}, "03 Strangers.flac"},
		{"a missing file", func(t *testing.T, f fixture) {
			removeAll(t, filepath.Join(f.home, "02 Sour Times.flac"))
		}, "02 Sour Times.flac"},
		{"a symlink out of the library", func(t *testing.T, f fixture) {
			removeAll(t, f.home)
			f.write(t, "elsewhere.flac", []byte("another album's"))
			if err := os.Symlink(f.path("elsewhere.flac"), f.home); err != nil {
				t.Fatal(err)
			}
		}, "it is no directory"},
		{"an album row there", func(t *testing.T, f fixture) {
			f.exec(t, `UPDATE albums SET rel_dir = ?`, []byte("Portishead/Dummy"))
		}, "an album in the database has its place"},
		{"a taken kept folder", func(t *testing.T, f fixture) {
			f.write(t, "kept/"+f.sub.String()+"/01 Mysterons.flac", []byte("kept before"))
		}, "its kept folder is taken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := ended(t)
			tc.change(t, f)
			library, kept := fileSums(t, f.library), fileSums(t, f.path("kept"))

			log := f.restarted(t)

			if got := fileSums(t, f.library); !maps.Equal(got, library) {
				t.Errorf("the library holds %v, want %v", got, library)
			}
			if got := fileSums(t, f.path("kept")); !maps.Equal(got, kept) {
				t.Errorf("kept/ holds %v, want %v", got, kept)
			}
			if got := journal(t, f.admitFixture, f.sub); len(got) != 1 || got["refused"] != 1 {
				t.Errorf("journal = %v, want one refused row", got)
			}
			if !strings.Contains(log, tc.cause) || !strings.Contains(log, f.home) {
				t.Errorf("the log gives no cause %q for %s:\n%s", tc.cause, f.home, log)
			}
		})
	}

	t.Run("a read error", func(t *testing.T) {
		f := ended(t)
		want := fileSums(t, f.home)
		song := filepath.Join(f.home, "02 Sour Times.flac")
		if err := os.Chmod(song, 0); err != nil {
			t.Fatal(err)
		}
		if r, err := os.Open(song); err == nil { //nolint:gosec // The path is the fixture's album.
			_ = r.Close()
			t.Skip("this user reads a file of mode 0")
		}

		f.restarted(t)

		if got := openEntries(t, f.admitFixture); got != 1 {
			t.Errorf("%d journal entries open after a read error, want 1", got)
		}
		if f.exists(t, "kept/"+f.sub.String()) {
			t.Error("a folder that couldn't be read was moved")
		}
		if err := os.Chmod(song, 0o600); err != nil {
			t.Fatal(err)
		}
		f.pass(t)
		if got := fileSums(t, f.path("kept/"+f.sub.String())); !maps.Equal(got, want) {
			t.Errorf("the next pass kept %v, want %v", got, want)
		}
	})
}

// TestKeptFolderIsNeverSwept: no pass of the server removes a file under
// kept/. Fixture state: a kept folder of an expired upload, whose row is
// there, and one of an upload no row names, as after an older restore,
// every file and directory older than each window. An orphaned build goes
// in the same startup, so the cleanup ran, and an admitted album's cover
// changed, so the repair pass has a repair to finish.
//
// Mutation: sweep-kept, cleanBuilds clears kept/ as it does admit/.
func TestKeptFolderIsNeverSwept(t *testing.T) {
	f, shelf, m := coverFixture(t)
	first, _ := keptPicture(t, 3)
	repaired := f.admittedWith(t, shelf, m, 41, first)
	sub := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 21), scan(t))...).id
	f.end(t, sub)
	old := f.clock.Now().Add(-100 * (testWindows.resume + testWindows.hold))
	for _, owner := range []id.ID{sub, id.New()} {
		dir := "kept/" + owner.String()
		for _, name := range []string{dir + "/01 Mysterons.flac", dir + "/Scans/folder.jpg"} {
			f.write(t, name, []byte("the only copy of "+name))
			f.setModTime(t, name, old)
		}
		f.setModTime(t, dir+"/Scans", old)
		f.setModTime(t, dir, old)
	}
	f.setModTime(t, "kept", old)
	orphan := buildDir(id.New())
	f.write(t, orphan+"/01 Gone.flac", []byte("debris"))
	want := fileSums(t, f.path("kept"))

	still := func(after string) {
		t.Helper()
		if got := fileSums(t, f.path("kept")); len(want) != 4 || !maps.Equal(got, want) {
			t.Fatalf("after %s kept/ holds %v, want %v", after, got, want)
		}
	}
	f.restarted(t)
	if f.exists(t, orphan) {
		t.Error("the orphaned build survived: the startup cleanup didn't run")
	}
	still("a startup")
	f.in.sweep(deadline(t))
	still("a sweep")
	if _, err := f.in.clean(deadline(t), testWindows.resume); err != nil {
		t.Fatalf("clean: %v", err)
	}
	if _, err := f.in.cleanBuilds(deadline(t)); err != nil {
		t.Fatalf("clean the builds: %v", err)
	}
	still("a cleanup")
	second, _ := keptPicture(t, 4)
	shelf.set(repaired, second)
	f.in.repairPass(deadline(t), fsys.RenameNoReplace)
	if got := repairs(t, f, repaired); len(got) != 1 || !strings.Contains(got[0], " done ") {
		t.Fatalf("repairs = %q, want one done: the repair pass did nothing", got)
	}
	still("a repair pass")
}
