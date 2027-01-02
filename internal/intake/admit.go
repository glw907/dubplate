package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// admitDir is the directory under staging that holds each admission's
// build directory.
const admitDir = "admit"

// buildDir is where submission sub's album is built under staging,
// copied and tagged before the rename that admits it.
func buildDir(sub id.ID) string {
	return path.Join(admitDir, sub.String())
}

// keptDir is where finishEnded puts the album of ended submission sub under
// staging. The folder can be the only copy, so nothing removes it.
func keptDir(sub id.ID) string { return path.Join("kept", sub.String()) }

// admitEvery admits accepted albums, one at a time, at each wake, until
// ctx ends (record 0073). While it passes over an album whose cover walk
// runs, it also wakes every coverRecheck, since a walk's end pokes no
// one. It runs only when the intake knows the library's root.
func (in *Intake) admitEvery(ctx context.Context) {
	for {
		_, passed, err := in.admitPass(ctx)
		if err != nil && ctx.Err() == nil {
			in.cfg.Log.Error("intake: admission", "error", err)
		}
		var recheck <-chan time.Time
		if passed {
			recheck = time.After(coverRecheck)
		}
		select {
		case <-in.subs.admitWake:
		case <-recheck:
		case <-ctx.Done():
			return
		}
	}
}

// admitPass removes the build directories no open journal entry names
// and finishes an open entry first, then tries once to admit each
// submission admitQueue lists, in its order, and returns how many it
// took: admitted, or refused as already in the library or as changed
// since the gate read it. It passes over an album not yet ready, whose
// first cover walk runs, and reports whether it passed over any. An
// entry it cannot finish stops the pass, so no album is admitted while
// another's files may sit in the library without rows. A repair cut
// short is settled next, and one that can't be stops nothing. An album
// whose admission fails stays accepted for the next pass, with its cause
// recorded once, and the failures come back joined. With every album
// tried, it takes one repair, which taken does not count. A repair that
// waits for its cover's walk is passed over as an album is.
func (in *Intake) admitPass(ctx context.Context) (taken int, passed bool, err error) {
	// A build it can't remove ends the pass too, but only once an open
	// entry has had its turn, or its stop would reach no admin.
	_, cleanErr := in.cleanBuilds(ctx)
	taken, stuck, err := in.finishOpen(ctx)
	if stuck != nil {
		err = errors.Join(err, in.recordStop(ctx, *stuck, err))
	}
	if err := errors.Join(cleanErr, err); err != nil {
		return taken, false, err
	}
	in.recoverRepairs(ctx)
	var lib *os.Root
	defer func() {
		if lib != nil {
			_ = lib.Close()
		}
	}()
	tried := make(map[id.ID]bool)
	var errs []error
	for ctx.Err() == nil {
		// The queue is read again after each album, so a member's album
		// accepted during the pass goes ahead of a run's read before it
		// (record 0079).
		queue, err := in.admitQueue(ctx)
		if err != nil {
			return taken, passed, errors.Join(append(errs, err)...)
		}
		i := slices.IndexFunc(queue, func(w waiting) bool { return !tried[w.sub] })
		if i < 0 {
			passed = in.repairPass(ctx, fsys.RenameNoReplace) || passed
			break
		}
		w := queue[i]
		tried[w.sub] = true
		if lib == nil {
			if lib, err = os.OpenRoot(in.cfg.Library); err != nil {
				return taken, passed, fmt.Errorf("open the library: %w", err)
			}
		}
		ok, err := in.ready(ctx, w)
		if err != nil {
			// The album waits as one whose walk runs, so the next look
			// comes at the recheck and not at the next sweep.
			errs = append(errs, err)
			passed = true
			continue
		}
		if !ok {
			passed = true
			continue
		}
		if err := in.admitOne(ctx, lib, w.sub); err != nil {
			errs = append(errs, fmt.Errorf("admit %s: %w", w.sub, err), in.recordFailure(ctx, w.sub, err))
			// A rename whose commit was lost leaves its entry open, and
			// nothing else is admitted until the next pass finishes it.
			if moves, err := catalog.OpenMoves(ctx, in.cfg.Store); err != nil || len(moves) > 0 {
				errs = append(errs, err)
				break
			}
			continue
		}
		taken++
	}
	return taken, passed, errors.Join(errs...)
}

// admitQueue lists the accepted submissions the admitter takes, each
// bound for Unlisted music or matched to a release. A member's comes
// ahead of any a folder-admit run wrote (record 0079).
// Within each, the first to reach accepted comes first.
func (in *Intake) admitQueue(ctx context.Context) ([]waiting, error) {
	queue, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (waiting, error) {
		var w waiting
		var unit gate.Unit
		err := rows.Scan(&w.sub, &w.release, &unit, &w.acceptedAt)
		w.oneTrack = unit == gate.UnitTrack
		return w, err
	}, `SELECT s.id, coalesce(s.mb_release_id, ''), s.verdict_unit,
		coalesce((SELECT min(e.at) FROM submission_events e WHERE e.submission_id = s.id AND e.kind = ?), 0) AS accepted_at
		FROM submissions s JOIN collections c ON c.id = s.collection_id
		WHERE s.state = ? AND (c.intake_route = ? OR s.mb_release_id IS NOT NULL)
		ORDER BY s.`+fromRun+`, accepted_at, s.id`,
		stateAccepted, stateAccepted, string(routeUnlisted))
	if err != nil {
		return nil, fmt.Errorf("read the admission queue: %w", err)
	}
	return queue, nil
}

// finishOpen finishes each open journal entry, of which there is at most
// one, and returns how many it finished. The startup pass and every
// admitter pass call it before anything else is admitted. An entry it
// can't finish stays open and comes back as stuck, beside the cause. The
// admitter records the stop and mails the admins. The startup pass leaves
// that to the admitter's first pass, because no listener opens until the
// startup pass returns and a mail server can take seconds to answer.
func (in *Intake) finishOpen(ctx context.Context) (finished int, stuck *catalog.Move, err error) {
	moves, err := catalog.OpenMoves(ctx, in.cfg.Store)
	if err != nil || len(moves) == 0 {
		return 0, nil, err
	}
	for _, m := range moves {
		if err := in.finish(ctx, m); err != nil {
			return 0, &m, fmt.Errorf("finish the open admission of %s: %w", m.Submission, err)
		}
	}
	return len(moves), nil, nil
}

