package fixture

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/engine/tagio"
)

// frontCover is the FLAC PICTURE type of a front cover.
const frontCover = 3

type manifest struct {
	Seeds  []seedEntry  `json:"seeds"`
	Albums []albumEntry `json:"albums"`
}

type seedEntry struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

type albumEntry struct {
	Artist string       `json:"artist"`
	Title  string       `json:"title"`
	Cover  *coverEntry  `json:"cover,omitempty"`
	Tracks []trackEntry `json:"tracks"`
}

// coverEntry is one album cover file written verbatim from a seed.
type coverEntry struct {
	Path string `json:"path"`
	Seed string `json:"seed"`
}

type trackEntry struct {
	Path string       `json:"path"`
	Seed string       `json:"seed"`
	Tags tagio.TagSet `json:"tags"`
	// PictureSeed names the seed embedded as the track's front cover.
	PictureSeed string `json:"picture,omitempty"`
}

// Library is a manifest whose every check has passed, with the seed
// bytes it was checked against.
type Library struct {
	manifest manifest
	seeds    map[string][]byte
}

// Load reads and checks the manifest at path. The seeds are read from a
// seeds directory beside it. A manifest with any problem yields one error
// naming all of them.
func Load(path string) (*Library, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	lib := &Library{manifest: m, seeds: make(map[string][]byte)}
	var problems []error
	if len(m.Albums) == 0 {
		problems = append(problems, errors.New("declares no albums"))
	}
	problems = append(problems, lib.readSeeds(filepath.Join(filepath.Dir(path), "seeds"))...)
	problems = append(problems, lib.checkPaths()...)
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid manifest %s: %w", path, errors.Join(problems...))
	}
	return lib, nil
}

// readSeeds reads each declared seed from dir into l.seeds and returns
// every problem with a seed: a name that is not a plain relative path or
// is declared twice, a file it cannot read, a digest that disagrees with
// the manifest, and a track's seed with no VORBIS_COMMENT block. A seed
// whose file reads stays in l.seeds whatever else is wrong with it.
func (l *Library) readSeeds(dir string) []error {
	var problems []error
	trackSeeds := make(map[string]bool)
	for _, a := range l.manifest.Albums {
		for _, t := range a.Tracks {
			trackSeeds[t.Seed] = true
		}
	}
	declared := make(map[string]bool)
	for _, s := range l.manifest.Seeds {
		if !fs.ValidPath(s.Name) || s.Name == "." {
			problems = append(problems, fmt.Errorf("seed %q: name is not a plain relative path", s.Name))
			continue
		}
		if declared[s.Name] {
			problems = append(problems, fmt.Errorf("seed %q declared twice", s.Name))
			continue
		}
		declared[s.Name] = true
		file := filepath.Join(dir, s.Name)
		b, err := os.ReadFile(file)
		if err != nil {
			problems = append(problems, fmt.Errorf("seed %q: %w", s.Name, err))
			continue
		}
		l.seeds[s.Name] = b
		if sum := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(sum[:]), s.SHA256) {
			problems = append(problems, fmt.Errorf("seed %q: sha256 is %x, manifest declares %s", s.Name, sum, s.SHA256))
		}
		if trackSeeds[s.Name] {
			if err := requireVorbisComment(file); err != nil {
				problems = append(problems, fmt.Errorf("seed %q: %w", s.Name, err))
			}
		}
	}
	return problems
}

// checkPaths returns every problem with the paths the albums' covers
// and tracks declare, and with the seeds they name: a path outside the
// library root, declared twice, or inside another declared path, and a
// seed missing from l.seeds.
func (l *Library) checkPaths() []error {
	var problems []error
	paths := make(map[string]bool)
	var labels []struct{ what, path string }
	checkPath := func(what, p string) {
		switch {
		case !fs.ValidPath(p) || p == ".":
			problems = append(problems, fmt.Errorf("%s: path is not a relative path inside the library root", what))
			return
		case paths[p]:
			problems = append(problems, fmt.Errorf("%s: path is declared twice", what))
			return
		}
		paths[p] = true
		labels = append(labels, struct{ what, path string }{what, p})
	}
	checkSeed := func(what, name string) {
		if _, ok := l.seeds[name]; !ok {
			problems = append(problems, fmt.Errorf("%s: seed %q is not available", what, name))
		}
	}
	for _, a := range l.manifest.Albums {
		if a.Cover != nil {
			what := "cover " + a.Cover.Path
			checkPath(what, a.Cover.Path)
			checkSeed(what, a.Cover.Seed)
		}
		for _, t := range a.Tracks {
			what := "track " + t.Path
			checkPath(what, t.Path)
			checkSeed(what, t.Seed)
			if t.PictureSeed != "" {
				checkSeed(what+" picture", t.PictureSeed)
			}
		}
	}
	// A file at one declared path cannot also be a directory holding
	// another, so the build would fail partway through writing the tree.
	for _, lp := range labels {
		for dir := path.Dir(lp.path); dir != "."; dir = path.Dir(dir) {
			if paths[dir] {
				problems = append(problems, fmt.Errorf("%s: path is inside %q, which is declared as a file", lp.what, dir))
				break
			}
		}
	}
	return problems
}

// requireVorbisComment refuses a seed that is not FLAC or has no
// VORBIS_COMMENT block, since tagio.Write would then stamp the
// building binary's version into the file.
func requireVorbisComment(path string) error {
	c, err := tagio.Parse(path)
	if err != nil {
		return err
	}
	if !c.HasVorbisComment() {
		return errors.New("no VORBIS_COMMENT block")
	}
	return nil
}

// Track is one track's identity as the manifest declares it. A tag the
// manifest leaves unset is the zero value.
type Track struct {
	// Path is the track's path relative to the library root.
	Path        string
	AlbumArtist string
	Album       string
	Title       string
	// Artists holds the track's artist tag followed by its multi-valued
	// artists tag.
	Artists []string
	Disc    int
	Number  int
}

// Tracks returns every track l declares, in manifest order. Its length is
// the count a scan of the built library must report.
func (l *Library) Tracks() []Track {
	var out []Track
	for _, a := range l.manifest.Albums {
		for _, t := range a.Tracks {
			tr := Track{
				Path:        t.Path,
				AlbumArtist: deref(t.Tags.AlbumArtist),
				Album:       deref(t.Tags.Album),
				Title:       deref(t.Tags.Title),
				Disc:        deref(t.Tags.Disc),
				Number:      deref(t.Tags.Track),
			}
			if t.Tags.Artist != nil {
				tr.Artists = append(tr.Artists, *t.Tags.Artist)
			}
			tr.Artists = append(tr.Artists, t.Tags.Artists...)
			out = append(out, tr)
		}
	}
	return out
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
