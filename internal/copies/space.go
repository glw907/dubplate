package copies

import (
	"fmt"

	"golang.org/x/sys/unix"
)

const (
	// maxCopyBytes is the most one copy may hold, about 4 hours 39 minutes at
	// 256 kbps, the highest rung.
	maxCopyBytes = 512 << 20
	// minFreePercent is the share of the leaf's file system that must be
	// free before an encode starts, since the store is on that volume too.
	// One encode writes at most one copy at the cap a rung, 3 GiB in all,
	// so the floor leaves room for it on a volume over 30 GiB.
	minFreePercent = 10
)

// A space is the size of a file system and the bytes of it free to an
// unprivileged user.
type space struct {
	size, free uint64
}

// underFloor reports whether less than minFreePercent of s is free.
func (s space) underFloor() bool {
	return s.free*100 < s.size*minFreePercent
}

// readSpace returns the space of the file system holding dir.
func readSpace(dir string) (space, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return space{}, fmt.Errorf("statfs %s: %w", dir, err)
	}
	unit := uint64(st.Frsize)
	return space{size: st.Blocks * unit, free: st.Bavail * unit}, nil
}
