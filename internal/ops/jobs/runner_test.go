package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// succeed is a body that returns at once with no final text.
func succeed(context.Context, func(string) error) (string, error) { return "", nil }

// blockUntil returns a body that reports one phase and then waits for
// release or its context, and a channel closed once it has reported.
func blockUntil(release <-chan struct{}) (body, <-chan struct{}) {
	started := make(chan struct{})
	return func(ctx context.Context, progress func(string) error) (string, error) {
		if err := progress("blocking"); err != nil {
			return "", err
		}
		close(started)
		select {
		case <-release:
			return "", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}, started
}

func TestNew_RefusesNilLogger(t *testing.T) {
	dir, h := newStore(t)
	_, err := New(context.Background(), Config{Store: h, Now: time.Now})
	if err == nil || !strings.Contains(err.Error(), "nil logger") {
		t.Fatalf("New() = %v, want a nil-logger refusal", err)
	}
	if names := leaseNames(t, dir); len(names) != 0 {
		t.Errorf("leases/ holds %v after a refused New, want nothing", names)
	}
}

// TestNew_RefusesNilRequiredField pins that New refuses each field
// [Config] documents as must-not-be-nil, naming it and taking no
// lease, rather than panicking at the first start that reads it.
func TestNew_RefusesNilRequiredField(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{name: "retention", mutate: func(c *Config) { c.Retention = nil }, wantErr: "open job runner: nil retention"},
		{name: "now", mutate: func(c *Config) { c.Now = nil }, wantErr: "open job runner: nil now"},
		{name: "backup policy", mutate: func(c *Config) { c.Backup.Policy = nil }, wantErr: "open job runner: nil backup policy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, h := newStore(t)
			cfg := Config{
				Store:     h,
				Now:       time.Now,
				Retention: defaultRetention,
				Backup:    BackupConfig{Enabled: true, Policy: defaultPolicy},
				Logger:    slog.New(slog.DiscardHandler),
			}
			tt.mutate(&cfg)
			r, err := New(context.Background(), cfg)
			if err == nil {
				_ = r.Close()
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("New() = %v, want %q", err, tt.wantErr)
			}
			if names := leaseNames(t, dir); len(names) != 0 {
				t.Errorf("leases/ holds %v after a refused New, want nothing", names)
			}
		})
	}

	t.Run("backup policy while disabled", func(t *testing.T) {
		_, h := newStore(t)
		r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Logger: slog.New(slog.DiscardHandler)})
		if err != nil {
			t.Fatalf("New() = %v, want a runner: Policy may be nil while backup is off", err)
		}
		_ = r.Close()
	})
}

