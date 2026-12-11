package backup

import (
	"context"
	"log/slog"
	"math"
	"os"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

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
	// archive directory and its sync record, and it must not be nil.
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
	maxDelete, err := guardLibrary(ctx, j.Store, root, j.Policy.GuardFraction)
	if err != nil {
		return "", err
	}
	pics, err := guardPictures(ctx, j.Store, j.PicturesDir, j.Policy.GuardFraction)
	if err != nil {
		return "", err
	}

	if err := progress("syncing the library"); err != nil {
		return "", err
	}
	err = t.run(ctx, nil, "sync", root, remote.join("library"),
		"--backup-dir", remote.join("archive/"+stamp),
		"--max-delete", strconv.Itoa(maxDelete))
	if err != nil {
		return "", err
	}
	if pics.leaf != "" {
		if err := progress("syncing the pictures"); err != nil {
			return "", err
		}
		args := append([]string{"sync", pics.leaf, remote.join("pictures"),
			"--backup-dir", remote.join("archive/" + stamp + "/pictures"),
			"--max-delete", strconv.Itoa(pics.maxDelete)}, pictureArgs...)
		err = t.run(ctx, nil, args...)
		if err != nil {
			return "", err
		}
	}
	synced := j.Now().UTC().Format(time.RFC3339)

	if err := progress("copying the store"); err != nil {
		return "", err
	}
	if err := j.Store.RemoveBackupStages(); err != nil {
		return "", fail(codeSnapshotFailed, "%v", err)
	}
	stage, err := j.Store.BackupCopy(ctx, j.Logger, j.Instance)
	if err != nil {
		return "", fail(codeSnapshotFailed, "%v", err)
	}
	defer func() {
		if err := os.Remove(stage); err != nil {
			j.Logger.Warn("backup stage not removed; the next backup removes it", "stage", stage, "err", err)
		}
	}()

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
