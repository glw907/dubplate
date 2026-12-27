package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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

// pictureBody is the file a seed's picture holds. Its SHA-256 names
// the file, as the store names each one it writes.
func pictureBody(seed byte) []byte {
	return []byte(fmt.Sprintf("picture %02x", seed))
}

// writePictures writes each seed's pictureBody under dir at the leaf
// path its hash names.
func writePictures(t *testing.T, dir string, seeds ...byte) {
	t.Helper()
	for _, s := range seeds {
		sum := sha256.Sum256(pictureBody(s))
		name := hex.EncodeToString(sum[:])
		p := filepath.Join(dir, name[:2], name+".jpg")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, pictureBody(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// pictureSnapshot returns a verified backup copy of a store holding
// incomingUser and a pictures row for each seed, named by the hash of
// its pictureBody, and each row's leaf path, <2 hex>/<hash>.jpg, in
// seed order.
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
			sum := sha256.Sum256(pictureBody(s))
			raw := sum[:]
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
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != strings.TrimSuffix(filepath.Base(rel), ".jpg") {
			t.Errorf("leaf file %s holds %q, whose hash is not its name", rel, b)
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
			snap, _ := pictureSnapshot(t, 0xab, 0xcd)
			remote, dir := snapshotRemote(t, snap)
			files := []string{"artist/album/one.flac"}
			writeTree(t, filepath.Join(dir, "library"), files...)
			writePictures(t, filepath.Join(dir, "pictures"), 0xab, 0xcd)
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
			snap, _ := pictureSnapshot(t, 0xab)
			remote, dir := snapshotRemote(t, snap)
			writeTree(t, filepath.Join(dir, "library"), "artist/album/one.flac")
			writePictures(t, filepath.Join(dir, "pictures"), 0xab)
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
	writePictures(t, leaf, 0xab)
	if out, err := libraryRestore(t, stateDir, remote, t.TempDir(), false); err != nil {
		t.Fatalf("Restore(): %v\n%s", err, out)
	}
	if got, want := readFile(t, filepath.Join(leaf, rels[0])), "picture ab"; got != want {
		t.Errorf("the local picture holds %q after the restore, want its own %q", got, want)
	}
}

// TestRestorePicturesReplacesADamagedLocalFile proves a local picture
// whose bytes no longer hash to its name is removed before the copy,
// so the copy brings the remote's good one in its place.
func TestRestorePicturesReplacesADamagedLocalFile(t *testing.T) {
	snap, rels := pictureSnapshot(t, 0xab)
	remote, dir := snapshotRemote(t, snap)
	writeTree(t, filepath.Join(dir, "library"), "artist/album/one.flac")
	writePictures(t, filepath.Join(dir, "pictures"), 0xab)
	stateDir := t.TempDir()
	leaf := filepath.Join(stateDir, "pictures")
	if err := os.MkdirAll(filepath.Join(leaf, filepath.Dir(rels[0])), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leaf, rels[0]), []byte("decayed bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := libraryRestore(t, stateDir, remote, t.TempDir(), false); err != nil {
		t.Fatalf("Restore(): %v\n%s", err, out)
	}
	if got, want := readFile(t, filepath.Join(leaf, rels[0])), "picture ab"; got != want {
		t.Errorf("the picture holds %q after the restore, want the remote's %q", got, want)
	}
}

// TestRestorePicturesDropsUnverifiedFiles proves the remote's bytes
// are outside input: a file whose bytes do not hash to its name is
// removed after the copy and named in the output, and the file beside
// it that does match stays.
func TestRestorePicturesDropsUnverifiedFiles(t *testing.T) {
	snap, rels := pictureSnapshot(t, 0xab, 0xcd)
	remote, dir := snapshotRemote(t, snap)
	writeTree(t, filepath.Join(dir, "library"), "artist/album/one.flac")
	writePictures(t, filepath.Join(dir, "pictures"), 0xab)
	forged := filepath.Join(dir, "pictures", rels[1])
	if err := os.MkdirAll(filepath.Dir(forged), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(forged, []byte("<script>not the picture</script>"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	out, err := libraryRestore(t, stateDir, remote, t.TempDir(), false)
	if err != nil {
		t.Fatalf("Restore(): %v\n%s", err, out)
	}
	if got, want := leafFiles(t, stateDir), rels[:1]; !slices.Equal(got, want) {
		t.Errorf("the pictures leaf holds %q, want only the verified %q", got, want)
	}
	if want := filepath.Base(rels[1]); !strings.Contains(out, want) || !strings.Contains(out, "the store could not have written it") {
		t.Errorf("Restore printed %q, want it to name the removed %s", out, want)
	}
}

// TestDropUnverified proves the check after the copy leaves only what
// the store could have written, at the store's modes: a file whose
// bytes hash to its name stays at 0600 in a 0700 directory, and a
// forged file, a stray name, a misplaced name, and a symlink to the
// tokens leaf are each removed and named.
func TestDropUnverified(t *testing.T) {
	stateDir := t.TempDir()
	leaf := filepath.Join(stateDir, "pictures")
	writePictures(t, leaf, 0xab)
	sum := sha256.Sum256(pictureBody(0xab))
	name := hex.EncodeToString(sum[:])
	good := name[:2] + "/" + name + ".jpg"
	forged := "cd/" + strings.Repeat("cd", 32) + ".jpg"
	writeTree(t, leaf, forged, "notes.html")
	// The right bytes under the wrong directory are not a name the
	// store writes either.
	other := "00"
	if name[:2] == other {
		other = "01"
	}
	misplaced := other + "/" + name + ".jpg"
	if err := os.MkdirAll(filepath.Join(leaf, other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leaf, misplaced), pictureBody(0xab), 0o644); err != nil {
		t.Fatal(err)
	}
	tokens := filepath.Join(stateDir, "tokens", "discogs")
	if err := os.MkdirAll(filepath.Dir(tokens), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokens, []byte("a token"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := "12/" + strings.Repeat("12", 32) + ".jpg"
	if err := os.MkdirAll(filepath.Join(leaf, "12"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(tokens, filepath.Join(leaf, link)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(leaf, 0o755); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	r := restorer{out: &out, pictures: leaf}
	if err := r.dropUnverified(); err != nil {
		t.Fatalf("dropUnverified(): %v", err)
	}

	var left []string
	err := filepath.WalkDir(leaf, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", p, got, want)
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(leaf, p)
			left = append(left, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{good}; !slices.Equal(left, want) {
		t.Errorf("the leaf holds %q, want only %q", left, want)
	}
	for _, rel := range []string{forged, "notes.html", misplaced, link} {
		if !strings.Contains(out.String(), rel) {
			t.Errorf("the output names no removal of %s:\n%s", rel, out.String())
		}
	}
	if got := readFile(t, tokens); got != "a token" {
		t.Errorf("the tokens file holds %q, want it untouched", got)
	}
}

// TestRunPicturesScrubsTheEnvironment proves a run over the pictures
// leaf hands rclone no RCLONE_* variable but the RCLONE_CONFIG ones,
// which name the remote, and carries the pinned flags, while an
// ordinary run keeps the whole environment.
func TestRunPicturesScrubsTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "rclone")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$DUBPLATE_ARGS_OUT\"\nprintenv > \"$DUBPLATE_ENV_OUT\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	argsOut := filepath.Join(dir, "args")
	envOut := filepath.Join(dir, "env")
	t.Setenv("DUBPLATE_ARGS_OUT", argsOut)
	t.Setenv("DUBPLATE_ENV_OUT", envOut)
	t.Setenv("RCLONE_INCLUDE", "**")
	t.Setenv("RCLONE_FILTER", "+ **")
	t.Setenv("RCLONE_LOCAL_LINKS", "true")
	t.Setenv("RCLONE_CONFIG_LOCAL_COPY_LINKS", "true")
	t.Setenv("RCLONE_CONFIG_LOCAL_NAS_TYPE", "sftp")
	t.Setenv("RCLONE_CONFIG_LOCAL_NAS_HOST", "nas.example")
	t.Setenv("RCLONE_CONFIG_LOCAL_TIME_TYPE", "ctime")
	t.Setenv("RCLONE_CONFIG_LOCAL_GLOBAL.MAX_DELETE", "-1")
	t.Setenv("RCLONE_CONFIG_VAULT_OVERRIDE.LINKS", "true")
	t.Setenv("RCLONE_CONFIG_VAULT_TYPE", "crypt")
	t.Setenv("RCLONE_CONFIG", "/etc/rclone.conf")
	tr := transport{bin: bin}

	if err := tr.runPictures(ctxFor(t), "sync", "/leaf", "remote:pictures"); err != nil {
		t.Fatalf("runPictures(): %v", err)
	}
	env := readFile(t, envOut)
	for _, gone := range []string{"RCLONE_INCLUDE=", "RCLONE_FILTER=", "RCLONE_LOCAL_LINKS=", "RCLONE_CONFIG_LOCAL_COPY_LINKS=",
		"RCLONE_CONFIG_LOCAL_TIME_TYPE=", "RCLONE_CONFIG_LOCAL_GLOBAL.MAX_DELETE=", "RCLONE_CONFIG_VAULT_OVERRIDE.LINKS="} {
		if strings.Contains(env, gone) {
			t.Errorf("a pictures run's environment holds %s", gone)
		}
	}
	for _, kept := range []string{"RCLONE_CONFIG_VAULT_TYPE=crypt", "RCLONE_CONFIG_LOCAL_NAS_TYPE=sftp", "RCLONE_CONFIG_LOCAL_NAS_HOST=nas.example", "RCLONE_CONFIG=/etc/rclone.conf", "DUBPLATE_ENV_OUT="} {
		if !strings.Contains(env, kept) {
			t.Errorf("a pictures run's environment lacks %s", kept)
		}
	}
	args := strings.Split(strings.TrimSpace(readFile(t, argsOut)), "\n")
	want := []string{"sync", "/leaf", "remote:pictures",
		"--include", "/{{[0-9a-f]{2}}}/{{[0-9a-f]{64}}}.jpg",
		"--copy-links=false", "--links=false", "--local-links=false", "--metadata=false"}
	if !slices.Equal(args, want) {
		t.Errorf("a pictures run's args %q, want %q", args, want)
	}

	if err := tr.run(ctxFor(t), nil, "sync", "/library", "remote:library"); err != nil {
		t.Fatalf("run(): %v", err)
	}
	if env := readFile(t, envOut); !strings.Contains(env, "RCLONE_INCLUDE=**") {
		t.Errorf("an ordinary run lost RCLONE_INCLUDE from its environment")
	}
}

// TestCopyPicturesListsScrubbed proves the restore's listing of the
// remote's pictures/ runs under the scrubbed environment too, so an
// RCLONE_EXCLUDE cannot empty it and skip the copy.
func TestCopyPicturesListsScrubbed(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "rclone")
	script := "#!/bin/sh\nif [ \"$1\" = lsjson ]; then printenv > \"$DUBPLATE_ENV_OUT\"; echo '[{\"Name\":\"ab\",\"IsDir\":true,\"Size\":-1}]'; fi\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	envOut := filepath.Join(dir, "env")
	t.Setenv("DUBPLATE_ENV_OUT", envOut)
	t.Setenv("RCLONE_EXCLUDE", "**")
	remote, err := parseRemote("vault:backups")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	r := restorer{out: &out, pictures: filepath.Join(t.TempDir(), "pictures")}
	if err := r.copyPictures(ctxFor(t), transport{bin: bin}, remote); err != nil {
		t.Fatalf("copyPictures(): %v\n%s", err, out.String())
	}
	if env := readFile(t, envOut); env == "" || strings.Contains(env, "RCLONE_EXCLUDE=") {
		t.Errorf("the listing ran with RCLONE_EXCLUDE in its environment, or never ran:\n%s", env)
	}
}
