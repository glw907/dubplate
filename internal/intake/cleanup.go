package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
	"github.com/tus/tusd/v2/pkg/handler"
)

// cleanupLockWait bounds cleanup's wait for an upload's tus lock. The
// lock asks its holder to stop, and only a closed submission's upload
// is asked, where stopping is intended; a holder that has not let go by
// then keeps its file for the next sweep.
const cleanupLockWait = 2 * time.Second

// clean removes the bytes outside every submission's staged set, and
// nothing else. The list is closed:
//
//   - all of a terminal submission's bytes;
//   - a submissions/ directory no row names;
//   - the archive of a ZIP past its verdict, in matching or accepted,
//     never in check_unfinished, whose retry extracts from it;
//   - the files of an accepted separate-tracks submission that are
//     refusedForGood, never a held track, whose mark may clear;
//   - a tus upload no row names, once older than window.
//
// An open submission's uploads, received or not, and a checking
// archive's x/ are never touched. clean walks what staging holds rather
// than the rows, so its cost follows the bytes on disk and not the
// history, and returns how many uploads and directories it removed. A
// failure leaves its item for the next sweep and the walk goes on.
func (in *Intake) clean(ctx context.Context, window time.Duration) (int, error) {
	removed := 0
	var errs []error
	uploads, err := in.stagedUploads()
	if err != nil {
		return 0, err
	}
	for name, modified := range uploads {
		file, err := id.Parse(name)
		if err != nil || file.IsZero() {
			continue
		}
		goes, known, err := in.uploadGoes(ctx, file)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !known {
			goes = in.cfg.Now().Sub(modified) > window
		}
		if !goes {
			continue
		}
		gone, err := in.removeUpload(ctx, name)
		if err != nil {
			errs = append(errs, err)
		}
		if gone {
			removed++
		}
	}

	dirs, err := fs.ReadDir(in.root.FS(), "submissions")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return removed, errors.Join(append(errs, fmt.Errorf("list extractions: %w", err))...)
	}
	for _, d := range dirs {
		submission, err := id.Parse(d.Name())
		if err != nil || submission.IsZero() {
			continue
		}
		n, err := in.cleanExtraction(ctx, submission)
		if err != nil {
			errs = append(errs, err)
		}
		removed += n
	}
	return removed, errors.Join(errs...)
}

// cleanBuilds removes each build directory under admit/ that no open
// journal entry names, the debris of an admission that stopped before
// its plan, and returns how many it removed. The one an open entry names
// holds an admission's files until recovery finishes it. Only the
// startup pass, before the admitter starts, and the admitter's own pass
// call it, so it never meets a build in progress.
func (in *Intake) cleanBuilds(ctx context.Context) (int, error) {
	dirs, err := fs.ReadDir(in.root.FS(), admitDir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("list builds: %w", err)
	}
	moves, err := catalog.OpenMoves(ctx, in.cfg.Store)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, d := range dirs {
		dir := path.Join(admitDir, d.Name())
		if slices.ContainsFunc(moves, func(m catalog.Move) bool { return m.BuildDir == dir }) {
			continue
		}
		if err := in.root.RemoveAll(dir); err != nil {
			return removed, fmt.Errorf("remove a build: %w", err)
		}
		removed++
	}
	return removed, nil
}

// stagedUploads maps the name of each upload in staging's tus directory
// to the newest modification time of its two files.
func (in *Intake) stagedUploads() (map[string]time.Time, error) {
	entries, err := fs.ReadDir(in.root.FS(), tusDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list uploads: %w", err)
	}
	uploads := make(map[string]time.Time, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".info")
		if info.ModTime().After(uploads[name]) {
			uploads[name] = info.ModTime()
		}
	}
	return uploads, nil
}

// uploadGoes reports whether the closed list takes upload file's tus
// files, and whether any row names it.
func (in *Intake) uploadGoes(ctx context.Context, file id.ID) (goes, known bool, err error) {
	var st state
	var unit gate.Unit
	var r role
	var failed bool
	err = in.cfg.Store.QueryRow(ctx, `SELECT s.state, s.verdict_unit, f.role, `+refusedForGood+`
		FROM submission_files f JOIN submissions s ON s.id = f.submission_id WHERE f.id = ?`, file).Scan(&st, &unit, &r, &failed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("read upload %s: %w", file, err)
	}
	return !kept(st, unit, r, failed), true, nil
}

