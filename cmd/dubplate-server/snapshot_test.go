package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// runSnapshotCmd runs the snapshot verb over environ with args and
// returns its stdout, its stderr, and its exit status.
func runSnapshotCmd(t *testing.T, environ []string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	root := rootFor(environ, productionRegistry(), &stdout, &stderr, append([]string{"snapshot"}, args...)...)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	err := root.ExecuteContext(ctx)
	code := 0
	if err != nil {
		code = 1
		if ee, ok := errors.AsType[*exitError](err); ok {
			code = ee.code
		}
		stderr.WriteString(err.Error() + "\n")
	}
	return stdout.String(), stderr.String(), code
}

// servedState is a state directory with a serve shell up on it, one
// member in its store, and two stored pictures its database lists.
type servedState struct {
	environ                  []string
	stateDir, library, store string

	// pictures are the stored pictures' paths under the state directory
	// and under a snapshot alike.
	pictures []string
}

func newServedState(t *testing.T) servedState {
	t.Helper()
	environ := serveAuthEnviron(t)
	if _, err := buildServeShell(t, environ); err != nil {
		t.Fatalf("build the serve shell: %v", err)
	}
	s := servedState{environ: environ, stateDir: environValue(environ, "DUBPLATE_STATE_DIR"),
		library: environValue(environ, "DUBPLATE_LIBRARY_ROOT")}
	s.store = storeDBPath(s.stateDir)
	seedMembers(t, s.stateDir, seedMember{address: rosterMemberAddress, displayName: "Member", username: "member"})
	for _, body := range []string{"the first picture", "the second picture"} {
		rel := s.listPicture(t, body)
		writeSnapshotFile(t, filepath.Join(s.stateDir, rel), body)
		s.pictures = append(s.pictures, rel)
	}
	return s
}

