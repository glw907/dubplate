package pictures

import "path/filepath"

// Dir returns the pictures leaf under stateDir, the one directory a
// snapshot copies out of the state directory.
func Dir(stateDir string) string {
	return filepath.Join(stateDir, leafName)
}
