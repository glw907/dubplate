package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// eventAdmissionRetried is the event an admin's retry of a stopped album
// records. Like admission_failed, it is not a state.
const eventAdmissionRetried = "admission_retried"

// A stoppedEntry is the open journal entry of a submission, as a write
// that settles it reads it.
type stoppedEntry struct {
	move id.ID
	// home is the album's directory under the library.
	home string
}

// openEntry reads submission sub's open journal entry in tx. It returns
// errNotFound for no such submission, and a not_waiting refusal for one
// with no open entry.
func openEntry(ctx context.Context, tx *store.Tx, sub id.ID) (stoppedEntry, error) {
	var move sql.Null[id.ID]
	var build, final, root []byte
	err := tx.QueryRow(ctx, `SELECT m.id, m.build_dir, m.final_dir, c.root_path
		FROM submissions s
		LEFT JOIN admission_moves m ON m.submission_id = s.id AND m.state = 'open'
		LEFT JOIN collections c ON c.id = m.collection_id
		WHERE s.id = ?`, sub).Scan(&move, &build, &final, &root)
	if errors.Is(err, sql.ErrNoRows) {
		return stoppedEntry{}, errNotFound
	}
	if err != nil {
		return stoppedEntry{}, fmt.Errorf("read the open admission of %s: %w", sub, err)
	}
	if !move.Valid {
		return stoppedEntry{}, ops.NewError(ops.CodeConflict, "the album is not stopped").WithDetail(ops.DetailNotWaiting)
	}
	if string(build) != buildDir(sub) || !fsys.ValidPath(string(final)) || !fsys.ValidPath(string(root)) {
		return stoppedEntry{}, fmt.Errorf("journal entry %s names build %q and final %q under %q, no paths admission writes",
			move.V, build, final, root)
	}
	return stoppedEntry{move: move.V, home: path.Join(string(root), string(final))}, nil
}

// retryStopped records that admin asked for stopped submission sub to be
// tried again, and wakes the admitter.
func (s *submissions) retryStopped(ctx context.Context, sub id.ID, admin identity.UserID) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		if _, err := openEntry(ctx, tx, sub); err != nil {
			return err
		}
		return appendAdmission(ctx, tx, sub, at, eventAdmissionRetried, "")
	})
	if err != nil {
		return err
	}
	nudge(s.admitWake)
	return nil
}

// dropStopped ends stopped submission sub rejected on admin's word, and
// removes its files. It then wakes the admitter, which sub held up.
func (in *Intake) dropStopped(ctx context.Context, sub id.ID, admin identity.UserID) error {
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	if err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return in.drop(ctx, tx, at, lib, sub, admin)
	}); err != nil {
		return err
	}
	// The drop has committed, so files left here fail nothing: the
	// admitter's next pass and the sweep remove them.
	if err := errors.Join(in.root.RemoveAll(buildDir(sub)), in.cleanSubmission(ctx, sub)); err != nil {
		in.cfg.Log.Warn("intake: a dropped album's files remain in staging", "submission", sub.String(), "cause", err.Error())
	}
	nudge(in.subs.admitWake)
	return nil
}

// drop is dropStopped's whole transaction. The album leaves the library
// last, so a write that fails leaves it where it was. When the commit
// after the rename is lost, the entry stays open with the files at its
// build directory, as an admission stopped after its plan leaves them,
// and the next pass finishes it.
func (in *Intake) drop(ctx context.Context, tx *store.Tx, at int64, lib *os.Root, sub id.ID, admin identity.UserID) error {
	if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
		return err
	}
	e, err := openEntry(ctx, tx, sub)
	if err != nil {
		return err
	}
	if err := catalog.CloseMove(ctx, tx, e.move, false); err != nil {
		return err
	}
	if err := releaseReservation(ctx, tx, sub); err != nil {
		return err
	}
	if err := move(ctx, tx, sub, at, stateRejected, string(reject.CouldNotCheck), stateAccepted); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE submission_events SET detail = ?
		WHERE submission_id = ? AND kind = ?`, admin.String(), sub, stateRejected); err != nil {
		return fmt.Errorf("record who dropped the album: %w", err)
	}
	return in.takeBack(lib, sub, e.home)
}

// takeBack renames submission sub's album from home, its directory in
// lib, to its build directory in staging. With a build still in staging
// nothing of sub's moved, so what lies at home is another album's and
// stays.
func (in *Intake) takeBack(lib *os.Root, sub id.ID, home string) error {
	staged, err := present(in.root, buildDir(sub))
	if err != nil {
		return err
	}
	moved, err := present(lib, home)
	if err != nil {
		return err
	}
	if moved && !staged {
		if err := in.root.MkdirAll(admitDir, 0o750); err != nil {
			return fmt.Errorf("make the build's parent: %w", err)
		}
		if _, err := moveDir(fsys.RenameNoReplace, lib, home, in.root, buildDir(sub)); err != nil {
			return fmt.Errorf("move the album out of the library: %w", err)
		}
	}
	// The plan made the artist's directory. Remove takes only an empty
	// one, and while the entry is open the admitter makes no other, so
	// a refusal means that it holds something and stays.
	_ = lib.Remove(path.Dir(home))
	return nil
}
