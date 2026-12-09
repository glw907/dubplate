// Package gate judges a submission's files: the manifest a member declares,
// the archive it arrives in, and each audio file inside. It is pure Go over
// the standard library and tagio, and imports nothing from the store, so
// the intake cross-compile check can build it for every platform.
package gate

import (
	"errors"
	"fmt"
	"hash/maphash"
	"path"
	"slices"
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

// fileSet is the set of file names a submission declares, for the check
// that no name sits under another's: the library could not store both
// a.flac and a.flac/b.flac, since the second needs a.flac to be a
// directory.
//
// It is keyed by a seeded hash, so [fileSet.underFile] hashes a name once,
// byte by byte, reading the hash at each slash, and compares strings only
// when a hash matches. A map of strings would hash each prefix whole, and a
// name of thousands of slashes would cost the square of its length.
type fileSet struct {
	seed   maphash.Seed
	byHash map[uint64][]string
}

func newFileSet(n int) fileSet {
	return fileSet{seed: maphash.MakeSeed(), byHash: make(map[uint64][]string, n)}
}

func (s fileSet) add(name string) {
	h := maphash.String(s.seed, name)
	s.byHash[h] = append(s.byHash[h], name)
}

func (s fileSet) has(name string) bool {
	return s.holds(maphash.String(s.seed, name), name)
}

func (s fileSet) holds(h uint64, name string) bool {
	return slices.Contains(s.byHash[h], name)
}

// underFile reports whether one of name's directories is a name in s.
func (s fileSet) underFile(name string) bool {
	var h maphash.Hash
	h.SetSeed(s.seed)
	for i := range len(name) {
		if name[i] == '/' && s.holds(h.Sum64(), name[:i]) {
			return true
		}
		_ = h.WriteByte(name[i])
	}
	return false
}
