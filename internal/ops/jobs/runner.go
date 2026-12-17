package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// writeWait bounds each store write the runner issues: how long it
// waits for the write pool's one connection in this process. The wait
// on another process's write lock is the store's busy timeout.
const writeWait = 30 * time.Second

// writeContext returns ctx bounded by [writeWait], for a store write a
// caller's request makes.
func writeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, writeWait)
}

// Config is what [New] needs from its caller. The runner opens nothing
// itself.
type Config struct {
	// Store is a handle opened in write mode. The runner never closes
	// it; its caller closes it after [Runner.Close].
	Store *store.Handle

	// Backup is the backup integration's configuration.
	Backup BackupConfig

	// Logger receives every transition the runner cannot record in the
	// store. It must not be nil.
	Logger *slog.Logger

	// Retention returns DUBPLATE_JOB_RETENTION's value in force. A
	// start reads it fresh before it queues a record, since a stored
	// value applies at the next operation that reads it; it must not
	// be nil.
	Retention settings.Reader[time.Duration]

	// Now returns the current time. It stamps every job record and
	// the backup run, and it must not be nil.
	Now func() time.Time
}

// BackupConfig configures the backup job.
type BackupConfig struct {
	// Enabled reports whether backup integration is on. While it is
	// off, a backup start answers unavailable and writes nothing.
	Enabled bool

	// Remote is the rclone destination, name:path. A job refuses a
	// malformed one before it reads the library.
	Remote string

	// LibraryRoot is the library tree a backup syncs.
	LibraryRoot string

	// PicturesDir is the pictures leaf a backup syncs after the
	// library.
	PicturesDir string

	// Policy returns the backup keys' values in force. A backup start
	// reads it before it queues a record, so a read error fails the
	// start naming the key and leaves no job record; it must not be
	// nil while Enabled is true.
	Policy settings.Reader[backup.Policy]
}

// A Runner runs jobs in this process and answers the start, status,
// and cancel operations. It is safe for concurrent use by multiple
// goroutines.
type Runner struct {
	store     *store.Handle
	lease     *store.InstanceLease
	logger    *slog.Logger
	backup    BackupConfig
	retention settings.Reader[time.Duration]
	now       func() time.Time

	// bindBackup makes a backup start's binder; New sets it to
	// [Runner.backupBinder].
	bindBackup func(context.Context) (binder, error)

	// mu guards jobs and closed. Every wg.Add happens under mu while
	// closed is false, so none can race Close's Wait at zero.
	mu     sync.Mutex
	jobs   map[id.ID]*job
	closed bool
	wg     sync.WaitGroup
}

// New takes an instance lease through cfg.Store, then recovers every
// queued or running record whose owner is dead, marking it
// interrupted. It refuses a cfg missing a field it documents as
// required, and fails, releasing the lease, when a record's owner
// lease cannot be read. ctx bounds the recovery's write.
func New(ctx context.Context, cfg Config) (*Runner, error) {
	switch {
	case cfg.Logger == nil:
		return nil, errors.New("open job runner: nil logger")
	case cfg.Retention == nil:
		return nil, errors.New("open job runner: nil retention")
	case cfg.Now == nil:
		return nil, errors.New("open job runner: nil now")
	case cfg.Backup.Enabled && cfg.Backup.Policy == nil:
		return nil, errors.New("open job runner: nil backup policy")
	}
	lease, err := cfg.Store.TakeInstanceLease()
	if err != nil {
		return nil, fmt.Errorf("open job runner: %w", err)
	}
	r := &Runner{
		store:     cfg.Store,
		lease:     lease,
		logger:    cfg.Logger,
		backup:    cfg.Backup,
		retention: cfg.Retention,
		now:       cfg.Now,
		jobs:      make(map[id.ID]*job),
	}
	r.bindBackup = r.backupBinder
	if err := r.recoverJobs(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("open job runner: %w", err), lease.Release())
	}
	return r, nil
}

// Close refuses every later start, waits for every job this runner
// started to end, its terminal write included, then releases the
// instance lease. It cancels no job: a caller that wants its jobs to
// stop cancels them first.
func (r *Runner) Close() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.wg.Wait()
	if err := r.lease.Release(); err != nil {
		return fmt.Errorf("close job runner: %w", err)
	}
	return nil
}

// start reads the retention value in force, takes kind's lease,
// recovers, inserts a queued record, and runs the body bind makes on a
// goroutine that releases the lease when it ends. The job is tracked
// before its record exists, so recovery never finds the record
// unfinished here without a job running it, and a start after
// [Runner.Close] has begun answers unavailable and writes nothing.
func (r *Runner) start(ctx context.Context, actor identity.Actor, kind string, bind binder) (id.ID, error) {
	retention, err := r.retention(ctx)
	if err != nil {
		return id.ID{}, fmt.Errorf("start %s job: %w", kind, err)
	}
	// A kind is snake_case (record 0040), and a lease's name takes
	// hyphens alone.
	kl, err := r.store.TakeKindLease(strings.ReplaceAll(kind, "_", "-"))
	if errors.Is(err, store.ErrLeaseBusy) {
		return id.ID{}, r.conflict(ctx, kind)
	}
	if err != nil {
		return id.ID{}, fmt.Errorf("start %s job: %w", kind, err)
	}
	if err := r.recoverJobs(ctx); err != nil {
		return id.ID{}, errors.Join(fmt.Errorf("start %s job: %w", kind, err), kl.Release())
	}
	j := newJob(ctx)
	j.body = bind(kl, j.id)
	if err := r.track(j); err != nil {
		j.cancel()
		return id.ID{}, errors.Join(err, kl.Release())
	}
	if err := r.insert(ctx, actor, kind, retention, j); err != nil {
		j.cancel()
		r.untrack(j)
		r.wg.Done()
		return id.ID{}, errors.Join(fmt.Errorf("start %s job: %w", kind, err), kl.Release())
	}

	go func() {
		defer r.wg.Done()
		defer func() {
			r.untrack(j)
			if err := kl.Release(); err != nil {
				r.logger.Error("release kind lease", "job", j.id, "err", err)
			}
		}()
		r.run(j)
	}()
	return j.id, nil
}

// track records j as running under this runner and counts it in
// Close's wait, which the caller ends with r.wg.Done once j's kind
// lease is released. It answers unavailable once Close has begun.
func (r *Runner) track(j *job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ops.NewError(ops.CodeUnavailable, "job runner closed")
	}
	r.jobs[j.id] = j
	r.wg.Add(1)
	return nil
}

// untrack forgets j once it has made its last write.
func (r *Runner) untrack(j *job) {
	r.mu.Lock()
	delete(r.jobs, j.id)
	r.mu.Unlock()
}

// tracked reports whether a job of this runner's still runs jobID's
// record.
func (r *Runner) tracked(jobID id.ID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.jobs[jobID]
	return ok
}
