package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
)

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
