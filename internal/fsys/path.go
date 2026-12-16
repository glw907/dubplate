package fsys

import (
	"path"
	"strings"
)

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

// oneComponent reports whether name is one path component: not empty,
// ".", or "..", and holding no slash or NUL.
func oneComponent(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}