// finish completes open entry m by what the directories show. With the
// build directory still in staging, the admission stopped after its
// plan, and the admit step runs whole. With only the final directory
// present, the rename ran and its commit was lost: once every recorded
// file is there at its recorded size, the admit step writes the rows from
// the store's record and renames nothing. With neither, the build was
// lost before the rename, so nothing moved: the entry closes refused and
// the next pass builds again from the staged originals. finishEnded takes
// the entry of an upload that is no longer accepted.
func (in *Intake) finish(ctx context.Context, m catalog.Move) error {
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	p, err := in.replan(ctx, m)
	if errors.Is(err, errWrongState) {
		// The submission left accepted, as an expiry can move it, so the
		// entry can admit nothing.
		return in.finishEnded(ctx, lib, m)
	}
	if err != nil {
		return err
	}
	built, err := present(in.root, m.BuildDir)
	if err != nil {
		return err
	}
	moved, err := present(lib, path.Join(p.root, m.FinalDir))
	if err != nil {
		return err
	}
	switch {
	case built:
		if err := checkRecorded(in.root, m.BuildDir, in.stagedPath(m.BuildDir), p); err != nil {
			// The build is not the one the plan recorded, and nothing has
			// moved: the next pass builds again from the checked originals.
			in.cfg.Log.Warn("intake: an open admission's build differs from its record; building again",
				"submission", m.Submission.String(), "cause", err.Error())
			return in.discard(ctx, m)
		}
		if err := makeParent(lib, p.home(), syncDir); err != nil {
			return err
		}
	case moved:
		// The files are in the library, so a mismatch stops here for an
		// admin rather than committing rows over them.
		if err := checkRecorded(lib, path.Join(p.root, m.FinalDir), in.finalPath(p.built), p); err != nil {
			return err
		}
		if err := syncMoved(in.root, buildDir(p.sub), lib, p.home()); err != nil {
			return err
		}
		p.moved = true
	default:
		in.cfg.Log.Warn("intake: an open admission's build was lost before its rename; building again",
			"submission", m.Submission.String())
		return in.closeRefused(ctx, m.ID)
	}
	return in.admitPlanned(ctx, lib, p)
}

// finishEnded closes open entry m, whose submission is no longer accepted.
// With the build still in staging, nothing moved, and the build goes.
// Otherwise the album in the library may be the only copy, so it moves to
// its keptDir, but only when it is exactly what the entry's plan recorded
// and no album row has its place: any other folder there may be another
// album's, and stays. An error leaves the entry open for the next pass.
func (in *Intake) finishEnded(ctx context.Context, lib *os.Root, m catalog.Move) error {
	built, err := present(in.root, m.BuildDir)
	if err != nil {
		return err
	}
	if built {
		in.cfg.Log.Warn("intake: an open admission's submission is no longer accepted", "submission", m.Submission.String())
		return in.discard(ctx, m)
	}
	var root []byte
	if err := in.cfg.Store.QueryRow(ctx, `SELECT root_path FROM collections WHERE id = ?`, m.Collection).Scan(&root); err != nil {
		return fmt.Errorf("read the collection of an ended upload: %w", err)
	}
	home, kept := path.Join(string(root), m.FinalDir), keptDir(m.Submission)
	log := in.cfg.Log.With("submission", m.Submission.String(), "folder", kept,
		"place", filepath.Join(in.cfg.Library, filepath.FromSlash(home)))

	taken, err := present(in.root, kept)
	if err != nil {
		return err
	}
	// Lstat, unlike present, finds a symlink that leaves the library, which
	// checkEnded refuses.
	_, err = lib.Lstat(home)
	moved := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		return fmt.Errorf("look for the album of an ended upload: %w", err)
	}
	switch {
	case !moved && taken:
		// An earlier pass moved the folder, then failed to sync or close.
		if err := syncDir(in.root, path.Dir(kept)); err != nil {
			return err
		}
		log.Warn("intake: kept the album of an upload that ended")
		removeEmptyParent(lib, home)
		return in.closeRefused(ctx, m.ID)
	case !moved:
		log.Warn("intake: an upload ended, and its album is not in the library")
		return in.closeRefused(ctx, m.ID)
	case taken:
		err = fmt.Errorf("%w: its kept folder is taken", errBuildUnfit)
	default:
		err = in.checkEnded(ctx, lib, m, home)
	}
	if errors.Is(err, errBuildUnfit) {
		log.Warn("intake: left a library folder that may not be the ended upload's", "cause", err.Error())
		return in.closeRefused(ctx, m.ID)
	}
	if err != nil {
		return fmt.Errorf("check the album of an ended upload: %w", err)
	}
	if err := makeParent(in.root, kept, syncDir); err != nil {
		return err
	}
	if _, err := moveDir(fsys.RenameNoReplace, lib, home, in.root, kept); err != nil {
		return fmt.Errorf("keep the album of an ended upload: %w", err)
	}
	log.Warn("intake: kept the album of an upload that ended")
	removeEmptyParent(lib, home)
	return in.closeRefused(ctx, m.ID)
}

// checkEnded fails with errBuildUnfit unless home, a directory under lib,
// holds exactly the files m's plan recorded and no album row lies there. A
// cover.jpg passes unchecked, since the store has no record of it.
func (in *Intake) checkEnded(ctx context.Context, lib *os.Root, m catalog.Move, home string) error {
	info, err := lib.Lstat(home)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: it is no directory", errBuildUnfit)
	}
	held, err := catalog.DirHeld(ctx, in.cfg.Store, m.Collection, id.ID{}, m.FinalDir)
	if err != nil {
		return err
	}
	if held {
		return fmt.Errorf("%w: an album in the database has its place", errBuildUnfit)
	}
	dir := filepath.Join(in.cfg.Library, filepath.FromSlash(home))
	files, err := in.recordedFiles(ctx, m.Submission, dir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%w: the upload has no recorded file", errBuildUnfit)
	}
	for _, f := range files {
		if f.name == "" {
			return fmt.Errorf("%w: file %s has no recorded place under %s", errBuildUnfit, f.file, dir)
		}
	}
	_, err = checkFiles(lib, home, files)
	return err
}

// present reports whether name exists under root. A file where name has a
// directory leaves no room for it, so name doesn't exist.
func present(root *os.Root, name string) (bool, error) {
	_, err := root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", name, err)
	}
	return true, nil
}

// checkRecorded confirms that dir under root, on disk at onDisk, holds
// exactly the files p recorded, each a regular file at its recorded size
// and hash, and a cover.jpg only where its tracks carry that cover, so
// recovery never writes rows for a file that is absent, changed, or not
// the one the plan wrote. A difference fails with errBuildUnfit. The cover is read from a track only once the
// walk has checked the track.
func checkRecorded(root *os.Root, dir, onDisk string, p *planned) error {
	cover, err := checkFiles(root, dir, p.files())
	if err != nil {
		return fmt.Errorf("check the recorded build: %w", err)
	}
	if err := recoverCover(onDisk, p); err != nil {
		return fmt.Errorf("check the recorded build: %w", err)
	}
	switch {
	case p.cover == nil && cover != nil:
		return fmt.Errorf("check the recorded build: %w: %s is no file the plan recorded", errBuildUnfit, coverName)
	case p.cover != nil && cover == nil:
		return fmt.Errorf("check the recorded build: %w: %s is missing", errBuildUnfit, coverName)
	case p.cover != nil && (cover.size != p.cover.size || !bytes.Equal(cover.hash, p.cover.hash)):
		return fmt.Errorf("check the recorded build: %w: %s hashes to %x, its tracks' cover to %x", errBuildUnfit, coverName, cover.hash, p.cover.hash)
	}
	return nil
}

