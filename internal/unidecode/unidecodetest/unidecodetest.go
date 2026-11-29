// Package unidecodetest loads the pinned Unidecode table for tests.
//
// A package whose tests load the table runs them with -count=1. The
// cached wheel file sits outside the module, GOPATH, and GOROOT roots,
// so Go's test cache does not track it, and a cached "ok" would survive
// a missing or replaced wheel.
package unidecodetest

import (
	"fmt"
	"os"

	"github.com/glw907/dubplate/internal/unidecode"
)

// TableFromCachedWheel builds and parses a table from the workstation's
// cached wheel (see [unidecode.WheelCachePath]). A failure to read the
// wheel carries the read error and names `make unidecode-wheel`, which
// fills the cache.
func TableFromCachedWheel() (*unidecode.Table, error) {
	path, err := unidecode.WheelCachePath()
	if err != nil {
		return nil, err
	}
	wheel, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read cached wheel at %s: %w; run make unidecode-wheel", path, err)
	}
	data, err := unidecode.Build(wheel)
	if err != nil {
		return nil, fmt.Errorf("build table from cached wheel: %w", err)
	}
	table, err := unidecode.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse built table: %w", err)
	}
	return table, nil
}
