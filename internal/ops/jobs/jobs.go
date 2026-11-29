package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// cancelPoll is how often a running job's owner re-reads
// cancel_requested between the body's progress reports.
const cancelPoll = 2 * time.Second

// jobErrorCode is the failure code of a body error that carries none.
const jobErrorCode = "job_error"

// A body is a job's work. It reports each phase through progress,
// which records the phase and returns the context's error once a
// cancel has been requested. A body that succeeds may return a final
// progress text for its record; one that fails returns an error, whose
// failure code the runner reads through a [coded] in its chain.
type body func(ctx context.Context, progress func(phase string) error) (final string, err error)

// A binder makes a job's body once the runner holds its kind lease
// and has minted its record id.
type binder func(kl *store.KindLease, jobID id.ID) body

// coded is implemented by a body error that names its own failure
// code. Any other error is recorded as [jobErrorCode].
type coded interface {
	error
	FailureCode() string
}

// A job is one record this runner owns while its body runs.
type job struct {
	id     id.ID
	body   body
	ctx    context.Context
	cancel context.CancelFunc
}

// storeContext returns a context for one of a job's own store calls,
// which must work after the job's context is done: its terminal write
// above all.
func storeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), writeWait)
}

// writeContext returns ctx bounded by [writeWait], for a store write a
// caller's request makes.
func writeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, writeWait)
}

// newJob returns a job under a fresh record id, not yet recorded, for
// the caller to give its body. Its context carries ctx's values but
// never its cancellation, since the job outlives the call that starts
// it.
func newJob(ctx context.Context) *job {
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	return &job{id: id.New(), ctx: jctx, cancel: cancel}
}

