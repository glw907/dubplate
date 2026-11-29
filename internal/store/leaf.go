package store

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// leafDirName is the one directory under the state directory the store
// occupies.
const leafDirName = "store"

// leafDirPerm is the mode every directory in the leaf carries: the leaf
// itself, db/, snapshots/, staging/, and leases/.
const leafDirPerm = 0o700

// lockFilePerm is the mode of store.lock and of every lease file, each
// a sensitive coordination file inside a leafDirPerm directory.
const lockFilePerm = 0o600

// dbFileName is the database file's name inside db/.
const dbFileName = "dubplate.db"

// leaf names every path the store leaf holds.
type leaf struct {
	root              string
	lockPath          string
	dbDir             string
	dbPath            string
	snapshotsDir      string
	stagingDir        string
	leasesDir         string
	restoreIntentPath string
}

// newLeaf returns the leaf rooted at stateDir's "store" subdirectory.
// It builds paths only; it creates nothing.
func newLeaf(stateDir string) leaf {
	root := filepath.Join(stateDir, leafDirName)
	dbDir := filepath.Join(root, "db")
	return leaf{
		root:              root,
		lockPath:          filepath.Join(root, "store.lock"),
		dbDir:             dbDir,
		dbPath:            filepath.Join(dbDir, dbFileName),
		snapshotsDir:      filepath.Join(root, "snapshots"),
		stagingDir:        filepath.Join(root, "staging"),
		leasesDir:         filepath.Join(root, "leases"),
		restoreIntentPath: filepath.Join(root, "restore-intent"),
	}
}

// geteuid reads the effective uid the leaf's owner must match. A test
// replaces it to meet a leaf owned by another user without running as
// one.
var geteuid = os.Geteuid

// create makes l's leaf, store.lock, and its four directories (each
// leafDirPerm), tolerating any of them already existing: a crash can
// stop an earlier create partway, and a second process can race it.
// It refuses, creating nothing, when geteuid() does not own stateDir,
// so a first run as root can never leave a root-owned leaf.
func (l leaf) create(stateDir string) error {
	info, err := os.Stat(stateDir)
	if err != nil {
		return fmt.Errorf("create leaf: stat state directory: %w", err)
	}
	if err := checkOwner(info); err != nil {
		return fmt.Errorf("create leaf: state directory %s: %w", stateDir, err)
	}

	for _, dir := range []string{l.root, l.dbDir, l.snapshotsDir, l.stagingDir, l.leasesDir} {
		if err := os.MkdirAll(dir, leafDirPerm); err != nil {
			return fmt.Errorf("create leaf: make %s: %w", dir, err)
		}
		// MkdirAll is a no-op on a directory that already exists, at
		// whatever mode it already carries, so an explicit chmod is the
		// only way an idempotent retry still guarantees leafDirPerm.
		if err := os.Chmod(dir, leafDirPerm); err != nil {
			return fmt.Errorf("create leaf: chmod %s: %w", dir, err)
		}
	}

	f, err := os.OpenFile(l.lockPath, os.O_CREATE|os.O_RDWR, lockFilePerm)
	if err != nil {
		return fmt.Errorf("create leaf: create %s: %w", l.lockPath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("create leaf: close %s: %w", l.lockPath, err)
	}
	return nil
}

// checkOwner refuses when info's owning uid differs from geteuid(),
// naming the owner and the fix a caller running as the wrong user
// needs: the owner's account with the server's environment file loaded,
// which a bare su shell does not do.
func checkOwner(info fs.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("check owner: no unix stat info for %s", info.Name())
	}
	if int(st.Uid) == geteuid() {
		return nil
	}
	name := ownerName(st.Uid)
	return fmt.Errorf("owned by %s: run the command as %s with the server's environment file loaded", name, name)
}

// checkLeafShape refuses when info, the stat of the leaf at path, is
// not a leafDirPerm directory: a regular file, or a directory at any
// other mode.
func checkLeafShape(info fs.FileInfo, path string) error {
	if !info.IsDir() {
		return fmt.Errorf("leaf %s: not a directory, want a directory at mode %04o", path, leafDirPerm)
	}
	if mode := info.Mode().Perm(); mode != leafDirPerm {
		return fmt.Errorf("leaf %s: mode %04o, want a directory at mode %04o", path, mode, leafDirPerm)
	}
	return nil
}

