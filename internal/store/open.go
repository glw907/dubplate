package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

// holdersLogInterval is how often a serve-mode lock wait logs the
// lock's holders after its first record, which it logs on the first
// failed poll.
const holdersLogInterval = 5 * time.Second

// holdersLogMsg is the message of every record a serve-mode lock wait
// logs while another process holds the lock.
const holdersLogMsg = "store lock held by another process; waiting"

// preRestorePrefix frames the name of a copy taken before a restore.
const preRestorePrefix = "pre-restore-"

// stateError is a refusal carrying the inspect state it reports as.
type stateError struct {
	state State
	err   error
}

func (e *stateError) Error() string { return e.err.Error() }

// Unwrap returns the formatted error itself, so a cause named with %w
// stays in the chain even when the format wraps more than one.
func (e *stateError) Unwrap() error { return e.err }

// refusal returns a stateError reporting as s. It calls [fmt.Errorf]
// directly because go vet admits %w only there.
func refusal(s State, format string, args ...any) error {
	return &stateError{state: s, err: fmt.Errorf(format, args...)}
}

// dbKind is what classify found at the database path.
type dbKind int

const (
	// dbAbsent is no database file, and no copy in snapshots/.
	dbAbsent dbKind = iota + 1

	// dbInterrupted is a first create a crash stopped before its first
	// migration committed: a zero-byte file with no -wal, or a file
	// holding only SQLite's header, and no copy in snapshots/.
	dbInterrupted

	// dbStore is a marked dubplate store whose ledger agrees with the
	// binary at every version the binary carries.
	dbStore
)

// dbClass is classify's verdict. version is the store's user_version
// when kind is dbStore.
type dbClass struct {
	kind    dbKind
	version int
}

// leafState is what l.stat found.
type leafState struct {
	exists    bool
	complete  bool
	hasLock   bool
	hasLeases bool

	// intent is the leaf's restore-intent record, nil when it has none.
	intent *intentRecord
}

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

// stat runs the steps every mode takes before the filesystem
// probe: statLeaf's, and then a read of the restore-intent record,
// refusing one it cannot read. Each mode decides what a record it read
// means.
func (l leaf) stat() (leafState, error) {
	ls, err := l.statLeaf()
	if err != nil || !ls.exists {
		return ls, err
	}
	ls.intent, err = l.readIntent()
	return ls, err
}

// statLeaf stats l's leaf and its five names, and checks a present
// leaf's shape and its owner against geteuid(). An absent leaf reports
// exists false and meets no owner check, since there is nothing yet to
// own.
func (l leaf) statLeaf() (leafState, error) {
	info, err := os.Stat(l.root)
	if errors.Is(err, fs.ErrNotExist) {
		return leafState{}, nil
	}
	if err != nil {
		return leafState{}, refusal(StateRefused, "stat %s: %w", l.root, err)
	}
	if err := checkLeafShape(info, l.root); err != nil {
		return leafState{}, refusal(StateRefused, "%w", err)
	}
	if err := checkOwner(info); err != nil {
		return leafState{}, refusal(StateRefused, "leaf %s: %w", l.root, err)
	}

	ls := leafState{exists: true}
	if ls.hasLock, err = pathExists(l.lockPath); err != nil {
		return leafState{}, err
	}
	if ls.hasLeases, err = pathExists(l.leasesDir); err != nil {
		return leafState{}, err
	}
	ls.complete = ls.hasLock && ls.hasLeases
	for _, p := range []string{l.dbDir, l.snapshotsDir, l.stagingDir} {
		ok, err := pathExists(p)
		if err != nil {
			return leafState{}, err
		}
		ls.complete = ls.complete && ok
	}
	return ls, nil
}

// probeAndWarn is probe for a mode that opens the store: it logs the
// FUSE warning to logger rather than returning it.
func (l leaf) probeAndWarn(logger *slog.Logger) error {
	warning, err := l.probe()
	if err != nil {
		return err
	}
	if warning != "" {
		logger.Warn("store filesystem may span hosts", "detail", warning)
	}
	return nil
}

