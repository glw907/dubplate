package pictures

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestOpenChecksTheLeafMode: Open takes an existing pictures leaf only
// at mode 0700 or narrower, since os.Mkdir leaves an existing
// directory's mode as it finds it, and a leaf it creates is 0700.
func TestOpenChecksTheLeafMode(t *testing.T) {
	now := func() time.Time { return time.UnixMicro(1_700_000_000_000_000) }
	tests := []struct {
		name    string
		mode    os.FileMode
		wantErr bool
	}{
		{name: "0700", mode: 0o700},
		{name: "0500", mode: 0o500},
		{name: "0750", mode: 0o750, wantErr: true},
		{name: "0755", mode: 0o755, wantErr: true},
		{name: "0707", mode: 0o707, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := t.TempDir()
			leaf := filepath.Join(stateDir, "pictures")
			if err := os.Mkdir(leaf, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(leaf, tt.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(leaf, 0o700) })
			_, err := Open(stateDir, nil, now)
			if (err != nil) != tt.wantErr {
				t.Errorf("Open() over a %o leaf: error = %v, want an error: %v", tt.mode, err, tt.wantErr)
			}
		})
	}

	t.Run("a created leaf", func(t *testing.T) {
		stateDir := t.TempDir()
		if _, err := Open(stateDir, nil, now); err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		info, err := os.Stat(filepath.Join(stateDir, "pictures"))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o700 {
			t.Errorf("created leaf mode = %o, want 700", got)
		}
	})
}
