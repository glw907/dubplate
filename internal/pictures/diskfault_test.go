package pictures

import (
	"errors"
	"io/fs"
	"syscall"
	"testing"
)

func TestIsDiskFault(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"open, bad sector", &fs.PathError{Op: "open", Path: "x", Err: syscall.EIO}, true},
		{"stat, corrupt inode", &fs.PathError{Op: "stat", Path: "x", Err: syscall.EUCLEAN}, true},
		{"read, failed checksum", &fs.PathError{Op: "read", Path: "x", Err: syscall.EBADMSG}, true},
		{"write, failing target", &fs.PathError{Op: "write", Path: "x", Err: syscall.EIO}, false},
		{"write, full target", &fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}, false},
		{"open, no permission", &fs.PathError{Op: "open", Path: "x", Err: syscall.EACCES}, false},
		{"open, too many files", &fs.PathError{Op: "open", Path: "x", Err: syscall.EMFILE}, false},
		{"no path", errors.New("other"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDiskFault(tt.err); got != tt.want {
				t.Errorf("isDiskFault(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
