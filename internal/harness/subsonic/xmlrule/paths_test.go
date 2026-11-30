package xmlrule

import (
	"slices"
	"strings"
	"testing"
)

// TestInvalidSetsPath pins how a violation's ordinal and attribute
// become its Path: a placed element takes its tree path, the envelope and
// a document violation take none, and an attribute with no placed
// element hangs off the envelope's name.
func TestInvalidSetsPath(t *testing.T) {
	body := []byte(`<subsonic-response status="ok"><album><song/><song id="x"/></album></subsonic-response>`)
	tests := []struct {
		name string
		v    Violation
		want string
	}{
		{"envelope", Violation{Source: SourceBinding, ordinal: 1}, ""},
		{"envelope attribute", Violation{Source: SourceXSD, ordinal: 1, attr: "status"}, "subsonic-response/status"},
		{"child element", Violation{Source: SourceResidual, ordinal: 2}, "subsonic-response/album"},
		{"repeated element", Violation{Source: SourceXSD, ordinal: 4}, "subsonic-response/album/song/1"},
		{"repeated element attribute", Violation{Source: SourceResidual, ordinal: 4, attr: "id"}, "subsonic-response/album/song/1/id"},
		{"document names no element", Violation{Source: SourceDocument, ordinal: 3}, ""},
		{"unlocated attribute", Violation{Source: SourceXSD, ordinal: 0, attr: "id"}, "subsonic-response/id"},
		{"ordinal past the body", Violation{Source: SourceXSD, ordinal: 9}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := invalid(body, []Violation{tt.v})
			if got := res.Violations[0].Path; got != tt.want {
				t.Errorf("Path = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestElementPaths pins the path of every element by ordinal: a
// repeated name is indexed from zero, a single child is not, and indexes
// count only the siblings of that name.
func TestElementPaths(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    []string
		wantErr string
	}{
		{"root only", `<r/>`, []string{"r"}, ""},
		{
			"single child is not indexed", `<r><a><b/></a></r>`,
			[]string{"r", "r/a", "r/a/b"}, "",
		},
		{
			"repeated name is indexed", `<r><a/><a/></r>`,
			[]string{"r", "r/a/0", "r/a/1"}, "",
		},
		{
			"other siblings do not shift the index", `<r><a/><x/><a><b/></a></r>`,
			[]string{"r", "r/a/0", "r/x", "r/a/1", "r/a/1/b"}, "",
		},
		{
			"document order is depth first", `<r><a><c/><c/></a><b><c/></b></r>`,
			[]string{"r", "r/a", "r/a/c/0", "r/a/c/1", "r/b", "r/b/c"}, "",
		},
		{"malformed", `<r><a></b></r>`, nil, "closed by"},
		{"no element", ` `, nil, "no root element"},
		{"second root", `<r/><s/>`, nil, "second root"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := elementPaths([]byte(tt.body))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("paths = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
