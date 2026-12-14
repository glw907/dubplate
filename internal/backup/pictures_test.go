package backup_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/backup"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/ops/jobs"
	"github.com/glw907/dubplate/internal/store"
)

// tokenMarker is the value a fixture's tokens/discogs holds, so a
// test can look for it in every argv and every remote file.
const tokenMarker = "discogs-token-marker-6f1e2d3c4b5a"

// pictureHash returns the lowercase hex of a 32-byte hash made of
// seed repeated, and its leaf path, <2 hex>/<hash>.jpg.
func pictureHash(seed byte) (raw []byte, rel string) {
	raw = bytes.Repeat([]byte{seed}, 32)
	name := hex.EncodeToString(raw)
	return raw, name[:2] + "/" + name + ".jpg"
}

// plantPictures inserts one pictures row for each seed and returns
// each row's leaf path, in seed order.
func plantPictures(t *testing.T, h *store.Handle, seeds ...byte) []string {
	t.Helper()
	var rels []string
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, s := range seeds {
			raw, rel := pictureHash(s)
			if _, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at)
VALUES (?, ?, 1500, 1500, 100, 1)`, id.New(), raw); err != nil {
				return err
			}
			rels = append(rels, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant %d pictures: %v", len(seeds), err)
	}
	return rels
}

// seeds returns n distinct hash seeds.
func seeds(n int) []byte {
	s := make([]byte, n)
	for i := range s {
		s[i] = byte(0x10 + i)
	}
	return s
}

// plantTokens writes stateDir's tokens/discogs holding tokenMarker,
// as source-tokens lays the leaf out.
func plantTokens(t *testing.T, stateDir string) {
	t.Helper()
	leaf := filepath.Join(stateDir, "tokens")
	if err := os.Mkdir(leaf, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leaf, "discogs"), []byte("token="+tokenMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// runPicturesBackup runs one backup through a runner over h whose
// pictures leaf is leaf, under the default policy.
func runPicturesBackup(t *testing.T, h *store.Handle, remote, root, leaf string) ops.JobStatus {
	t.Helper()
	r := newRunnerWithPictures(t, h, remote, root, leaf, nil, defaultPolicy)
	st := await(t, r, start(t, r))
	if err := r.Close(); err != nil {
		t.Fatalf("close runner: %v", err)
	}
	return st
}

// indexOf returns the index of the first argv whose subcommand is sub
// and which names arg, or -1.
func indexOf(argvs [][]string, sub, arg string) int {
	return slices.IndexFunc(argvs, func(a []string) bool {
		return len(a) > 0 && a[0] == sub && slices.Contains(a, arg)
	})
}

// TestBackupCarriesThePictures is picture-backup's first claim: a run
// over a real rclone remote carries a walked cover and an uploaded
// photo to pictures/, leaves a file already under a cover's name alone
// and archives nothing, syncs the pictures after the library and before
// the store, and never names or sends the tokens leaf.
func TestBackupCarriesThePictures(t *testing.T) {
	real, err := exec.LookPath("rclone")
	if err != nil {
		t.Fatalf("rclone is a prerequisite of this test: %v", err)
	}
	remote, remoteDir := localRemote(t)
	s := useStandin(t, standinConfig{})
	t.Setenv(standinExecEnv, real)

	stateDir := newStateDir(t)
	h := openWrite(t, stateDir)
	plantTracks(t, h, 1)
	lib := t.TempDir()
	writeTree(t, lib, "artist/one.flac")
	rels := plantPictures(t, h, 0xab, 0xcd)
	cover, photo := rels[0], rels[1]
	leaf := filepath.Join(stateDir, "pictures")
	writeTree(t, leaf, cover, photo)
	plantTokens(t, stateDir)
	// A name the store never writes stays on the server, and an
	// environment that tells rclone to follow links changes nothing.
	// TestRunPicturesScrubsTheEnvironment covers the variables that
	// would also break the run's other steps.
	writeTree(t, leaf, "notes.html")
	t.Setenv("RCLONE_COPY_LINKS", "true")
	t.Setenv("RCLONE_LOCAL_COPY_LINKS", "true")
	t.Setenv("RCLONE_METADATA", "true")
	// The remote already holds a different file under the cover's name,
	// longer than the new one so the sync would see it differ. A name is
	// a hash, so the sync leaves a file already there alone.
	stale := "a different file under the cover's name, left in place"
	if err := os.MkdirAll(filepath.Join(remoteDir, "pictures", filepath.Dir(cover)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remoteDir, "pictures", cover), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}

	st := runPicturesBackup(t, h, remote, lib, leaf)
	wantState(t, st, ops.JobSucceeded, "")

	if got, want := treeFiles(t, filepath.Join(remoteDir, "pictures")), []string{cover, photo}; !slices.Equal(got, want) {
		t.Errorf("remote pictures/ holds %q, want %q", got, want)
	}
	if got := readRemote(t, filepath.Join(remoteDir, "pictures", cover)); got != stale {
		t.Errorf("remote pictures/%s holds %q, want the file already there, %q", cover, got, stale)
	}
	if got := readRemote(t, filepath.Join(remoteDir, "pictures", photo)); got != photo {
		t.Errorf("remote pictures/%s holds %q, want the leaf's %q", photo, got, photo)
	}
	stamps := snapshotStamps(t, remoteDir)
	if len(stamps) != 1 {
		t.Fatalf("snapshots/ holds %q, want one", stamps)
	}
	if got := treeFiles(t, filepath.Join(remoteDir, "archive", stamps[0], "pictures")); len(got) != 0 {
		t.Errorf("archive holds %q for the pictures, want nothing: the sync replaces no file", got)
	}

	argvs := s.invocations(t)
	lib0 := indexOf(argvs, "sync", remote+"/library")
	pics := indexOf(argvs, "sync", remote+"/pictures")
	send := indexOf(argvs, "copyto", remote+"/snapshots/"+stamps[0]+".db")
	if lib0 < 0 || pics < 0 || send < 0 || lib0 >= pics || pics >= send {
		t.Errorf("library sync at %d, pictures sync at %d, store send at %d in %q; want them in that order", lib0, pics, send, argvs)
	}
	if pics >= 0 {
		a := argvs[pics]
		if a[1] != leaf {
			t.Errorf("pictures sync source %q, want the leaf %q", a[1], leaf)
		}
		if !slices.Contains(a, remote+"/archive/"+stamps[0]+"/pictures") {
			t.Errorf("pictures sync %q names no backup directory under the run's archive", a)
		}
		for _, flag := range []string{"--copy-links=false", "--links=false", "--local-links=false", "--metadata=false", "--ignore-existing", "/{{[0-9a-f]{2}}}/{{[0-9a-f]{64}}}.jpg"} {
			if !slices.Contains(a, flag) {
				t.Errorf("pictures sync %q lacks %s", a, flag)
			}
		}
	}
	for _, a := range argvs {
		for _, arg := range a {
			if strings.Contains(arg, "tokens") || strings.Contains(arg, tokenMarker) || arg == stateDir {
				t.Errorf("rclone call %q names %q, which reaches the tokens leaf", a, arg)
			}
		}
	}
	err = filepath.WalkDir(remoteDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if b, err := os.ReadFile(p); err != nil {
			return err
		} else if bytes.Contains(b, []byte(tokenMarker)) {
			t.Errorf("remote file %s carries the token marker", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the remote: %v", err)
	}
}

// TestBackupKeepsRemotePictures is the pictures sync's guard against a
// lost leaf, run through the real rclone: a remote pictures/ that holds a
// picture the leaf lacks makes --max-delete 0 refuse, so the sync exits
// 7 and the remote keeps both files, with nothing archived and no store
// snapshot sent.
func TestBackupKeepsRemotePictures(t *testing.T) {
	real, err := exec.LookPath("rclone")
	if err != nil {
		t.Fatalf("rclone is a prerequisite of this test: %v", err)
	}
	remote, remoteDir := localRemote(t)
	useStandin(t, standinConfig{})
	t.Setenv(standinExecEnv, real)

	stateDir := newStateDir(t)
	h := openWrite(t, stateDir)
	plantTracks(t, h, 1)
	lib := t.TempDir()
	writeTree(t, lib, "artist/one.flac")
	rels := plantPictures(t, h, 0xab)
	leaf := filepath.Join(stateDir, "pictures")
	writeTree(t, leaf, rels[0])
	// The remote holds the leaf's picture and one the leaf has lost, under
	// a name the store would write.
	lost := "ef/" + strings.Repeat("ef", 32) + ".jpg"
	writeTree(t, filepath.Join(remoteDir, "pictures"), rels[0], lost)

	st := runPicturesBackup(t, h, remote, lib, leaf)
	wantState(t, st, ops.JobFailed, "rclone_exit_7")
	if got, want := treeFiles(t, filepath.Join(remoteDir, "pictures")), []string{rels[0], lost}; !slices.Equal(got, want) {
		t.Errorf("remote pictures/ holds %q, want both files", got)
	}
	if got := treeFiles(t, filepath.Join(remoteDir, "archive")); len(got) != 0 {
		t.Errorf("remote archive/ holds %q, want nothing", got)
	}
	if got := treeFiles(t, filepath.Join(remoteDir, "snapshots")); len(got) != 0 {
		t.Errorf("snapshots/ holds %q after a failed sync, want nothing", got)
	}
}

// readRemote returns a local remote's file, or "" when it is absent.
func readRemote(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

// TestPicturesGuard is picture-backup's second claim: with rows in
// pictures, a leaf holding fewer files than the guard fraction of them
// is refused before rclone starts, and a leaf that holds them, or no
// rows and no files, or no leaf at all, runs with no pictures sync.
func TestPicturesGuard(t *testing.T) {
	tests := []struct {
		name     string
		rows     int
		files    int
		strays   int // files under names the store never writes
		noLeaf   bool
		wantCode string
		// wantSync is the --max-delete the pictures sync must carry,
		// or "" when no pictures sync may run.
		wantSync string
	}{
		{name: "ten rows, an empty leaf", rows: 10, files: 0, wantCode: "pictures_short"},
		{name: "ten rows, four files", rows: 10, files: 4, wantCode: "pictures_short"},
		{name: "ten rows, four files and six strays", rows: 10, files: 4, strays: 6, wantCode: "pictures_short"},
		{name: "ten rows, ten files", rows: 10, files: 10, wantSync: "0"},
		{name: "no rows, no files", rows: 0, files: 0},
		{name: "no rows, no leaf", rows: 0, noLeaf: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := useStandin(t, standinConfig{})
			stateDir := newStateDir(t)
			h := openWrite(t, stateDir)
			plantTracks(t, h, 1)
			lib := t.TempDir()
			writeTree(t, lib, "artist/one.flac")
			rels := plantPictures(t, h, seeds(tt.rows)...)
			leaf := filepath.Join(stateDir, "pictures")
			if !tt.noLeaf {
				if err := os.Mkdir(leaf, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for i := range tt.files {
				writeTree(t, leaf, rels[i])
			}
			for i := range tt.strays {
				writeTree(t, leaf, fmt.Sprintf("ab/stray-%d.jpg.partial", i))
			}
			remote := "teststand:" + t.TempDir()

			st := runPicturesBackup(t, h, remote, lib, leaf)
			if tt.wantCode != "" {
				wantState(t, st, ops.JobFailed, tt.wantCode)
				for _, want := range []string{strconv.Itoa(tt.files) + " files", strconv.Itoa(tt.rows) + " pictures"} {
					if !strings.Contains(st.FailureMessage, want) {
						t.Errorf("refusal %q, want it to name %q", st.FailureMessage, want)
					}
				}
				if argvs := s.invocations(t); len(argvs) != 0 {
					t.Errorf("the stand-in saw %q, want no call", argvs)
				}
				return
			}
			wantState(t, st, ops.JobSucceeded, "")
			argvs := s.invocations(t)
			i := indexOf(argvs, "sync", remote+"/pictures")
			switch {
			case tt.wantSync == "" && i >= 0:
				t.Errorf("pictures sync %q ran over no rows and no files, want none", argvs[i])
			case tt.wantSync != "" && i < 0:
				t.Errorf("no pictures sync in %q, want one", argvs)
			case tt.wantSync != "":
				a := argvs[i]
				if j := slices.Index(a, "--max-delete"); j < 0 || j+1 >= len(a) || a[j+1] != tt.wantSync {
					t.Errorf("pictures sync %q, want --max-delete %s", a, tt.wantSync)
				}
			}
		})
	}
}

// TestPicturesLeafRefusals proves a run refuses a pictures leaf it
// cannot trust before rclone starts: an absent leaf while rows name
// pictures, a leaf that is a symlink or holds one, either of which
// could lead the sync to the rest of the state directory, and a leaf
// that is a file.
func TestPicturesLeafRefusals(t *testing.T) {
	tests := []struct {
		name     string
		rows     int
		setup    func(t *testing.T, stateDir, leaf string)
		wantCode string
	}{
		{name: "absent with rows", rows: 2, setup: func(*testing.T, string, string) {}, wantCode: "pictures_missing"},
		{name: "a symlink to the state directory", rows: 0, setup: func(t *testing.T, stateDir, leaf string) {
			if err := os.Symlink(stateDir, leaf); err != nil {
				t.Fatal(err)
			}
		}, wantCode: "pictures_unreadable"},
		{name: "a symlink in the leaf", rows: 0, setup: func(t *testing.T, stateDir, leaf string) {
			if err := os.MkdirAll(filepath.Join(leaf, "ab"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(stateDir, "tokens", "discogs"), filepath.Join(leaf, "ab", "link.jpg")); err != nil {
				t.Fatal(err)
			}
		}, wantCode: "pictures_unreadable"},
		{name: "a file", rows: 0, setup: func(t *testing.T, _, leaf string) {
			if err := os.WriteFile(leaf, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, wantCode: "pictures_unreadable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := useStandin(t, standinConfig{})
			stateDir := newStateDir(t)
			h := openWrite(t, stateDir)
			plantTracks(t, h, 1)
			lib := t.TempDir()
			writeTree(t, lib, "artist/one.flac")
			plantPictures(t, h, seeds(tt.rows)...)
			leaf := filepath.Join(stateDir, "pictures")
			tt.setup(t, stateDir, leaf)

			st := runPicturesBackup(t, h, "teststand:"+t.TempDir(), lib, leaf)
			wantState(t, st, ops.JobFailed, tt.wantCode)
			if argvs := s.invocations(t); len(argvs) != 0 {
				t.Errorf("the stand-in saw %q, want no call", argvs)
			}
		})
	}
}

// newRunnerWithPictures opens a production runner over h with backup
// on under policy and leaf as its pictures leaf, closed at cleanup
// before h.
func newRunnerWithPictures(t *testing.T, h *store.Handle, remote, root, leaf string, logs *syncBuffer, policy backup.Policy) *jobs.Runner {
	t.Helper()
	return openRunner(t, h, jobs.BackupConfig{
		Enabled: true, Remote: remote, LibraryRoot: root, PicturesDir: leaf,
		Policy: policyReader(policy),
	}, logs)
}