// errBuildUnfit reports a build recovery can't put in the library, apart
// from an error met while reading it.
var errBuildUnfit = errors.New("the build is unfit")

// checkFiles confirms that dir under root holds each of files at its
// size and hash, and no other file, and fails with errBuildUnfit when it
// doesn't. It returns the one exception, a cover.jpg that files leaves
// out, with its size and hash, for the caller to judge.
func checkFiles(root *os.Root, dir string, files []*builtFile) (cover *builtFile, err error) {
	want := make(map[string]*builtFile, len(files))
	for _, f := range files {
		want[f.name] = f
	}
	err = fs.WalkDir(root.FS(), dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(name, dir+"/")
		f, ok := want[rel]
		if !ok && rel == coverName && d.Type().IsRegular() {
			cover = &builtFile{}
			return hashFile(root, name, cover)
		}
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("%w: %s is no recorded file", errBuildUnfit, rel)
		}
		delete(want, rel)
		var got builtFile
		if err := hashFile(root, name, &got); err != nil {
			return err
		}
		if got.size != f.size || !bytes.Equal(got.hash, f.hash) {
			return fmt.Errorf("%w: %s holds %d bytes hashing to %x, its record %d and %x",
				errBuildUnfit, rel, got.size, got.hash, f.size, f.hash)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for name := range want {
		return nil, fmt.Errorf("%w: %s is missing", errBuildUnfit, name)
	}
	return cover, nil
}

// settleEntry runs fn, a write that can end an open journal entry, and
// starts no other until fn has returned. The store's write lock can't
// promise that: when ctx ends, the write rolls back and frees the lock
// while fn may still be about to rename the album.
func (in *Intake) settleEntry(ctx context.Context, fn func(ctx context.Context, tx *store.Tx, at int64) error) error {
	in.settling.Lock()
	defer in.settling.Unlock()
	return in.subs.update(ctx, fn)
}

// closeRefused closes open entry move as refused, in its own write.
func (in *Intake) closeRefused(ctx context.Context, move id.ID) error {
	return in.settleEntry(ctx, func(ctx context.Context, tx *store.Tx, _ int64) error {
		return catalog.CloseMove(ctx, tx, move, false)
	})
}

// discard closes open entry m as refused, then removes its build. An
// entry that did not close keeps its build, because an open entry with no
// build reads as an album already in the library.
func (in *Intake) discard(ctx context.Context, m catalog.Move) error {
	if err := in.closeRefused(ctx, m.ID); err != nil {
		return err
	}
	return in.root.RemoveAll(m.BuildDir)
}

// admitOne runs admission's three steps over accepted submission sub:
// build, with no lock held; plan, which records the journal entry; and
// admit, the one Update that writes the rows and renames the build
// directory into the library last. A staged file that changed since the
// gate read it ends the submission rejected. Any other failure before
// the rename leaves the submission accepted and removes the build
// directory, unless its journal entry is still open.
func (in *Intake) admitOne(ctx context.Context, lib *os.Root, sub id.ID) error {
	b, err := in.build(ctx, sub)
	if errors.Is(err, errSourceChanged) {
		return in.refuseChanged(ctx, sub, err)
	}
	if err != nil {
		return errors.Join(err, in.root.RemoveAll(buildDir(sub)))
	}
	p, err := in.plan(ctx, lib, b)
	if err != nil {
		_, cleanErr := in.cleanBuilds(ctx)
		return errors.Join(err, cleanErr)
	}
	if p.refused {
		return in.settle(ctx, p)
	}
	return in.admitPlanned(ctx, lib, p)
}

// admitPlanned runs the admit step over p in its own Update, then settles
// what admission leaves in staging.
func (in *Intake) admitPlanned(ctx context.Context, lib *os.Root, p *planned) error {
	err := in.settleEntry(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return in.admit(ctx, tx, at, lib, p)
	})
	if err != nil {
		return errors.Join(err, in.abandon(ctx, lib, p))
	}
	if p.refused {
		removeEmptyParent(lib, p.home())
	}
	return in.settle(ctx, p)
}

// settle removes what admission leaves in staging once p's submission is
// no longer open: a refused build, and the staged originals.
func (in *Intake) settle(ctx context.Context, p *planned) error {
	if p.refused {
		if err := in.root.RemoveAll(buildDir(p.sub)); err != nil {
			return fmt.Errorf("remove a refused build: %w", err)
		}
	}
	return in.cleanSubmission(ctx, p.sub)
}

// refuseChanged ends accepted submission sub rejected as could_not_check,
// since a staged file changed after the gate read it, with cause the
// build's error. The submission's reservation is released and its build
// and staged originals removed.
func (in *Intake) refuseChanged(ctx context.Context, sub id.ID, cause error) error {
	in.cfg.Log.Warn("intake: a staged file changed after its check; rejecting the upload",
		"submission", sub.String(), "cause", cause.Error())
	if err := in.root.RemoveAll(buildDir(sub)); err != nil {
		return fmt.Errorf("remove the build: %w", err)
	}
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := releaseReservation(ctx, tx, sub); err != nil {
			return err
		}
		return move(ctx, tx, sub, at, stateRejected, string(reject.CouldNotCheck), stateAccepted)
	})
	if err != nil {
		return fmt.Errorf("reject a changed upload: %w", err)
	}
	return in.cleanSubmission(ctx, sub)
}

// recordFailure appends one admission_failed event to submission sub,
// with cause's text as its reason, unless sub is no longer accepted or
// appendFailure finds it recorded. The reason is no reject code, so a
// member's view of the journey shows the event with no reason.
func (in *Intake) recordFailure(ctx context.Context, sub id.ID, cause error) error {
	reason := validUTF8(cause.Error())
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		var current state
		if err := tx.QueryRow(ctx, `SELECT state FROM submissions WHERE id = ?`, sub).Scan(&current); err != nil {
			return fmt.Errorf("read the failed submission's state: %w", err)
		}
		// An admin's drop can end the submission while the pass admits it,
		// which fails the pass and is no failure of the album's.
		if current != stateAccepted {
			return nil
		}
		_, err := appendFailure(ctx, tx, sub, at, reason)
		return err
	})
	if err != nil {
		return fmt.Errorf("record the admission failure of %s: %w", sub, err)
	}
	return nil
}

// appendFailure appends an admission_failed event with reason to
// submission sub, unless the latest failure since it was accepted, or
// since an admin's retry, says the same. unprompted reports a failure it
// appended that follows no retry.
func appendFailure(ctx context.Context, tx *store.Tx, sub id.ID, at int64, reason string) (unprompted bool, err error) {
	var kind, last string
	err = tx.QueryRow(ctx, `SELECT kind, coalesce(reason, '') FROM submission_events
		WHERE submission_id = ? AND kind IN (?, ?, ?) ORDER BY seq DESC LIMIT 1`,
		sub, stateAccepted, eventAdmissionFailed, eventAdmissionRetried).Scan(&kind, &last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("read the last admission failure: %w", err)
	}
	if kind == eventAdmissionFailed && last == reason {
		return false, nil
	}
	return kind != eventAdmissionRetried, appendAdmission(ctx, tx, sub, at, eventAdmissionFailed, reason)
}

