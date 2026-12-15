package store

import (
	"context"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// gateFactsSubmission is migration 0011's fixture submission
// (testdata/fixtures/0011_gate_facts.sql).
const gateFactsSubmission = "x'1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c'"

// TestSchemaOriginalTagsAreAStrictJSONObject proves submission_files'
// original_tags holds only a JSON object written as strict JSON text: a
// JSON5 object, an array, and text that is no JSON at all each fail the
// CHECK, and SQLite's binary JSONB fails the STRICT table's TEXT type.
//
// Mutation: the CHECK keeps only json_type(original_tags) = 'object', so
// the JSON5 object is admitted and the text that is no JSON raises a
// malformed-JSON error, not the CHECK: both subtests fail.
func TestSchemaOriginalTagsAreAStrictJSONObject(t *testing.T) {
	insert := `INSERT INTO submission_files (id, submission_id, rel_path, size, role, original_tags)
		VALUES (?, ` + gateFactsSubmission + `, ?, 1, 'audio', %s)`
	tests := []struct {
		name, value string
		ok          bool
		code        int // the refusal's extended code
	}{
		{name: "a JSON5 object", value: `'{a:1,}'`, code: sqliteCheckCode},
		{name: "a JSONB object", value: `jsonb('{"a":1}')`, code: sqliteDatatypeCode},
		{name: "an array", value: `'["a"]'`, code: sqliteCheckCode},
		{name: "text that is no JSON", value: `'not json'`, code: sqliteCheckCode},
		// hex of 40,000 random bytes is 80,000 characters, past the 65,536 cap.
		{name: "an object past 64 KiB", value: `'{"lyrics":"' || hex(randomblob(40000)) || '"}'`, code: sqliteCheckCode},
		// 20,000 four-byte characters are 80,000 bytes, though length() on
		// text counts 20,000.
		{name: "an object past 64 KiB of four-byte characters", value: `'{"lyrics":"' || replace(hex(zeroblob(20000)), '00', '😀') || '"}'`, code: sqliteCheckCode},
		{name: "a strict object", value: `'{"album":"Dummy","track":1}'`, ok: true},
		{name: "none", value: `NULL`, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(), strings.Replace(insert, "%s", tt.value, 1), id.New(), []byte("t/"+tt.name+".flac"))
			if tt.ok {
				if err != nil {
					t.Fatalf("insert = %v, want it admitted", err)
				}
				return
			}
			if code := sqliteCode(err); code != tt.code {
				t.Errorf("insert = %v, code %d, want refused with %d", err, code, tt.code)
			}
		})
	}
}
