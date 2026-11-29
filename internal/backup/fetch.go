package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/store"
)

// latestSnapshot names, in place of a stamp, the newest snapshot on the
// remote.
const latestSnapshot = "latest"

// A source is the remote a restore reads its store and its library
// from, through a transport whose child inherits the restore's store
// lock.
type source struct {
	t      transport
	remote remotePath
}

// A snapshot is one object under the remote's snapshots/: the stamp it
// is named by, and its size in bytes, -1 when the backend reports
// none.
type snapshot struct {
	stamp string
	size  int64
}

// resolve decides which snapshot a restore reads from want, a stamp or
// [latestSnapshot]. It refuses a stamp that does not parse before any
// rclone run, and otherwise decides from snapshots/'s listing alone,
// as [pickSnapshot] does: a copyto of a missing object ends on an
// error that names no path.
func (s source) resolve(ctx context.Context, want string, older bool) (snapshot, error) {
	if want != latestSnapshot {
		if _, err := store.ParseStamp(want); err != nil {
			return snapshot{}, fmt.Errorf("restore snapshot: %w", err)
		}
	}
	dir := s.remote.join("snapshots")
	entries, err := s.t.list(ctx, dir, false)
	if err != nil {
		return snapshot{}, err
	}
	return pickSnapshot(entries, dir, want, older)
}

// pickSnapshot picks want from entries, the listing of the remote path
// dir. The latest snapshot is the greatest stamp among the names that
// parse as <stamp>.db, whatever order the listing gives: stamps sort
// lexicographically in time order. It refuses a stamp the listing
// lacks, naming its remote path; latest on a listing with no
// snapshot, naming dir; and a stamp older than the latest unless older
// is set, naming the latest.
func pickSnapshot(entries []remoteEntry, dir, want string, older bool) (snapshot, error) {
	sizes := make(map[string]int64)
	var latest string
	for _, e := range entries {
		stamp, ok := e.snapshotStamp()
		if !ok {
			continue
		}
		sizes[stamp] = e.Size
		latest = max(latest, stamp)
	}

	if want == latestSnapshot {
		if latest == "" {
			return snapshot{}, fmt.Errorf("no snapshot under %s", dir)
		}
		return snapshot{stamp: latest, size: sizes[latest]}, nil
	}
	size, ok := sizes[want]
	if !ok {
		return snapshot{}, fmt.Errorf("no snapshot %s/%s.db in the remote's listing", dir, want)
	}
	if want != latest && !older {
		return snapshot{}, fmt.Errorf("snapshot %s is not the latest snapshot %s: restore an older snapshot with --older", want, latest)
	}
	return snapshot{stamp: want, size: size}, nil
}

// fetch copies snap from the remote into sess's stage and sets the
// stage's mode to 0600. It first checks staging/ has room for snap,
// skipping the check with a line to out when the backend reports no
// size.
//
// copyto downloads to a temporary file and renames it into place, so
// the stage is a new file at whatever mode the umask leaves (0644
// under 022), and a stage created beforehand would be replaced; the
// chmod, not a pre-created file, is what makes the stage private. The
// leaf's directories are 0700, so nothing reads it in between. The
// fetch then seals the stage with [store.RestoreSession.SealStage]. A
// failed or canceled fetch removes the stage.
func (s source) fetch(ctx context.Context, sess *store.RestoreSession, out io.Writer, snap snapshot) error {
	src := s.remote.join("snapshots/" + snap.stamp + ".db")
	if snap.size < 0 {
		if _, err := fmt.Fprintf(out, "skipping the store free-space check: %s reports no size\n", src); err != nil {
			return fmt.Errorf("fetch %s: %w", src, err)
		}
	} else if err := sess.CheckSpace(snap.size); err != nil {
		return fmt.Errorf("fetch %s: %w", src, err)
	}

	stage := sess.StagePath()
	if err := s.t.run(ctx, nil, "copyto", src, stage); err != nil {
		return errors.Join(fmt.Errorf("fetch %s: %w", src, codeErr(err)), removeStage(stage))
	}
	if err := sess.SealStage(); err != nil {
		return errors.Join(fmt.Errorf("fetch %s: %w", src, err), removeStage(stage))
	}
	return nil
}