// appendAdmission appends an event of kind to submission sub at its next
// seq, with reason stored when it is not empty. appendEvent's vocabulary
// holds the states and stalled alone, and an admission's events are
// neither.
func appendAdmission(ctx context.Context, tx *store.Tx, sub id.ID, at int64, kind, reason string) error {
	_, err := tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind, reason)
		SELECT ?, ?, coalesce(max(seq), 0) + 1, ?, ?, nullif(?, '') FROM submission_events WHERE submission_id = ?`,
		id.New(), sub, at, kind, reason, sub)
	if err != nil {
		return fmt.Errorf("append %s: %w", kind, err)
	}
	return nil
}

// abandon undoes a plan whose admit transaction did not commit, while
// its build directory is still in staging, so the rename never ran: it
// closes the journal entry as refused and removes the build, and the
// artist's directory the plan made. A build directory already gone means
// the rename ran and the commit was lost; that entry stays open for
// recovery.
func (in *Intake) abandon(ctx context.Context, lib *os.Root, p *planned) error {
	if ok, err := present(in.root, buildDir(p.sub)); err != nil || !ok {
		return err
	}
	if err := in.discard(ctx, p.move); err != nil {
		return err
	}
	removeEmptyParent(lib, p.home())
	return nil
}

// built is an album's build: the facts its rows will carry, and each
// file's name under the build directory, with its hash and size once
// written. For separate tracks, album holds what the upload's one-track
// albums share, its directory among them, and each track carries its
// own album.
type built struct {
	sub   id.ID
	album catalog.Album
	// root is the collection's root under the library.
	root   string
	tracks []builtTrack
	extras []builtFile
	// cover is the album's cover.jpg, nil when the library kept none. No
	// submission_files row records it, so a plan never does.
	cover *builtFile
	// release is the release the album takes, for a repair that gives it
	// one, and nil for any other build.
	release *musicbrainz.AppliedRelease
}

// builtFile is one file of the build: the submission_files row it came
// from, the file it is copied from (a staged original, or for a repair
// one in the library), its name under the build directory, and its hash
// and size once written.
type builtFile struct {
	file   id.ID
	staged string
	name   string
	hash   []byte
	size   int64
}

type builtTrack struct {
	builtFile
	track catalog.Track
	// gateHash is the hash on record of the file it is copied from: the
	// gate's of a staged original, or the row's of a library track.
	gateHash []byte
	tags     tagio.TagSet
	// matched is the track's own in the build's release, when it has one.
	matched musicbrainz.AppliedTrack
	// album is the track's own album, for a separate track.
	album catalog.Album
}

// admittedSubmission is an accepted submission as build reads it.
type admittedSubmission struct {
	coll             id.ID
	root             []byte
	user             identity.UserID
	source, storeURL string
	albumKey         []byte
	artist, album    string
	year             sql.NullInt64
	kind             string
	unit             gate.Unit
	container        gate.Container
	level            catalog.Level
	// release and candidate are a matched album's release id and stored
	// match, both empty on an unlisted upload.
	release, candidate string
	// origin is the directory a folder-admit run read, nil for a member's
	// upload.
	origin []byte
}

// keptFile is one file a submission keeps, as build reads it.
type keptFile struct {
	id                   id.ID
	rel                  []byte
	role                 role
	disc, track          sql.NullInt64
	artist, title, tags  string
	audioKey, fileHash   []byte
	rate, bits, channels sql.NullInt64
	samples              sql.NullInt64
	level                catalog.Level
	origin               []byte
}

// errSourceChanged reports a file whose bytes no longer hash to what the
// gate, or its library row, recorded.
var errSourceChanged = errors.New("a file changed since its hash was recorded")

// readBuild reads accepted submission sub's build from the store alone:
// the album's facts, each track's facts, layout name, and tags, and each
// kept extra's place. It reads no file, so recovery reads the same
// build an interrupted admission made.
func (in *Intake) readBuild(ctx context.Context, sub id.ID) (*built, error) {
	var s admittedSubmission
	err := in.cfg.Store.QueryRow(ctx, `SELECT s.collection_id, c.root_path, s.user_id, s.source, coalesce(s.store_url, ''),
		s.album_key, coalesce(s.entered_artist, ''), coalesce(s.entered_album, ''), s.entered_year, coalesce(s.entered_kind, ''), s.verdict_unit,
		s.container, s.loudness, s.true_peak, coalesce(s.mb_release_id, ''), coalesce(s.match_candidate, ''), s.origin_dir
		FROM submissions s JOIN collections c ON c.id = s.collection_id WHERE s.id = ? AND s.state = ?`,
		sub, stateAccepted).Scan(&s.coll, &s.root, &s.user, &s.source, &s.storeURL, &s.albumKey, &s.artist, &s.album,
		&s.year, &s.kind, &s.unit, &s.container, &s.level.Loudness, &s.level.TruePeak, &s.release, &s.candidate, &s.origin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s is not accepted", errWrongState, sub)
	}
	if err != nil {
		return nil, fmt.Errorf("read the accepted submission: %w", err)
	}
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (keptFile, error) {
		var f keptFile
		return f, rows.Scan(&f.id, &f.rel, &f.role, &f.disc, &f.track, &f.artist, &f.title, &f.tags, &f.audioKey,
			&f.fileHash, &f.rate, &f.bits, &f.channels, &f.samples, &f.level.Loudness, &f.level.TruePeak, &f.origin)
	}, `SELECT id, rel_path, role, disc, track, coalesce(entered_artist, ''), coalesce(entered_title, ''),
		coalesce(original_tags, ''), audio_key, file_hash, sample_rate, bits_per_sample, channels, samples, loudness, true_peak,
		origin_path FROM submission_files WHERE submission_id = ? AND role IN (?, ?) AND verdict IS NULL ORDER BY rel_path`,
		sub, roleAudio, roleExtra)
	if err != nil {
		return nil, fmt.Errorf("read the kept files: %w", err)
	}

	b := &built{sub: sub, root: string(s.root), album: catalog.Album{
		Collection: s.coll, Submission: sub, User: s.user, Source: s.source, StoreURL: s.storeURL,
		AlbumKey: s.albumKey, Title: strings.TrimSpace(s.album), Artist: strings.TrimSpace(s.artist), Kind: s.kind, DiscTotal: 1,
		Loudness: s.level.Loudness, TruePeak: s.level.TruePeak, OneTrack: s.unit == gate.UnitTrack,
		OriginDir: string(s.origin),
	}}
	if s.year.Valid {
		y := int(s.year.Int64)
		b.album.Year = &y
	}
	translit := in.cfg.Probe.Tunables.Transliterate
	b.album.TitleSortKey = catalog.SortKey(b.album.Title, "", translit)
	b.album.ArtistSortKey = catalog.SortKey(b.album.Artist, "", translit)
	perDisc := map[int]int{}
	audio := 0
	for _, f := range files {
		if f.role == roleAudio && !b.album.OneTrack {
			disc := discOf(f)
			perDisc[disc]++
			b.album.DiscTotal = max(b.album.DiscTotal, disc)
			audio++
		}
	}
	var mc *matchCandidate
	var pairs map[int]musicbrainz.AppliedTrack
	if s.release != "" && !b.album.OneTrack {
		if mc, err = readStoredMatch(s.candidate, s.release); err != nil {
			return nil, err
		}
		if pairs, err = pairedTracks(mc, audio); err != nil {
			return nil, err
		}
		matchAlbum(&b.album, mc, translit)
	}
	staged := func(f keptFile) string {
		if s.container == gate.ContainerZip {
			return path.Join(extractDir(sub), f.id.String())
		}
		return uploadName(f.id)
	}
	for _, f := range files {
		if f.role != roleAudio {
			continue
		}
		t, file, err := readTrack(f, b.album, perDisc[discOf(f)], translit)
		if err != nil {
			return nil, err
		}
		if mc != nil {
			matchTrack(&t, b.album, mc.Release, pairs[len(b.tracks)], file, f.level, translit)
		}
		if b.album.OneTrack {
			// The upload's order numbers the files the one-track albums
			// share a directory with, so no two names meet.
			t.name = catalog.TrackName(1, len(b.tracks)+1, 1, t.track.Title)
		}
		t.staged = staged(f)
		b.tracks = append(b.tracks, t)
	}
	for _, f := range files {
		// Separate tracks keep no extras: the gate drops an archive's.
		place, kept := catalog.ExtraPlace(string(f.rel))
		if kept && f.role == roleExtra && !b.album.OneTrack {
			b.extras = append(b.extras, builtFile{file: f.id, staged: staged(f), name: place})
		}
	}
	return b, nil
}

// build copies submission sub's kept files into its build directory,
// checking each audio file against the hash the gate recorded, and
// writes each track's tags, with the library's kept cover as its one
// picture and as cover.jpg beside it (record 0080). A track whose staged bytes changed since the
// gate read them fails it with an error wrapping errSourceChanged.
func (in *Intake) build(ctx context.Context, sub id.ID) (*built, error) {
	b, err := in.readBuild(ctx, sub)
	if err != nil {
		return nil, err
	}
	dir := buildDir(sub)
	if err := in.root.RemoveAll(dir); err != nil {
		return nil, fmt.Errorf("clear the build directory: %w", err)
	}
	if err := in.root.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("make the build directory: %w", err)
	}
	cover, err := in.readCover(ctx, b)
	if err != nil {
		return nil, err
	}
	if cover != nil {
		if err := in.buildCover(dir, b, cover); err != nil {
			return nil, err
		}
	}
	for i := range b.tracks {
		if err := in.buildTrack(dir, &b.tracks[i], pictures(cover)); err != nil {
			return nil, err
		}
	}
	for i := range b.extras {
		if err := in.buildExtra(dir, &b.extras[i]); err != nil {
			return nil, err
		}
	}
	if err := syncDir(in.root, dir); err != nil {
		return nil, err
	}
	return b, nil
}

// discOf is a file's disc, 1 when its tags name none.
func discOf(f keptFile) int {
	if f.disc.Valid && f.disc.Int64 > 0 {
		return int(f.disc.Int64)
	}
	return 1
}

// readTrack works out audio file f's track facts, its name under the
// layout, and the tags build writes: the names entered for the album
// and the track, the file's own keys a release never owns, and the gain
// from the gate's levels. It also returns the tags the file arrived
// with. Its hash and size wait for the build.
func readTrack(f keptFile, a catalog.Album, discTracks int, translit func(rune) (string, bool)) (builtTrack, tagio.TagSet, error) {
	title := strings.TrimSpace(f.title)
	var file tagio.TagSet
	if f.tags != "" {
		if err := json.Unmarshal([]byte(f.tags), &file); err != nil {
			return builtTrack{}, file, fmt.Errorf("read the original tags of %s: %w", f.rel, err)
		}
	}
	// A fallback is member text no form checked, so it is cleaned as a
	// name from MusicBrainz is.
	if title == "" && file.Title != nil {
		title = releaseName(*file.Title)
	}
	if title == "" {
		title = releaseName(strings.TrimSuffix(path.Base(string(f.rel)), path.Ext(string(f.rel))))
	}
	artist := strings.TrimSpace(f.artist)
	if artist == "" {
		artist = a.Artist
	}
	disc, number := discOf(f), int(f.track.Int64)
	if a.OneTrack {
		// A separate track is an album of its own, named for the track,
		// keyed and measured as the gate keys and measures an album of
		// one track.
		a.ID, a.Title, a.Artist, a.DiscTotal = id.New(), title, artist, 1
		a.TitleSortKey, a.ArtistSortKey = catalog.SortKey(title, "", translit), catalog.SortKey(artist, "", translit)
		a.AlbumKey = oneTrackKey(f.audioKey)
		a.Loudness, a.TruePeak = f.level.Loudness, f.level.TruePeak
		disc, number, discTracks = 1, 1, 1
	}
	tags := catalog.UnlistedTags(file, catalog.Names{
		Album: a.Title, AlbumArtist: a.Artist, Artist: artist, Title: title, Year: a.Year,
		Disc: disc, Track: number, TrackTotal: discTracks, DiscTotal: a.DiscTotal,
	}, f.level, catalog.Level{Loudness: a.Loudness, TruePeak: a.TruePeak})
	var genre string
	if len(file.Genres) > 0 {
		genre = releaseName(file.Genres[0])
	}
	return builtTrack{
		file: f.id, name: catalog.TrackName(disc, number, a.DiscTotal, title),
		gateHash: f.fileHash, tags: tags, album: a,
		track: catalog.Track{
			ID: id.New(), Disc: disc, Track: number, Title: title, Artist: artist, Genre: genre,
			TitleSortKey: catalog.SortKey(title, "", translit),
			AudioKey:     f.audioKey, SampleRate: int(f.rate.Int64), BitsPerSample: int(f.bits.Int64),
			Channels: int(f.channels.Int64), Samples: f.samples.Int64, Loudness: f.level.Loudness, TruePeak: f.level.TruePeak,
			OriginPath: string(f.origin),
		},
	}, file, nil
}

// oneTrackKey is the album key of an album whose one track's audio key
// is audio: the gate's key over a track list, a SHA-256 over the count as
// eight big-endian bytes and then each audio key, so a separate track
// and an album upload of that one track share a key.
func oneTrackKey(audio []byte) []byte {
	h := sha256.New()
	h.Write(binary.BigEndian.AppendUint64(nil, 1))
	h.Write(audio)
	return h.Sum(nil)
}

// buildTrack copies t's staged original into dir under its layout name,
// refusing a copy whose bytes differ from the gate's, and tags it.
func (in *Intake) buildTrack(dir string, t *builtTrack, pics []tagio.Picture) error {
	if err := copyChecked(in.root, t.staged, in.root, path.Join(dir, t.name), t.gateHash); err != nil {
		return err
	}
	return in.tagTrack(dir, t, pics)
}

// tagTrack writes t's tags to its copy in dir, replaces its pictures with
// pics, and records the built file's hash and size on t.
func (in *Intake) tagTrack(dir string, t *builtTrack, pics []tagio.Picture) error {
	if err := tagio.Write(in.stagedPath(path.Join(dir, t.name)), t.tags, pics, 0o640); err != nil {
		return fmt.Errorf("tag %s: %w", t.name, err)
	}
	// hashFile syncs the file, which tagging rewrote, so the bytes a plan
	// records are on disk before the plan.
	return hashFile(in.root, path.Join(dir, t.name), &t.builtFile)
}

// stagedPath is name, a path under staging, on disk. The caller joins it
// from a build directory the server named and components the layout
// sanitized, so it leaves staging nowhere.
func (in *Intake) stagedPath(name string) string {
	return filepath.Join(in.cfg.Staging, filepath.FromSlash(name))
}

// buildExtra copies extra x's staged original into dir under its layout
// name, with a number added to any part of it another file has taken, and
// records the name it took and the file's hash and size.
func (in *Intake) buildExtra(dir string, x *builtFile) error {
	at, parent, err := in.makeExtraDir(dir, path.Dir(x.name))
	if err != nil {
		return err
	}
	defer func() { _ = at.Close() }()
	base := path.Base(x.name)
	ext := path.Ext(base)
	name := base
	// Every pass tries a new name, so the loop ends once it has passed the
	// files already built. Each is tried in the open directory: from the
	// build directory, every try would walk the whole path again.
	for n := 2; ; n++ {
		err := copyChecked(in.root, x.staged, at, name, nil)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		name = catalog.NumberedName(strings.TrimSuffix(base, ext), ext, n)
	}
	x.name = path.Join(parent, name)
	return hashFile(at, name, x)
}

// makeExtraDir makes the directory rel under dir and returns it open,
// for the caller to close, with the path it took. The layout can give a
// directory the name of a file: a picture moves under Artwork/, and a
// member may name a directory as a track. A component a file holds takes
// a number.
func (in *Intake) makeExtraDir(dir, rel string) (_ *os.Root, _ string, err error) {
	at, err := in.root.OpenRoot(dir)
	if err != nil {
		return nil, "", fmt.Errorf("open the build directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = at.Close()
		}
	}()
	var made []string
	// Each level is opened from the one above it: a ZIP can name a path
	// thousands of levels deep, and a walk from the top for each would
	// hold up every other album.
	for part := range strings.SplitSeq(rel, "/") {
		name := part
		for n := 2; ; n++ {
			isDir, err := makeOrFindDir(at, name)
			if err != nil {
				return nil, "", fmt.Errorf("make the directory of an extra: %w", err)
			}
			if isDir {
				break
			}
			name = catalog.NumberedName(part, "", n)
		}
		next, err := at.OpenRoot(name)
		if err != nil {
			return nil, "", fmt.Errorf("open the directory of an extra: %w", err)
		}
		_ = at.Close()
		at = next
		made = append(made, name)
	}
	return at, path.Join(made...), nil
}

// makeOrFindDir makes the directory name in at, and reports whether name
// is a directory now: false means a file holds it.
func makeOrFindDir(at *os.Root, name string) (bool, error) {
	err := at.Mkdir(name, 0o750)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return false, err
	}
	info, err := at.Lstat(name)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// copyChecked copies source, a path under from, to a new file name in
// to, and syncs it. With want set, the bytes copied must hash to it, and
// others are refused with errSourceChanged.
func copyChecked(from *os.Root, source string, to *os.Root, name string, want []byte) error {
	src, err := from.Open(source)
	if err != nil {
		return fmt.Errorf("open %s to copy it: %w", source, err)
	}
	defer func() { _ = src.Close() }()
	dst, err := to.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	h := sha256.New()
	_, err = io.Copy(dst, io.TeeReader(src, h))
	err = errors.Join(err, dst.Sync(), dst.Close())
	if err != nil {
		return fmt.Errorf("copy %s: %w", source, err)
	}
	if want != nil && !bytes.Equal(h.Sum(nil), want) {
		return fmt.Errorf("%w: %s", errSourceChanged, source)
	}
	return nil
}

// syncDir syncs directory name under root.
func syncDir(root *os.Root, name string) error {
	d, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open %s to sync it: %w", name, err)
	}
	if err := errors.Join(d.Sync(), d.Close()); err != nil {
		return fmt.Errorf("sync %s: %w", name, err)
	}
	return nil
}

// hashFile records the SHA-256 and size of the file at name under root
// in f, and syncs it.
func hashFile(root *os.Root, name string, f *builtFile) error {
	r, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open built %s: %w", name, err)
	}
	defer func() { _ = r.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return fmt.Errorf("hash built %s: %w", name, err)
	}
	if err := r.Sync(); err != nil {
		return fmt.Errorf("sync built %s: %w", name, err)
	}
	f.hash, f.size = h.Sum(nil), n
	return nil
}

// planned is a build with its place in the library and its journal
// entry.
type planned struct {
	*built
	move catalog.Move
	// moved is set when recovery finds the rename already ran, so the
	// admit step writes the rows and renames nothing.
	moved bool
	// refused is set by admit when the collection already holds the
	// album.
	refused bool
}

// plan places b's album in its collection and, in one Update, records the
// journal entry and each built file's hash, size, and final path beside
// its submission_files row, which recovery reads. It then makes and
// syncs the directories above the album in the library.
func (in *Intake) plan(ctx context.Context, lib *os.Root, b *built) (*planned, error) {
	b.album.ID = id.New()
	p := &planned{built: b, move: catalog.Move{
		ID: id.New(), Submission: b.sub, Collection: b.album.Collection, BuildDir: buildDir(b.sub),
	}}
	var dropped []string
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		var dir string
		var err error
		if b.album.OneTrack {
			if dropped, err = dropHeld(ctx, tx, at, p); err != nil || p.refused {
				return err
			}
			dir, err = catalog.PlaceTracks(ctx, tx, b.album.Collection, b.sub)
		} else {
			dir, err = catalog.PlaceAlbum(ctx, tx, b.album.Collection, catalog.AlbumDir(b.album.Artist, b.album.Title), b.album.ID)
		}
		if err != nil {
			return err
		}
		if !fsys.ValidPath(b.root) || !fsys.ValidPath(dir) {
			return fmt.Errorf("album directory %q under root %q is not a path the library may store", dir, b.root)
		}
		b.album.RelDir, p.move.FinalDir = dir, dir
		if err := catalog.OpenMove(ctx, tx, p.move, at); err != nil {
			return err
		}
		final := in.finalPath(b)
		for _, f := range p.files() {
			if _, err := tx.Exec(ctx, `UPDATE submission_files SET built_path = ?, built_hash = ?, built_size = ?
				WHERE id = ? AND submission_id = ?`, []byte(filepath.Join(final, filepath.FromSlash(f.name))), f.hash, f.size,
				f.file, p.sub); err != nil {
				return fmt.Errorf("record a built file: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if p.refused {
		return p, nil
	}
	// A dropped file has no recorded place, so one left by a stop here
	// fails recovery's check of the build, which then builds again.
	for _, name := range dropped {
		if err := in.root.Remove(path.Join(buildDir(b.sub), name)); err != nil {
			return nil, errors.Join(fmt.Errorf("remove a held track from the build: %w", err), in.abandon(ctx, lib, p))
		}
	}
	p.placeTracks()
	if err := makeParent(lib, p.home(), syncDir); err != nil {
		return nil, errors.Join(err, in.abandon(ctx, lib, p))
	}
	return p, nil
}

// dropHeld marks already_in_library each track of separate-tracks plan p
// whose audio the collection holds, or the Library holds for an upload
// bound for Unlisted music, or an earlier track of the upload carries,
// and takes it out of p, returning its name in the build. It reads the
// tracks' audio-key index in tx, under the write lock. With no track
// left, the submission ends rejected as already in the library and p is
// marked refused.
func dropHeld(ctx context.Context, tx *store.Tx, at int64, p *planned) ([]string, error) {
	var kept []builtTrack
	var dropped []string
	seen := map[string]bool{}
	for _, t := range p.tracks {
		held, err := catalog.TrackHeld(ctx, tx, p.sub, t.track.AudioKey)
		if err != nil {
			return nil, err
		}
		if !held && !seen[string(t.track.AudioKey)] {
			seen[string(t.track.AudioKey)] = true
			kept = append(kept, t)
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = ? WHERE id = ? AND submission_id = ?`,
			string(reject.AlreadyInLibrary), t.file, p.sub); err != nil {
			return nil, fmt.Errorf("mark a held track: %w", err)
		}
		dropped = append(dropped, t.name)
	}
	p.tracks = kept
	if len(kept) > 0 {
		return dropped, nil
	}
	p.refused = true
	if err := releaseReservation(ctx, tx, p.sub); err != nil {
		return nil, err
	}
	return nil, move(ctx, tx, p.sub, at, stateRejected, string(reject.AlreadyInLibrary), stateAccepted)
}

