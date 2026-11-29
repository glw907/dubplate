package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"syscall"
	"time"
)

// holdersLogInterval is how often a serve-mode lock wait logs the
// lock's holders after its first record, which it logs on the first
// failed poll.
const holdersLogInterval = 5 * time.Second

// holdersLogMsg is the message of every record a serve-mode lock wait
// logs while another process holds the lock.
const holdersLogMsg = "store lock held by another process; waiting"

// A Reconciler produces the reconciliation report of a restore that
// left its store below the binary's version, from the restore's stamp
// and source, on h, a handle at the binary's version that is valid
// only for the call.
type Reconciler func(ctx context.Context, h *Handle, stamp string, in RestoreIntent) (report []byte, err error)

// ServeOptions carries serve mode's thresholds and its reconciler, each
// the caller's: the store reads no environment.
type ServeOptions struct {
	// BusyTimeout bounds how long a statement waits on another
	// connection's lock inside SQLite. It must be at least one
	// millisecond.
	BusyTimeout time.Duration

	// MigrationWait bounds each wait for the store lock, shared or
	// exclusive.
	MigrationWait time.Duration

	// Keep is how many pre-migration copies a migration keeps when
	// Backup is off. It must be at least 1.
	Keep int

	// Backup reports whether remote backup is on. The zero value is
	// off, and a migration then prunes pre-migration copies to Keep;
	// with it on, a migration prunes none.
	Backup bool

	// Logger receives the lock holders during a wait, and a warning for
	// a FUSE filesystem. It must not be nil.
	Logger *slog.Logger

	// Reconcile finishes a restore that left its store below the
	// binary's version. Serve calls it once the store is migrated, on
	// a handle at the binary's version, with the record's stamp and
	// source, and writes the report it returns into the leaf before
	// removing the restore-intent record. A nil Reconcile refuses such
	// a store; an error refuses it too, leaving the record for the
	// next start.
	Reconcile Reconciler
}

// OpenWrite opens the store under stateDir in write mode, holding its
// lock shared until the handle closes. It never creates a store, the
// leaf, lock file, and leases/ included, never migrates one, and never
// removes a staging file: a live backup may be staging under its own
// shared lock. It refuses an absent store naming "start serve first",
// a leaf serve has not finished creating, a store at any version but
// the binary's, and a leaf holding a restore-intent record, which it
// reads again once it holds the lock, since a restore may write one
// while this open waits. ctx bounds the wait for the lock.
//
// The handle takes no lease of its own; a caller that runs jobs takes
// one with [Handle.TakeInstanceLease].
func OpenWrite(ctx context.Context, stateDir string, busyTimeout time.Duration) (*Handle, error) {
	l := newLeaf(stateDir)
	files, err := readMigrations(migrationSource())
	if err != nil {
		return nil, err
	}
	ls, err := l.stat()
	if err != nil {
		return nil, err
	}
	if ls.intent != nil {
		return nil, ls.intent.refusal(l)
	}
	if !ls.exists {
		return nil, noStore(l)
	}
	if _, err := l.probe(); err != nil {
		return nil, err
	}
	if !ls.hasLock {
		c, err := l.classifyLockless()
		if err != nil {
			return nil, err
		}
		return nil, writeRefusal(l, c, len(files))
	}

	lock, err := waitLock(ctx, l.lockPath, syscall.LOCK_SH, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("open store for writing: %w", err)
	}
	// A restore may have written its record while this open waited.
	if err := l.checkIntent(); err != nil {
		return nil, errors.Join(err, lock.release())
	}
	c, err := classify(ctx, l, busyTimeout, files)
	if err == nil {
		err = writeRefusal(l, c, len(files))
	}
	if err == nil && !ls.hasLeases {
		err = refusal(StateNotAStore, "leaf %s has no %s: start serve to finish creating it", l.root, l.leasesDir)
	}
	if err != nil {
		return nil, errors.Join(err, lock.release())
	}
	h, err := openHandle(l, len(files), busyTimeout)
	if err != nil {
		return nil, errors.Join(err, lock.release())
	}
	h.lock = lock
	return h, nil
}

// writeRefusal returns write mode's refusal of c, or nil for a store at
// the binary's version head.
func writeRefusal(l leaf, c dbClass, head int) error {
	switch {
	case c.kind == dbAbsent:
		return noStore(l)
	case c.kind == dbInterrupted:
		return interruptedCreate(l)
	case c.version > head:
		return newerStore(l, c.version, head)
	case c.version < head:
		return refusal(StateOlder, "store %s at version %d, binary at version %d: start serve to migrate", l.dbPath, c.version, head)
	}
	return nil
}