// kept reports whether staging keeps a file in role r of a submission in
// st with verdict unit unit, where failed is true for a file
// refusedForGood. It is the complement of clean's closed list, and every file
// stagedSet selects is kept.
func kept(st state, unit gate.Unit, r role, failed bool) bool {
	switch {
	case st.terminal():
		return false
	case r == roleArchive:
		return !slices.Contains([]state{stateMatching, statePushedBack, stateMatchUnavailable, stateAccepted}, st)
	}
	return !failed || st != stateAccepted || unit != gate.UnitTrack
}

// removeUpload removes upload name's data file and .info under its tus
// lock, and reports whether it did. A lock its holder keeps past
// cleanupLockWait leaves both files.
func (in *Intake) removeUpload(ctx context.Context, name string) (bool, error) {
	lock, err := in.locker.NewLock(name)
	if err != nil {
		return false, fmt.Errorf("lock upload %s: %w", name, err)
	}
	wait, cancel := context.WithTimeout(ctx, cleanupLockWait)
	defer cancel()
	switch err := lock.Lock(wait, func() {}); {
	case errors.Is(err, handler.ErrLockTimeout):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("lock upload %s: %w", name, err)
	}
	defer func() { _ = lock.Unlock() }()
	for _, file := range []string{path.Join(tusDir, name), path.Join(tusDir, name+".info")} {
		if err := in.root.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("remove upload: %w", err)
		}
	}
	return true, nil
}

// cleanExtraction removes what the closed list takes of submission
// sub's directory under submissions/: all of it when no row names the
// submission or the submission is terminal, and the failing members of
// an accepted separate-tracks archive. It returns how many directories
// and members it removed.
func (in *Intake) cleanExtraction(ctx context.Context, sub id.ID) (int, error) {
	var st state
	var unit gate.Unit
	err := in.cfg.Store.QueryRow(ctx, `SELECT state, verdict_unit FROM submissions WHERE id = ?`, sub).Scan(&st, &unit)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("read submission %s: %w", sub, err)
	}
	if err != nil || st.terminal() {
		if err := in.root.RemoveAll(path.Join("submissions", sub.String())); err != nil {
			return 0, fmt.Errorf("remove extraction: %w", err)
		}
		return 1, nil
	}
	type member struct {
		id     id.ID
		role   role
		failed bool
	}
	members, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (member, error) {
		var m member
		return m, rows.Scan(&m.id, &m.role, &m.failed)
	}, `SELECT id, role, `+refusedForGood+` FROM submission_files WHERE submission_id = ? AND role != ?`, sub, roleArchive)
	if err != nil {
		return 0, fmt.Errorf("read members: %w", err)
	}
	removed := 0
	for _, m := range members {
		if kept(st, unit, m.role, m.failed) {
			continue
		}
		err := in.root.Remove(path.Join(extractDir(sub), m.id.String()))
		switch {
		case err == nil:
			removed++
		case !errors.Is(err, fs.ErrNotExist):
			return removed, fmt.Errorf("remove failing member: %w", err)
		}
	}
	return removed, nil
}

// cleanSubmission removes what the closed list takes of submission sub's
// bytes, at once after its verdict rather than at the next sweep.
func (in *Intake) cleanSubmission(ctx context.Context, sub id.ID) error {
	uploads, err := store.QueryAll(ctx, in.cfg.Store, scanID, `SELECT f.id FROM submission_files f JOIN submissions s ON s.id = f.submission_id
		WHERE s.id = ? AND (s.container = ? OR f.role = ?)`, sub, gate.ContainerFiles, roleArchive)
	if err != nil {
		return fmt.Errorf("read uploads: %w", err)
	}
	for _, file := range uploads {
		goes, _, err := in.uploadGoes(ctx, file)
		if err != nil {
			return err
		}
		if !goes {
			continue
		}
		if _, err := in.removeUpload(ctx, file.String()); err != nil {
			return err
		}
	}
	_, err = in.cleanExtraction(ctx, sub)
	return err
}
