package unidecode

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// cachedWheelPath returns the workstation's cached wheel, which the
// install tests pass as the wheel file, and fails when it is absent.
func cachedWheelPath(t *testing.T) string {
	t.Helper()
	loadCachedWheel(t)
	path, err := WheelCachePath()
	if err != nil {
		t.Fatalf("locate wheel cache: %v", err)
	}
	return path
}

// denyNetwork returns options whose client reaches a server that fails
// the test on any request, so a call that should never download fails
// instead of opening a connection.
func denyNetwork(t *testing.T) InstallOptions {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected request: this call should reach the network never")
	}))
	t.Cleanup(server.Close)
	client, _ := newTestClient(t, server)
	return InstallOptions{Client: client}
}

// fromFile returns denyNetwork's options set to build from the wheel
// file at path.
func fromFile(t *testing.T, path string) InstallOptions {
	t.Helper()
	opts := denyNetwork(t)
	opts.WheelFile = path
	return opts
}

// fromCache returns fromFile's options for the workstation's cached
// wheel.
func fromCache(t *testing.T) InstallOptions {
	t.Helper()
	return fromFile(t, cachedWheelPath(t))
}

// withGeteuid swaps the package's geteuid seam for f, restoring it at
// cleanup; no test in this package runs in parallel, so the swap is
// safe.
func withGeteuid(t *testing.T, f func() int) {
	t.Helper()
	orig := geteuid
	geteuid = f
	t.Cleanup(func() { geteuid = orig })
}

// foreign is a geteuid that names a uid other than the process's.
func foreign() int { return os.Geteuid() + 1 }

// Load returns the installed table, so its lookup transliterates, and
// refuses a state directory with none as missing.
//
// Mutation: Load returns a nil table with a nil error.
func TestLoad(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := Load(stateDir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load(no table) = %v, want an error wrapping fs.ErrNotExist", err)
	}

	installTestTable(t, stateDir)
	table, err := Load(stateDir)
	if err != nil {
		t.Fatalf("Load(installed) = %v, want nil", err)
	}
	if got, ok := table.Lookup('é'); !ok || got != "e" {
		t.Errorf("Lookup('é') = %q, %v; want \"e\", true", got, ok)
	}
}

// installTestTable installs a valid table into stateDir by running
// [Install] against the cached wheel, never by copying bytes.
func installTestTable(t *testing.T, stateDir string) {
	t.Helper()
	if _, _, err := Install(context.Background(), stateDir, fromCache(t)); err != nil {
		t.Fatalf("install test table into %s: %v", stateDir, err)
	}
}

func TestInstallRefusesAbsentStateDir(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "absent")
	_, _, err := Install(context.Background(), stateDir, denyNetwork(t))
	if err == nil || !strings.Contains(err.Error(), stateDir) {
		t.Fatalf("error = %v, want a refusal naming %s", err, stateDir)
	}
}

// TestInstallRefusesForeignStateDirOwner proves the state
// directory's ownership refusal: a dropped owner check would let this
// pass instead.
func TestInstallRefusesForeignStateDirOwner(t *testing.T) {
	withGeteuid(t, foreign)

	_, _, err := Install(context.Background(), t.TempDir(), denyNetwork(t))
	if err == nil || !strings.Contains(err.Error(), "with the server's environment file loaded") {
		t.Fatalf("error = %v, want a refusal naming the environment-file fix", err)
	}
}

// TestInstallOwnershipChecksPrecedeAlreadyInstalled installs
// a valid table as the real owner, then makes every later ownership
// check see a foreign uid: the refusal must still fire, so the checks
// run before the already-installed check reads the table at all.
func TestInstallOwnershipChecksPrecedeAlreadyInstalled(t *testing.T) {
	stateDir := t.TempDir()
	installTestTable(t, stateDir)

	withGeteuid(t, foreign)
	_, already, err := Install(context.Background(), stateDir, denyNetwork(t))
	if err == nil {
		t.Fatal("error = nil, want a refusal: ownership checks must run before the already-installed check")
	}
	if already {
		t.Error("already = true, want false on a refusal")
	}
}

// TestInstallRefusesForeignLeafOwner proves the leaf's
// ownership refusal apart from the state directory's: geteuid answers
// the state directory's check with the real owner, since the test
// process created it, and only the leaf's check sees a foreign uid.
func TestInstallRefusesForeignLeafOwner(t *testing.T) {
	stateDir := t.TempDir()
	leafPath := filepath.Join(stateDir, "unidecode")
	if err := os.Mkdir(leafPath, 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}

	real := os.Geteuid()
	calls := 0
	withGeteuid(t, func() int {
		calls++
		if calls == 1 {
			return real
		}
		return real + 1
	})

	_, _, err := Install(context.Background(), stateDir, denyNetwork(t))
	if err == nil || !strings.Contains(err.Error(), leafPath) || !strings.Contains(err.Error(), "with the server's environment file loaded") {
		t.Fatalf("error = %v, want a refusal naming %s and the environment-file fix", err, leafPath)
	}
}

