package catalog

import "testing"

// TestSortKey holds the folded key to literals: a sort name wins over the
// name, a rune the table maps becomes its ASCII, one it does not stays,
// and white space folds to single spaces.
func TestSortKey(t *testing.T) {
	lookup := func(r rune) (string, bool) {
		ascii, ok := map[rune]string{'ö': "o", 'Ø': "O"}[r]
		return ascii, ok
	}
	tests := []struct {
		name, sortName string
		translit       func(rune) (string, bool)
		want           string
	}{
		{"Probe Band", "Band, Probe", lookup, "band, probe"},
		{"Björk", "", lookup, "bjork"},
		{"Mø", "Ø, M", lookup, "o, m"},
		{"プローブ", "", lookup, "プローブ"},
		{"  The   Cure ", "", lookup, "the cure"},
		{"Björk", "", nil, "björk"},
	}
	for _, tt := range tests {
		if got := SortKey(tt.name, tt.sortName, tt.translit); got != tt.want {
			t.Errorf("SortKey(%q, %q) = %q, want %q", tt.name, tt.sortName, got, tt.want)
		}
	}
}
