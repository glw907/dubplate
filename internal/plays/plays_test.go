package plays

import (
	"strings"
	"testing"
)

// TestCleanPlayer proves a client's name is kept as valid text with no
// control or bidirectional formatting character, cut to 64 runes.
// Fixture state: none; each row is a name a client might send.
func TestCleanPlayer(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"a plain name", "Amperfy", "Amperfy"},
		{"spaces trimmed", "  Feishin  ", "Feishin"},
		{"a newline and a tab dropped", "Sub\nson\tic", "Subsonic"},
		{"a right-to-left override dropped", "evil\u202Egnp.exe", "evilgnp.exe"},
		{"invalid UTF-8 dropped", "Sym\xfffonium", "Symfonium"},
		{"cut to 64 runes", strings.Repeat("é", 70), strings.Repeat("é", 64)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanPlayer(tt.in); got != tt.want {
				t.Errorf("cleanPlayer(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