// checkEntry refuses a journal entry whose directories are no paths
// admission writes, before anything is renamed or removed by them.
func checkEntry(m catalog.Move) error {
	if m.BuildDir != buildDir(m.Submission) || !fsys.ValidPath(m.FinalDir) {
		return fmt.Errorf("journal entry %s names build %q and final %q, no paths admission writes", m.ID, m.BuildDir, m.FinalDir)
	}
	return nil
}

// replan reads back the plan of open entry m from the store: the build's
// facts as readBuild works them out, and each file's name, hash, and size
// as plan recorded them. The album takes a new id, since no row holds
// the one the interrupted plan chose.
func (in *Intake) replan(ctx context.Context, m catalog.Move) (*planned, error) {
	if err := checkEntry(m); err != nil {
		return nil, err
	}
	b, err := in.readBuild(ctx, m.Submission)
	if err != nil {
		return nil, err
	}
	b.album.ID, b.album.RelDir = id.New(), m.FinalDir
	p := &planned{built: b, move: m}
	dir := in.finalPath(b)
	files, err := in.recordedFiles(ctx, m.Submission, dir)
	if err != nil {
		return nil, err
	}
	byFile := make(map[id.ID]*builtFile, len(files))
	for _, f := range files {
		byFile[f.file] = f
	}
	for _, f := range p.files() {
		r, ok := byFile[f.file]
		if !ok || r.name == "" {
			return nil, fmt.Errorf("file %s has no recorded place under %s", f.file, dir)
		}
		f.name, f.hash, f.size = r.name, r.hash, r.size
	}
	p.placeTracks()
	return p, nil
}

