package store

import (
	"context"
	"testing"
)

// TestSchemaOriginColumns proves migration 0015's checks over its
// fixture's folder-admitted submission 6a6a..., file 6b6b..., album
// 6c6c..., and track 6d6d...: an absolute origin and NULL are stored, and
// a relative origin, one holding a NUL, a job id of the wrong length, and
// a release id of the wrong length are refused.
//
// Mutation: origin_path carries no absolute-path check (the relative
// path is stored).
func TestSchemaOriginColumns(t *testing.T) {
	const (
		sub   = "x'6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a6a'"
		file  = "x'6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b6b'"
		album = "x'6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c6c'"
		track = "x'6d6d6d6d6d6d6d6d6d6d6d6d6d6d6d6d'"
	)
	tests := []struct {
		name, stmt string
		ok         bool
	}{
		{"an absolute origin dir", `UPDATE submissions SET origin_dir = CAST('/srv/x' AS BLOB) WHERE id = ` + sub, true},
		{"no origin dir", `UPDATE submissions SET origin_dir = NULL WHERE id = ` + sub, true},
		{"a relative origin dir", `UPDATE submissions SET origin_dir = CAST('srv/x' AS BLOB) WHERE id = ` + sub, false},
		{"an origin dir with a NUL", `UPDATE submissions SET origin_dir = x'2f7300' WHERE id = ` + sub, false},
		{"a relative origin path", `UPDATE submission_files SET origin_path = CAST('a.flac' AS BLOB) WHERE id = ` + file, false},
		{"a relative album origin", `UPDATE albums SET origin_dir = CAST('x' AS BLOB) WHERE id = ` + album, false},
		{"a relative track origin", `UPDATE tracks SET origin_path = CAST('x.flac' AS BLOB) WHERE id = ` + track, false},
		{"an absolute track origin", `UPDATE tracks SET origin_path = CAST('/x.flac' AS BLOB) WHERE id = ` + track, true},
		{"a short job id", `UPDATE submissions SET job_id = x'6e6e' WHERE id = ` + sub, false},
		{"a short release id", `UPDATE submissions SET requested_release_id = 'abc' WHERE id = ` + sub, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(), tt.stmt)
			if (err == nil) != tt.ok {
				t.Errorf("%s: error = %v, want stored: %v", tt.stmt, err, tt.ok)
			}
		})
	}
}
