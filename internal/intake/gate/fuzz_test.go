package gate

import (
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/fsys"
)

// FuzzValidPath feeds arbitrary strings to [fsys.ValidPath], the
// validator every member name meets here. It must never panic, and a
// path it accepts must be local by the standard library's own reading,
// so no accepted member name can climb out of its directory.
func FuzzValidPath(f *testing.F) {
	for _, s := range []string{"a/b.flac", "../x", "/abs", "", "a\x00b", "CON", "a//b", "caf\xe9.flac"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if fsys.ValidPath(p) && !filepath.IsLocal(p) {
			t.Fatalf("ValidPath accepted %q, which filepath.IsLocal refuses", p)
		}
	})
}

// FuzzWalkZIP stages arbitrary bytes as an archive and walks it as an
// album and as separate tracks. A walk may refuse; it must never panic,
// and a walk that succeeds keeps only members with an accepted, local
// path, whose declared sizes sum to Total within the policy's cap.
func FuzzWalkZIP(f *testing.F) {
	f.Add(newZIPFixture(f).file("01 Track.flac", "fLaC").bytes())
	f.Add(newZIPFixture(f).file("../01 Track.flac", "fLaC").bytes())
	f.Add(newZIPFixture(f).bytes())
	p := zipPolicy()
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, unit := range []Unit{UnitAlbum, UnitTrack} {
			_, w, err := walkStaged(t, data, p, unit)
			if err != nil {
				continue
			}
			var sum int64
			for _, m := range w.Members {
				if !fsys.ValidPath(m.Path) || !filepath.IsLocal(m.Path) {
					t.Errorf("unit %s: kept member %q, a path ValidPath or filepath.IsLocal refuses", unit, m.Path)
				}
				sum += m.Size
			}
			if w.Total != sum {
				t.Errorf("unit %s: Total = %d, want the members' sum %d", unit, w.Total, sum)
			}
			if w.Total > p.MaxAlbumBytes {
				t.Errorf("unit %s: Total = %d, over the policy's cap %d", unit, w.Total, p.MaxAlbumBytes)
			}
		}
	})
}
