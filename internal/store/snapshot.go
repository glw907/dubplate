package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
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

// verifyCopy refuses the copy at path unless PRAGMA integrity_check
// answers the single row "ok", user_version reads want, and
// application_id reads the store marker. It opens the copy through the
// inspect DSN: the copy is a rollback-journal database, and a writing
// DSN would convert it to WAL and leave -wal and -shm files beside it.
// An empty file passes the integrity check, so the version and the
// marker are what refuse it.
func verifyCopy(ctx context.Context, path string, busyTimeout time.Duration, want int) (err error) {
	db, err := openInspectConn(path, busyTimeout)
	if err != nil {
		return fmt.Errorf("verify %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("verify %s: integrity check: %w", path, err)
	}
	var report []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			_ = rows.Close()
			return fmt.Errorf("verify %s: integrity check: %w", path, err)
		}
		report = append(report, line)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("verify %s: integrity check: %w", path, err)
	}
	if !slices.Equal(report, []string{"ok"}) {
		return fmt.Errorf("verify %s: integrity check: %s", path, strings.Join(report, "; "))
	}

	var version, marker int
	if err := db.QueryRowContext(ctx, "SELECT user_version, application_id FROM pragma_user_version, pragma_application_id").Scan(&version, &marker); err != nil {
		return fmt.Errorf("verify %s: read version and marker: %w", path, err)
	}
	if version != want {
		return fmt.Errorf("verify %s: copy at version %d, want %d", path, version, want)
	}
	if marker != storeMarker {
		return fmt.Errorf("verify %s: application_id %#x, want the store marker %#x", path, marker, storeMarker)
	}
	return nil
}

// checkFreeSpace refuses unless the filesystem holding dir has room for
// one full copy of db's store plus a WAL at its post-checkpoint bound,
// counting the space available to an unprivileged user.
func checkFreeSpace(ctx context.Context, db *sql.DB, dir string) error {
	var pages, pageSize uint64
	if err := db.QueryRowContext(ctx, "SELECT page_count, page_size FROM pragma_page_count, pragma_page_size").Scan(&pages, &pageSize); err != nil {
		return fmt.Errorf("read store size: %w", classifyErr(err))
	}
	need := pages*pageSize + journalSizeLimit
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
// pre-migration or pre-restore copy in dir, or "" when dir holds none
// or does not exist.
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
		if !e.Type().IsRegular() || !isCopy(name) {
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

// SnapshotTo writes a verified copy of the store to staged, a path in
// any existing directory, at mode 0600. Writers in this or any other
// process keep committing across the copy. It refuses before it creates
// anything when staged exists or when the filesystem holding its
// directory lacks room for one copy, and it removes staged on any later
// failure. The copy's bytes are durable once SnapshotTo returns, and its
// directory entry once the caller syncs the directory. It then
// checkpoints the store's WAL without waiting: a checkpoint a reader
// blocks is logged to logger and does not fail the copy.
func (h *Handle) SnapshotTo(ctx context.Context, logger *slog.Logger, staged string) (err error) {
	copied := false
	defer func() {
		if err == nil {
			return
		}
		if copied {
			err = removeStage(staged, err)
		}
		err = fmt.Errorf("snapshot %s: %w", staged, err)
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
