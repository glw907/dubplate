package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// migrationTables names, per migration file's version, every table the
// file creates. olderStore drops the tables of each version above its
// target, so the store re-migrates cleanly: a migration whose tables
// this list does not name fails the re-migration with "table already
// exists" rather than passing vacuously.
//
// Version 1 needs no entry: the ledger table is the migration's own.
// Each list drops a table only after the tables that reference it, and
// an index goes with its table.
var migrationTables = map[int][]string{
	2: {"jobs"},
	3: {"tracks", "albums", "collections", "users"},
	4: {"settings", "settings_audit", "settings_generation"},
	5: {"move_intents", "device_credentials", "group_quota", "member_quota", "member_preferences", "member_overrides"},
	6: {"submission_warnings", "submission_events", "submission_files", "submissions"},
	8: {"covers", "pictures"},
	9: {"artist_carriers", "artist_photos"},
}

// migrationUndo names, per migration file's version, the statements
// that reverse what the file adds to a table an earlier migration
// created. That table survives a cut to a later target, so its added
// column and index would fail the re-migration "duplicate column name".
// olderStore runs a version's undo before it drops that version's
// tables. An index goes before its column, because SQLite refuses to
// drop an indexed column.
//
// Version 7 also rebuilt settings under a CHECK naming env_seed, so its
// undo restores 0004's table, whose CHECK names env-seed: a store cut
// below 7 then refuses the new spelling and holds only the old one, as
// a real store from before 0007 does. The other columns 0007 respells
// are empty in the fresh store olderStore cuts, so they need no undo.
var migrationUndo = map[int][]string{
	7: {
		"ALTER TABLE settings RENAME TO settings_snake",
		`CREATE TABLE settings (
	key TEXT NOT NULL PRIMARY KEY,
	value TEXT NOT NULL,
	source TEXT NOT NULL CHECK (source IN ('env-seed', 'admin')),
	seed_value TEXT,
	actor TEXT NOT NULL,
	updated_at INTEGER NOT NULL
) STRICT`,
		"INSERT INTO settings SELECT key, value, replace(source, '_', '-'), seed_value, actor, updated_at FROM settings_snake",
		"DROP TABLE settings_snake",
		"ALTER TABLE collections RENAME COLUMN user_id TO owner",
		"ALTER TABLE submissions RENAME COLUMN user_id TO uploader",
	},
	6: {"DROP INDEX collections_intake_route", "ALTER TABLE collections DROP COLUMN intake_route"},
	// next_try_at's CHECK names tries, so it goes first.
	10: {
		"ALTER TABLE covers DROP COLUMN walked_plan", "ALTER TABLE covers DROP COLUMN next_try_at",
		"ALTER TABLE covers DROP COLUMN tries",
		"ALTER TABLE artist_photos DROP COLUMN walked_plan", "ALTER TABLE artist_photos DROP COLUMN next_try_at",
		"ALTER TABLE artist_photos DROP COLUMN tries",
	},
	11: {
		"ALTER TABLE submission_files DROP COLUMN loudness", "ALTER TABLE submission_files DROP COLUMN true_peak",
		"ALTER TABLE submission_files DROP COLUMN original_tags",
		"ALTER TABLE submissions DROP COLUMN loudness", "ALTER TABLE submissions DROP COLUMN true_peak",
	},
}

// storeDBPath is the store database file under stateDir.
func storeDBPath(stateDir string) string {
	return filepath.Join(stateDir, "store", "db", "dubplate.db")
}

// olderStore creates a store under stateDir through [store.OpenServe]
// and then cuts it back to version target: each migration above target
// is undone (migrationUndo) and the tables it created are dropped
// (migrationTables), the ledger loses their rows, and user_version is
// set to target. It returns the database path, closed with no -wal or
// -shm beside it. A migration above target that neither map covers
// fails the later re-migration.
func olderStore(t *testing.T, stateDir string, target int) string {
	t.Helper()
	h, err := store.OpenServe(context.Background(), stateDir, store.ServeOptions{
		BusyTimeout:   testBackupBusy,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close serve handle: %v", err)
	}

	head := store.Inspect(context.Background(), store.InspectOptions{StateDir: stateDir, BusyTimeout: testBackupBusy}).BinaryVersion
	if target < 1 || target > head {
		t.Fatalf("olderStore target %d: want a version from 1 through %d", target, head)
	}
	path := storeDBPath(stateDir)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for v := head; v > target; v-- {
		for _, stmt := range migrationUndo[v] {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("undo %q of migration %d: %v", stmt, v, err)
			}
		}
		for _, table := range migrationTables[v] {
			if _, err := db.Exec("DROP TABLE " + table); err != nil {
				t.Fatalf("drop %s of migration %d: %v", table, v, err)
			}
		}
	}
	if _, err := db.Exec(fmt.Sprintf("DELETE FROM migrations WHERE version > %d; PRAGMA user_version = %d", target, target)); err != nil {
		t.Fatalf("cut %s to version %d: %v", path, target, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + side); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s%s after the close: %v, want none", path, side, err)
		}
	}
	return path
}

// execStoreSQL runs query against the closed store file at path
// through a raw connection that is the last to close it, so no -wal
// remains.
func execStoreSQL(t *testing.T, path, query string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", strings.Fields(query)[0], err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestOlderStore proves the helper before the start-state tests lean
// on it: the store it leaves reports older at the target version with
// the migrations above it pending, and migrates to the binary's
// version through the real runner, which a store with a surviving
// table above the target would refuse.
func TestOlderStore(t *testing.T) {
	head := store.Inspect(context.Background(), store.InspectOptions{StateDir: t.TempDir(), BusyTimeout: testBackupBusy}).BinaryVersion
	for target := 1; target < head; target++ {
		t.Run(fmt.Sprintf("v%d", target), func(t *testing.T) {
			stateDir := t.TempDir()
			olderStore(t, stateDir, target)

			r := store.Inspect(context.Background(), store.InspectOptions{StateDir: stateDir, BusyTimeout: testBackupBusy})
			if r.State != store.StateOlder || r.StoreVersion != target {
				t.Fatalf("report = %v at v%d (%s), want older at v%d", r.State, r.StoreVersion, r.Reason, target)
			}
			if got := len(r.Pending); got != head-target {
				t.Errorf("pending = %v, want %d files", r.Pending, head-target)
			}

			h, err := store.OpenServe(context.Background(), stateDir, store.ServeOptions{
				BusyTimeout: testBackupBusy, MigrationWait: 30 * time.Second, Keep: 3, Logger: slog.New(slog.DiscardHandler),
			})
			if err != nil {
				t.Fatalf("re-migrate: %v", err)
			}
			if err := h.Close(); err != nil {
				t.Fatal(err)
			}
			if r := store.Inspect(context.Background(), store.InspectOptions{StateDir: stateDir, BusyTimeout: testBackupBusy}); r.State != store.StateCurrent {
				t.Errorf("state after re-migration = %v (%s), want current", r.State, r.Reason)
			}
		})
	}
}
