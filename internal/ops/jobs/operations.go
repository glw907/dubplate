package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// backupDisabled is the reason a start gives while backup integration
// is off.
const backupDisabled = "backup integration disabled"

// StartBackup starts a backup job owned by this runner, recording
// actor as the one who started it, and returns its record id. It
// answers unavailable while backup integration is off, and conflict
// while another backup holds the kind's lease: naming that job's id
// when its record is unfinished, or a transfer that outlived its
// process when none is.
func (r *Runner) StartBackup(ctx context.Context, actor identity.Actor) (jobID id.ID, err error) {
	defer func() { err = wrapCanceled(ctx, err) }()

	if !r.backup.Enabled {
		return id.ID{}, ops.NewError(ops.CodeUnavailable, backupDisabled)
	}
	bind, err := r.bindBackup(ctx)
	if err != nil {
		return id.ID{}, fmt.Errorf("start backup job: %w", err)
	}
	return r.start(ctx, actor, ops.KindBackup, bind)
}

// backupBinder reads the backup policy and returns the binder that
// makes the backup kind's body under it.
func (r *Runner) backupBinder(ctx context.Context) (binder, error) {
	policy, err := r.backup.Policy(ctx)
	if err != nil {
		return nil, err
	}
	return func(kl *store.KindLease, jobID id.ID) body {
		return backup.Job{
			Store:       r.store,
			Lease:       kl,
			Instance:    r.lease.Instance(),
			RunID:       jobID.String(),
			Remote:      r.backup.Remote,
			LibraryRoot: r.backup.LibraryRoot,
			PicturesDir: r.backup.PicturesDir,
			Policy:      policy,
			Logger:      r.logger,
			Now:         r.now,
		}.Run
	}, nil
}

// conflict answers a start whose kind lease is busy. It recovers first,
// so a dead owner's record is interrupted rather than named.
func (r *Runner) conflict(ctx context.Context, kind string) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	if err := r.recoverJobs(ctx); err != nil {
		return fmt.Errorf("start %s job: %w", kind, err)
	}
	var (
		unfinished id.ID
		state      string
	)
	err := r.store.QueryRow(ctx, `SELECT id, state FROM jobs
WHERE kind = ? AND state IN ('queued', 'running')
ORDER BY at DESC, id DESC LIMIT 1`, kind).Scan(&unfinished, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return ops.NewError(ops.CodeConflict, "a previous run's transfer is still running")
	}
	if err != nil {
		return fmt.Errorf("start %s job: read unfinished job: %w", kind, err)
	}
	return ops.NewError(ops.CodeConflict, fmt.Sprintf("%s job %s is %s", kind, unfinished, state))
}

// JobStatus reads jobID's record. It answers not found for an id no
// record holds. It takes the actor every operation takes but does not
// check it, since every caller is a local operator, who may read any
// job.
func (r *Runner) JobStatus(ctx context.Context, _ identity.Actor, jobID id.ID) (st ops.JobStatus, err error) {
	defer func() { err = wrapCanceled(ctx, err) }()
	return r.status(ctx, jobID)
}

// CancelJob asks for the cancellation of jobID's job. A queued job
// ends canceled at once. A running job, whichever process owns it, has
// its cancel_requested set, and its owner ends it canceled unless it
// finishes first; the status returned reports it running. A finished
// job is left unchanged and its state reported. Like [Runner.JobStatus],
// it does not check the actor.
func (r *Runner) CancelJob(ctx context.Context, _ identity.Actor, jobID id.ID) (st ops.JobStatus, err error) {
	defer func() { err = wrapCanceled(ctx, err) }()

	if err := r.requestCancel(ctx, jobID); err != nil {
		return ops.JobStatus{}, err
	}
	return r.status(ctx, jobID)
}

// CancelOwn cancels the context of jobID's job when this runner owns
// it and it has not yet ended, and reports whether it did. It writes
// nothing: it is the path for a caller whose cancel write failed, and
// the job then ends canceled through its own terminal write.
func (r *Runner) CancelOwn(jobID id.ID) bool {
	r.mu.Lock()
	j, ok := r.jobs[jobID]
	r.mu.Unlock()
	if ok {
		j.cancel()
	}
	return ok
}

// wrapCanceled reports err as an error matching [ops.CodeCanceled] when
// ctx was canceled, so a caller who gave up sees that code rather than
// whatever the aborted store call returned; a deadline that ran out
// stays the error it is. The code's Reason is empty because the aborted
// call's text may name a path. That text stays in the message, for logs
// only, and out of the chain, so no second code matches.
func wrapCanceled(ctx context.Context, err error) error {
	if err == nil || ctx.Err() != context.Canceled {
		return err
	}
	return fmt.Errorf("%w: %v", ops.NewError(ops.CodeCanceled, ""), err)
}

