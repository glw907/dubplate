package catalog

import "testing"

// TestGenreKey holds the fold to literals: case, spaces, and punctuation
// go, "&" reads as "and", an accented letter loses its mark, and a letter
// of any script stays.
func TestGenreKey(t *testing.T) {
	tests := []struct{ name, want string }{
		{"Hip-Hop", "hiphop"},
		{"hip hop", "hiphop"},
		{"R&B", "randb"},
		{"r&b", "randb"},
		{"Rock & Roll", "rockandroll"},
		{"rock and roll", "rockandroll"},
		{"danzón", "danzon"},
		{"danzo\u0301n", "danzon"},
		{"Danzon", "danzon"},
		{"Children’s", "childrens"},
		{"Folk, World, & Country", "folkworldandcountry"},
		{"2 Tone", "2tone"},
		{"演歌", "演歌"},
		{"!!!", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := GenreKey(tt.name); got != tt.want {
			t.Errorf("GenreKey(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