// listPicture writes the database row of a picture whose bytes are body,
// with no file, and returns the path the file would have under the state
// directory.
func (s servedState) listPicture(t *testing.T, body string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	h, err := store.OpenWrite(ctx, s.stateDir, testBackupBusy)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at)
			VALUES (?, ?, 1, 1, ?, 1)`, id.New(), sum[:], len(body))
		return err
	})
	if err != nil {
		t.Fatalf("list a picture: %v", err)
	}
	name := hex.EncodeToString(sum[:])
	return filepath.Join("pictures", name[:2], name+".jpg")
}

// writeSnapshotFile writes body at path, making its folders.
func writeSnapshotFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// queryInt returns the one integer query answers on the database at
// path, opened read-only.
func queryInt(t *testing.T, path, query string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatalf("%s on %s: %v", query, path, err)
	}
	return n
}

// checkSnapshot asserts dir holds s's whole snapshot and nothing else at
// its top: the database at the store's version with its one member and a
// clean integrity check, and each picture under its bytes' SHA-256.
func checkSnapshot(t *testing.T, s servedState, dir string) {
	t.Helper()
	if got, want := readDirNames(t, dir), []string{"dubplate.db", "pictures"}; !slices.Equal(got, want) {
		t.Errorf("the snapshot's top holds %q, want %q", got, want)
	}
	copied := filepath.Join(dir, "dubplate.db")
	version := queryInt(t, s.store, "PRAGMA user_version")
	if version == 0 {
		t.Fatal("the store's own version reads 0")
	}
	if got := queryInt(t, copied, "PRAGMA user_version"); got != version {
		t.Errorf("the snapshot's version = %d, want the store's %d", got, version)
	}
	if got := queryInt(t, copied, "SELECT count(*) FROM pragma_integrity_check WHERE integrity_check <> 'ok'"); got != 0 {
		t.Errorf("the integrity check reports %d problems, want 0", got)
	}
	if got := queryInt(t, copied, "SELECT count(*) FROM users WHERE address = '"+rosterMemberAddress+"'"); got != 1 {
		t.Errorf("the snapshot holds %d rows for the member, want 1", got)
	}
	for _, rel := range s.pictures {
		sum := fileSum(t, filepath.Join(dir, rel))
		if got, want := hex.EncodeToString(sum[:])+".jpg", filepath.Base(rel); got != want {
			t.Errorf("picture %s hashes to %s", want, got)
		}
	}
}

// TestSnapshotCmd runs the snapshot verb beside a live serve shell.
func TestSnapshotCmd(t *testing.T) {
	t.Run("a served store", func(t *testing.T) {
		s := newServedState(t)
		dir := t.TempDir()
		for _, want := range []string{
			filepath.Join(dir, "dubplate.db") + ": 2 pictures copied, 0 already there\n",
			filepath.Join(dir, "dubplate.db") + ": 0 pictures copied, 2 already there\n",
		} {
			stdout, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
			if code != 0 {
				t.Fatalf("exit = %d, want 0; stderr:\n%s", code, stderr)
			}
			if stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			checkSnapshot(t, s, dir)
		}
	})

	// Each row's dir returns the --to value. Its top must read the same
	// after the run, and a missing one must still be missing.
	t.Run("refusals", func(t *testing.T) {
		s := newServedState(t)
		subfolder := func(t *testing.T, parent string) string {
			t.Helper()
			dir := filepath.Join(parent, "snapshots")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			return dir
		}
		foreign := func(rel string) func(t *testing.T) string {
			return func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				writeSnapshotFile(t, filepath.Join(dir, rel), "someone's file")
				return dir
			}
		}
		const overlaps = "overlaps the server's directory"
		for _, tt := range []struct {
			name, want string
			dir        func(t *testing.T) string
		}{
			{"a missing DIR", "no such file or directory", func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing") }},
			{"DIR is a file", "is not a directory", func(t *testing.T) string {
				path := filepath.Join(t.TempDir(), "file")
				writeSnapshotFile(t, path, "a file")
				return path
			}},
			{"a foreign file", "notes.txt", foreign("notes.txt")},
			{"a foreign file under pictures", "pictures/notes.txt", foreign("pictures/notes.txt")},
			{"a folder named as the database", "dubplate.db", foreign("dubplate.db/inner")},
			{"DIR inside the state directory", overlaps, func(t *testing.T) string { return subfolder(t, s.stateDir) }},
			{"DIR inside the library", overlaps, func(t *testing.T) string { return subfolder(t, s.library) }},
			{"DIR around the state directory", overlaps, func(*testing.T) string { return filepath.Dir(s.stateDir) }},
			{"DIR around the library", overlaps, func(*testing.T) string { return filepath.Dir(s.library) }},
			{"DIR is the state directory", overlaps, func(*testing.T) string { return s.stateDir }},
			{"a link into the state directory", overlaps, func(t *testing.T) string {
				link := filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(subfolder(t, s.stateDir), link); err != nil {
					t.Fatal(err)
				}
				return link
			}},
			{"no folder named", "--to names no folder", func(*testing.T) string { return "" }},
		} {
			t.Run(tt.name, func(t *testing.T) {
				dir := tt.dir(t)
				info, statErr := os.Stat(dir)
				holds := statErr == nil && info.IsDir()
				var before []string
				if holds {
					before = readDirNames(t, dir)
				}
				stdout, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
				if code != 1 {
					t.Errorf("exit = %d, want 1; stdout:\n%s", code, stdout)
				}
				if !strings.Contains(stderr, tt.want) {
					t.Errorf("stderr = %q, want it to hold %q", stderr, tt.want)
				}
				if holds {
					if after := readDirNames(t, dir); !slices.Equal(after, before) {
						t.Errorf("DIR holds %q after the refusal, want %q", after, before)
					}
				}
				if statErr != nil {
					if _, err := os.Stat(dir); !os.IsNotExist(err) {
						t.Errorf("stat of the missing DIR after the refusal = %v, want not found", err)
					}
				}
			})
		}
	})

	// A pictures leaf that is a link elsewhere is still the server's.
	t.Run("DIR around a linked pictures leaf", func(t *testing.T) {
		s := newServedState(t)
		dir := t.TempDir()
		leaf := filepath.Join(s.stateDir, "pictures")
		if err := os.Rename(leaf, filepath.Join(dir, "pictures")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(dir, "pictures"), leaf); err != nil {
			t.Fatal(err)
		}
		upload := filepath.Join(dir, s.pictures[0]+".tmp-55")
		writeSnapshotFile(t, upload, "an upload being written")
		_, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
		if code != 1 || !strings.Contains(stderr, "overlaps the server's directory") {
			t.Errorf("exit = %d, stderr = %q, want 1 and an overlap refusal", code, stderr)
		}
		if _, err := os.Stat(upload); err != nil {
			t.Errorf("the server's unfinished upload: %v", err)
		}
		if got := readDirNames(t, dir); !slices.Equal(got, []string{"pictures"}) {
			t.Errorf("DIR holds %q, want the pictures leaf alone", got)
		}
	})

	// The leftover in DIR stands for the file the lease's holder is
	// writing, which a second run must not remove.
	t.Run("a held lease", func(t *testing.T) {
		s := newServedState(t)
		dir := t.TempDir()
		staged := filepath.Join(dir, "dubplate.db.new")
		writeSnapshotFile(t, staged, "another run's copy")
		h, err := store.OpenWrite(t.Context(), s.stateDir, testBackupBusy)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = h.Close() }()
		lease, err := h.TakeKindLease("snapshot")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lease.Release() }()

		_, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
		if code != 75 {
			t.Errorf("exit = %d, want 75; stderr:\n%s", code, stderr)
		}
		if got := readDirNames(t, dir); !slices.Equal(got, []string{"dubplate.db.new"}) {
			t.Errorf("DIR holds %q, want the other run's file alone", got)
		}
	})

	// A picture that can't be read stops the run between the database's
	// copy and its rename.
	t.Run("interrupted", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a file of any mode")
		}
		s := newServedState(t)
		dir := t.TempDir()
		final := filepath.Join(dir, "dubplate.db")
		writeSnapshotFile(t, final, "the earlier snapshot")
		for _, leftover := range []string{"dubplate.db.new", "dubplate.db.new-journal", s.pictures[0] + ".tmp-123"} {
			writeSnapshotFile(t, filepath.Join(dir, leftover), "a killed run's leftover")
		}
		blocked := filepath.Join(s.stateDir, s.pictures[1])
		if err := os.Chmod(blocked, 0); err != nil {
			t.Fatal(err)
		}
		if _, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir); code != 1 || !strings.Contains(stderr, blocked) {
			t.Fatalf("exit = %d, stderr = %q, want 1 and a refusal naming %s", code, stderr, blocked)
		}
		got, err := os.ReadFile(final)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "the earlier snapshot" {
			t.Errorf("the earlier database changed before the pictures were copied; it now holds %d bytes", len(got))
		}
		// The run removed the leftover it found, so this one is its own:
		// the database was copied before the pictures.
		if _, err := os.Stat(filepath.Join(dir, "dubplate.db.new")); err != nil {
			t.Errorf("the new database's copy when the pictures failed: %v", err)
		}

		if err := os.Chmod(blocked, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir); code != 0 {
			t.Fatalf("the next run's exit = %d, want 0; stderr:\n%s", code, stderr)
		}
		checkSnapshot(t, s, dir)
		if _, err := os.Stat(filepath.Join(dir, s.pictures[0]+".tmp-123")); !os.IsNotExist(err) {
			t.Errorf("stat of the unfinished picture = %v, want not found", err)
		}
	})

	// The source is damaged at another size than its earlier copy, and
	// DIR holds an earlier database the run must still replace.
	t.Run("damaged picture", func(t *testing.T) {
		s := newServedState(t)
		dir := t.TempDir()
		if _, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir); code != 0 {
			t.Fatalf("the earlier snapshot's exit = %d, want 0; stderr:\n%s", code, stderr)
		}
		writeSnapshotFile(t, filepath.Join(dir, "dubplate.db"), "the earlier snapshot")
		if err := os.Remove(filepath.Join(dir, s.pictures[1])); err != nil {
			t.Fatal(err)
		}
		damaged := filepath.Join(s.stateDir, s.pictures[0])
		writeSnapshotFile(t, damaged, "the first pic")
		unlisted := filepath.Join(s.stateDir, "pictures", "00", strings.Repeat("0", 64)+".jpg")
		writeSnapshotFile(t, unlisted, "a damaged picture no row lists, met before the sound one")

		stdout, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
		if code != 1 {
			t.Errorf("exit = %d, want 1; stderr:\n%s", code, stderr)
		}
		if want := filepath.Join(dir, "dubplate.db") + ": 1 pictures copied, 0 already there\n"; stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
		for _, path := range []string{damaged, unlisted} {
			if want := path + " is damaged"; strings.Count(stderr, want) != 1 {
				t.Errorf("stderr = %q, want it to hold %q once", stderr, want)
			}
		}
		if strings.Contains(stderr, " is missing") || strings.Contains(stderr, s.pictures[1]) {
			t.Errorf("stderr = %q, want the damaged pictures alone", stderr)
		}
		got, err := os.ReadFile(filepath.Join(dir, s.pictures[0]))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "the first picture" {
			t.Errorf("the earlier copy of the damaged picture = %q, want %q", got, "the first picture")
		}
		checkSnapshot(t, s, dir)
	})

	t.Run("missing picture", func(t *testing.T) {
		s := newServedState(t)
		dir := t.TempDir()
		writeSnapshotFile(t, filepath.Join(dir, "dubplate.db"), "the earlier snapshot")
		missing := filepath.Join(s.stateDir, s.listPicture(t, "a lost picture"))

		stdout, stderr, code := runSnapshotCmd(t, s.environ, "--to", dir)
		if code != 1 {
			t.Errorf("exit = %d, want 1; stderr:\n%s", code, stderr)
		}
		if want := filepath.Join(dir, "dubplate.db") + ": 2 pictures copied, 0 already there\n"; stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
		if want := missing + " is missing"; strings.Count(stderr, want) != 1 {
			t.Errorf("stderr = %q, want it to hold %q once", stderr, want)
		}
		for _, rel := range s.pictures {
			if strings.Contains(stderr, rel) {
				t.Errorf("stderr = %q, which names the sound picture %s", stderr, rel)
			}
		}
		if got := queryInt(t, filepath.Join(dir, "dubplate.db"), "SELECT count(*) FROM pictures"); got != 3 {
			t.Errorf("the new database lists %d pictures, want 3", got)
		}
		checkSnapshot(t, s, dir)
	})

	t.Run("help", func(t *testing.T) {
		stdout, _, code := runSnapshotCmd(t, nil, "--help")
		if code != 0 {
			t.Fatalf("exit = %d, want 0", code)
		}
		help := strings.Join(strings.Fields(stdout), " ")
		_, left, ok := strings.Cut(help, "leaves out")
		if !ok {
			t.Fatalf("help never says what it leaves out:\n%s", stdout)
		}
		for _, name := range []string{"music", "lossy copies", "transliteration table", "source tokens", "auth folder"} {
			if !strings.Contains(left, name) {
				t.Errorf("help does not name the %s as left out", name)
			}
		}
		if !strings.Contains(help, "docs/server-runbook.md") {
			t.Error("help does not name the runbook a restore follows")
		}
	})
}
