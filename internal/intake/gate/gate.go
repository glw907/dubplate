// Package gate judges a submission's files: the manifest a member declares,
// the archive it arrives in, and each audio file inside. It is pure Go over
// the standard library and tagio, and imports nothing from the store, so
// the intake cross-compile check can build it for every platform.
package gate

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// Unit is what a submission's verdict covers.
type Unit string

const (
	// UnitAlbum judges every file together: one failing track rejects the
	// whole album.
	UnitAlbum Unit = "album"
	// UnitTrack judges each file on its own.
	UnitTrack Unit = "track"
)

// Container is how a submission's files arrive.
type Container string

const (
	// ContainerFiles is loose files, one upload each.
	ContainerFiles Container = "files"
	// ContainerZip is one ZIP archive.
	ContainerZip Container = "zip"
)

// ErrCouldNotRun marks a check the server failed to complete: a read error
// on a staged file, or a tagio error that is no verdict about the file. It
// is never a verdict, because a verdict that blames the file removes its
// bytes. A cancelled context is neither this nor a verdict.
var ErrCouldNotRun = errors.New("the check could not run")

func couldNotRun(op string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrCouldNotRun, op, err)
}

// ValidPath reports whether p is a relative path the library may store: no
// leading slash, no empty, ".", or ".." component, no NUL, no backslash,
// and equal to its own [path.Clean] form. It mirrors the relative-path
// CHECK on the store's path columns and adds the backslash, which SQL
// admits.
func ValidPath(p string) bool {
	if p == "" || p[0] == '/' || strings.ContainsAny(p, "\x00\\") || path.Clean(p) != p {
		return false
	}
	// Clean leaves a lone "." or a leading ".." in place.
	for part := range strings.SplitSeq(p, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

// underFile reports whether one of name's directories is itself a name in
// files. The library could not store both: a.flac/b.flac needs a.flac to
// be a directory, and the file holds that name.
func underFile(name string, files map[string]bool) bool {
	for i := range len(name) {
		if name[i] == '/' && files[name[:i]] {
			return true
		}
	}
	return false
}