func TestInstallRefusesBadLeafShape(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, leafPath string)
		want  string
	}{
		{
			name: "leaf is a file",
			setup: func(t *testing.T, leafPath string) {
				t.Helper()
				if err := os.WriteFile(leafPath, []byte("not a directory"), 0o644); err != nil {
					t.Fatalf("write file at leaf path: %v", err)
				}
			},
			want: "not a directory, want a directory",
		},
		{
			name: "leaf has the wrong mode",
			setup: func(t *testing.T, leafPath string) {
				t.Helper()
				if err := os.Mkdir(leafPath, 0o700); err != nil {
					t.Fatalf("mkdir leaf: %v", err)
				}
			},
			want: "mode 0700, want 0755",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			leafPath := filepath.Join(stateDir, "unidecode")
			tt.setup(t, leafPath)

			_, _, err := Install(context.Background(), stateDir, denyNetwork(t))
			if err == nil {
				t.Fatal("error = nil, want a refusal")
			}
			if !strings.Contains(err.Error(), leafPath) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to name %s and say %q", err, leafPath, tt.want)
			}
		})
	}
}

// TestInstallRefusesUnreadableLeaf proves a leaf whose stat
// fails for a reason other than absence refuses, naming the leaf,
// rather than reading as absent and writing a table beside it.
func TestInstallRefusesUnreadableLeaf(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions, so the leaf's stat cannot be made to fail this way")
	}
	stateDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateDir, "unidecode"), 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}
	if err := os.Chmod(stateDir, 0o000); err != nil {
		t.Fatalf("chmod state directory: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o700) })

	_, _, err := Install(context.Background(), stateDir, denyNetwork(t))
	if err == nil || !strings.Contains(err.Error(), filepath.Join(stateDir, "unidecode")) {
		t.Fatalf("error = %v, want a refusal naming the leaf", err)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error = %v, want it to wrap fs.ErrPermission", err)
	}
}

// TestInstallAlreadyInstalledMakesNoRequest proves the
// idempotent path: one that fetches anyway fails this on the request
// count.
func TestInstallAlreadyInstalledMakesNoRequest(t *testing.T) {
	stateDir := t.TempDir()
	installTestTable(t, stateDir)

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected request when a valid table is already installed")
	}))
	defer server.Close()
	client, rt := newTestClient(t, server)

	path, already, err := Install(context.Background(), stateDir, InstallOptions{Client: client})
	if err != nil {
		t.Fatalf("Install() error = %v, want nil", err)
	}
	if rt.requests != 0 {
		t.Errorf("requests = %d, want 0", rt.requests)
	}
	if !already {
		t.Error("already = false, want true")
	}
	if want := filepath.Join(stateDir, "unidecode", "unidecode-1.4.0.tbl"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

// TestInstallReplacesASymlinkedTable proves the
// already-installed probe refuses a table reached through a symlink,
// even one whose target is a valid table: the install rebuilds it and
// leaves a regular file in the link's place.
func TestInstallReplacesASymlinkedTable(t *testing.T) {
	elsewhere := t.TempDir()
	installTestTable(t, elsewhere)

	stateDir := t.TempDir()
	leafPath := filepath.Join(stateDir, "unidecode")
	if err := os.Mkdir(leafPath, 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}
	path := filepath.Join(leafPath, "unidecode-1.4.0.tbl")
	if err := os.Symlink(filepath.Join(elsewhere, "unidecode", "unidecode-1.4.0.tbl"), path); err != nil {
		t.Fatalf("symlink table: %v", err)
	}

	_, already, err := Install(context.Background(), stateDir, fromCache(t))
	if err != nil {
		t.Fatalf("Install() error = %v, want nil", err)
	}
	if already {
		t.Error("already = true, want an install in the link's place")
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat table: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("table mode = %v, want a regular file in the link's place", info.Mode())
	}
}

// TestInstallRefusesSymlinkedLeaf proves the leaf's shape
// check reads the link itself: a symlink to a directory that would
// pass every check refuses as not a directory, and its target is
// never written.
func TestInstallRefusesSymlinkedLeaf(t *testing.T) {
	target := filepath.Join(t.TempDir(), "real-leaf")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatalf("chmod target: %v", err)
	}
	stateDir := t.TempDir()
	leafPath := filepath.Join(stateDir, "unidecode")
	if err := os.Symlink(target, leafPath); err != nil {
		t.Fatalf("symlink leaf: %v", err)
	}

	_, _, err := Install(context.Background(), stateDir, fromCache(t))
	if err == nil || !strings.Contains(err.Error(), leafPath) || !strings.Contains(err.Error(), "not a directory, want a directory") {
		t.Fatalf("error = %v, want a refusal naming %s as not a directory", err, leafPath)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("link target holds %v after a refused install, want it empty", entries)
	}
}

