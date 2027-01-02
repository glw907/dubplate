package catalog

import (
	"slices"
	"testing"
)

// TestKindsFromReleaseTypes holds the kind each MusicBrainz release type
// gives, and which kind leads when a release has several.
//
// Mutation: primary-first, the primary type is the main kind.
func TestKindsFromReleaseTypes(t *testing.T) {
	tests := []struct {
		name   string
		types  []string
		kind   string
		others []string
	}{
		{"no type", nil, "album", nil},
		{"album", []string{"album"}, "album", nil},
		{"ep", []string{"ep"}, "ep", nil},
		{"single", []string{"single"}, "single", nil},
		{"other", []string{"other"}, "album", nil},
		{"broadcast", []string{"broadcast"}, "album", nil},
		{"compilation", []string{"album", "compilation"}, "compilation", []string{"album"}},
		{"soundtrack", []string{"album", "soundtrack"}, "soundtrack", []string{"album"}},
		{"live", []string{"album", "live"}, "live", []string{"album"}},
		{"demo", []string{"album", "demo"}, "demo", []string{"album"}},
		{"spokenword", []string{"album", "spokenword"}, "spoken_word", []string{"album"}},
		{"remix", []string{"album", "remix"}, "remixes", []string{"album"}},
		{"dj-mix", []string{"album", "dj-mix"}, "dj_mix", []string{"album"}},
		{"mixtape/street", []string{"album", "mixtape/street"}, "mixtape", []string{"album"}},
		{"interview", []string{"album", "interview"}, "album", nil},
		{"audiobook", []string{"album", "audiobook"}, "album", nil},
		{"audio drama", []string{"album", "audio drama"}, "album", nil},
		{"field recording", []string{"album", "field recording"}, "album", nil},
		{"a type MusicBrainz adds later", []string{"ep", "hologram"}, "ep", nil},
		{"a live compilation", []string{"album", "compilation", "live"}, "live", []string{"compilation", "album"}},
		{"a mixed mixtape", []string{"album", "dj-mix", "mixtape/street"}, "dj_mix", []string{"mixtape", "album"}},
		{"a live ep", []string{"ep", "live"}, "live", []string{"ep"}},
		{"a live broadcast", []string{"broadcast", "live"}, "live", []string{"album"}},
		{"a second type with no first", []string{"live"}, "live", nil},
		{"a type given twice", []string{"album", "live", "live"}, "live", []string{"album"}},
		{"two types of one kind", []string{"broadcast", "other", "live"}, "live", []string{"album"}},
		{"two first types of one kind", []string{"album", "other"}, "album", nil},
		{"every kind", []string{"single", "compilation", "remix", "spokenword", "demo", "live", "mixtape/street", "dj-mix", "soundtrack"},
			"soundtrack", []string{"dj_mix", "mixtape", "live", "demo", "spoken_word", "remixes", "compilation", "single"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, others := KindsOf(tt.types)
			if kind != tt.kind || !slices.Equal(others, tt.others) {
				t.Errorf("KindsOf(%q) = %q, %q, want %q, %q", tt.types, kind, others, tt.kind, tt.others)
			}
		})
	}
}
