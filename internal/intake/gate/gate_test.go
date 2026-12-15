package gate

import (
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/reject"
)

// Ancestor names that end at and run past maphash's 128-byte buffer.
var (
	long128 = strings.Repeat("x", 128)
	long300 = strings.Repeat("y", 300)
)

// TestPrefixDuplicate holds #126: a name that is a file and also a
// directory of another name is unsafe_path, in a ZIP's walk and in a
// manifest alike, and the refusal names the longer path whichever comes
// first. A name that merely begins with another (a.flac2/) is no conflict.
func TestPrefixDuplicate(t *testing.T) {
	zipCases := []struct {
		name  string
		names []string
		where string // empty for a pass
	}{
		{"file, then a file under it", []string{"a.flac", "a.flac/b.flac"}, "a.flac/b.flac"},
		{"a file under it, then the file", []string{"a.flac/b.flac", "a.flac"}, "a.flac/b.flac"},
		{"a file two levels under", []string{"x/a", "x/a/b/c.flac"}, "x/a/b/c.flac"},
		{"file, then a directory entry of its name", []string{"a.flac", "a.flac/"}, "a.flac/"},
		{"a directory entry, then the file", []string{"a.flac/", "a.flac"}, "a.flac/"},
		{"a name that only begins with another", []string{"a.flac", "a.flac2/b.flac"}, ""},
		{"a directory entry and its files", []string{"a/", "a/b.flac", "a/c.flac"}, ""},
		// fileSet reads a running hash at each slash; these ancestors end at,
		// and run past, maphash's 128-byte buffer, where a streamed hash
		// that disagreed with maphash.String would let the name through.
		{"a 128-byte file, then a file under it", []string{long128, long128 + "/b.flac"}, long128 + "/b.flac"},
		{"a 300-byte file, then a file under it", []string{long300, long300 + "/b.flac"}, long300 + "/b.flac"},
	}
	for _, tt := range zipCases {
		t.Run("zip: "+tt.name, func(t *testing.T) {
			f := newZIPFixture(t)
			for _, n := range tt.names {
				f.file(n, "")
			}
			_, w, err := walkStaged(t, f.bytes(), zipPolicy(), UnitAlbum)
			if tt.where == "" {
				if err != nil {
					t.Fatalf("WalkZIP = %v, want a pass", err)
				}
				return
			}
			if w != nil {
				t.Fatal("WalkZIP returned a walk, want a refusal")
			}
			wantRefusal(t, err, reject.UnsafePath, tt.where)
		})
	}

	manifestCases := []struct {
		name  string
		paths []string
		want  []string
	}{
		{"file first", []string{"a.flac", "a.flac/b.flac"}, []string{"a.flac/b.flac=unsafe_path"}},
		{"file last", []string{"a.flac/b.flac", "a.flac"}, []string{"a.flac/b.flac=unsafe_path"}},
		{"a name that only begins with another", []string{"a.flac", "a.flac2/b.flac"}, nil},
		{"a 300-byte file last", []string{long300 + "/b.flac", long300}, []string{long300 + "/b.flac=unsafe_path"}},
		// The depth check runs before the prefix check, so a path that is
		// both too deep and under a file draws path_too_deep.
		{"a path too deep under a file", []string{"a", "a/b/c/d.flac"}, []string{"a/b/c/d.flac=path_too_deep"}},
	}
	for _, tt := range manifestCases {
		t.Run("manifest: "+tt.name, func(t *testing.T) {
			var files []ManifestFile
			for _, p := range tt.paths {
				files = append(files, mf(p, 10))
			}
			r, err := CheckManifest(album("cd", files...), testPolicy())
			if err != nil {
				t.Fatalf("CheckManifest error = %v, want a reject reason, never a malformed manifest", err)
			}
			if got := fileCodes(r); !slices.Equal(got, tt.want) {
				t.Errorf("file reasons = %q, want %q", got, tt.want)
			}
		})
	}
}
