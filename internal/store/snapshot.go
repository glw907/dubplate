package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// dbSuffix ends the name of a store file kept outside db/.
const dbSuffix = ".db"

// preCreate makes an empty file at path at mode 0600, whatever the
// process umask, and refuses without touching an existing file. It is
// the only way a database or snapshot file comes to exist: no DSN can
// create one.
func preCreate(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("pre-create %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("pre-create %s: close: %w", path, err)
	}
	return nil
}

// preMigratePrefix and dbSuffix frame a pre-migration copy's name
// around its version.
const preMigratePrefix = "pre-migrate-v"

// preMigrateName is the name of the copy taken before migrating a
// store at version v.
func preMigrateName(v int) string {
	return preMigratePrefix + strconv.Itoa(v) + dbSuffix
}

// takeSnapshot writes a verified copy of the store in l, at version
// want, to l's snapshots directory as name. It stages the copy in l's
// staging directory, which must not already hold name: VACUUM INTO
// writes only into an absent or empty file
// (sqlite.org/lang_vacuum.html), and the stage is pre-created at 0600
// so the copy is never wider. A copy of name already in snapshots is
// replaced by the rename.
//
// The copy runs on a maintenance connection: VACUUM fails on a
// connection with an open transaction, and on the write pool it would
// hold the one connection every in-process writer waits for. VACUUM
// INTO gives the copy the source connection's pager flags, so its
// synchronous=FULL makes the copy durable without a sync of its own;
// the snapshots directory is synced by hand after the rename. The
// stage is removed on any failure through the rename. The copy ends
// with a truncating WAL checkpoint on the store.
func takeSnapshot(ctx context.Context, l leaf, busyTimeout time.Duration, name string, want int) (err error) {
	final := filepath.Join(l.snapshotsDir, name)
	staged := filepath.Join(l.stagingDir, name)
	defer func() {
		if err != nil {
			err = fmt.Errorf("snapshot %s: %w", final, err)
		}
	}()

	db, err := openMaintenanceConn(l.dbPath, busyTimeout)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	if err := checkFreeSpace(ctx, db, l.stagingDir); err != nil {
		return err
	}
	if err := stageCopy(ctx, db, staged, busyTimeout, want); err != nil {
		return err
	}
	if err := os.Rename(staged, final); err != nil {
		return removeStage(staged, fmt.Errorf("rename %s into %s: %w", staged, l.snapshotsDir, err))
	}
	if err := syncDir(l.snapshotsDir); err != nil {
		return err
	}

	// A checkpoint that a reader blocks reports busy rather than
	// failing; it only bounds the WAL, so busy is not a refusal.
	_, _, _, err = checkpointTruncate(ctx, db)
	return err
}

// stageCopy pre-creates staged and writes db's verified copy into it.
// It leaves an existing staged untouched, and removes the staged file
// it created when the copy fails.
func stageCopy(ctx context.Context, db *sql.DB, staged string, busyTimeout time.Duration, want int) error {
	if err := preCreate(staged); err != nil {
		return err
	}
	if err := copyInto(ctx, db, staged, busyTimeout, want); err != nil {
		return removeStage(staged, err)
	}
	return nil
}

// removeStage removes staged after err stopped the copy, and returns
// err joined with any failure of the removal.
func removeStage(staged string, err error) error {
	if rmErr := os.Remove(staged); rmErr != nil {
		return errors.Join(err, fmt.Errorf("remove %s: %w", staged, rmErr))
	}
	return err
}

// rowQuerier is the single-row query that *sql.DB and *sql.Conn share.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// checkpointTruncate runs PRAGMA wal_checkpoint(TRUNCATE) on q. busy
// reports a reader that kept the checkpoint from finishing, which is
// a result, not an error; frames and done are the WAL's frame count
// and the frames checkpointed.
func checkpointTruncate(ctx context.Context, q rowQuerier) (busy bool, frames, done int, err error) {
	var blocked int
	if err := q.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&blocked, &frames, &done); err != nil {
		return false, 0, 0, fmt.Errorf("checkpoint: %w", classifyErr(err))
	}
	return blocked != 0, frames, done, nil
}

// copyInto writes db's store into the empty file staged and verifies
// the copy.
func copyInto(ctx context.Context, db *sql.DB, staged string, busyTimeout time.Duration, want int) error {
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", staged); err != nil {
		return fmt.Errorf("copy into %s: %w", staged, classifyWriteErr(staged, err))
	}
	return verifyCopy(ctx, staged, busyTimeout, want)
}

// versionRule is how a copy's user_version must compare with the
// version a verifier wants.
type versionRule int

const (
	// versionExact accepts only the wanted version: a copy the store
	// takes of itself.
	versionExact versionRule = iota + 1

	// versionAtMost accepts the wanted version or any below it: a
	// snapshot a restore brings in, which serve migrates.
	versionAtMost
)

