package pictures

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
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
		{"open, lost medium", &fs.PathError{Op: "open", Path: "x", Err: syscall.ENODATA}, true},
		{"open, stale mount", &fs.PathError{Op: "open", Path: "x", Err: syscall.ESTALE}, true},
		{"write, failing target", &fs.PathError{Op: "write", Path: "x", Err: syscall.EIO}, false},
		{"write, full target", &fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}, false},
		{"open, no permission", &fs.PathError{Op: "open", Path: "x", Err: syscall.EACCES}, false},
		{"open, too many files", &fs.PathError{Op: "open", Path: "x", Err: syscall.EMFILE}, false},
		{"open, no memory", &fs.PathError{Op: "open", Path: "x", Err: syscall.ENOMEM}, false},
		{"no path", errors.New("other"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDiskFault(tt.err); got != tt.want {
				t.Errorf("isDiskFault(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

// A faultFS answers fault in place of the call op on name.
type faultFS struct {
	fs.FS
	op, name string
	fault    syscall.Errno
}

func (f faultFS) Open(name string) (fs.File, error) {
	if f.op == "open" && name == f.name {
		return nil, &fs.PathError{Op: "open", Path: name, Err: f.fault}
	}
	file, err := f.FS.Open(name)
	if err == nil && f.op == "stat" && name == f.name {
		return faultFile{file, f}, nil
	}
	return file, err
}

func (f faultFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if f.op == "readdir" && name == f.name {
		return nil, &fs.PathError{Op: "readdirent", Path: name, Err: f.fault}
	}
	return fs.ReadDir(f.FS, name)
}

type faultFile struct {
	fs.File
	on faultFS
}

func (f faultFile) Stat() (fs.FileInfo, error) {
	return nil, &fs.PathError{Op: "stat", Path: f.on.name, Err: f.on.fault}
}

// Picture A's folder sorts first, so a fault there that stopped the run
// would leave B uncopied.
func TestCopyTo_DiskFaults(t *testing.T) {
	const fileA, fileB = "aa/" + copyNameA + ".jpg", "bb/" + copyNameB + ".jpg"
	for _, tt := range []struct {
		name, op, on     string
		fault            syscall.Errno
		copied           int
		damaged, missing []string
	}{
		{"a picture that won't open", "open", fileA, syscall.EIO, 1, []string{fileA}, nil},
		{"a picture on a lost medium", "open", fileA, syscall.ENODATA, 1, []string{fileA}, nil},
		{"a picture gone since its folder was read", "open", fileA, syscall.ENOENT, 1, nil, []string{fileA}},
		{"a folder gone since its parent was read", "readdir", "aa", syscall.ENOENT, 1, nil, []string{fileA}},
		{"a picture with a corrupt inode", "stat", fileA, syscall.EUCLEAN, 1, []string{fileA}, nil},
		{"a folder that can't be read", "readdir", "aa", syscall.EBADMSG, 1, []string{"aa"}, []string{fileA}},
		{"no folder can be read", "readdir", ".", syscall.EIO, 0, []string{""}, []string{fileA, fileB}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			from, target := t.TempDir(), filepath.Join(t.TempDir(), "pictures")
			plant(t, filepath.Join(from, fileA), copyBodyA)
			plant(t, filepath.Join(from, fileB), copyBodyB)
			under := func(names []string) []string {
				var paths []string
				for _, name := range names {
					paths = append(paths, filepath.Join(from, name))
				}
				return paths
			}
			src := faultFS{os.DirFS(from), tt.op, tt.on, tt.fault}
			got, err := copyAll(t.Context(), src, from, target, []string{copyNameA, copyNameB})
			if err != nil {
				t.Fatalf("copyAll: %v", err)
			}
			want := CopyReport{Copied: tt.copied, Damaged: under(tt.damaged), Missing: under(tt.missing)}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("copyAll = %+v, want %+v", got, want)
			}
			if tt.copied == 1 {
				body, err := os.ReadFile(filepath.Join(target, fileB))
				if err != nil || string(body) != copyBodyB {
					t.Errorf("the sound picture's copy = %q, %v, want %q", body, err, copyBodyB)
				}
			}
		})
	}
}
