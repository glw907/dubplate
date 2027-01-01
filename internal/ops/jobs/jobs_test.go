package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// TestRun_CancelFirst pins the cancel-first row: a queued record
// canceled before its run step moves it to running never runs its
// body, and stays canceled.
func TestRun_CancelFirst(t *testing.T) {
	_, h := newStore(t)
	logs := &syncBuffer{}
	r := newRunnerFor(t, h, logs)
	ran := false
	j := newJob(context.Background())
	j.body = func(context.Context, func(string) error) (string, error) {
		ran = true
		return "", nil
	}
	if err := r.insert(deadline(t), testActor, ops.KindFolderAdmit, defaultJobRetention, j); err != nil {
		t.Fatalf("insert: %v", err)
	}
	st, err := r.CancelJob(deadline(t), testActor, j.id)
	if err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	if st.State != ops.JobCanceled {
		t.Fatalf("CancelJob() state = %s, want canceled", st.State)
	}

	r.run(j)
	if ran {
		t.Error("the body ran after its record was canceled")
	}
	if rec := mustRecord(t, h, j.id[:]); rec.state != "canceled" {
		t.Errorf("record reads %s, want canceled", rec.state)
	}
	if got := logs.String(); !strings.Contains(got, "job ended before it ran") || !strings.Contains(got, j.id.String()) {
		t.Errorf("logs %q do not record the refused start of %s", got, j.id)
	}
}

// TestCancelJob_States pins the in-process cancel rows. The queued
// record's owner is the runner itself, whose lease is held, so its own
// recovery never interrupts it first.
func TestCancelJob_States(t *testing.T) {
	past := time.Now().Add(-time.Hour).UnixMicro()
	tests := []struct {
		name      string
		jobID     func(t *testing.T, h *store.Handle, r *Runner) id.ID
		wantErr   error
		wantState ops.JobState
		wantWrite bool
	}{
		{
			name:    "unknown id",
			jobID:   func(*testing.T, *store.Handle, *Runner) id.ID { return id.New() },
			wantErr: ops.CodeNotFound,
		},
		{
			name: "queued",
			jobID: func(t *testing.T, h *store.Handle, r *Runner) id.ID {
				return id.ID(plant(t, h, record{state: "queued", owner: r.lease.Instance(), at: past}))
			},
			wantState: ops.JobCanceled,
			wantWrite: true,
		},
		{
			name: "terminal",
			jobID: func(t *testing.T, h *store.Handle, r *Runner) id.ID {
				return id.ID(plant(t, h, record{state: "succeeded", owner: r.lease.Instance(), at: past, started: past, finished: past}))
			},
			wantState: ops.JobSucceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := newStore(t)
			r := newRunnerFor(t, h, nil)
			jobID := tt.jobID(t, h, r)
			var before record
			if tt.wantErr == nil {
				before = mustRecord(t, h, jobID[:])
			}

			st, err := r.CancelJob(deadline(t), testActor, jobID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("CancelJob() = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("CancelJob: %v", err)
			}
			if st.State != tt.wantState {
				t.Errorf("CancelJob() state = %s, want %s", st.State, tt.wantState)
			}
			after := mustRecord(t, h, jobID[:])
			if wrote := after.updated != before.updated; wrote != tt.wantWrite {
				t.Errorf("record written = %v, want %v", wrote, tt.wantWrite)
			}
			if tt.wantState == ops.JobCanceled && (after.finished == 0 || st.FinishedAt == nil) {
				t.Errorf("finished_at %d, response %v: want both set", after.finished, st.FinishedAt)
			}
			if tt.wantState == ops.JobCanceled && !after.cancelRequested {
				t.Error("cancel_requested is unset on a canceled record")
			}
		})
	}
}

// TestJobStatus pins the status rows: an unknown id is not found and a
// known one reads its record.
func TestJobStatus(t *testing.T) {
	_, h := newStore(t)
	r := newRunnerFor(t, h, nil)
	at := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	jobID := id.ID(plant(t, h, record{kind: "backup", state: "succeeded", owner: newInstance(), at: at.UnixMicro(), started: at.UnixMicro(), finished: at.Add(time.Minute).UnixMicro()}))

	if _, err := r.JobStatus(deadline(t), testActor, id.New()); !errors.Is(err, ops.CodeNotFound) {
		t.Errorf("unknown id: JobStatus() = %v, want not found", err)
	}
	got, err := r.JobStatus(deadline(t), testActor, jobID)
	if err != nil {
		t.Fatalf("JobStatus: %v", err)
	}
	if got.JobID != jobID || got.Kind != "backup" || got.State != ops.JobSucceeded || !got.QueuedAt.Equal(at) {
		t.Errorf("JobStatus() = %+v, want id %s, kind backup, succeeded, queued at %v", got, jobID, at)
	}
	if got.FinishedAt == nil || !got.FinishedAt.Equal(at.Add(time.Minute)) {
		t.Errorf("FinishedAt = %v, want %v", got.FinishedAt, at.Add(time.Minute))
	}
}