// probe refuses when l sits on a filesystem that spans hosts, and
// returns a warning for FUSE, which may.
func (l leaf) probe() (warning string, err error) {
	target := l.probeTarget()
	verdict, magic, err := probeFilesystem(target)
	if err != nil {
		return "", refusal(StateRefused, "probe filesystem: %w", err)
	}
	switch verdict {
	case fsRefuseMultiHost:
		return "", refusal(StateRefused, "%s is on a filesystem of type %#x that spans hosts; WAL needs every process on one host", target, magic)
	case fsWarnFUSE:
		return fmt.Sprintf("%s is on FUSE (type %#x), which may span hosts; WAL needs every process on one host", target, magic), nil
	}
	return "", nil
}

// classify decides what l's database path holds. It decides absence
// and a zero-byte file by os.Stat alone, and reads everything else
// through the inspect DSN, which opens read-only: a writing DSN sets
// WAL on open, which would rewrite a foreign rollback-journal file's
// header before it could be refused. A database that is absent or an
// interrupted create beside a copy in snapshots/ is refused, since the
// store it replaces may have been lost rather than never made.
func classify(ctx context.Context, l leaf, busyTimeout time.Duration, files []migration) (dbClass, error) {
	info, err := os.Stat(l.dbPath)
	if errors.Is(err, fs.ErrNotExist) {
		return l.besideCopy(dbAbsent)
	}
	if err != nil {
		return dbClass{}, refusal(StateRefused, "stat %s: %w", l.dbPath, err)
	}
	if info.Size() > 0 {
		return classifyOpen(ctx, l, busyTimeout, files)
	}

	wal := l.dbPath + "-wal"
	ok, err := pathExists(wal)
	if err != nil {
		return dbClass{}, err
	}
	if ok {
		return dbClass{}, refusal(StateNotAStore, "%s is zero bytes beside %s: not a store; no mode changes either file", l.dbPath, wal)
	}
	return l.besideCopy(dbInterrupted)
}

// classifyLockless is classify for a leaf with no store.lock, which
// inspect and write mode never create. It opens nothing it cannot
// lock, so a database file there is not yet a store.
func (l leaf) classifyLockless() (dbClass, error) {
	ok, err := pathExists(l.dbPath)
	if err != nil {
		return dbClass{}, err
	}
	if ok {
		return dbClass{}, refusal(StateNotAStore, "%s has no lock file %s: start serve to finish creating it", l.dbPath, l.lockPath)
	}
	return l.besideCopy(dbAbsent)
}

// classifyOpen is classify for a database file that is not empty.
func classifyOpen(ctx context.Context, l leaf, busyTimeout time.Duration, files []migration) (c dbClass, err error) {
	db, err := openInspectConn(l.dbPath, busyTimeout)
	if err != nil {
		return dbClass{}, refusal(StateRefused, "open %s: %w", l.dbPath, err)
	}
	defer func() {
		if cerr := db.Close(); cerr != nil && err == nil {
			err = refusal(StateRefused, "close %s: %w", l.dbPath, cerr)
		}
	}()

	var marker, version, objects int64
	err = db.QueryRowContext(ctx,
		"SELECT application_id, user_version, (SELECT count(*) FROM sqlite_schema) FROM pragma_application_id, pragma_user_version",
	).Scan(&marker, &version, &objects)
	if err != nil {
		// SQLITE_NOTADB is what a file that is not a SQLite database
		// answers on its first read.
		if primaryCode(err) == sqlite3.SQLITE_NOTADB {
			return dbClass{}, refusal(StateNotAStore, "%s is not a database", l.dbPath)
		}
		return dbClass{}, refusal(StateRefused, "read %s: %w", l.dbPath, err)
	}

	switch {
	case marker == 0 && version == 0 && objects == 0:
		return l.besideCopy(dbInterrupted)
	case marker == 0:
		return dbClass{}, refusal(StateNotAStore, "%s is a SQLite database never marked as a dubplate store", l.dbPath)
	case marker != storeMarker:
		return dbClass{}, refusal(StateNotAStore, "%s is a SQLite database with application_id %#x, not a dubplate store", l.dbPath, marker)
	case version < 0:
		return dbClass{}, refusal(StateRefused, "%s: %s", l.dbPath, belowAnyVersion(version))
	}

	// A binary cannot judge ledger rows above its own highest version,
	// which a newer binary leaves behind as a matter of course.
	if version > int64(len(files)) {
		return dbClass{kind: dbStore, version: int(version)}, nil
	}
	if err := checkLedger(ctx, db, files, int(version)); err != nil {
		return dbClass{}, refusal(StateRefused, "%s: %w", l.dbPath, err)
	}
	return dbClass{kind: dbStore, version: int(version)}, nil
}