// TestInstallReplacesInvalidTable proves an invalid table on
// disk is rebuilt and replaced, and the old bytes never survive a
// success.
func TestInstallReplacesInvalidTable(t *testing.T) {
	stateDir := t.TempDir()
	leafPath := filepath.Join(stateDir, "unidecode")
	if err := os.MkdirAll(leafPath, 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}
	path := filepath.Join(leafPath, tableFileName)
	oldBytes := []byte("not a valid table")
	if err := os.WriteFile(path, oldBytes, 0o644); err != nil {
		t.Fatalf("write invalid table: %v", err)
	}

	if _, _, err := Install(context.Background(), stateDir, fromCache(t)); err != nil {
		t.Fatalf("Install() error = %v, want nil", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read table: %v", err)
	}
	if bytes.Equal(got, oldBytes) {
		t.Fatal("table bytes unchanged, want the invalid table replaced")
	}
	if _, err := Parse(got); err != nil {
		t.Fatalf("Parse(written table): %v", err)
	}
}

func TestInstallRefusesBadFromPath(t *testing.T) {
	tests := []struct {
		name string
		from func(t *testing.T) string
	}{
		{"absent", func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing.whl") }},
		{"a directory", func(t *testing.T) string { return t.TempDir() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			from := tt.from(t)

			_, _, err := Install(context.Background(), stateDir, fromFile(t, from))
			if err == nil || !strings.Contains(err.Error(), from) {
				t.Fatalf("error = %v, want a refusal naming %s", err, from)
			}
			if _, statErr := os.Stat(filepath.Join(stateDir, "unidecode")); !errors.Is(statErr, fs.ErrNotExist) {
				t.Errorf("leaf exists after a refused install: %v", statErr)
			}
		})
	}
}

// TestInstallRefusesOversizedFromFile proves the wheel file cap
// refuses before the file is hashed: a cap check that hashed first
// would refuse on checksum instead, which the message check below
// would catch. The file is one byte past the 1 MiB cap.
func TestInstallRefusesOversizedFromFile(t *testing.T) {
	stateDir := t.TempDir()
	fromPath := filepath.Join(t.TempDir(), "oversized.whl")
	f, err := os.Create(fromPath)
	if err != nil {
		t.Fatalf("create scratch file: %v", err)
	}
	if err := f.Truncate(1<<20 + 1); err != nil {
		t.Fatalf("truncate scratch file: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close scratch file: %v", err)
	}

	_, _, err = Install(context.Background(), stateDir, fromFile(t, fromPath))
	if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") || !strings.Contains(err.Error(), fromPath) {
		t.Fatalf("error = %v, want a size refusal naming %s", err, fromPath)
	}
	if _, statErr := os.Stat(filepath.Join(stateDir, "unidecode")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("leaf exists after a refused install: %v", statErr)
	}
}

func TestInstallRefusesWrongFromFile(t *testing.T) {
	stateDir := t.TempDir()
	fromPath := filepath.Join(t.TempDir(), "wrong.whl")
	if err := os.WriteFile(fromPath, []byte("not the pinned wheel"), 0o644); err != nil {
		t.Fatalf("write scratch file: %v", err)
	}

	_, _, err := Install(context.Background(), stateDir, fromFile(t, fromPath))
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") || !strings.Contains(err.Error(), fromPath) {
		t.Fatalf("error = %v, want a checksum refusal naming %s", err, fromPath)
	}
	if !strings.Contains(err.Error(), WheelSHA256) {
		t.Errorf("error = %q, want it to name the pinned sha256 %s", err.Error(), WheelSHA256)
	}
}

// TestInstallDownloadRefusalWrapsErrDownload proves a
// failed download writes nothing and wraps ErrDownload, which the
// command turns into the offline guidance.
func TestInstallDownloadRefusalWrapsErrDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	client, _ := newTestClient(t, server)

	stateDir := t.TempDir()
	_, _, err := Install(context.Background(), stateDir, InstallOptions{Client: client})
	if !errors.Is(err, ErrDownload) {
		t.Fatalf("error = %v, want it to wrap ErrDownload", err)
	}
	if _, statErr := os.Stat(filepath.Join(stateDir, "unidecode")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("leaf exists after a refused download: %v", statErr)
	}
}

