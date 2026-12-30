package backup

import (
	"context"
	"log/slog"
	"math"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// maxLibrarySyncs is how many times one run syncs the library before it
// gives up on a store copy that matches the files it sent.
const maxLibrarySyncs = 3

// writeWait bounds the wait for an open store write to end.
const writeWait = 30 * time.Second

// finishedMessage is the [Job.Run] result for a run whose prune
// reported nothing of its own: the clean case, with no skip or
// failure to surface.
const finishedMessage = "backup finished"

// A Job is one backup run's inputs. Every field is required.
type Job struct {
	// Store is a handle opened in write mode.
	Store *store.Handle

	// Lease is the backup kind lease the caller holds for the run.
	// rclone inherits it.
	Lease *store.KindLease

	// Instance is the name of the caller's instance lease, which names
	// the run's store copy in staging/.
	Instance string

	// RunID names the run in the snapshot's metadata.
	RunID string

	// Remote is the destination, name:path as rclone reads it.
	Remote string

	// LibraryRoot is the library tree to sync. Symlinks in it are
	// resolved once, at the run's start.
	LibraryRoot string

	// PicturesDir is the pictures leaf to sync, an absolute path. It is
	// the one directory of the state directory a run carries.
	PicturesDir string

	// Policy is the run's guard and prune values, as [PolicyFrom]
	// reads them.
	Policy Policy

	// Logger receives what the run cannot report through its result.
	Logger *slog.Logger

	// Now returns the current time. It stamps the run's remote
	// archive directories, its snapshot, and its sync record, and it
	// must not be nil.
	Now func() time.Time
}

// A Policy is the three registry values a backup run takes.
type Policy struct {
	// GuardFraction is the share of the catalog's tracks the library
	// tree must hold as regular files before the sync may run: at
	// least a value in (0, 1], never NaN. The caller's registry (a
	// store-homed key) owns the policy default and its bounds; Run
	// validates only the structural invariant this package's own
	// arithmetic depends on.
	GuardFraction float64

	// SnapshotKeep is how many remote snapshots a prune keeps in
	// total, this run's own included: at least 1.
	SnapshotKeep int

	// ArchiveRetention is how long an archive directory survives past
	// its stamp: above zero.
	ArchiveRetention time.Duration
}

// validate refuses a zero or out-of-range policy value, which would
// otherwise silently disable the guard, purge the archive, or panic
// the snapshot prune.
func (p Policy) validate() error {
	switch {
	case p.SnapshotKeep < 1:
		return fail(codeJobInvalid, "snapshot keep %d must be at least 1", p.SnapshotKeep)
	case math.IsNaN(p.GuardFraction), p.GuardFraction <= 0, p.GuardFraction > 1:
		return fail(codeJobInvalid, "guard fraction %g must be greater than 0 and at most 1", p.GuardFraction)
	case p.ArchiveRetention <= 0:
		return fail(codeJobInvalid, "archive retention %s must be greater than 0", p.ArchiveRetention)
	}
	return nil
}

// Run runs the backup, reporting each phase through progress, and
// stops with progress's error when progress returns one. A failure
// before the sync never starts rclone. A failure's code, which its job
// record carries, is readable through a FailureCode method on an error
// in its chain.
//
// A repair moves an album's files and then commits its rows. When one
// ends while Run syncs the library, Run syncs it again before it sends
// the store, so that the snapshot's rows name the files on the remote.
// It fails as library_changing after three library syncs. Each one
// archives under a later stamp, and the snapshot takes the first.
//
// Run removes every staging/backup-*.db before it stages its own copy,
// which only the holder of the backup kind lease may do.
//
// Once the send succeeds, Run writes the backup reference and then
// prunes the remote's snapshots and archive and the local snapshots
// directory; a skipped or failed prune is folded into the returned
// text rather than the run's error, since the backup itself landed. A
// clean prune reports no text of its own, so Run's returned text
// names the run finished instead of repeating the last phase it
// reported.
func (j Job) Run(ctx context.Context, progress func(phase string) error) (string, error) {
	start := j.Now()
	stamp := store.FormatStamp(start)
	if err := progress("checking the library"); err != nil {
		return "", err
	}
	if err := j.Policy.validate(); err != nil {
		return "", err
	}
	t, err := newTransport(j.Lease.DupFiles)
	if err != nil {
		return "", fail(codeRcloneMissing, "%v", err)
	}
	remote, err := parseRemote(j.Remote)
	if err != nil {
		return "", fail(codeRemoteInvalid, "%v", err)
	}
	root, err := resolveRoot(j.LibraryRoot)
	if err != nil {
		return "", err
	}
	r := run{Job: j, t: t, remote: remote, root: root, start: start, progress: progress}
	if r.maxDelete, err = guardLibrary(ctx, j.Store, root, j.Policy.GuardFraction); err != nil {
		return "", err
	}
	if r.pics, err = guardPictures(ctx, j.Store, j.PicturesDir, j.Policy.GuardFraction); err != nil {
		return "", err
	}

	stage, synced, err := r.syncAndCopy(ctx)
	if err != nil {
		return "", err
	}
	defer j.removeStage(stage)

	if err := progress("sending the store"); err != nil {
		return "", err
	}
	err = t.run(ctx, nil, "copyto", stage, remote.join("snapshots/"+stamp+".db"),
		"-M",
		"--metadata-set", "run_id="+j.RunID,
		"--metadata-set", "sync_completed="+synced)
	if err != nil {
		return "", err
	}

	if err := j.Store.WriteBackupRef(stamp, j.Remote); err != nil {
		return "", fail(codeReferenceFailed, "%v", err)
	}

	if err := progress("pruning old snapshots"); err != nil {
		return "", err
	}
	p := prune{t: t, remote: remote, stamp: stamp, store: j.Store, start: start,
		snapshotKeep: j.Policy.SnapshotKeep, archiveRetention: j.Policy.ArchiveRetention}
	result := p.run(ctx, j.Logger)
	if result == "" {
		result = finishedMessage
	}
	return result, nil
}

// A run is what [Job.Run] settled before its first sync.
type run struct {
	Job
	t         transport
	remote    remotePath
	root      string
	start     time.Time
	maxDelete int
	pics      picturesSync
	progress  func(phase string) error
}

// syncAndCopy syncs the library and the pictures and copies the store,
// and returns the copy's path and the time the syncs ended. It syncs the
// library again for as long as a repair ended between a sync's start and
// the copy, up to maxLibrarySyncs. The caller removes the copy.
func (r run) syncAndCopy(ctx context.Context) (stage, synced string, err error) {
	at := r.start
	for n := 1; ; n++ {
		before, err := catalog.ClosedRepairs(ctx, r.Store)
		if err != nil {
			return "", "", err
		}
		if err := r.syncLibrary(ctx, store.FormatStamp(at)); err != nil {
			return "", "", err
		}
		// A repair that moved files during the sync may not have
		// committed, and a copy taken now would miss it. This comes ahead
		// of the next progress report, itself a store write, so that a
		// wait that runs out carries this step's code.
		if err := r.awaitWrite(ctx); err != nil {
			return "", "", fail(codeSnapshotFailed, "wait for an open store write: %v", err)
		}
		if n == 1 {
			if err := r.syncPictures(ctx); err != nil {
				return "", "", err
			}
		}
		synced = r.Now().UTC().Format(time.RFC3339)

		stage, after, err := r.copyStore(ctx)
		if err != nil {
			return "", "", err
		}
		if slices.Equal(before, after) {
			return stage, synced, nil
		}
		r.removeStage(stage)
		if n == maxLibrarySyncs {
			return "", "", fail(codeLibraryChanging, "a repair ended during each of %d library syncs; run the backup again", n)
		}

		if err := r.progress("checking the library"); err != nil {
			return "", "", err
		}
		if r.maxDelete, err = guardLibrary(ctx, r.Store, r.root, r.Policy.GuardFraction); err != nil {
			return "", "", err
		}
		// A stamp counts microseconds, and two syncs that shared one
		// would archive over each other.
		next := at.Add(time.Microsecond)
		if at = r.Now(); at.Before(next) {
			at = next
		}
	}
}

// syncLibrary syncs the library, archiving under stamp.
func (r run) syncLibrary(ctx context.Context, stamp string) error {
	if err := r.progress("syncing the library"); err != nil {
		return err
	}
	return r.t.run(ctx, nil, "sync", r.root, r.remote.join("library"),
		"--backup-dir", r.remote.join("archive/"+stamp),
		"--max-delete", strconv.Itoa(r.maxDelete))
}

// syncPictures syncs the pictures leaf when the run owes that step.
func (r run) syncPictures(ctx context.Context) error {
	if r.pics.leaf == "" {
		return nil
	}
	if err := r.progress("syncing the pictures"); err != nil {
		return err
	}
	return r.t.runPictures(ctx, "sync", r.pics.leaf, r.remote.join("pictures"),
		"--backup-dir", r.remote.join("archive/"+store.FormatStamp(r.start)+"/pictures"),
		"--max-delete", "0", "--ignore-existing")
}

// awaitWrite returns once every store write open when it was called has
// ended, by making an empty one.
func (r run) awaitWrite(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return r.Store.Update(ctx, func(context.Context, *store.Tx) error { return nil })
}

// copyStore stages a copy of the store and returns its path and the
// closed repairs its rows hold.
func (r run) copyStore(ctx context.Context) (string, []id.ID, error) {
	if err := r.progress("copying the store"); err != nil {
		return "", nil, err
	}
	if err := r.Store.RemoveBackupStages(); err != nil {
		return "", nil, fail(codeSnapshotFailed, "%v", err)
	}
	stage, err := r.Store.BackupCopy(ctx, r.Logger, r.Instance)
	if err != nil {
		return "", nil, fail(codeSnapshotFailed, "%v", err)
	}
	var closed []id.ID
	err = r.Store.ReadBackupCopy(stage, func(copied *store.Handle) (err error) {
		closed, err = catalog.ClosedRepairs(ctx, copied)
		return err
	})
	if err != nil {
		r.removeStage(stage)
		return "", nil, fail(codeSnapshotFailed, "%v", err)
	}
	return stage, closed, nil
}

// removeStage removes the store copy at stage.
func (j Job) removeStage(stage string) {
	if err := os.Remove(stage); err != nil {
		j.Logger.Warn("backup stage not removed; the next backup removes it", "stage", stage, "err", err)
	}
}