// recordedFiles reads the files plan recorded for submission sub, each
// named by its place under dir, an absolute library directory, and with an
// empty name when its recorded place isn't a valid path there. A file with
// a verdict is left out, as readBuild leaves it out: it may keep the place
// an earlier plan gave it.
func (in *Intake) recordedFiles(ctx context.Context, sub id.ID, dir string) ([]*builtFile, error) {
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (*builtFile, error) {
		var f builtFile
		var place []byte
		if err := rows.Scan(&f.file, &place, &f.hash, &f.size); err != nil {
			return nil, err
		}
		rel, under := strings.CutPrefix(string(place), dir+string(filepath.Separator))
		if name := filepath.ToSlash(rel); under && fsys.ValidPath(name) {
			f.name = name
		}
		return &f, nil
	}, `SELECT id, built_path, built_hash, built_size FROM submission_files
		WHERE submission_id = ? AND role IN (?, ?) AND verdict IS NULL AND built_path IS NOT NULL`,
		sub, roleAudio, roleExtra)
	if err != nil {
		return nil, fmt.Errorf("read the recorded build: %w", err)
	}
	return files, nil
}

// files returns every file of p's build, the tracks first, each
// pointing into the build.
func (b *built) files() []*builtFile {
	files := make([]*builtFile, 0, len(b.tracks)+len(b.extras))
	for i := range b.tracks {
		files = append(files, &b.tracks[i].builtFile)
	}
	for i := range b.extras {
		files = append(files, &b.extras[i])
	}
	return files
}