// removeStage removes the stage a fetch left, if any.
func removeStage(stage string) error {
	if err := os.Remove(stage); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove stage: %w", err)
	}
	return nil
}

// A treeSize is rclone size --json's measure of a remote tree. Bytes
// is a floor: some backends do not always report a file's size, and
// rclone counts each such file as empty and in Sizeless.
type treeSize struct {
	Count    int64 `json:"count"`
	Bytes    int64 `json:"bytes"`
	Sizeless int64 `json:"sizeless"`
}

// librarySize measures the remote's library/. rclone exits 3 on an
// absent directory, so a caller lists the remote's root first.
func (s source) librarySize(ctx context.Context) (treeSize, error) {
	dir := s.remote.join("library")
	var stdout bytes.Buffer
	if err := s.t.run(ctx, &stdout, "size", "--json", dir); err != nil {
		return treeSize{}, fmt.Errorf("measure %s: %w", dir, err)
	}
	size, err := parseTreeSize(stdout.Bytes())
	if err != nil {
		return treeSize{}, fmt.Errorf("measure %s: %w", dir, err)
	}
	return size, nil
}

// checkRemoteLibrary checks the remote library and the library root
// before the fetch. It refuses a remote with no library/, and a library
// root whose file system lacks room for the remote tree's bytes, a
// floor since a backend may report no size for a file. It prints the
// root, whether it is a mount point, and the free space it read, since
// an unmounted mount point is an empty directory no check can tell from
// a root on its parent's file system.
func (s source) checkRemoteLibrary(ctx context.Context, root string, out io.Writer) error {
	dirs, err := s.t.list(ctx, s.remote.join(""), true)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(dirs, func(e remoteEntry) bool { return e.IsDir && e.Name == "library" }) {
		return fmt.Errorf("restore the library: the remote holds no %s", s.remote.join("library"))
	}
	size, err := s.librarySize(ctx)
	if err != nil {
		return err
	}
	free, err := fsys.FreeBytes(root)
	if err != nil {
		return fmt.Errorf("restore the library: %w", err)
	}
	mount, err := fsys.MountPoint(root)
	if err != nil {
		return fmt.Errorf("restore the library: %w", err)
	}
	kind := "not a mount point"
	if mount {
		kind = "a mount point"
	}
	if _, err := fmt.Fprintf(out, "library root %s is %s: %d bytes free; the remote's library/ holds at least %d bytes in %d files, %d of them without a size\n",
		root, kind, free, size.Bytes, size.Count, size.Sizeless); err != nil {
		return fmt.Errorf("restore: write output: %w", err)
	}
	if free < uint64(max(size.Bytes, 0)) {
		return fmt.Errorf("restore the library: free space on %s: %d bytes free, need %d", root, free, size.Bytes)
	}
	return nil
}

// parseTreeSize parses rclone size --json's output.
func parseTreeSize(b []byte) (treeSize, error) {
	var size treeSize
	if err := json.Unmarshal(b, &size); err != nil {
		return treeSize{}, fmt.Errorf("parse rclone size: %w", err)
	}
	return size, nil
}

// remoteWarning returns a warning naming both remotes when configured,
// the remote a restore reads, is not referenced, the remote the backup
// reference names, as rclone reads each; it returns "" when they
// agree or referenced is empty. Before the store carries an identity,
// a differing remote is the one sign that a snapshot may belong to
// another store.
func remoteWarning(configured remotePath, referenced string) string {
	if referenced == "" {
		return ""
	}
	if ref, err := parseRemote(referenced); err == nil && ref.join("") == configured.join("") {
		return ""
	}
	return fmt.Sprintf("warning: restoring from %s, but the backup reference names %s", configured.join(""), referenced)
}