// TestRetention pins spec criterion 17 and the retention rows. Each
// fixture's records are planted through the write method, the next
// start prunes, and only the records named in keep survive beside the
// start's own. The interrupted fixture is written by recovery and then
// aged by shifting its times back, so a recovery that left finished_at
// NULL leaves nothing to age.
func TestRetention(t *testing.T) {
	day := 24 * time.Hour
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).UnixMicro() }
	tests := []struct {
		name  string
		plant func(t *testing.T, h *store.Handle) (keep, drop [][]byte)
	}{
		{"no record past 90 days", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			ok := plant(t, h, record{state: "failed", owner: newInstance(), at: ago(10 * day), finished: ago(10 * day)})
			return [][]byte{ok}, nil
		}},
		{"only the newest succeeded record is protected", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			oldOK := plant(t, h, record{state: "succeeded", owner: newInstance(), at: ago(100 * day), finished: ago(100 * day)})
			oldFail := plant(t, h, record{state: "failed", owner: newInstance(), at: ago(100 * day), finished: ago(100 * day)})
			newOK := plant(t, h, record{state: "succeeded", owner: newInstance(), at: ago(10 * day), finished: ago(10 * day)})
			return [][]byte{newOK}, [][]byte{oldOK, oldFail}
		}},
		{"the only succeeded record of a kind", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			only := plant(t, h, record{state: "succeeded", owner: newInstance(), at: ago(100 * day), finished: ago(100 * day)})
			return [][]byte{only}, nil
		}},
		{"the only succeeded record of each of two kinds", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			newer := plant(t, h, record{kind: "scan", state: "succeeded", owner: newInstance(), at: ago(100 * day), finished: ago(100 * day)})
			older := plant(t, h, record{state: "succeeded", owner: newInstance(), at: ago(110 * day), finished: ago(110 * day)})
			return [][]byte{newer, older}, nil
		}},
		{"two newest succeeded records finished together", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			at := ago(100 * day)
			low, high := id.ID{15: 1}, id.ID{15: 2}
			plant(t, h, record{id: low[:], state: "succeeded", owner: newInstance(), at: at, finished: at})
			plant(t, h, record{id: high[:], state: "succeeded", owner: newInstance(), at: at, finished: at})
			return [][]byte{high[:]}, [][]byte{low[:]}
		}},
		{"an interrupted record written by recovery", func(t *testing.T, h *store.Handle) ([][]byte, [][]byte) {
			id := plant(t, h, record{state: "running", owner: newInstance()})
			r := newRunnerFor(t, h, nil)
			if err := r.Close(); err != nil {
				t.Fatalf("close recovering runner: %v", err)
			}
			shift := (100 * day).Microseconds()
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE jobs SET at = at - ?, updated_at = updated_at - ?, finished_at = finished_at - ?
WHERE id = ? AND state = 'interrupted'`, shift, shift, shift, id)
				return err
			})
			if err != nil {
				t.Fatalf("age the interrupted record: %v", err)
			}
			return nil, [][]byte{id}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := newStore(t)
			keep, drop := tt.plant(t, h)
			r := newRunnerFor(t, h, nil)
			jobID, err := r.StartFolderAdmit(deadline(t), testActor, admit(succeed))
			if err != nil {
				t.Fatalf("StartFolderAdmit: %v", err)
			}
			if err := r.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			for _, id := range keep {
				if _, ok := readRecord(t, h, id); !ok {
					t.Errorf("record %x deleted, want it kept", id)
				}
			}
			for _, id := range drop {
				if rec, ok := readRecord(t, h, id); ok {
					t.Errorf("%s record %x kept, want it deleted", rec.state, id)
				}
			}
			if n, want := countRecords(t, h), len(keep)+1; n != want {
				t.Errorf("%d records after the start, want %d (the kept ones and job %s)", n, want, jobID)
			}
		})
	}
}

// TestRetention_ReaderValue proves the retention consumer reads
// DUBPLATE_JOB_RETENTION fresh at each start rather than once at [New]:
// the reader's own value changes between the runner's construction and
// its start, and the prune this start runs must see the later value.
// A finished record aged 72h survives the default 2160h a stale read
// at New would have kept, and is deleted only under the 48h a correct
// per-start read sees.
func TestRetention_ReaderValue(t *testing.T) {
	_, h := newStore(t)
	old := plant(t, h, record{state: "failed", owner: newInstance(),
		at: time.Now().Add(-72 * time.Hour).UnixMicro(), finished: time.Now().Add(-72 * time.Hour).UnixMicro()})

	value := defaultJobRetention
	r, err := New(context.Background(), Config{
		Now:       time.Now,
		Store:     h,
		Logger:    slog.New(slog.DiscardHandler),
		Retention: func(context.Context) (time.Duration, error) { return value, nil },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	value = 48 * time.Hour
	jobID, err := r.StartFolderAdmit(deadline(t), testActor, admit(succeed))
	if err != nil {
		t.Fatalf("StartFolderAdmit: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, ok := readRecord(t, h, old); ok {
		t.Errorf("record %x kept, want it deleted under the 48h retention read at start", old)
	}
	if n, want := countRecords(t, h), 1; n != want {
		t.Errorf("%d records after the start, want %d (job %s alone)", n, want, jobID)
	}
}

// TestStartFolderAdmit_RetentionErrorNoRecord pins that a start whose
// retention read fails refuses on the reader's own error and leaves no
// job record.
func TestStartFolderAdmit_RetentionErrorNoRecord(t *testing.T) {
	_, h := newStore(t)
	wantErr := errors.New("value outside its bounds")
	r, err := New(context.Background(), Config{
		Now:       time.Now,
		Store:     h,
		Logger:    slog.New(slog.DiscardHandler),
		Retention: func(context.Context) (time.Duration, error) { return 0, wantErr },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	_, err = r.StartFolderAdmit(deadline(t), testActor, admit(succeed))
	if !errors.Is(err, wantErr) {
		t.Fatalf("StartFolderAdmit() = %v, want it to wrap %v", err, wantErr)
	}
	if n := countRecords(t, h); n != 0 {
		t.Errorf("%d records after a refused start, want 0", n)
	}
}