// placeTracks sets each track row's path under the collection's root,
// from the album's directory, and its file's hash and size, from the
// build.
func (p *planned) placeTracks() {
	for i := range p.tracks {
		t := &p.tracks[i]
		t.track.RelPath = p.album.RelDir + "/" + t.name
		t.track.FileHash, t.track.Size = t.hash, t.size
	}
}

// home is b's album directory under the library.
func (b *built) home() string { return path.Join(b.root, b.album.RelDir) }

// finalPath is b's album directory on disk, under the library.
func (in *Intake) finalPath(b *built) string {
	return filepath.Join(in.cfg.Library, filepath.FromSlash(b.home()))
}

// makeParent makes the directories above home, an album's directory in
// the library, and syncs each one with sync, from the library's root down.
// One that was already there is synced too: a crash may have come between
// the call that made it and its sync.
func makeParent(lib *os.Root, home string, sync func(root *os.Root, name string) error) error {
	parent := path.Dir(home)
	if err := lib.MkdirAll(parent, 0o750); err != nil {
		return fmt.Errorf("make the album's parent: %w", err)
	}
	if err := sync(lib, "."); err != nil {
		return err
	}
	dir := ""
	for name := range strings.SplitSeq(parent, "/") {
		dir = path.Join(dir, name)
		if err := sync(lib, dir); err != nil {
			return err
		}
	}
	return nil
}

// removeEmptyParent removes the directory above home, an album's place in
// the library, if it is empty. Remove refuses a directory that holds
// anything, but it would unlink a file or a symlink.
func removeEmptyParent(lib *os.Root, home string) {
	parent := path.Dir(home)
	if info, err := lib.Lstat(parent); err == nil && info.IsDir() {
		_ = lib.Remove(parent)
	}
}