// TestClose_ReleasesInstanceLease pins that a runner's instance lease
// file exists while it is open and is gone after its close.
func TestClose_ReleasesInstanceLease(t *testing.T) {
	dir, h := newStore(t)
	r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	instance := r.lease.Instance()
	if !onlyLease(t, dir, instance) {
		t.Fatalf("leases/ holds %v while open, want only %s", leaseNames(t, dir), instance)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if names := leaseNames(t, dir); slices.Contains(names, instance) {
		t.Errorf("leases/ holds %v after Close, want no %s", names, instance)
	}
}

// TestStartBackup_FlagOff pins spec criterion 8's start half: the
// start answers unavailable with the exact reason, writes no record,
// and takes no kind lease.
func TestStartBackup_FlagOff(t *testing.T) {
	dir, h := newStore(t)
	r, err := New(context.Background(), Config{Store: h, Now: time.Now, Retention: defaultRetention, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	_, err = r.StartBackup(deadline(t), testActor)
	var opsErr *ops.Error
	if !errors.As(err, &opsErr) || !errors.Is(err, ops.CodeUnavailable) {
		t.Fatalf("StartBackup() = %v, want an unavailable *ops.Error", err)
	}
	if opsErr.Reason != "backup integration disabled" {
		t.Errorf("reason = %q, want %q", opsErr.Reason, "backup integration disabled")
	}
	if n := countRecords(t, h); n != 0 {
		t.Errorf("%d records after a refused start, want 0", n)
	}
	if !onlyLease(t, dir, r.lease.Instance()) {
		t.Errorf("leases/ holds %v, want only the instance lease %s", leaseNames(t, dir), r.lease.Instance())
	}
}

// TestStartBackup_RecordsActor pins spec criterion 2's record half:
// the start's actor parameter is the record's actor, and the runner's
// own instance its owner.
func TestStartBackup_RecordsActor(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil, succeed)
	jobID, err := r.StartBackup(deadline(t), identity.LocalActor("alice"))
	if err != nil {
		t.Fatalf("StartBackup: %v", err)
	}
	rec := waitState(t, h, jobID[:], "succeeded", 10*time.Second)
	if rec.actor != "local:alice" {
		t.Errorf("actor = %q, want %q", rec.actor, "local:alice")
	}
	if rec.owner != r.lease.Instance() {
		t.Errorf("owner = %q, want the runner's instance %q", rec.owner, r.lease.Instance())
	}
	if rec.started == 0 || rec.finished == 0 {
		t.Errorf("started_at %d, finished_at %d: want both set", rec.started, rec.finished)
	}
}

// TestStartBackup_KindLeaseBusy pins the two conflict rows: a live
// record is named by its id, and with none left after recovery the
// answer names a transfer that outlived its process. The second row's
// store holds a dead owner's running record, which recovery must
// interrupt before the answer, so an answer given before recovery
// names that record's id instead.
func TestStartBackup_KindLeaseBusy(t *testing.T) {
	t.Run("a live record", func(t *testing.T) {
		_, h := newStore(t)
		release := make(chan struct{})
		defer close(release)
		b, started := blockUntil(release)
		first := newRunnerFor(t, h, nil, b)
		jobID, err := first.StartBackup(deadline(t), testActor)
		if err != nil {
			t.Fatalf("first StartBackup: %v", err)
		}
		<-started

		second := newRunnerFor(t, h, nil, succeed)
		_, err = second.StartBackup(deadline(t), testActor)
		if !errors.Is(err, ops.CodeConflict) {
			t.Fatalf("second StartBackup() = %v, want a conflict", err)
		}
		if !strings.Contains(err.Error(), jobID.String()) {
			t.Errorf("conflict %q does not name the running job %s", err, jobID)
		}
	})

	t.Run("no live record after recovery", func(t *testing.T) {
		_, h := newStore(t)
		held, err := h.TakeKindLease(ops.KindBackup)
		if err != nil {
			t.Fatalf("TakeKindLease: %v", err)
		}
		t.Cleanup(func() { _ = held.Release() })
		r := newRunnerFor(t, h, nil, succeed)
		dead := plant(t, h, record{state: "running", owner: newInstance(), started: time.Now().UnixMicro()})

		_, err = r.StartBackup(deadline(t), testActor)
		if !errors.Is(err, ops.CodeConflict) {
			t.Fatalf("StartBackup() = %v, want a conflict", err)
		}
		if want := "a previous run's transfer is still running"; !strings.Contains(err.Error(), want) {
			t.Errorf("conflict %q, want it to say %q", err, want)
		}
		if strings.Contains(err.Error(), fmt.Sprintf("%x", dead)) {
			t.Errorf("conflict %q names the dead owner's record", err)
		}
		if rec := mustRecord(t, h, dead); rec.state != "interrupted" {
			t.Errorf("dead owner's record reads %s, want interrupted", rec.state)
		}
		if n := countRecords(t, h); n != 1 {
			t.Errorf("%d records, want only the planted one", n)
		}
	})
}

// codedErr is a body error that names its own failure code.
type codedErr struct{ code, msg string }

func (e *codedErr) Error() string       { return e.msg }
func (e *codedErr) FailureCode() string { return e.code }

// TestRun_BodyOutcomes pins how a body's return reaches its record: a
// coded error's code and message, any other error as job_error, and a
// success's final progress text.
func TestRun_BodyOutcomes(t *testing.T) {
	tests := []struct {
		name         string
		final        string
		err          error
		wantState    string
		wantCode     string
		wantMessage  string
		wantProgress string
	}{
		{"coded error", "", fmt.Errorf("send: %w", &codedErr{code: "rclone_exit_7", msg: "sync failed"}), "failed", "rclone_exit_7", "send: sync failed", "started"},
		{"other error", "", errors.New("disk on fire"), "failed", "job_error", "disk on fire", "started"},
		{"success with final text", "prune skipped: clock behind", nil, "succeeded", "", "", "prune skipped: clock behind"},
		{"success without final text", "", nil, "succeeded", "", "", "started"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := newStore(t)
			r := newRunnerFor(t, h, nil, func(_ context.Context, progress func(string) error) (string, error) {
				if err := progress("started"); err != nil {
					return "", err
				}
				return tt.final, tt.err
			})
			jobID, err := r.StartBackup(deadline(t), testActor)
			if err != nil {
				t.Fatalf("StartBackup: %v", err)
			}
			if err := r.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			rec := mustRecord(t, h, jobID[:])
			if rec.state != tt.wantState || rec.code != tt.wantCode || rec.message != tt.wantMessage || rec.progress != tt.wantProgress {
				t.Errorf("record = %s code %q message %q progress %q, want %s code %q message %q progress %q",
					rec.state, rec.code, rec.message, rec.progress, tt.wantState, tt.wantCode, tt.wantMessage, tt.wantProgress)
			}
			if rec.finished == 0 {
				t.Error("finished_at is NULL on a terminal record")
			}
		})
	}
}

// TestClose_WaitsForRunningJob pins that Close returns only after a
// running job's goroutine has written its terminal state.
func TestClose_WaitsForRunningJob(t *testing.T) {
	_, h := newStore(t)
	release := make(chan struct{})
	b, started := blockUntil(release)
	r, err := newRunner(context.Background(), Config{Store: h, Now: time.Now, Backup: BackupConfig{Enabled: true}, Logger: slog.New(slog.DiscardHandler)}, b)
	if err != nil {
		t.Fatalf("newRunner: %v", err)
	}
	jobID, err := r.StartBackup(deadline(t), testActor)
	if err != nil {
		t.Fatalf("StartBackup: %v", err)
	}
	<-started

	closed := make(chan error, 1)
	go func() { closed <- r.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Close returned %v while the job still ran", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatalf("Close: %v", err)
	}
	if rec := mustRecord(t, h, jobID[:]); rec.state != "succeeded" {
		t.Errorf("record reads %s when Close returned, want succeeded", rec.state)
	}
}

// TestStartBackup_ReleasesKindLease pins that a finished job frees its
// kind for the next start.
func TestStartBackup_ReleasesKindLease(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil, succeed)
	for i := range 2 {
		jobID, err := r.StartBackup(deadline(t), testActor)
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		waitState(t, h, jobID[:], "succeeded", 10*time.Second)
		r.wg.Wait()
	}
	kl, err := h.TakeKindLease(ops.KindBackup)
	if errors.Is(err, store.ErrLeaseBusy) {
		t.Fatal("kind lease still held after both jobs ended")
	}
	if err != nil {
		t.Fatalf("TakeKindLease: %v", err)
	}
	_ = kl.Release()
}

