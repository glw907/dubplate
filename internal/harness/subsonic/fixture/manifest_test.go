package fixture

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// stripVorbisComment rewrites a FLAC file without its VORBIS_COMMENT block.
func stripVorbisComment(t *testing.T, src string) []byte {
	t.Helper()
	blocks, raw, frames := readBlocks(t, src)
	var keep []rawBlock
	for _, b := range blocks {
		if b.typ != vorbisCommentBlock {
			keep = append(keep, b)
		}
	}
	out := []byte("fLaC")
	for i, b := range keep {
		head := b.typ
		if i == len(keep)-1 {
			head |= 0x80
		}
		out = append(out, head, byte(len(b.payload)>>16), byte(len(b.payload)>>8), byte(len(b.payload)))
		out = append(out, b.payload...)
	}
	return append(out, raw[frames:]...)
}

func TestLoadStates(t *testing.T) {
	good, err := os.ReadFile("../data/fixture/seeds/tone-220.flac")
	if err != nil {
		t.Fatal(err)
	}
	noComment := stripVorbisComment(t, "../data/fixture/seeds/tone-220.flac")
	bent := slices.Clone(good)
	bent[len(bent)-1] ^= 0xff
	sum := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	seedDecl := func(name string, b []byte) seedEntry { return seedEntry{Name: name, SHA256: sum(b)} }
	one := func(p, seed string) albumEntry {
		return albumEntry{Tracks: []trackEntry{{Path: p, Seed: seed}}}
	}

	tests := []struct {
		name   string
		absent bool              // no manifest file at all
		files  map[string][]byte // seed files written under seeds/
		raw    string            // manifest bytes when set, else m is marshalled
		m      *manifest
		want   []string // fragments every one of which the error names
		not    []string // fragments the error must not name
	}{
		{
			name:   "absent manifest",
			absent: true,
			want:   []string{"read manifest", "manifest.json"},
		},
		{
			name: "empty",
			m:    &manifest{},
			want: []string{"invalid manifest", "declares no albums"},
		},
		{
			name: "malformed",
			raw:  `{"seeds": [`,
			want: []string{"parse manifest", "offset"},
		},
		{
			name: "unknown member",
			raw:  `{"seeds": [], "albums": [], "surprise": 1}`,
			want: []string{"parse manifest", "surprise"},
		},
		{
			name:  "seed hash differs",
			files: map[string][]byte{"a.flac": bent},
			m: &manifest{
				Seeds:  []seedEntry{seedDecl("a.flac", good)},
				Albums: []albumEntry{one("x.flac", "a.flac")},
			},
			want: []string{`seed "a.flac": sha256`},
		},
		{
			name: "seed declared twice, its file absent",
			m: &manifest{
				Seeds:  []seedEntry{seedDecl("a.flac", good), seedDecl("a.flac", good)},
				Albums: []albumEntry{one("x.flac", "a.flac")},
			},
			want: []string{`seed "a.flac" declared twice`},
		},
		{
			name:  "seed without a VORBIS_COMMENT block",
			files: map[string][]byte{"n.flac": noComment},
			m: &manifest{
				Seeds:  []seedEntry{seedDecl("n.flac", noComment)},
				Albums: []albumEntry{one("x.flac", "n.flac")},
			},
			want: []string{`seed "n.flac": no VORBIS_COMMENT block`},
		},
		{
			name:  "one path inside another",
			files: map[string][]byte{"ok.flac": good},
			m: &manifest{
				Seeds: []seedEntry{seedDecl("ok.flac", good)},
				Albums: []albumEntry{{
					Cover: &coverEntry{Path: "a", Seed: "ok.flac"},
					Tracks: []trackEntry{
						{Path: "a/b.flac", Seed: "ok.flac"},
						{Path: "x.flac", Seed: "ok.flac"},
						{Path: "x.flac/y.flac", Seed: "ok.flac"},
						{Path: "x.flacz", Seed: "ok.flac"},
					},
				}},
			},
			want: []string{
				`track a/b.flac: path is inside "a", which is declared as a file`,
				`track x.flac/y.flac: path is inside "x.flac", which is declared as a file`,
			},
			not: []string{"x.flacz"},
		},
		{
			name:  "many bad",
			files: map[string][]byte{"ok.flac": good, "bent.flac": bent, "n.flac": noComment},
			m: &manifest{
				Seeds: []seedEntry{
					seedDecl("ok.flac", good), seedDecl("bent.flac", good),
					seedDecl("n.flac", noComment), seedDecl("gone.flac", good),
				},
				Albums: []albumEntry{{
					Cover: &coverEntry{Path: "../cover.jpg", Seed: "ok.flac"},
					Tracks: []trackEntry{
						{Path: "dup.flac", Seed: "ok.flac"},
						{Path: "dup.flac", Seed: "ok.flac"},
						{Path: "/abs.flac", Seed: "ok.flac"},
						{Path: "m1.flac", Seed: "gone.flac"},
						{Path: "m2.flac", Seed: "undeclared.flac"},
						{Path: "b.flac", Seed: "bent.flac"},
						{Path: "n.flac", Seed: "n.flac"},
					},
				}},
			},
			want: []string{
				`track dup.flac: path is declared twice`,
				`track /abs.flac: path is not a relative path`,
				`cover ../cover.jpg: path is not a relative path`,
				`seed "gone.flac": `,
				`seed "undeclared.flac" is not available`,
				`seed "bent.flac": sha256`,
				`seed "n.flac": no VORBIS_COMMENT block`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "seeds"), 0o755); err != nil {
				t.Fatal(err)
			}
			for n, b := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, "seeds", n), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "manifest.json")
			switch {
			case tt.absent:
			case tt.raw != "":
				if err := os.WriteFile(path, []byte(tt.raw), 0o644); err != nil {
					t.Fatal(err)
				}
			default:
				b, err := json.Marshal(tt.m)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			lib, err := Load(path)
			if err == nil {
				t.Fatalf("Load succeeded with %d tracks, want an error", len(lib.Tracks()))
			}
			for _, frag := range tt.want {
				if !strings.Contains(err.Error(), frag) {
					t.Errorf("error does not name %q:\n%v", frag, err)
				}
			}
			for _, frag := range tt.not {
				if strings.Contains(err.Error(), frag) {
					t.Errorf("error names %q:\n%v", frag, err)
				}
			}
		})
	}
}