// verifyCopy refuses the copy at path unless PRAGMA integrity_check
// answers the single row "ok", user_version reads want, and
// application_id reads the store marker. It opens the copy through the
// inspect DSN: the copy is a rollback-journal database, and a writing
// DSN would convert it to WAL and leave -wal and -shm files beside it.
func verifyCopy(ctx context.Context, path string, busyTimeout time.Duration, want int) (err error) {
	db, err := openInspectConn(path, busyTimeout)
	if err != nil {
		return fmt.Errorf("verify %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	_, err = verifyOpen(ctx, db, path, want, versionExact)
	return err
}

// verifyOpen is the check a verifier runs on db, open on the copy at
// path, and returns the copy's user_version. It refuses unless PRAGMA
// integrity_check answers the single row "ok", user_version meets want
// under rule, and application_id reads the store marker. An empty file
// passes the integrity check and reads version 0, so the marker is
// what refuses it.
func verifyOpen(ctx context.Context, db *sql.DB, path string, want int, rule versionRule) (int, error) {
	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return 0, fmt.Errorf("verify %s: integrity check: %w", path, err)
	}
	var report []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("verify %s: integrity check: %w", path, err)
		}
		report = append(report, line)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, fmt.Errorf("verify %s: integrity check: %w", path, err)
	}
	if !slices.Equal(report, []string{"ok"}) {
		return 0, fmt.Errorf("verify %s: integrity check: %s", path, strings.Join(report, "; "))
	}

	var version, marker int
	if err := db.QueryRowContext(ctx, "SELECT user_version, application_id FROM pragma_user_version, pragma_application_id").Scan(&version, &marker); err != nil {
		return 0, fmt.Errorf("verify %s: read version and marker: %w", path, err)
	}
	switch {
	case rule == versionExact && version != want:
		return 0, fmt.Errorf("verify %s: copy at version %d, want %d", path, version, want)
	case rule == versionAtMost && version > want:
		return 0, fmt.Errorf("verify %s: %s", path, newerThanBinary("copy", version, want))
	case version < 0:
		return 0, fmt.Errorf("verify %s: %s", path, belowAnyVersion(int64(version)))
	}
	if marker != storeMarker {
		return 0, fmt.Errorf("verify %s: application_id %#x, want the store marker %#x", path, marker, storeMarker)
	}
	return version, nil
}

// checkFreeSpace refuses unless the filesystem holding dir has room for
// one full copy of db's store plus a WAL at its post-checkpoint bound,
// counting the space available to an unprivileged user.
func checkFreeSpace(ctx context.Context, db *sql.DB, dir string) error {
	var pages, pageSize uint64
	if err := db.QueryRowContext(ctx, "SELECT page_count, page_size FROM pragma_page_count, pragma_page_size").Scan(&pages, &pageSize); err != nil {
		return fmt.Errorf("read store size: %w", classifyErr(err))
	}
	return requireFree(dir, pages*pageSize+journalSizeLimit)
}

// requireFree refuses unless the filesystem holding dir has need bytes
// available to an unprivileged user.
func requireFree(dir string, need uint64) error {
	free, err := freeBytes(dir)
	if err != nil {
		return err
	}
	if free < need {
		return fmt.Errorf("free space on %s: %d bytes free, need %d", dir, free, need)
	}
	return nil
}

// syncDir syncs the directory dir, making a rename into it durable.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("sync %s: %w", dir, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("sync %s: %w", dir, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("sync %s: close: %w", dir, err)
	}
	return nil
}

// pruneSnapshots deletes every pre-migration copy in dir but the keep
// with the highest versions. It considers only names of the form
// pre-migrate-v<N>.db, exactly as preMigrateName writes them, and
// leaves every other file alone.
func pruneSnapshots(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("prune %s: %w", dir, err)
	}
	var versions []int
	for _, e := range entries {
		if v, ok := parsePreMigrateName(e.Name()); ok && e.Type().IsRegular() {
			versions = append(versions, v)
		}
	}
	if len(versions) <= keep {
		return nil
	}
	slices.Sort(versions)
	for _, v := range versions[:len(versions)-keep] {
		p := filepath.Join(dir, preMigrateName(v))
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("prune %s: %w", p, err)
		}
	}
	return nil
}

// PrunePreMigrateCopies removes every pre-migration copy in the store's
// snapshots directory modified before the given time, and returns every
// removal's error joined. A copy written after before was not captured
// by the backup run that began then, so it stays. A pre-restore copy
// always stays: it holds the rows its restore did not bring back, so no
// backup captured them, and like a discarded store it is removed only
// by hand. The backup reference and every other name are untouched.
func (h *Handle) PrunePreMigrateCopies(before time.Time) error {
	dir := h.leaf.snapshotsDir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	var errs []error
	for _, e := range entries {
		if _, ok := parsePreMigrateName(e.Name()); !ok || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			errs = append(errs, fmt.Errorf("stat %s: %w", e.Name(), err))
			continue
		}
		if !info.ModTime().Before(before) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := os.Remove(path); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", path, err))
		}
	}
	return errors.Join(errs...)
}