// ownerName resolves uid to a username, falling back to "uid:<n>" when
// the uid has no passwd entry, the shape [user.LookupId] documents for
// its UnknownUserIdError.
func ownerName(uid uint32) string {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return fmt.Sprintf("uid:%d", uid)
	}
	return u.Username
}

// leafState is what l.stat found.
type leafState struct {
	exists    bool
	complete  bool
	hasLock   bool
	hasLeases bool

	// intent is the leaf's restore-intent record, nil when it has none.
	intent *intentRecord
}

// stat runs the steps every mode takes before the filesystem
// probe: statLeaf's, and then a read of the restore-intent record,
// refusing one it cannot read. Each mode decides what a record it read
// means.
func (l leaf) stat() (leafState, error) {
	ls, err := l.statLeaf()
	if err != nil || !ls.exists {
		return ls, err
	}
	ls.intent, err = l.readIntent()
	return ls, err
}

// statLeaf stats l's leaf and its five names, and checks a present
// leaf's shape and its owner against geteuid(). An absent leaf reports
// exists false and meets no owner check, since there is nothing yet to
// own.
func (l leaf) statLeaf() (leafState, error) {
	info, err := os.Stat(l.root)
	if errors.Is(err, fs.ErrNotExist) {
		return leafState{}, nil
	}
	if err != nil {
		return leafState{}, refusal(StateRefused, "stat %s: %w", l.root, err)
	}
	if err := checkLeafShape(info, l.root); err != nil {
		return leafState{}, refusal(StateRefused, "%w", err)
	}
	if err := checkOwner(info); err != nil {
		return leafState{}, refusal(StateRefused, "leaf %s: %w", l.root, err)
	}

	ls := leafState{exists: true}
	if ls.hasLock, err = pathExists(l.lockPath); err != nil {
		return leafState{}, err
	}
	if ls.hasLeases, err = pathExists(l.leasesDir); err != nil {
		return leafState{}, err
	}
	ls.complete = ls.hasLock && ls.hasLeases
	for _, p := range []string{l.dbDir, l.snapshotsDir, l.stagingDir} {
		ok, err := pathExists(p)
		if err != nil {
			return leafState{}, err
		}
		ls.complete = ls.complete && ok
	}
	return ls, nil
}

// probeAndWarn is probe for a mode that opens the store: it logs the
// FUSE warning to logger rather than returning it.
func (l leaf) probeAndWarn(logger *slog.Logger) error {
	warning, err := l.probe()
	if err != nil {
		return err
	}
	if warning != "" {
		logger.Warn("store filesystem may span hosts", "detail", warning)
	}
	return nil
}

// probe refuses when l sits on a filesystem that spans hosts, and
// returns a warning for FUSE, which may.
func (l leaf) probe() (warning string, err error) {
	target := l.probeTarget()
	verdict, magic, err := probeFilesystem(target)
	if err != nil {
		return "", refusal(StateRefused, "probe filesystem: %w", err)
	}
	switch verdict {
	case fsRefuseMultiHost:
		return "", refusal(StateRefused, "%s is on a filesystem of type %#x that spans hosts; WAL needs every process on one host", target, magic)
	case fsWarnFUSE:
		return fmt.Sprintf("%s is on FUSE (type %#x), which may span hosts; WAL needs every process on one host", target, magic), nil
	}
	return "", nil
}

// clearStaging removes every entry in dir. Only a process holding the
// lock stages a file, so under serve's exclusive lock any entry there
// is a leftover of a copy a crash interrupted.
func clearStaging(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("clear staging: %w", err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("clear staging: %w", err)
		}
	}
	return nil
}

// pathExists reports whether p exists, refusing on any stat error but
// not-exist.
func pathExists(p string) (bool, error) {
	_, err := os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, refusal(StateRefused, "stat %s: %w", p, err)
}