// admit writes p's album and tracks, releases the reservation, moves the
// submission to admitted, closes the journal entry, and renames the build
// directory into the library, last, with RENAME_NOREPLACE, unless
// recovery found the rename already ran. A collection that already holds
// the album refuses it through its album-key index: the submission ends
// rejected as already in the library and the entry closes refused. It is
// the admit transaction's whole callback, so any error leaves no row.
func (in *Intake) admit(ctx context.Context, tx *store.Tx, at int64, lib *os.Root, p *planned) error {
	if p.album.OneTrack {
		if err := addOneTrackAlbums(ctx, tx, at, p); err != nil {
			return err
		}
		return in.closeAdmitted(ctx, tx, at, lib, p)
	}
	err := catalog.AddAlbum(ctx, tx, p.album, at)
	if errors.Is(err, catalog.ErrAlbumHeld) && p.moved {
		// The files are in the library already, so refusing would leave
		// them with no row; the entry stays open for an admin to read.
		return fmt.Errorf("the collection holds this album, and its files moved into %s: %w", p.album.RelDir, err)
	}
	if errors.Is(err, catalog.ErrAlbumHeld) {
		p.refused = true
		if err := releaseReservation(ctx, tx, p.sub); err != nil {
			return err
		}
		if err := catalog.CloseMove(ctx, tx, p.move.ID, false); err != nil {
			return err
		}
		return move(ctx, tx, p.sub, at, stateRejected, string(reject.AlreadyInLibrary), stateAccepted)
	}
	if err != nil {
		return err
	}
	for _, t := range p.tracks {
		if err := catalog.AddTrack(ctx, tx, p.album, t.track); err != nil {
			return err
		}
	}
	if err := catalog.FillGenres(ctx, tx, p.album.ID); err != nil {
		return err
	}
	return in.closeAdmitted(ctx, tx, at, lib, p)
}

// addOneTrackAlbums writes an album of one track for each track of
// separate-tracks plan p, in the directory they share. It reads the
// audio-key index again under the write lock: a track held since the
// plan marked the others fails the transaction, and the next pass plans
// again.
func addOneTrackAlbums(ctx context.Context, tx *store.Tx, at int64, p *planned) error {
	for _, t := range p.tracks {
		held, err := catalog.TrackHeld(ctx, tx, p.sub, t.track.AudioKey)
		if err != nil {
			return err
		}
		if held {
			return fmt.Errorf("%w since its plan: %s", errTrackHeld, t.name)
		}
		a := t.album
		a.RelDir = p.album.RelDir
		if err := catalog.AddAlbum(ctx, tx, a, at); err != nil {
			return err
		}
		if err := catalog.AddTrack(ctx, tx, a, t.track); err != nil {
			return err
		}
		if err := catalog.FillGenres(ctx, tx, a.ID); err != nil {
			return err
		}
	}
	return nil
}

// closeAdmitted ends admitted plan p in tx: it releases the reservation,
// moves the submission to admitted, closes the journal entry, and
// renames the build directory into the library, last, unless recovery
// found the rename already ran.
func (in *Intake) closeAdmitted(ctx context.Context, tx *store.Tx, at int64, lib *os.Root, p *planned) error {
	if err := releaseReservation(ctx, tx, p.sub); err != nil {
		return err
	}
	if err := move(ctx, tx, p.sub, at, stateAdmitted, "", stateAccepted); err != nil {
		return err
	}
	if err := catalog.CloseMove(ctx, tx, p.move.ID, true); err != nil {
		return err
	}
	if !p.moved {
		return in.renameIn(lib, p)
	}
	// A drop whose commit was lost puts the files back in staging, which
	// can happen after recovery checked them here.
	there, err := present(lib, p.home())
	if err != nil {
		return err
	}
	if !there {
		return fmt.Errorf("the album left %s since recovery checked it", p.home())
	}
	return nil
}

// renameIn moves p's build directory to its final directory under lib,
// refusing an existing target. A failed sync is returned, so the rows
// roll back while the rename may not be on disk: the build directory is
// gone, the journal entry stays open, and recovery syncs again before it
// writes the rows.
func (in *Intake) renameIn(lib *os.Root, p *planned) error {
	if _, err := moveDir(fsys.RenameNoReplace, in.root, buildDir(p.sub), lib, p.home()); err != nil {
		return fmt.Errorf("move the album into the library: %w", err)
	}
	return nil
}

// syncMoved syncs the two directories that a rename of src under from to
// dst under to changed, so the rows recovery writes never commit over a
// rename that is not on disk.
func syncMoved(from *os.Root, src string, to *os.Root, dst string) error {
	srcParent, dstParent, err := openParents(from, src, to, dst)
	if err != nil {
		return err
	}
	defer func() { _ = errors.Join(srcParent.Close(), dstParent.Close()) }()
	return syncParents(srcParent, dstParent)
}

// A renameFunc renames within two open directories and replaces nothing,
// as fsys.RenameNoReplace does.
type renameFunc func(from *os.File, name string, to *os.File, target string) error

// moveDir renames directory src under from to dst under to, then syncs
// both parent directories. It reports whether the rename ran, which a
// failed sync leaves true.
func moveDir(rename renameFunc, from *os.Root, src string, to *os.Root, dst string) (moved bool, err error) {
	srcParent, dstParent, err := openParents(from, src, to, dst)
	if err != nil {
		return false, err
	}
	defer func() { _ = errors.Join(srcParent.Close(), dstParent.Close()) }()
	if err := rename(srcParent, path.Base(src), dstParent, path.Base(dst)); err != nil {
		return false, err
	}
	return true, syncParents(srcParent, dstParent)
}

// openParents opens the two directories a rename of src under from to
// dst under to changes.
func openParents(from *os.Root, src string, to *os.Root, dst string) (srcParent, dstParent *os.File, err error) {
	srcParent, err = from.Open(path.Dir(src))
	if err != nil {
		return nil, nil, fmt.Errorf("open the parent of %s: %w", src, err)
	}
	dstParent, err = to.Open(path.Dir(dst))
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("open the parent of %s: %w", dst, err), srcParent.Close())
	}
	return srcParent, dstParent, nil
}

// syncParents syncs the two directories a rename changed.
func syncParents(from, to *os.File) error {
	if err := errors.Join(to.Sync(), from.Sync()); err != nil {
		return fmt.Errorf("sync the directories of a moved album: %w", err)
	}
	return nil
}

// releaseReservation sets submission sub's reservation to zero: an
// admitted album's bytes are charged as tracks, and a refused one keeps
// none.
func releaseReservation(ctx context.Context, tx *store.Tx, sub id.ID) error {
	if _, err := tx.Exec(ctx, `UPDATE submissions SET reserved_bytes = 0 WHERE id = ?`, sub); err != nil {
		return fmt.Errorf("release reservation: %w", err)
	}
	return nil
}

// eventAdmissionFailed is the event a failed admission records when its
// cause first appears or changes. Like stalled, it is not a state: the
// submission stays accepted and is tried again at each sweep.
const eventAdmissionFailed = "admission_failed"
