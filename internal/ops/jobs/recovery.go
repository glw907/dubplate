package jobs

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// recoverJobs marks interrupted every queued or running record whose owner
// no longer holds its instance lease, in one write. It tries only the
// owners the records name: a record is inserted only after its owner
// holds its lease, so no lease it tries is one still being taken. It
// fails, naming the lease, when a lease can be neither locked nor
// found. A record this runner owns is judged by the jobs it tracks
// instead of by its lease, which it holds itself.
func (r *Runner) recoverJobs(ctx context.Context) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	return r.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		owners, err := unfinishedOwners(ctx, tx)
		if err != nil {
			return err
		}
		for _, owner := range owners {
			if owner == r.lease.Instance() {
				if err := r.recoverOwn(ctx, tx); err != nil {
					return err
				}
				continue
			}
			held, err := r.store.InstanceLeaseHeld(owner)
			if err != nil {
				return fmt.Errorf("recover jobs: %w", err)
			}
			if held {
				continue
			}
			if err := r.interrupt(ctx, tx, "owner_instance", owner); err != nil {
				return fmt.Errorf("mark jobs of %s interrupted: %w", owner, err)
			}
		}
		return nil
	})
}

// unfinishedOwners returns each distinct owner of a queued or running record.
func unfinishedOwners(ctx context.Context, tx *store.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, "SELECT DISTINCT owner_instance FROM jobs WHERE state IN ('queued', 'running')")
	if err != nil {
		return nil, fmt.Errorf("read job owners: %w", err)
	}
	owners, err := column[string](rows)
	if err != nil {
		return nil, fmt.Errorf("read job owners: %w", err)
	}
	return owners, nil
}

// recoverOwn marks interrupted every queued or running record this
// runner owns that no job of its runs: one whose job ended without the
// write that would have finished it. start tracks a job before its
// record is inserted and untracks it only after its last write, so a
// tracked job's record is never taken for a stranded one.
func (r *Runner) recoverOwn(ctx context.Context, tx *store.Tx) error {
	rows, err := tx.Query(ctx, "SELECT id FROM jobs WHERE owner_instance = ? AND state IN ('queued', 'running')", r.lease.Instance())
	if err != nil {
		return fmt.Errorf("read own jobs: %w", err)
	}
	ids, err := column[id.ID](rows)
	if err != nil {
		return fmt.Errorf("read own jobs: %w", err)
	}
	for _, jobID := range ids {
		if r.tracked(jobID) {
			continue
		}
		if err := r.interrupt(ctx, tx, "id", jobID); err != nil {
			return fmt.Errorf("mark job %s interrupted: %w", jobID, err)
		}
	}
	return nil
}

// interrupt marks interrupted every queued or running record whose
// column, a jobs column name, holds value.
func (r *Runner) interrupt(ctx context.Context, tx *store.Tx, column string, value any) error {
	t := r.now().UnixMicro()
	_, err := tx.Exec(ctx, `UPDATE jobs SET state = 'interrupted', finished_at = ?, updated_at = ?
WHERE `+column+` = ? AND state IN ('queued', 'running')`, t, t, value)
	return err
}

// column scans rows' one column into a slice and closes rows. A scan
// failure ends the scan, and Close, which reports the first error the
// transaction recorded, returns it.
func column[T any](rows *store.Rows) ([]T, error) {
	var vals []T
	for rows.Next() {
		var v T
		if rows.Scan(&v) != nil {
			break
		}
		vals = append(vals, v)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return vals, nil
}