// requestCancel records a cancel of jobID's job: canceled outright when
// queued, cancel_requested when running, and nothing when finished.
func (r *Runner) requestCancel(ctx context.Context, jobID id.ID) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	return r.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var state string
		err := tx.QueryRow(ctx, "SELECT state FROM jobs WHERE id = ?", jobID).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			return ops.NewError(ops.CodeNotFound, fmt.Sprintf("job %s", jobID))
		}
		if err != nil {
			return fmt.Errorf("read job %s: %w", jobID, err)
		}
		t := r.now().UnixMicro()
		switch ops.JobState(state) {
		case ops.JobQueued:
			_, err = tx.Exec(ctx, `UPDATE jobs SET state = 'canceled', cancel_requested = 1, finished_at = ?, updated_at = ?
WHERE id = ? AND state = 'queued'`, t, t, jobID)
		case ops.JobRunning:
			_, err = tx.Exec(ctx, `UPDATE jobs SET cancel_requested = 1, updated_at = ?
WHERE id = ? AND state = 'running'`, t, jobID)
		}
		if err != nil {
			return fmt.Errorf("cancel job %s: %w", jobID, err)
		}
		return nil
	})
}

// status reads jobID's record. An unfinished record of this runner's
// instance that no job of its runs is stranded: its job ended without
// the write that would have finished it, and the held instance lease
// keeps every other process's recovery off it. status recovers such a
// record before it answers, so a caller polling for a terminal state
// gets one, and fails when that recovery's write fails.
func (r *Runner) status(ctx context.Context, jobID id.ID) (ops.JobStatus, error) {
	st, owner, err := r.readStatus(ctx, jobID)
	if err != nil || st.State.Terminal() || owner != r.lease.Instance() || r.tracked(jobID) {
		return st, err
	}
	if err := r.recoverJobs(ctx); err != nil {
		return ops.JobStatus{}, fmt.Errorf("read job %s: %w", jobID, err)
	}
	st, _, err = r.readStatus(ctx, jobID)
	return st, err
}

// readStatus reads jobID's record and the instance that owns it.
func (r *Runner) readStatus(ctx context.Context, jobID id.ID) (ops.JobStatus, string, error) {
	var (
		st                   ops.JobStatus
		state, owner         string
		phase, code, message sql.NullString
		queued, updated      int64
		started, finished    sql.NullInt64
	)
	err := r.store.QueryRow(ctx, `SELECT kind, state, owner_instance, progress, failure_code, failure_message, at, started_at, updated_at, finished_at
FROM jobs WHERE id = ?`, jobID).Scan(&st.Kind, &state, &owner, &phase, &code, &message, &queued, &started, &updated, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return ops.JobStatus{}, "", ops.NewError(ops.CodeNotFound, fmt.Sprintf("job %s", jobID))
	}
	if err != nil {
		return ops.JobStatus{}, "", fmt.Errorf("read job %s: %w", jobID, err)
	}
	st.JobID = jobID
	st.State = ops.JobState(state)
	st.Phase, st.FailureCode, st.FailureMessage = phase.String, code.String, message.String
	st.QueuedAt, st.UpdatedAt = store.TimeFromMicros(queued), store.TimeFromMicros(updated)
	st.StartedAt, st.FinishedAt = optionalMicros(started), optionalMicros(finished)
	return st, owner, nil
}

func optionalMicros(us sql.NullInt64) *time.Time {
	if !us.Valid {
		return nil
	}
	t := store.TimeFromMicros(us.Int64)
	return &t
}

// A FolderAdmit is a folder-admit run's work, given its job's record id,
// which the run stamps on each row it hands the server. It reports each
// phase through progress, as a body does.
type FolderAdmit func(ctx context.Context, jobID id.ID, progress func(phase string) error) (final string, err error)

// StartFolderAdmit starts a folder-admit run owned by this runner, which
// runs run as its body, and returns its record id. It answers conflict
// while another run holds the kind's lease, naming that run's job.
func (r *Runner) StartFolderAdmit(ctx context.Context, actor identity.Actor, run FolderAdmit) (jobID id.ID, err error) {
	defer func() { err = wrapCanceled(ctx, err) }()
	return r.start(ctx, actor, ops.KindFolderAdmit, func(_ *store.KindLease, jobID id.ID) body {
		return func(ctx context.Context, progress func(string) error) (string, error) {
			return run(ctx, jobID, progress)
		}
	})
}

// FolderAdmitOpen returns a reader of whether a folder-admit run's job
// is queued or running in h, which the server's worker reads to know it
// must read its queue often. A run whose process died reads as open
// until a runner's recovery marks its record interrupted.
func FolderAdmitOpen(h *store.Handle) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		var open bool
		err := h.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM jobs WHERE kind = ? AND state IN ('queued', 'running'))`,
			ops.KindFolderAdmit).Scan(&open)
		if err != nil {
			return false, fmt.Errorf("read open folder-admit runs: %w", err)
		}
		return open, nil
	}
}