// parsePreMigrateName reports the version name carries when name is
// exactly what preMigrateName writes for it.
func parsePreMigrateName(name string) (int, bool) {
	digits, ok := strings.CutPrefix(name, preMigratePrefix)
	if !ok {
		return 0, false
	}
	digits, ok = strings.CutSuffix(digits, dbSuffix)
	if !ok {
		return 0, false
	}
	v, err := strconv.Atoi(digits)
	if err != nil || v < 1 || preMigrateName(v) != name {
		return 0, false
	}
	return v, true
}

// preRestorePrefix frames the name of a copy taken before a restore.
const preRestorePrefix = "pre-restore-"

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

// backupPrefix begins the name of a backup copy's stage in staging/
// and of the backup reference in snapshots/; backupRefSuffix ends the
// reference's.
const (
	backupPrefix    = "backup-"
	backupRefSuffix = ".ref"
)

// BackupCopy writes a verified copy of the store to
// staging/backup-<instance>.db and returns its path. The caller sends
// the copy and then removes it; the store never keeps one. instance is
// the caller's instance lease's, which names no other live stage.
//
// It refuses before it creates anything when the filesystem lacks room
// for one copy plus a WAL at its post-checkpoint bound, or when the
// stage already exists. The copy runs on a maintenance connection by
// VACUUM INTO, which reads the last committed state without taking the
// write lock, so a writer in this or any other process keeps
// committing across it. A copy that fails verification is removed.
//
// The copy ends with a truncating WAL checkpoint that does not wait: a
// checkpoint that waits for a reader blocks every new writer until it
// gives up. A checkpoint a reader blocks is logged to logger and does
// not fail the copy.
func (h *Handle) BackupCopy(ctx context.Context, logger *slog.Logger, instance string) (string, error) {
	if !validInstance(instance) {
		return "", fmt.Errorf("backup copy: instance %q is not 32 lowercase hex characters", instance)
	}
	staged := filepath.Join(h.leaf.stagingDir, backupPrefix+instance+dbSuffix)
	if err := h.backupCopy(ctx, logger, staged); err != nil {
		return "", fmt.Errorf("backup copy %s: %w", staged, err)
	}
	return staged, nil
}

// SnapshotTo writes a verified copy of the store to staged, a path in
// any existing directory, at mode 0600. Writers in this or any other
// process keep committing across the copy. It refuses before it creates
// anything when staged exists or when the filesystem holding its
// directory lacks room for one copy, and it removes staged on any later
// failure. The copy's bytes are durable once SnapshotTo returns, and its
// directory entry once the caller syncs the directory.
func (h *Handle) SnapshotTo(ctx context.Context, logger *slog.Logger, staged string) error {
	if err := h.backupCopy(ctx, logger, staged); err != nil {
		return fmt.Errorf("snapshot %s: %w", staged, err)
	}
	return nil
}

// backupCopy is the copy BackupCopy and SnapshotTo share. It removes
// staged on any failure after it created it, the maintenance
// connection's close included.
func (h *Handle) backupCopy(ctx context.Context, logger *slog.Logger, staged string) (err error) {
	copied := false
	defer func() {
		if err != nil && copied {
			err = removeStage(staged, err)
		}
	}()

	db, err := openMaintenanceConn(h.path, h.busyTimeout)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	if err := checkFreeSpace(ctx, db, filepath.Dir(staged)); err != nil {
		return err
	}
	if err := stageCopy(ctx, db, staged, h.busyTimeout, h.version); err != nil {
		return err
	}
	copied = true
	return checkpointNoWait(ctx, db, logger, h.path)
}

// checkpointNoWait runs a truncating WAL checkpoint on one of db's
// connections with that connection's busy timeout at 0.
// sqlite.org/c3ref/wal_checkpoint_v2.html: a FULL or stronger
// checkpoint "blocks new database writers while it is pending" while
// it waits on readers through the busy handler, so with the store's own timeout every writer would
// stall for up to that long behind a single held reader. With 0, a
// blocked checkpoint answers busy at once, and that answer is logged.
func checkpointNoWait(ctx context.Context, db *sql.DB, logger *slog.Logger, path string) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("checkpoint: connect: %w", classifyErr(err))
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	if _, err := conn.ExecContext(ctx, "PRAGMA busy_timeout = 0"); err != nil {
		return fmt.Errorf("checkpoint: busy timeout off: %w", classifyErr(err))
	}
	busy, walFrames, checkpointed, err := checkpointTruncate(ctx, conn)
	if err != nil {
		return err
	}
	if busy {
		logger.Warn("store checkpoint blocked by a reader; the WAL stays until a later checkpoint",
			"store", path, "wal_frames", walFrames, "checkpointed", checkpointed)
	}
	return nil
}

