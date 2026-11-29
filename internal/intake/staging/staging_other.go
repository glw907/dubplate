//go:build !linux

package staging

import (
	"errors"
	"fmt"
)

// Read refuses with an error wrapping [errors.ErrUnsupported], carried in
// the result as on Linux.
func Read(path string) Dir {
	return Dir{Path: path, Err: fmt.Errorf("staging checks are built for Linux only: %w", errors.ErrUnsupported)}
}
