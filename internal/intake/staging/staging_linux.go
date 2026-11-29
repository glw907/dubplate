package staging

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Read stats path and reports its device and mount. A failure is
// carried in the result for [Check] to word, not returned.
func Read(path string) Dir {
	d := Dir{Path: path}

	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		d.Err = fmt.Errorf("stat %s: %w", path, err)
		return d
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		d.Err = fmt.Errorf("%s is not a directory", path)
		return d
	}
	if err := unix.Access(path, unix.W_OK); err != nil {
		d.Err = fmt.Errorf("write access to %s: %w", path, err)
		return d
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		d.Err = fmt.Errorf("resolve %s: %w", path, err)
		return d
	}
	d.resolved = resolved
	d.dev = uint64(st.Dev)

	var stx unix.Statx_t
	switch err := unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_MNT_ID, &stx); {
	case err != nil:
		d.mountErr = fmt.Errorf("statx %s: %w", path, err)
	case stx.Mask&unix.STATX_MNT_ID == 0:
		d.mountErr = fmt.Errorf("statx %s did not return STATX_MNT_ID (mask %#x)", path, stx.Mask)
	default:
		d.mountID = stx.Mnt_id
	}
	return d
}