// OpenServe opens the store under stateDir in serve mode, the one mode
// that creates or migrates a store, and returns a handle at the
// binary's version holding the lock shared until it closes. It refuses
// opts without a Logger before it touches any file.
//
// Serve accepts one restore-intent record, reconcile_pending, and
// refuses every other. Beside that record, under the exclusive lock,
// it migrates the store, calls opts.Reconcile, writes the report into
// the leaf as restore-report-<stamp>.txt, and removes the record
// before it opens the store.
//
// flock(2) does not convert a lock atomically: "the existing lock is
// first removed, and then a new lock is established", and another
// process's pending request may be granted between the two. So serve
// holds no connection across a conversion, and after taking the lock
// exclusively it reads the store afresh, since a restore may have
// replaced it in the gap. Each wait for the lock, shared or exclusive,
// is bounded by opts.MigrationWait and logs the holders.
func OpenServe(ctx context.Context, stateDir string, opts ServeOptions) (*Handle, error) {
	if opts.Logger == nil {
		return nil, errors.New("open store for serving: nil logger")
	}
	l := newLeaf(stateDir)
	files, err := readMigrations(migrationSource())
	if err != nil {
		return nil, err
	}
	ls, err := l.stat()
	if err != nil {
		return nil, err
	}
	if ls.intent != nil && ls.intent.State != intentReconcilePending {
		return nil, ls.intent.refusal(l)
	}
	if !ls.complete {
		if err := l.create(stateDir); err != nil {
			return nil, err
		}
	}
	if err := l.probeAndWarn(opts.Logger); err != nil {
		return nil, err
	}

	settled := 0
	for {
		lock, err := waitLock(ctx, l.lockPath, syscall.LOCK_SH, opts.MigrationWait, opts.Logger)
		if err != nil {
			return nil, err
		}
		h, err := openShared(ctx, l, files, opts)
		if err == nil && h != nil {
			h.lock = lock
			return h, nil
		}
		if err := errors.Join(err, lock.release()); err != nil {
			return nil, err
		}

		lock, err = waitLock(ctx, l.lockPath, syscall.LOCK_EX, opts.MigrationWait, opts.Logger)
		if err != nil {
			return nil, err
		}
		if settled > 0 {
			// A settled store opens on the next pass unless another
			// process replaced it or recorded a restore after the
			// exclusive lock was released.
			opts.Logger.Warn("store changed after it was settled; settling again", "settled", settled)
		}
		if err := errors.Join(settle(ctx, l, files, opts), lock.release()); err != nil {
			return nil, err
		}
		settled++
	}
}

// openShared is serve mode's read under the shared lock. It returns a
// handle, holding no lock of its own, on a store at the binary's
// version, and nil for every store that needs settle's work under the
// exclusive lock. A restore-intent record always needs it, one a
// restore wrote while serve waited for this lock included.
func openShared(ctx context.Context, l leaf, files []migration, opts ServeOptions) (*Handle, error) {
	recorded, err := pathExists(l.restoreIntentPath)
	if err != nil || recorded {
		return nil, err
	}
	c, err := classify(ctx, l, opts.BusyTimeout, files)
	if err != nil {
		return nil, err
	}
	head := len(files)
	switch {
	case c.kind != dbStore || c.version < head:
		return nil, nil
	case c.version > head:
		return nil, newerStore(l, c.version, head)
	}
	return openHandle(l, head, opts.BusyTimeout)
}

// settle is serve mode's work under the exclusive lock. It re-reads
// the leaf, refusing every restore-intent record but a
// reconcile_pending one, removes staging leftovers, and then creates,
// completes an interrupted create of, or migrates the store. Beside a
// reconcile_pending record it then finishes the restore. It closes
// every connection it opens.
func settle(ctx context.Context, l leaf, files []migration, opts ServeOptions) (err error) {
	rec, err := l.readIntent()
	if err != nil {
		return err
	}
	if rec != nil && rec.State != intentReconcilePending {
		return rec.refusal(l)
	}
	if rec != nil && opts.Reconcile == nil {
		return refusal(StateRestoreInProgress, "restore-intent record %s (state %s): serve has no reconciler to finish the restore", l.restoreIntentPath, rec.State)
	}
	c, err := classify(ctx, l, opts.BusyTimeout, files)
	if err != nil {
		return err
	}
	head := len(files)
	if c.kind == dbStore && c.version > head {
		return newerStore(l, c.version, head)
	}
	if rec != nil && c.kind != dbStore {
		return refusal(StateRefused, "restore-intent record %s (state %s) names a restored store, but %s holds none", l.restoreIntentPath, rec.State, l.dbPath)
	}
	if err := clearStaging(l.stagingDir); err != nil {
		return err
	}
	switch {
	case c.kind == dbStore && c.version == head && rec == nil:
		return nil
	case c.kind == dbAbsent:
		if err := preCreate(l.dbPath); err != nil {
			return err
		}
	}

	h, err := openHandle(l, head, opts.BusyTimeout)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	if err := migrate(ctx, h, l, files, migrateOptions{busyTimeout: opts.BusyTimeout, keep: opts.Keep, backup: opts.Backup}); err != nil {
		return err
	}
	if rec == nil {
		return nil
	}
	return finishRestore(ctx, l, h, *rec, opts.Reconcile)
}

// finishRestore runs reconcile on h, the migrated store a
// reconcile_pending record left, writes the report it returns into the
// leaf, and only then removes the record, so a failure at any step
// leaves the record for the next start to retry.
func finishRestore(ctx context.Context, l leaf, h *Handle, rec intentRecord, reconcile Reconciler) error {
	report, err := reconcile(ctx, h, rec.Stamp, rec.RestoreIntent)
	if err != nil {
		return fmt.Errorf("reconcile the restored store %s: %w", l.dbPath, err)
	}
	if err := l.writeReport(rec.Stamp, report); err != nil {
		return fmt.Errorf("write the reconciliation report: %w", err)
	}
	return l.removeIntent()
}
