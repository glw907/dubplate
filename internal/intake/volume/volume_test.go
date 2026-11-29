package volume

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
)

// dir builds a Dir that reads cleanly: device 7, mount 40.
func dir(path, resolved string) Dir {
	return Dir{Path: path, resolved: resolved, dev: 7, mountID: 40}
}

// TestSameMount: only a device or mount mismatch is ErrDifferentMounts;
// a mount that could not be learned, or a directory Stat refused, is a
// refusal of another kind, so a report can tell the two apart.
func TestSameMount(t *testing.T) {
	library := dir("/srv/music/library", "/srv/music/library")
	tests := []struct {
		name      string
		root      Dir
		wantNil   bool
		elsewhere bool
	}{
		{"one mount", dir("/srv/music/library/c1", "/srv/music/library/c1"), true, false},
		{"another device", Dir{Path: "/mnt/c1", resolved: "/mnt/c1", dev: 8, mountID: 40}, false, true},
		{"another mount", Dir{Path: "/mnt/c1", resolved: "/mnt/c1", dev: 7, mountID: 41}, false, true},
		{"mount unknown", Dir{Path: "/mnt/c1", resolved: "/mnt/c1", dev: 7, mountID: 40, mountErr: errors.New("statx")}, false, false},
		{"unreadable", Dir{Path: "/mnt/c1", Err: errors.New("stat /mnt/c1: permission denied"), dev: 7, mountID: 40}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SameMount(tt.root, library)
			if (err == nil) != tt.wantNil {
				t.Errorf("SameMount = %v, want nil %t", err, tt.wantNil)
			}
			if got := errors.Is(err, ErrDifferentMounts); got != tt.elsewhere {
				t.Errorf("errors.Is(%v, ErrDifferentMounts) = %t, want %t", err, got, tt.elsewhere)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name     string
		staging  Dir
		library  Dir
		wantNil  bool
		contains []string
	}{
		{
			name:    "all match",
			staging: dir("/srv/music/staging", "/srv/music/staging"),
			library: dir("/srv/music/library", "/srv/music/library"),
			wantNil: true,
		},
		{
			name:     "staging absent",
			staging:  Dir{Path: "/srv/music/staging", Err: fmt.Errorf("stat: %w", fs.ErrNotExist)},
			library:  dir("/srv/music/library", "/srv/music/library"),
			contains: []string{"staging directory /srv/music/staging does not exist"},
		},
		{
			name:     "staging not writable",
			staging:  Dir{Path: "/srv/music/staging", Err: errors.New("write access to /srv/music/staging: read-only file system")},
			library:  dir("/srv/music/library", "/srv/music/library"),
			contains: []string{"staging directory", "/srv/music/staging", "write access"},
		},
		{
			name:     "library root absent",
			staging:  dir("/srv/music/staging", "/srv/music/staging"),
			library:  Dir{Path: "/srv/music/library", Err: fmt.Errorf("stat: %w", fs.ErrNotExist)},
			contains: []string{"library root /srv/music/library does not exist"},
		},
		{
			name:     "library inside staging after symlink resolution",
			staging:  dir("/srv/music/staging", "/srv/music/staging"),
			library:  dir("/srv/music/link", "/srv/music/staging/inner"),
			contains: []string{"nest", "/srv/music/staging", "/srv/music/staging/inner"},
		},
		{
			name:     "staging inside library after symlink resolution",
			staging:  dir("/srv/music/link", "/srv/music/library/stage"),
			library:  dir("/srv/music/library", "/srv/music/library"),
			contains: []string{"nest", "/srv/music/library/stage"},
		},
		{
			name:     "both resolve to one directory",
			staging:  dir("/a", "/srv/music"),
			library:  dir("/b", "/srv/music"),
			contains: []string{"nest"},
		},
		{
			name:    "sibling prefix is not nesting",
			staging: dir("/srv/music/stage", "/srv/music/stage"),
			library: dir("/srv/music/stage-two", "/srv/music/stage-two"),
			wantNil: true,
		},
		{
			name:     "devices differ",
			staging:  dir("/srv/music/staging", "/srv/music/staging"),
			library:  Dir{Path: "/srv/music/library", resolved: "/srv/music/library", dev: 8, mountID: 40},
			contains: []string{"different devices", "device 7", "device 8"},
		},
		{
			name:     "bind mount keeps the device but not the mount",
			staging:  dir("/srv/music/staging", "/srv/music/staging"),
			library:  Dir{Path: "/srv/music/library", resolved: "/srv/music/library", dev: 7, mountID: 41},
			contains: []string{"sit in different mounts", "mount 40", "mount 41"},
		},
		{
			name:     "statx fails",
			staging:  Dir{Path: "/srv/music/staging", resolved: "/srv/music/staging", dev: 7, mountErr: errors.New("statx /srv/music/staging: function not implemented")},
			library:  dir("/srv/music/library", "/srv/music/library"),
			contains: []string{"statx /srv/music/staging", "function not implemented"},
		},
		{
			name:     "mount id unknown even though every other field matches",
			staging:  dir("/srv/music/staging", "/srv/music/staging"),
			library:  Dir{Path: "/srv/music/library", resolved: "/srv/music/library", dev: 7, mountID: 40, mountErr: errors.New("statx /srv/music/library did not return STATX_MNT_ID (mask 0x7ff)")},
			contains: []string{"library root", "STATX_MNT_ID", "0x7ff"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Check(tt.staging, tt.library)
			if tt.wantNil {
				if err != nil {
					t.Fatalf("Check = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("Check = nil, want a refusal")
			}
			for _, s := range tt.contains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("Check = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}