// TestOperationBoundary_ContextCanceled pins R-6bii5's seam boundary: a
// caller whose context is already canceled at the method's return
// sees an error matching [ops.CodeCanceled], never the store's own
// classification of the aborted call.
func TestOperationBoundary_ContextCanceled(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil, succeed)
	planted := plant(t, h, record{state: "queued"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := r.JobStatus(ctx, testActor, id.ID(planted))
	if !errors.Is(err, ops.CodeCanceled) {
		t.Fatalf("JobStatus() with an already-canceled context = %v, want it to match ops.CodeCanceled", err)
	}
	opsErr, ok := errors.AsType[*ops.Error](err)
	if !ok {
		t.Fatalf("JobStatus() with an already-canceled context = %v, want an *ops.Error in its chain", err)
	}
	if opsErr.Reason != "" {
		t.Fatalf("JobStatus() with an already-canceled context has Reason %q, want it empty: the aborted store call's text must not reach the wire body", opsErr.Reason)
	}
}

// TestOperationBoundary_ContextAliveClassifiesItsOwnError pins the seam
// boundary's other row: a caller whose context is still alive gets
// the store's own classification, never canceled, even for a job
// id that does not exist.
func TestOperationBoundary_ContextAliveClassifiesItsOwnError(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil, succeed)
	missing, err := id.Parse("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("id.Parse: %v", err)
	}

	_, err = r.JobStatus(deadline(t), testActor, missing)
	if !errors.Is(err, ops.CodeNotFound) {
		t.Fatalf("JobStatus() for a missing id = %v, want it to match ops.CodeNotFound", err)
	}
	if errors.Is(err, ops.CodeCanceled) {
		t.Fatalf("JobStatus() for a missing id also matches ops.CodeCanceled, want it not to")
	}
}

// TestCancelJob_ContextCanceledDuringWrite pins R-6bii5's write-pool
// row: a context canceled while CancelJob waits for the write pool's
// one connection, held here by a concurrent Update on the same
// handle, answers ops.CodeCanceled well before the store's busy
// timeout, because database/sql's connection wait honors ctx directly
// rather than falling through to SQLite's busy handler.
func TestCancelJob_ContextCanceledDuringWrite(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil, succeed)
	planted := plant(t, h, record{state: "running", owner: r.lease.Instance()})

	holding := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- h.Update(deadline(t), func(context.Context, *store.Tx) error {
			close(holding)
			<-release
			return nil
		})
	}()
	<-holding

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := r.CancelJob(ctx, testActor, id.ID(planted))
	elapsed := time.Since(start)

	close(release)
	if updateErr := <-done; updateErr != nil {
		t.Fatalf("the blocking Update: %v", updateErr)
	}

	if !errors.Is(err, ops.CodeCanceled) {
		t.Fatalf("CancelJob() while the write pool was held = %v, want it to match ops.CodeCanceled", err)
	}
	if elapsed >= testBusy {
		t.Errorf("CancelJob() took %v to answer, want well under the %v busy timeout", elapsed, testBusy)
	}
}

// TestStartBackup_AfterCloseRefused pins that a start after Close is
// refused as unavailable and writes no record: Close has released the
// instance lease, so a record inserted then would have no live owner
// and another process's recovery would interrupt a running job.
func TestStartBackup_AfterCloseRefused(t *testing.T) {
	_, h := newStore(t)
	r, err := newRunner(context.Background(), Config{Store: h, Now: time.Now, Backup: BackupConfig{Enabled: true}, Logger: slog.New(slog.DiscardHandler)}, succeed)
	if err != nil {
		t.Fatalf("newRunner: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	jobID, err := r.StartBackup(deadline(t), testActor)
	r.wg.Wait()
	if !errors.Is(err, ops.CodeUnavailable) {
		t.Errorf("StartBackup after Close = %v, %v; want an error matching ops.CodeUnavailable", jobID, err)
	}
	if n := countRecords(t, h); n != 0 {
		t.Errorf("StartBackup after Close left %d records, want 0", n)
	}
}
