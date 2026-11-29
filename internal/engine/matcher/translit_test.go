package matcher

import (
	"strings"
	"testing"
)

// testTransliterate is the pinned Unidecode table's lookup, which
// TestMain loads before any test runs.
var testTransliterate func(rune) (string, bool)

// testTunables returns DefaultTunables with testTransliterate installed,
// the configuration every scoring test runs under.
func testTunables() Tunables {
	tun := DefaultTunables()
	tun.Transliterate = testTransliterate
	return tun
}

func TestTransliterate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty string", input: "", want: ""},
		{name: "already ascii", input: "hello", want: "hello"},
		{name: "cafe with e-acute (U+00E9)", input: "caf" + string(rune(0xe9)), want: "cafe"},
		{
			name:  "an unmapped codepoint contributes nothing",
			input: "a" + string(rune(0x241)) + "b",
			want:  "ab",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := transliterate(testTransliterate, tt.input); got != tt.want {
				t.Errorf("transliterate(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestTransliterateNilLookupPanics proves that scoring under a Tunables
// with no transliterator panics naming the field, rather than falling
// back to ASCII-only stripping.
func TestTransliterateNilLookupPanics(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected transliterate to panic with a nil lookup")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "Tunables.Transliterate") {
			t.Errorf("panic value %v does not name Tunables.Transliterate", r)
		}
	}()
	transliterate(nil, "abc")
}
