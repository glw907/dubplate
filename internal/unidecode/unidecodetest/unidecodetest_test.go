package unidecodetest

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestTableFromCachedWheel(t *testing.T) {
	table, err := TableFromCachedWheel()
	if err != nil {
		t.Fatalf("TableFromCachedWheel: %v", err)
	}
	got, ok := table.Lookup('é')
	if !ok || got != "e" {
		t.Fatalf("Lookup(é) = %q, %v, want \"e\", true", got, ok)
	}
}

func TestTableFromCachedWheelMissingCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	table, err := TableFromCachedWheel()
	if table != nil {
		t.Errorf("TableFromCachedWheel with no cache = %v, want a nil table", table)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("TableFromCachedWheel with no cache error = %v, want it to wrap fs.ErrNotExist", err)
	}
	if err != nil && !strings.Contains(err.Error(), "run make unidecode-wheel") {
		t.Errorf("error = %q, want it to name make unidecode-wheel", err)
	}
}
