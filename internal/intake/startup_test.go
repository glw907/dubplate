package intake

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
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
				c := f.checkingWith(t, m, zipped(gate.UnitAlbum, archive), archive)
				f.in.check(deadline(t), c.id)
				if err := f.s.commitProbe(deadline(t), c.id, probeOutcome{to: st}); err != nil {
					t.Fatalf("fixture: %v", err)
				}
				return c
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
