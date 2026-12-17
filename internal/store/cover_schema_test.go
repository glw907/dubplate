package store

import (
	"context"
	"strings"
	"testing"
)

// TestSchemaCoverHashIsASHA256 proves migration 0014's check on
// albums.cover_hash over fixture album c3c3...: a 32-byte hash and NULL
// are stored, and a hash of any other length is refused.
//
// Mutation: the column carries no length check (the 31-byte hash is
// stored).
func TestSchemaCoverHashIsASHA256(t *testing.T) {
	tests := []struct {
		name, value string
		ok          bool
	}{
		{"a SHA-256", "x'" + strings.Repeat("0b", 32) + "'", true},
		{"no cover", "NULL", true},
		{"31 bytes", "x'" + strings.Repeat("0b", 31) + "'", false},
		{"text", "'cover'", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(),
				`UPDATE albums SET cover_hash = `+tt.value+` WHERE id = x'c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3'`)
			if (err == nil) != tt.ok {
				t.Errorf("set cover_hash to %s: error = %v, want stored: %v", tt.name, err, tt.ok)
			}
		})
	}
}