func TestLoadAcceptsUppercaseDigest(t *testing.T) {
	good, err := os.ReadFile("../data/fixture/seeds/tone-220.flac")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "seeds"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "seeds", "a.flac"), good, 0o644); err != nil {
		t.Fatal(err)
	}
	m := manifest{
		Seeds:  []seedEntry{{Name: "a.flac", SHA256: strings.ToUpper(fmt.Sprintf("%x", sha256.Sum256(good)))}},
		Albums: []albumEntry{{Tracks: []trackEntry{{Path: "x.flac", Seed: "a.flac"}}}},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("Load refused an uppercase digest: %v", err)
	}
}

func TestTracks(t *testing.T) {
	lib, err := Load(committedManifest)
	if err != nil {
		t.Fatal(err)
	}
	tracks := lib.Tracks()
	if len(tracks) != 29 {
		t.Errorf("got %d tracks, want 29", len(tracks))
	}
	byPath := map[string]Track{}
	for _, tr := range tracks {
		byPath[tr.Path] = tr
	}
	tests := []struct {
		path string
		want Track
	}{
		{"Borealis Trio/Double Feature/Disc 2/01 Reprise.flac", Track{
			AlbumArtist: "Borealis Trio", Album: "Double Feature", Title: "Reprise",
			Artists: []string{"Borealis Trio"}, Disc: 2, Number: 1,
		}},
		{"Alpha Artist/Single Disc/03 Together.flac", Track{
			AlbumArtist: "Alpha Artist", Album: "Single Disc", Title: "Together",
			Artists: []string{"Alpha Artist feat. Guest Singer", "Alpha Artist", "Guest Singer"}, Disc: 1, Number: 3,
		}},
		{"Delta Duo/Greatest Hits/02 Last Light.flac", Track{
			AlbumArtist: "Delta Duo", Album: "Greatest Hits", Title: "Last Light",
			Artists: []string{"Delta Duo"}, Number: 2,
		}},
		{"Loose/untagged.flac", Track{}},
	}
	for _, tt := range tests {
		got, ok := byPath[tt.path]
		if !ok {
			t.Errorf("no track %s", tt.path)
			continue
		}
		tt.want.Path = tt.path
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.path, got, tt.want)
		}
	}
}