// besideCopy returns kind for a database that is absent or an
// interrupted create, unless snapshots/ holds a copy or a backup
// reference, in which case it refuses naming the newest and the
// restore that brings its store back.
func (l leaf) besideCopy(kind dbKind) (dbClass, error) {
	name, err := newestCopy(l.snapshotsDir)
	if err != nil {
		return dbClass{}, err
	}
	if name == "" {
		return dbClass{kind: kind}, nil
	}
	p := filepath.Join(l.snapshotsDir, name)
	if stamp, ok := parseBackupRefName(name); ok {
		return dbClass{}, refusal(StateRefused, "%s holds no store, but the backup reference %s exists: restore the backup with restore --snapshot %s", l.dbPath, p, stamp)
	}
	return dbClass{}, refusal(StateRefused, "%s holds no store, but a copy %s exists: restore it with restore --from-file %s", l.dbPath, p, p)
}

// isCopy reports whether name is a pre-migration or pre-restore copy's.
func isCopy(name string) bool {
	_, migrated := parsePreMigrateName(name)
	return migrated || strings.HasPrefix(name, preRestorePrefix) && strings.HasSuffix(name, dbSuffix)
}

// newestCopy returns the name of the most recently modified
// pre-migration copy, pre-restore copy, or backup reference in dir, or
// "" when dir holds none or does not exist.
func newestCopy(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", refusal(StateRefused, "read %s: %w", dir, err)
	}
	var (
		newest string
		at     time.Time
	)
	for _, e := range entries {
		name := e.Name()
		_, ref := parseBackupRefName(name)
		if !e.Type().IsRegular() || !isCopy(name) && !ref {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return "", refusal(StateRefused, "stat %s: %w", filepath.Join(dir, name), err)
		}
		if newest == "" || info.ModTime().After(at) {
			newest, at = name, info.ModTime()
		}
	}
	return newest, nil
}

// clearStaging removes every entry in dir. Only a process holding the
// lock stages a file, so under serve's exclusive lock any entry there
// is a leftover of a copy a crash interrupted.
func clearStaging(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("clear staging: %w", err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("clear staging: %w", err)
		}
	}
	return nil
}

// pathExists reports whether p exists, refusing on any stat error but
// not-exist.
func pathExists(p string) (bool, error) {
	_, err := os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, refusal(StateRefused, "stat %s: %w", p, err)
}

// noStore is the refusal of a mode that never creates a store.
func noStore(l leaf) error {
	return refusal(StateAbsent, "no store at %s: start serve first", l.dbPath)
}

// interruptedCreate is how inspect and write mode report a first
// create a crash stopped, which only serve completes.
func interruptedCreate(l leaf) error {
	return refusal(StateNotAStore, "%s is an unfinished create, not a store: start serve to finish creating it", l.dbPath)
}

// newerStore is the refusal of a store above the binary's version.
func newerStore(l leaf, version, head int) error {
	return refusal(StateNewer, "%s", newerThanBinary("store "+l.dbPath, version, head))
}

// newerRestored is the refusal of a restored store above the binary's
// version, naming the binary that can resume the restore.
func newerRestored(path string, version, head int) error {
	return fmt.Errorf("%s: resume with a binary at version %d or above", newerThanBinary("restored store "+path, version, head), version)
}

// newerThanBinary words the refusal of what, a store or a copy of one,
// at a version above the binary's head.
func newerThanBinary(what string, version, head int) string {
	return fmt.Sprintf("%s at version %d is newer than this binary's version %d", what, version, head)
}

// belowAnyVersion words the refusal of a negative user_version, which
// no migration sets.
func belowAnyVersion(version int64) string {
	return fmt.Sprintf("user_version %d is below any version a migration sets", version)
}