// TestInstallFailedDownloadLeavesExistingFileUntouched
// proves a failed download, attempting to replace an invalid table,
// never removes what was already there.
func TestInstallFailedDownloadLeavesExistingFileUntouched(t *testing.T) {
	stateDir := t.TempDir()
	leafPath := filepath.Join(stateDir, "unidecode")
	if err := os.MkdirAll(leafPath, 0o755); err != nil {
		t.Fatalf("mkdir leaf: %v", err)
	}
	path := filepath.Join(leafPath, tableFileName)
	existing := []byte("stale but present")
	if err := os.WriteFile(path, existing, 0o644); err != nil {
		t.Fatalf("write existing table: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	client, _ := newTestClient(t, server)

	_, _, err := Install(context.Background(), stateDir, InstallOptions{Client: client})
	if err == nil {
		t.Fatal("error = nil, want a download refusal")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read table: %v", err)
	}
	if !bytes.Equal(got, existing) {
		t.Error("table bytes changed after a failed download")
	}
}

// TestInstallSuccess proves the success path end to end
// through the network: the leaf's mode is set explicitly rather than
// left to the umask, the table file is 0644, the written table
// round-trips through Parse, and the output names the path and
// version.
func TestInstallSuccess(t *testing.T) {
	wheel := loadCachedWheel(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(wheel)
	}))
	defer server.Close()
	client, rt := newTestClient(t, server)

	stateDir := t.TempDir()

	// This test runs serially (this package runs no test in parallel):
	// a restrictive umask proves the leaf's 0755 mode is set by an
	// explicit os.Chmod, not left to what os.Mkdir produces under the
	// umask in effect.
	oldMask := syscall.Umask(0o027)
	defer syscall.Umask(oldMask)

	gotPath, already, err := Install(context.Background(), stateDir, InstallOptions{Client: client})
	if err != nil {
		t.Fatalf("Install() error = %v, want nil", err)
	}
	if rt.requests != 1 {
		t.Errorf("requests = %d, want 1", rt.requests)
	}

	leafPath := filepath.Join(stateDir, "unidecode")
	leafInfo, err := os.Stat(leafPath)
	if err != nil {
		t.Fatalf("stat leaf: %v", err)
	}
	if mode := leafInfo.Mode().Perm(); mode != 0o755 {
		t.Errorf("leaf mode = %04o, want 0755", mode)
	}

	path := filepath.Join(leafPath, tableFileName)
	tableInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat table: %v", err)
	}
	if mode := tableInfo.Mode().Perm(); mode != 0o644 {
		t.Errorf("table mode = %04o, want 0644", mode)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read table: %v", err)
	}
	if _, err := Parse(data); err != nil {
		t.Errorf("Parse(installed table): %v", err)
	}

	if gotPath != path || already {
		t.Errorf("Install() = %q, %v, want %q, false", gotPath, already, path)
	}
}

// TestInstallCreatesNothingUnderStateDirOnRefusal proves the
// state directory is still empty after each refusal that runs before
// any write.
func TestInstallCreatesNothingUnderStateDirOnRefusal(t *testing.T) {
	tests := []struct {
		name string
		// setup returns the options the row needs.
		setup func(t *testing.T) InstallOptions
	}{
		{"foreign state directory owner", func(t *testing.T) InstallOptions {
			withGeteuid(t, foreign)
			return denyNetwork(t)
		}},
		{"absent wheel file", func(t *testing.T) InstallOptions {
			return fromFile(t, filepath.Join(t.TempDir(), "missing.whl"))
		}},
		{"wheel file that is a directory", func(t *testing.T) InstallOptions {
			return fromFile(t, t.TempDir())
		}},
		{"wheel file that is not the pinned wheel", func(t *testing.T) InstallOptions {
			path := filepath.Join(t.TempDir(), "wrong.whl")
			if err := os.WriteFile(path, []byte("not the pinned wheel"), 0o644); err != nil {
				t.Fatalf("write scratch file: %v", err)
			}
			return fromFile(t, path)
		}},
		{"refused download", func(t *testing.T) InstallOptions {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
			}))
			t.Cleanup(server.Close)
			client, _ := newTestClient(t, server)
			return InstallOptions{Client: client}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			if _, _, err := Install(context.Background(), stateDir, tt.setup(t)); err == nil {
				t.Fatal("error = nil, want a refusal")
			}

			after, err := os.ReadDir(stateDir)
			if err != nil {
				t.Fatalf("ReadDir: %v", err)
			}
			if len(after) != 0 {
				t.Fatalf("state directory listing = %v, want empty", after)
			}
		})
	}
}