// ReadBackupCopy is [Handle.ReadSnapshot] on stage, a copy that
// [Handle.BackupCopy] made.
func (h *Handle) ReadBackupCopy(stage string, read func(copied *Handle) error) error {
	return h.ReadSnapshot(stage, read)
}

// ReadSnapshot calls read with a handle on staged, a copy that
// [Handle.SnapshotTo] made, and returns read's error. SQLite itself
// refuses every write through the handle, so the file stays as it was
// verified. The handle holds no store lock, belongs to no state
// directory, and closes when read returns.
func (h *Handle) ReadSnapshot(staged string, read func(copied *Handle) error) (err error) {
	db, err := openInspectConn(staged, h.busyTimeout)
	if err != nil {
		return fmt.Errorf("read snapshot %s: %w", staged, err)
	}
	copied := &Handle{write: db, read: db, path: staged, version: h.version, busyTimeout: h.busyTimeout}
	defer func() { err = errors.Join(err, copied.Close()) }()
	return read(copied)
}

// RemoveBackupStages removes every staging/backup-*.db and leaves every
// other name in staging/ alone. Only a caller holding the backup kind
// lease may call it: the lease proves no backup, a transfer that
// inherited it included, still reads a stage.
func (h *Handle) RemoveBackupStages() error {
	entries, err := os.ReadDir(h.leaf.stagingDir)
	if err != nil {
		return fmt.Errorf("remove backup stages: %w", err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, backupPrefix) || !strings.HasSuffix(name, dbSuffix) {
			continue
		}
		if err := os.Remove(filepath.Join(h.leaf.stagingDir, name)); err != nil {
			return fmt.Errorf("remove backup stage: %w", err)
		}
	}
	return nil
}

// WriteBackupRef records that the backup stamped stamp reached remote,
// as snapshots/backup-<stamp>.ref, and then removes every earlier
// reference, so snapshots/ holds one. It refuses a stamp [ParseStamp]
// refuses, writing nothing. The reference is written durably, its
// directory synced after the rename.
//
// The reference is what tells a lost database from a store never
// made once a backup has deleted every local copy: serve refuses to
// create a store beside one, naming the stamp to restore.
//
// It refuses a remote containing a newline, a carriage return, or a
// NUL, since the reference's body is line-oriented and any of those
// would corrupt it or a later parse of it.
func (h *Handle) WriteBackupRef(stamp, remote string) error {
	return h.leaf.writeBackupRef(stamp, remote)
}

// writeBackupRef is [Handle.WriteBackupRef] on l, which a restore
// session shares so the two writers cannot drift.
func (l leaf) writeBackupRef(stamp, remote string) error {
	if _, err := ParseStamp(stamp); err != nil {
		return fmt.Errorf("write backup reference: %w", err)
	}
	if strings.ContainsAny(remote, "\n\r\x00") {
		return fmt.Errorf("write backup reference: remote %q contains a newline, a carriage return, or a NUL", remote)
	}
	name := backupPrefix + stamp + backupRefSuffix
	path := filepath.Join(l.snapshotsDir, name)
	body := "stamp " + stamp + "\nremote " + remote + "\n"
	err := atomicfile.WriteStream(path, 0o600, func(w io.Writer) error {
		_, err := io.WriteString(w, body)
		return err
	})
	if err != nil {
		return fmt.Errorf("write backup reference: %w", err)
	}

	entries, err := os.ReadDir(l.snapshotsDir)
	if err != nil {
		return fmt.Errorf("remove earlier backup references: %w", err)
	}
	for _, e := range entries {
		if _, ok := parseBackupRefName(e.Name()); !ok || e.Name() == name {
			continue
		}
		if err := os.Remove(filepath.Join(l.snapshotsDir, e.Name())); err != nil {
			return fmt.Errorf("remove earlier backup reference: %w", err)
		}
	}
	return nil
}

// parseBackupRefName reports the stamp name carries when name is a
// backup reference's, backup-<stamp>.ref with a stamp [ParseStamp]
// accepts.
func parseBackupRefName(name string) (string, bool) {
	stamp, ok := strings.CutPrefix(name, backupPrefix)
	if !ok {
		return "", false
	}
	stamp, ok = strings.CutSuffix(stamp, backupRefSuffix)
	if !ok {
		return "", false
	}
	if _, err := ParseStamp(stamp); err != nil {
		return "", false
	}
	return stamp, true
}
