package unidecode

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"syscall"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/fsys"
)

// installVerb is the command the installer's refusals and [DoctorRows]
// name as the fix for a missing or invalid table.
const installVerb = "unidecode install"

// leafName is the one directory under the state directory that the
// installed table lives in.
const leafName = "unidecode"

// leafPerm and tablePerm are the leaf's and the table file's modes:
// world-readable, since the table is public data whose integrity comes
// from its checksum at every load, never from its mode.
const (
	leafPerm  = 0o755
	tablePerm = 0o644
)

// InstallOptions carries what [Install] takes from its caller.
type InstallOptions struct {
	// WheelFile, when set, names a local copy of the pinned wheel to
	// build from instead of downloading it.
	WheelFile string

	// Client downloads the pinned wheel when WheelFile is empty. Its
	// Timeout bounds the download.
	Client *http.Client
}

// ErrDownload reports that [Install] could not download the pinned
// wheel, so a caller can offer the offline route through
// [InstallOptions.WheelFile].
var ErrDownload = errors.New("download wheel")

// geteuid reads the effective uid that the state directory's and the
// leaf's owners must match. A test swaps it to drive the refusals.
var geteuid = os.Geteuid

// maxTableSize bounds how much of an installed table checkInstalled
// reads, well above the 255,458 bytes the pinned wheel builds.
const maxTableSize = 1 << 20 // 1 MiB

// errTableTooLarge reports that an installed table exceeded
// maxTableSize.
var errTableTooLarge = errors.New("table exceeds maximum size")

func leafPath(stateDir string) string {
	return filepath.Join(stateDir, leafName)
}

// tablePath returns the table file that [Install] writes and
// [DoctorRows] reads, under stateDir's unidecode leaf.
func tablePath(stateDir string) string {
	return filepath.Join(leafPath(stateDir), tableFileName)
}

// checkInstalled reports whether stateDir holds a table [Load] would
// return.
func checkInstalled(stateDir string) error {
	_, err := Load(stateDir)
	return err
}

// Load reads the table [Install] wrote under stateDir. It refuses
// unless stateDir's unidecode leaf is a directory, not a symlink,
// holding a table that is a regular file, not a symlink, that reads
// within maxTableSize and verifies through [Parse]. A missing file,
// leaf, or state directory satisfies errors.Is(err, fs.ErrNotExist).
// It never touches the network and creates nothing.
func Load(stateDir string) (*Table, error) {
	leaf := leafPath(stateDir)
	leafInfo, err := os.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if !leafInfo.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", leaf)
	}

	// The type check reads the open descriptor, so it and the read meet
	// one file. O_NOFOLLOW refuses a symlink at the open, and O_NONBLOCK
	// keeps a FIFO with no writer from blocking it.
	path := tablePath(stateDir)
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := readCapped(f, maxTableSize, errTableTooLarge)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	table, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return table, nil
}

// Install builds the pinned table into stateDir's unidecode leaf and
// returns the table's path. already reports that a valid table was
// there before the call, which then wrote nothing. The wheel comes
// from opts.WheelFile when it is set, and from the pinned URL over
// opts.Client otherwise; a failed download wraps [ErrDownload].
//
// Every refusal below writes nothing: stateDir absent or owned by
// another user, and a leaf that exists but is not a directory of mode
// 0755 owned by the effective user (a symlink is not a directory). Only
// past those does Install check whether a valid table is already
// installed, so a run as another user against a valid table still
// refuses. Otherwise it obtains the wheel, builds the table, creates
// the leaf, and writes the table atomically, reading it back through
// [Parse] before it reports success.
func Install(ctx context.Context, stateDir string, opts InstallOptions) (path string, already bool, err error) {
	stateInfo, err := os.Stat(stateDir)
	if err != nil {
		return "", false, fmt.Errorf("state directory %s: %w", stateDir, err)
	}
	if err := checkOwner(stateInfo, stateDir); err != nil {
		return "", false, err
	}

	leaf := leafPath(stateDir)
	leafExists, err := checkLeaf(leaf)
	if err != nil {
		return "", false, err
	}

	path = tablePath(stateDir)
	if checkInstalled(stateDir) == nil {
		return path, true, nil
	}

	table, err := obtainTable(ctx, opts)
	if err != nil {
		return "", false, err
	}

	if !leafExists {
		// Mkdir's mode is masked by the umask, so the chmod sets it exactly.
		if err := os.Mkdir(leaf, leafPerm); err != nil {
			return "", false, fmt.Errorf("create leaf %s: %w", leaf, err)
		}
		if err := os.Chmod(leaf, leafPerm); err != nil {
			return "", false, fmt.Errorf("chmod leaf %s: %w", leaf, err)
		}
	}
	if err := atomicfile.WriteFile(path, table, tablePerm); err != nil {
		return "", false, fmt.Errorf("write table %s: %w", path, err)
	}

	if err := checkInstalled(stateDir); err != nil {
		return "", false, fmt.Errorf("verify written table: %w", err)
	}
	return path, false, nil
}

// obtainTable builds the table from opts.WheelFile when it is set, or
// from the pinned wheel downloaded over opts.Client otherwise.
func obtainTable(ctx context.Context, opts InstallOptions) ([]byte, error) {
	var wheel []byte
	var err error
	if opts.WheelFile == "" {
		if wheel, err = FetchWheel(ctx, opts.Client); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrDownload, err)
		}
	} else if wheel, err = readWheelFile(opts.WheelFile); err != nil {
		return nil, fmt.Errorf("wheel file %s: %w", opts.WheelFile, err)
	}
	return Build(wheel)
}

// readWheelFile reads path as an offline wheel through [ReadWheel],
// which caps the read and checks the checksum.
func readWheelFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("is a directory, want a file")
	}
	return ReadWheel(f)
}

// checkLeaf reports whether the leaf at path exists, refusing one
// that fails its shape or owner check. It reads the leaf itself, never
// a symlink's target, so a symlink refuses as not a directory.
func checkLeaf(path string) (exists bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("leaf %s: %w", path, err)
	}
	if err := validateLeafShape(info, path); err != nil {
		return false, err
	}
	if err := checkOwner(info, path); err != nil {
		return false, err
	}
	return true, nil
}

// checkOwner refuses when info's owning uid differs from geteuid(),
// naming the owner and the environment-file fix: the table is written
// into a directory the server's user owns, so another user's run would
// leave a table the server cannot replace.
func checkOwner(info fs.FileInfo, path string) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%s: cannot determine its owner", path)
	}
	if int(st.Uid) == geteuid() {
		return nil
	}
	name := fsys.OwnerName(st.Uid)
	return fmt.Errorf("%s owned by %s: run dubplate-server %s as %s with the server's environment file loaded",
		path, name, installVerb, name)
}

// validateLeafShape refuses when info, the leaf's stat, is not a
// directory of mode leafPerm: a regular file at path, or a directory at
// any other mode.
func validateLeafShape(info fs.FileInfo, path string) error {
	if !info.IsDir() {
		return fmt.Errorf("leaf %s: not a directory, want a directory: remove it and rerun dubplate-server %s",
			path, installVerb)
	}
	if mode := info.Mode().Perm(); mode != leafPerm {
		return fmt.Errorf("leaf %s: mode %04o, want %04o: fix its mode and rerun dubplate-server %s",
			path, mode, leafPerm, installVerb)
	}
	return nil
}
