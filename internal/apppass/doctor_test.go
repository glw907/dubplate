package apppass

import (
	"bytes"
	"context"
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// keyDoctorBytes is the key file every case below starts from, bytes
// 0x00 to 0x1f, and keyDoctorID its id: the first 8 bytes of their
// SHA-256, computed outside this package.
var (
	keyDoctorBytes = []byte("\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f" +
		"\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f")
	keyDoctorID = [8]byte{0x63, 0x0d, 0xcd, 0x29, 0x66, 0xc4, 0x33, 0x66}
)

// TestKeyRow proves the app password key row against each state of the
// key file and of the live app passwords an inspection counted, and
// that no case creates or changes the file. Fixture state: a fresh
// state directory holding an auth leaf, with the key file the case
// names or none.
func TestKeyRow(t *testing.T) {
	const name = "app password key"
	otherID := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	read := store.Report{State: store.StateCurrent, StoreVersion: 21, Facts: &store.Facts{}}
	tests := []struct {
		name   string
		key    []byte // nil writes no key file
		mode   os.FileMode
		report store.Report
		live   map[[8]byte]int
		want   doctor.Row
	}{
		{"every password under the key", keyDoctorBytes, 0o600, read, map[[8]byte]int{keyDoctorID: 2},
			doctor.Row{Name: name, Status: "ok"}},
		{"a key and no password", keyDoctorBytes, 0o600, read, nil,
			doctor.Row{Name: name, Status: "ok"}},
		{"no key and no password", nil, 0, read, nil,
			doctor.Row{Name: name, Status: "ok"}},
		{"no key and 2 passwords", nil, 0, read, map[[8]byte]int{keyDoctorID: 1, otherID: 1},
			doctor.Row{Name: name, Status: "auth/app-passwords.key is missing; serve will mint a new key, and 2 app passwords will stop working", Failed: true}},
		{"no key and 1 password", nil, 0, read, map[[8]byte]int{keyDoctorID: 1},
			doctor.Row{Name: name, Status: "auth/app-passwords.key is missing; serve will mint a new key, and 1 app password will stop working", Failed: true}},
		{"3 passwords under another key", keyDoctorBytes, 0o600, read, map[[8]byte]int{otherID: 3},
			doctor.Row{Name: name, Status: "3 app passwords are sealed under another key; auth/app-passwords.key was replaced", Failed: true}},
		{"1 of 3 passwords under another key", keyDoctorBytes, 0o600, read, map[[8]byte]int{keyDoctorID: 2, otherID: 1},
			doctor.Row{Name: name, Status: "1 app password is sealed under another key; auth/app-passwords.key was replaced", Failed: true}},
		{"mode 0644", keyDoctorBytes, 0o644, read, map[[8]byte]int{keyDoctorID: 2},
			doctor.Row{Name: name, Status: "auth/app-passwords.key: mode 644, want 600", Failed: true}},
		{"31 bytes", keyDoctorBytes[:31], 0o600, read, map[[8]byte]int{keyDoctorID: 2},
			doctor.Row{Name: name, Status: "auth/app-passwords.key: 31 bytes, want 32", Failed: true}},
		{"no key and no store", nil, 0, store.Report{State: store.StateAbsent}, nil,
			doctor.Row{Name: name, Status: "ok"}},
		{"no key and a store older than app passwords", nil, 0, store.Report{State: store.StateOlder, StoreVersion: 1}, nil,
			doctor.Row{Name: name, Status: "ok"}},
		{"no key and a store not read", nil, 0, store.Report{State: store.StateBusy}, nil,
			doctor.Row{Name: name, Status: "not checked"}},
		{"a key and a store not read", keyDoctorBytes, 0o600, store.Report{State: store.StateRefused}, map[[8]byte]int{otherID: 1},
			doctor.Row{Name: name, Status: "not checked"}},
		{"mode 0644 and a store not read", keyDoctorBytes, 0o644, store.Report{State: store.StateBusy}, nil,
			doctor.Row{Name: name, Status: "auth/app-passwords.key: mode 644, want 600", Failed: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := keyDir(t)
			path := filepath.Join(stateDir, "auth", "app-passwords.key")
			if tt.key != nil {
				if err := os.WriteFile(path, tt.key, tt.mode); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, tt.mode); err != nil {
					t.Fatal(err)
				}
			}
			rows := DoctorRows(true, true, stateDir, tt.report, Facts{live: tt.live})
			if len(rows) != 2 || rows[1] != tt.want {
				t.Errorf("DoctorRows() = %+v, want %+v second of 2", rows, tt.want)
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			if tt.key == nil && len(entries) != 0 {
				t.Errorf("the auth leaf holds %v after the row, want nothing", entries)
			}
			if got, err := os.ReadFile(path); tt.key != nil && (err != nil || !bytes.Equal(got, tt.key)) {
				t.Errorf("the key file holds %x (%v) after the row, want %x", got, err, tt.key)
			}
		})
	}

	t.Run("a link to a good key", func(t *testing.T) {
		stateDir := keyDir(t)
		target := filepath.Join(t.TempDir(), "elsewhere.key")
		if err := os.WriteFile(target, keyDoctorBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(stateDir, "auth", "app-passwords.key")); err != nil {
			t.Fatal(err)
		}
		rows := DoctorRows(true, true, stateDir, read, Facts{live: map[[8]byte]int{keyDoctorID: 2}})
		if want := (doctor.Row{Name: name, Status: "auth/app-passwords.key: not a regular file", Failed: true}); len(rows) != 2 || rows[1] != want {
			t.Errorf("DoctorRows() = %+v, want %+v second of 2", rows, want)
		}
	})

	// The leaf is a file here, so the open fails with a path error, whose
	// path the row leaves out.
	t.Run("an open that fails", func(t *testing.T) {
		stateDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stateDir, "auth"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		rows := DoctorRows(true, true, stateDir, read, Facts{})
		if want := (doctor.Row{Name: name, Status: "auth/app-passwords.key: not a directory", Failed: true}); len(rows) != 2 || rows[1] != want {
			t.Errorf("DoctorRows() = %+v, want %+v second of 2", rows, want)
		}
	})

	t.Run("no state directory", func(t *testing.T) {
		rows := DoctorRows(true, true, "", store.Report{}, Facts{})
		if want := (doctor.Row{Name: name, Status: "not checked"}); len(rows) != 2 || rows[1] != want {
			t.Errorf("DoctorRows() = %+v, want %+v second of 2", rows, want)
		}
	})
}

// TestKeyDoctorFacts proves the reader counts by key id the app
// passwords that can sign in. Fixture state: amy holds two under the
// fixed key, one under another, and one she removed; a removed member
// holds one.
func TestKeyDoctorFacts(t *testing.T) {
	stateDir := keyDir(t)
	if err := os.WriteFile(filepath.Join(stateDir, "auth", "app-passwords.key"), keyDoctorBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := LoadKey(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	ts := newTestStore(t, key)
	create := func(actor identity.Actor, name string) Made {
		t.Helper()
		made, err := ts.s.Create(t.Context(), actor, name)
		if err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
		return made
	}
	create(ts.actor(), "one")
	create(ts.actor(), "two")
	if err := ts.s.Remove(t.Context(), ts.actor(), create(ts.actor(), "removed").ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	other := create(ts.actor(), "other key")
	err = ts.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE app_passwords SET key_id = x'0102030405060708' WHERE id = ?`, other.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	ts.addRemoved(t, "gone")

	var f Facts
	if err := f.Reader()(ctx, keyDoctorQuerier{ts.h}, 21); err != nil {
		t.Fatalf("read the facts: %v", err)
	}
	want := map[[8]byte]int{keyDoctorID: 2, {1, 2, 3, 4, 5, 6, 7, 8}: 1}
	if !maps.Equal(f.live, want) {
		t.Errorf("live app passwords by key = %v, want %v", f.live, want)
	}

	// A store at version 15 has no app_passwords table, so a query there
	// would fail the whole inspection; the nil Querier panics on one.
	var older Facts
	if err := older.Reader()(ctx, nil, 15); err != nil || older.live != nil {
		t.Errorf("from a version 15 store the reader gave %v (%v), want nothing read", older.live, err)
	}
}

// keyDoctorQuerier runs a [store.Reader]'s queries over an open store.
type keyDoctorQuerier struct{ h *store.Handle }

func (q keyDoctorQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return q.h.Query(ctx, query, args...)
}

func (q keyDoctorQuerier) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return q.h.QueryRow(ctx, query, args...)
}
