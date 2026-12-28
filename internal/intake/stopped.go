package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/glw907/dubplate/internal/catalog"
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

// openEntry reads submission sub's open journal entry in tx, and home,
// the directory under the library it admits the album to. It returns
// errNotFound for no such submission, and a not_waiting refusal for one
// with no open entry.
func openEntry(ctx context.Context, tx *store.Tx, sub id.ID) (entry id.ID, home string, err error) {
	var open sql.Null[id.ID]
	var build, final, root []byte
	err = tx.QueryRow(ctx, `SELECT m.id, m.build_dir, m.final_dir, c.root_path
		FROM submissions s
		LEFT JOIN admission_moves m ON m.submission_id = s.id AND m.state = 'open'
		LEFT JOIN collections c ON c.id = m.collection_id
		WHERE s.id = ?`, sub).Scan(&open, &build, &final, &root)
	if errors.Is(err, sql.ErrNoRows) {
		return id.ID{}, "", errNotFound
	}
	if err != nil {
		return id.ID{}, "", fmt.Errorf("read the open admission of %s: %w", sub, err)
	}
	if !open.Valid {
		return id.ID{}, "", ops.NewError(ops.CodeConflict, "the album is not stopped").WithDetail(ops.DetailNotWaiting)
	}
	m := catalog.Move{ID: open.V, Submission: sub, BuildDir: string(build), FinalDir: string(final)}
	if err := checkEntry(m); err != nil {
		return id.ID{}, "", err
	}
	return m.ID, path.Join(string(root), m.FinalDir), nil
}

// retryStopped records that admin asked for stopped submission sub to be
// tried again, and wakes the admitter.
func (s *submissions) retryStopped(ctx context.Context, sub id.ID, admin identity.UserID) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		if _, _, err := openEntry(ctx, tx, sub); err != nil {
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
// rename moves the album.
func (in *Intake) dropStopped(ctx context.Context, sub id.ID, admin identity.UserID, rename renameFunc) error {
	lib, err := os.OpenRoot(in.cfg.Library)
	if err != nil {
		return fmt.Errorf("open the library: %w", err)
	}
	defer func() { _ = lib.Close() }()
	if err := in.settleEntry(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		return in.drop(ctx, tx, at, lib, sub, admin, rename)
	}); err != nil {
		// A lost commit leaves the album in staging for a pass to finish.
		if staged, _ := present(in.root, buildDir(sub)); staged {
			nudge(in.subs.admitWake)
		}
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
func (in *Intake) drop(ctx context.Context, tx *store.Tx, at int64, lib *os.Root, sub id.ID, admin identity.UserID, rename renameFunc) error {
	if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
		return err
	}
	entry, home, err := openEntry(ctx, tx, sub)
	if err != nil {
		return err
	}
	if err := catalog.CloseMove(ctx, tx, entry, false); err != nil {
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
	return in.takeBack(lib, sub, home, rename)
}

// takeBack renames submission sub's album from home, its directory in
// lib, to its build directory in staging. With a build still in staging
// nothing of sub's moved, so what lies at home is another album's and
// stays.
func (in *Intake) takeBack(lib *os.Root, sub id.ID, home string, rename renameFunc) error {
	staged, err := present(in.root, buildDir(sub))
	if err != nil {
		return err
	}
	if !staged {
		moved, err := present(lib, home)
		if err != nil {
			return err
		}
		if moved {
			if err := in.root.MkdirAll(admitDir, 0o750); err != nil {
				return fmt.Errorf("make the build's parent: %w", err)
			}
			if _, err := moveDir(rename, lib, home, in.root, buildDir(sub)); err != nil {
				return fmt.Errorf("move the album out of the library: %w", err)
			}
		}
	}
	// The plan made the artist's directory. Remove refuses one that holds
	// anything, which then stays, but it would unlink a file or a symlink.
	artist := path.Dir(home)
	if info, err := lib.Lstat(artist); err == nil && info.IsDir() {
		_ = lib.Remove(artist)
	}
	return nil
}
