//go:build !linux

package volume

import (
	"errors"
	"fmt"
)

// Stat refuses with an error wrapping [errors.ErrUnsupported], carried in
// the result as on Linux.
func Stat(path string) Dir {
	return Dir{Path: path, Err: fmt.Errorf("staging checks are built for Linux only: %w", errors.ErrUnsupported)}
}