// insert records j as a queued job of kind owned by this runner's
// instance lease, then deletes every finished record past retention but
// the newest succeeded record of each kind, in one write. retention is
// DUBPLATE_JOB_RETENTION's value in force, read by the caller before
// this call.
func (r *Runner) insert(ctx context.Context, actor identity.Actor, kind string, retention time.Duration, j *job) error {
	ctx, cancel := writeContext(ctx)
	defer cancel()
	at := r.now().UnixMicro()
	err := r.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO jobs (id, kind, at, state, owner_instance, actor, updated_at)
VALUES (?, ?, ?, 'queued', ?, ?, ?)`, j.id, kind, at, r.lease.Instance(), actor.String(), at); err != nil {
			return fmt.Errorf("insert job: %w", err)
		}
		cutoff := at - retention.Microseconds()
		if _, err := tx.Exec(ctx, `DELETE FROM jobs
WHERE state IN ('succeeded', 'failed', 'canceled', 'interrupted')
	AND finished_at < ?
	AND id NOT IN (SELECT id FROM (`+newestSucceeded+`))`, cutoff); err != nil {
			return fmt.Errorf("prune jobs: %w", err)
		}
		return nil
	})
	return err
}

// run moves j from queued to running, runs its body, and records how
// it ended. A record no longer queued, canceled before it ran, ends j
// without running the body.
func (r *Runner) run(j *job) {
	defer j.cancel()
	ran, err := r.markRunning(j)
	if err != nil {
		r.logger.Error("job could not start", "job", j.id, "err", err)
		return
	}
	if !ran {
		return
	}

	var poller sync.WaitGroup
	stop := make(chan struct{})
	poller.Go(func() { r.pollCancel(j, stop) })
	final, bodyErr := j.body(j.ctx, func(phase string) error { return r.progress(j, phase) })
	close(stop)
	poller.Wait()

	if err := r.finish(j, outcomeOf(j.ctx, final, bodyErr)); err != nil {
		r.logger.Error("job end not recorded", "job", j.id, "err", err)
	}
}

// markRunning moves j's record from queued to running and reports
// whether it did. A record in any other state is left alone and
// logged: a cancel landed before the job ran.
func (r *Runner) markRunning(j *job) (bool, error) {
	ran, state, err := r.transition(j, `UPDATE jobs SET started_at = ?, updated_at = ?, state = 'running'
WHERE id = ? AND state = 'queued'`)
	if err != nil {
		return false, fmt.Errorf("mark job running: %w", err)
	}
	if !ran {
		r.logger.Info("job ended before it ran", "job", j.id, "state", state)
	}
	return ran, nil
}

// transition runs query, an UPDATE of j's record guarded by the state
// it moves from, in one write, and reports whether it moved the
// record. When it did not, state is the state the record holds.
// query's first two placeholders take the write's time, its last j's
// id, and args fill those between.
func (r *Runner) transition(j *job, query string, args ...any) (moved bool, state string, err error) {
	ctx, cancel := storeContext(j.ctx)
	defer cancel()
	err = r.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		t := r.now().UnixMicro()
		res, err := tx.Exec(ctx, query, slices.Concat([]any{t, t}, args, []any{j.id})...)
		if err != nil {
			return err
		}
		if moved, err = store.Affected(res); err != nil || moved {
			return err
		}
		return tx.QueryRow(ctx, "SELECT state FROM jobs WHERE id = ?", j.id).Scan(&state)
	})
	return moved, state, err
}

// An outcome is how a job's body ended, as its terminal write records
// it.
type outcome struct {
	state    ops.JobState
	progress string
	code     string
	message  string
}

// outcomeOf decides a body's outcome. An error after the job's
// context is done is a cancel, whatever the error; a success is a
// success, whatever the context.
func outcomeOf(ctx context.Context, final string, err error) outcome {
	switch {
	case err == nil:
		return outcome{state: ops.JobSucceeded, progress: final}
	case ctx.Err() != nil:
		return outcome{state: ops.JobCanceled}
	}
	code := jobErrorCode
	if c, ok := errors.AsType[coded](err); ok {
		code = c.FailureCode()
	}
	return outcome{state: ops.JobFailed, code: code, message: err.Error()}
}

// finish moves j's record from running to o's terminal state. A record
// no longer running, finished by recovery or a queued cancel, is left
// alone and the refusal logged.
func (r *Runner) finish(j *job, o outcome) error {
	done, state, err := r.transition(j, `UPDATE jobs SET finished_at = ?, updated_at = ?, state = ?,
	progress = coalesce(nullif(?, ''), progress), failure_code = nullif(?, ''), failure_message = nullif(?, '')
WHERE id = ? AND state = 'running'`, string(o.state), o.progress, o.code, o.message)
	if err != nil {
		return fmt.Errorf("record job %s: %w", o.state, err)
	}
	if !done {
		r.logger.Warn("job end refused: record already finished", "job", j.id, "want", string(o.state), "state", state)
	}
	return nil
}

// progress records phase as j's progress and reports whether a cancel
// has been requested, canceling j's context and returning its error
// when one has.
func (r *Runner) progress(j *job, phase string) error {
	ctx, cancel := storeContext(j.ctx)
	defer cancel()
	var requested bool
	err := r.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET progress = ?, updated_at = ? WHERE id = ? AND state = 'running'`,
			phase, r.now().UnixMicro(), j.id); err != nil {
			return fmt.Errorf("record job progress: %w", err)
		}
		return tx.QueryRow(ctx, "SELECT cancel_requested FROM jobs WHERE id = ?", j.id).Scan(&requested)
	})
	if err != nil {
		return err
	}
	if requested {
		j.cancel()
		return j.ctx.Err()
	}
	return nil
}

// pollCancel re-reads j's cancel_requested every [cancelPoll] until
// stop closes, canceling j's context once a cancel is requested.
func (r *Runner) pollCancel(j *job, stop <-chan struct{}) {
	t := time.NewTicker(cancelPoll)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-j.ctx.Done():
			return
		case <-t.C:
		}
		ctx, cancel := storeContext(j.ctx)
		var requested bool
		err := r.store.QueryRow(ctx, "SELECT cancel_requested FROM jobs WHERE id = ?", j.id).Scan(&requested)
		cancel()
		if err != nil {
			r.logger.Warn("read job cancel request", "job", j.id, "err", err)
			continue
		}
		if requested {
			j.cancel()
			return
		}
	}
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

// status reads jobID's record. A record live under this runner's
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
	st.QueuedAt, st.UpdatedAt = store.Micros(queued), store.Micros(updated)
	st.StartedAt, st.FinishedAt = optionalMicros(started), optionalMicros(finished)
	return st, owner, nil
}

func optionalMicros(us sql.NullInt64) *time.Time {
	if !us.Valid {
		return nil
	}
	t := store.Micros(us.Int64)
	return &t
}
