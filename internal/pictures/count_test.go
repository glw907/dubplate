package pictures

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// TestStoredCountsTheRows: Stored answers how many pictures rows the
// store holds, over none and three.
func TestStoredCountsTheRows(t *testing.T) {
	h := openStore(t)
	if got, err := Stored(t.Context(), h); err != nil || got != 0 {
		t.Fatalf("Stored() over no rows = %d, %v; want 0, nil", got, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, seed := range []byte{1, 2, 3} {
			if _, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at)
VALUES (?, ?, 1, 1, 1, 1)`, id.New(), bytes.Repeat([]byte{seed}, 32)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Stored(t.Context(), h); err != nil || got != 3 {
		t.Errorf("Stored() over three rows = %d, %v; want 3, nil", got, err)
	}
}

// TestDirNamesTheLeaf: Dir is the leaf Open uses under a state
// directory.
func TestDirNamesTheLeaf(t *testing.T) {
	if got, want := Dir("/var/lib/dubplate"), "/var/lib/dubplate/pictures"; got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}
