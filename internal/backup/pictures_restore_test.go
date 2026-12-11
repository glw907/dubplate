package backup

import (
	"bytes"
	"context"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// pictureSnapshot returns a verified backup copy of a store holding
// incomingUser and a pictures row for each seed, and each row's leaf
// path, <2 hex>/<hash>.jpg, in seed order.
func pictureSnapshot(t *testing.T, seeds ...byte) (string, []string) {
	t.Helper()
	dir := storeWithUser(t, incomingUser)
	h, err := store.OpenWrite(ctxFor(t), dir, testBusy)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	defer func() { _ = h.Close() }()
	var rels []string
	err = h.Update(ctxFor(t), func(ctx context.Context, tx *store.Tx) error {
		for _, s := range seeds {
			raw := bytes.Repeat([]byte{s}, 32)
			name := hex.EncodeToString(raw)
			if _, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at)
VALUES (?, ?, 1500, 1500, 100, 1)`, id.New(), raw); err != nil {
				return err
			}
			rels = append(rels, name[:2]+"/"+name+".jpg")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant pictures: %v", err)
	}
	p, err := h.BackupCopy(ctxFor(t), slog.New(slog.DiscardHandler), testInstance)
	if err != nil {
		t.Fatalf("BackupCopy: %v", err)
	}
	return p, rels
}

// storedNames returns the leaf path of each picture the store under
// stateDir names, read from its rows, sorted.
func storedNames(t *testing.T, stateDir string) []string {
	t.Helper()
	db := rawDB(t, leafOf(stateDir).db, true)
	rows, err := db.QueryContext(ctxFor(t), "SELECT hash FROM pictures")
	if err != nil {
		t.Fatalf("read pictures rows: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		name := hex.EncodeToString(raw)
		names = append(names, name[:2]+"/"+name+".jpg")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	return names
}

// leafFiles lists the regular files under the pictures leaf of
// stateDir, sorted; an absent leaf lists none.
func leafFiles(t *testing.T, stateDir string) []string {
	t.Helper()
	leaf := filepath.Join(stateDir, "pictures")
	var files []string
	err := filepath.WalkDir(leaf, func(p string, d fs.DirEntry, err error) error {
		if p == leaf && err != nil && os.IsNotExist(err) {
			return filepath.SkipAll
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(leaf, p)
		if err != nil {
			return err
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != rel {
			t.Errorf("leaf file %s holds %q (%v), want %q", rel, b, err, rel)
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", leaf, err)
	}
	slices.Sort(files)
	return files
}

// TestRestoreBringsThePicturesBack is picture-backup's third claim: a
// library restore into a fresh state directory leaves the pictures
// leaf holding each file the restored store's rows name, and a restore
// killed between the library copy and the pictures copy ends the same
// once resumed.
func TestRestoreBringsThePicturesBack(t *testing.T) {
	for _, crash := range []string{"", stepLibraryCopied} {
		name := "whole"
		if crash != "" {
			name = "crash at " + crash
		}
		t.Run(name, func(t *testing.T) {
			snap, rels := pictureSnapshot(t, 0xab, 0xcd)
			remote, dir := snapshotRemote(t, snap)
			files := []string{"artist/album/one.flac"}
			writeTree(t, filepath.Join(dir, "library"), files...)
			writeTree(t, filepath.Join(dir, "pictures"), rels...)
			// A remote file the store could never have written stays
			// on the remote.
			writeTree(t, filepath.Join(dir, "pictures"), "evil.html", "ab/notes.txt")
			stateDir := t.TempDir()
			root := t.TempDir()

			if crash == "" {
				if out, err := libraryRestore(t, stateDir, remote, root, false); err != nil {
					t.Fatalf("Restore(): %v\n%s", err, out)
				}
			} else {
				crashChild(t, childRestore{StateDir: stateDir, Snapshot: stampNew, Remote: remote, Library: true, LibraryRoot: root, CrashAt: crash})
				if got := recordState(t, stateDir); got != "library" {
					t.Fatalf("record after the crash %q, want library", got)
				}
				assertTree(t, root, files)
				if got := leafFiles(t, stateDir); len(got) != 0 {
					t.Fatalf("the leaf holds %q after a crash before the pictures copy, want nothing", got)
				}
				if out, err := resume(t, stateDir); err != nil {
					t.Fatalf("resume: %v\n%s", err, out)
				}
			}

			assertTree(t, root, files)
			want := storedNames(t, stateDir)
			if len(want) != 2 {
				t.Fatalf("the restored store names %q, want two pictures", want)
			}
			if got := leafFiles(t, stateDir); !slices.Equal(got, want) {
				t.Errorf("the pictures leaf holds %q, want the rows' %q", got, want)
			}
			info, err := os.Lstat(filepath.Join(stateDir, "pictures"))
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); !info.IsDir() || got != 0o700 {
				t.Errorf("the pictures leaf is %v, want a directory at 0700", info.Mode())
			}
			assertComplete(t, stateDir, completion{incoming: incomingUser, refs: []string{stampNew}})
		})
	}
}

// TestRestorePicturesAbsentOnRemote proves a library restore from a
// remote that holds no pictures/, written before backups carried
// them, finishes and says no picture came back.
func TestRestorePicturesAbsentOnRemote(t *testing.T) {
	remote, files := libraryRemote(t, snapshotFile(t))
	stateDir := t.TempDir()
	root := t.TempDir()
	out, err := libraryRestore(t, stateDir, remote, root, false)
	if err != nil {
		t.Fatalf("Restore(): %v\n%s", err, out)
	}
	assertTree(t, root, files)
	if want := "the remote holds no pictures/"; !strings.Contains(out, want) {
		t.Errorf("Restore printed %q, want it to name %q", out, want)
	}
	assertComplete(t, stateDir, completion{incoming: incomingUser, refs: []string{stampNew}})
}

// TestRestorePicturesLeafRefusals proves the pictures copy refuses a
// leaf that is a symlink, or holds one, which would lead rclone's copy
// out of the leaf.
func TestRestorePicturesLeafRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, leaf string)
		want  string
	}{
		{name: "the leaf a symlink", setup: func(t *testing.T, leaf string) {
			if err := os.Symlink(t.TempDir(), leaf); err != nil {
				t.Fatal(err)
			}
		}, want: "is a symlink"},
		{name: "a symlink in the leaf", setup: func(t *testing.T, leaf string) {
			if err := os.Mkdir(leaf, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(leaf, "ab")); err != nil {
				t.Fatal(err)
			}
		}, want: "is a symlink"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap, rels := pictureSnapshot(t, 0xab)
			remote, dir := snapshotRemote(t, snap)
			writeTree(t, filepath.Join(dir, "library"), "artist/album/one.flac")
			writeTree(t, filepath.Join(dir, "pictures"), rels...)
			stateDir := t.TempDir()
			tt.setup(t, filepath.Join(stateDir, "pictures"))
			out, err := libraryRestore(t, stateDir, remote, t.TempDir(), false)
			if err == nil || !strings.HasPrefix(err.Error(), "restore the pictures: ") || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Restore() = %v, want a pictures error naming %q\n%s", err, tt.want, out)
			}
		})
	}
}

// TestRestorePicturesKeepsALocalFile proves the copy never replaces a
// picture already in the leaf: a file is named by the hash of its
// bytes, so the local copy is the one to trust.
func TestRestorePicturesKeepsALocalFile(t *testing.T) {
	snap, rels := pictureSnapshot(t, 0xab)
	remote, dir := snapshotRemote(t, snap)
	writeTree(t, filepath.Join(dir, "library"), "artist/album/one.flac")
	if err := os.MkdirAll(filepath.Join(dir, "pictures", filepath.Dir(rels[0])), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pictures", rels[0]), []byte("the remote's other bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	leaf := filepath.Join(stateDir, "pictures")
	if err := os.Mkdir(leaf, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTree(t, leaf, rels...)
	if out, err := libraryRestore(t, stateDir, remote, t.TempDir(), false); err != nil {
		t.Fatalf("Restore(): %v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(leaf, rels[0])); got != rels[0] {
		t.Errorf("the local picture holds %q after the restore, want its own %q", got, rels[0])
	}
}
