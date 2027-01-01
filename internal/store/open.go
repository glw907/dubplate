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

// ServeOptions carries serve mode's thresholds, each the caller's: the
// store reads no environment.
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
}

// OpenWrite opens the store under stateDir in write mode, holding its
// lock shared until the handle closes. It never creates a store, the
// leaf, lock file, and leases/ included, never migrates one, and never
// removes a staging file: a live backup may be staging under its own
// shared lock. It refuses an absent store naming "start serve first",
// a leaf serve has not finished creating, a store at any version but
// the binary's, and a leaf holding a restore-intent file, which it looks
// for again once it holds the lock, since an older binary's restore may
// write one while this open waits. ctx bounds the wait for the lock.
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
	if err := l.checkIntent(); err != nil {
		return nil, err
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
// opts without a Logger before it touches any file, and a leaf holding a
// restore-intent file before it changes one.
//
// flock(2) does not convert a lock atomically: "the existing lock is
// first removed, and then a new lock is established", and another
// process's pending request may be granted between the two. So serve
// holds no connection across a conversion, and after taking the lock
// exclusively it reads the store afresh, since another process may have
// changed it in the gap. Each wait for the lock, shared or exclusive,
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
	if err := l.checkIntent(); err != nil {
		return nil, err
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
			// process replaced it after the exclusive lock was released.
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
// exclusive lock.
func openShared(ctx context.Context, l leaf, files []migration, opts ServeOptions) (*Handle, error) {
	if err := l.checkIntent(); err != nil {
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
// the leaf, refusing a restore-intent file, removes staging leftovers,
// and then creates, completes an interrupted create of, or migrates the
// store. It closes every connection it opens.
func settle(ctx context.Context, l leaf, files []migration, opts ServeOptions) (err error) {
	if err := l.checkIntent(); err != nil {
		return err
	}
	c, err := classify(ctx, l, opts.BusyTimeout, files)
	if err != nil {
		return err
	}
	head := len(files)
	if c.kind == dbStore && c.version > head {
		return newerStore(l, c.version, head)
	}
	if err := clearStaging(l.stagingDir); err != nil {
		return err
	}
	switch {
	case c.kind == dbStore && c.version == head:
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
	return migrate(ctx, h, l, files, migrateOptions{busyTimeout: opts.BusyTimeout, keep: opts.Keep, backup: opts.Backup})
}
