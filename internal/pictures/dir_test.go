package pictures

import "testing"

// TestDirNamesTheLeaf: Dir is the leaf Open uses under a state
// directory.
func TestDirNamesTheLeaf(t *testing.T) {
	if got, want := Dir("/var/lib/dubplate"), "/var/lib/dubplate/pictures"; got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}
