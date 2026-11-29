package backup

import (
	"fmt"
	"path"
	"strings"
)

// A remotePath is a backup destination as rclone names it: a configured
// remote's name and a path under that remote.
type remotePath struct {
	name string
	path string
}

// parseRemote parses s as name:path, splitting at the first colon.
// The name must be one or more ASCII letters, digits, and underscores.
// It refuses a value with no colon, which rclone would read as a local
// path. The path may be empty, which rclone reads as the remote's
// root.
func parseRemote(s string) (remotePath, error) {
	name, p, ok := strings.Cut(s, ":")
	if !ok {
		return remotePath{}, fmt.Errorf("backup remote %q: no colon: want name:path", s)
	}
	if name == "" || strings.ContainsFunc(name, notNameRune) {
		return remotePath{}, fmt.Errorf("backup remote %q: name %q is not ASCII letters, digits, and underscores", s, name)
	}
	return remotePath{name: name, path: p}, nil
}

// join returns the destination sub names under r. It joins the path
// part with [path.Join], never by concatenation, so an empty path gives
// name:sub rather than name:/sub, which rclone reads from the backend's
// root.
func (r remotePath) join(sub string) string {
	return r.name + ":" + path.Join(r.path, sub)
}

// notNameRune reports whether c falls outside rclone's remote-name
// alphabet: ASCII letters, digits, and underscores.
func notNameRune(c rune) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
		return false
	}
	return true
}
