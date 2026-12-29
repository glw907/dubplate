package catalog

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// TestLayout holds record 0095's layout and hook 12's portable names.
// Each expected path is a literal; every one must also be a path the
// library may store.
func TestLayout(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"a FAT-forbidden character", AlbumDir(`AC/DC`, `Who: Made? Who* <"|\>`), "AC_DC/Who_ Made_ Who_ _____"},
		{"a control character", AlbumDir("Tab\tArtist", "Album"), "Tab_Artist/Album"},
		{"a trailing dot and space", AlbumDir("Artist. ", "Album... "), "Artist/Album"},
		{"a reserved DOS name", AlbumDir("CON", "nul"), "CON_/nul_"},
		{"a reserved DOS name with an extension", AlbumDir("Com1.Band", "Lpt9"), "Com1_.Band/Lpt9_"},
		{"a reserved DOS name before a dot", AlbumDir("Nul.Mixtape", "aux."), "Nul_.Mixtape/aux_"},
		{"a .. in a name", AlbumDir("..", "a..b"), "_/a..b"},
		{"an empty name", AlbumDir("", " "), "_/_"},
		{"a single-disc track", TrackName(1, 7, 1, "Title"), "07 Title.flac"},
		{"a multi-disc track", TrackName(1, 1, 2, "Title"), "1-01 Title.flac"},
		{"a track on disc 10", TrackName(10, 12, 12, "Title"), "10-12 Title.flac"},
		{"a 300-byte title", TrackName(1, 1, 1, strings.Repeat("a", 300)), "01 " + strings.Repeat("a", 247) + ".flac"},
		{"a 300-byte title of two-byte runes", TrackName(1, 1, 1, strings.Repeat("é", 150)), "01 " + strings.Repeat("é", 123) + ".flac"},
		{"a 300-byte album name", AlbumDir("A", strings.Repeat("b", 300)), "A/" + strings.Repeat("b", 255)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
			if !fsys.ValidPath(tt.got) {
				t.Errorf("%q is not a path the library may store", tt.got)
			}
			for part := range strings.SplitSeq(tt.got, "/") {
				if len(part) > 255 {
					t.Errorf("component %q is %d bytes, over 255", part, len(part))
				}
			}
		})
	}

	t.Run("two albums that would share a directory", func(t *testing.T) {
		h := openStore(t)
		owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
		coll := plantCollection(t, h, owner, "shared")
		first, second := id.ID{0x0a, 0x0b, 0x0c, 0x0d, 0xff}, id.ID{0x1a, 0x2b, 0x3c, 0x4d, 0xee}
		placed := func(album id.ID) string {
			var dir string
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				var err error
				dir, err = PlaceAlbum(ctx, tx, coll, AlbumDir("Artist", "Album"), album)
				return err
			})
			if err != nil {
				t.Fatalf("place: %v", err)
			}
			return dir
		}
		if got := placed(first); got != "Artist/Album" {
			t.Fatalf("first album at %q, want Artist/Album", got)
		}
		plantAlbumAt(t, h, owner, coll, first, "Artist/Album")
		if got := placed(second); got != "Artist/Album [1a2b3c4d]" {
			t.Errorf("second album at %q, want Artist/Album [1a2b3c4d]", got)
		}
		if got := placed(first); got != "Artist/Album" {
			t.Errorf("first album placed again at %q, want its own Artist/Album", got)
		}
	})
}

// TestExtraPlace holds record 0095's rule for a member's extra files:
// images go under Artwork/ at the path they came with, rip logs and
// booklets stay where they were, and anything else has no place. A kept
// file keeps its own extension, so none the gate passed as no audio
// lands under an audio file's. Each expected place is a literal, and
// each must be a path the library may store.
//
// Mutation: the extension is matched in the case the member typed (each
// upper-case row fails).
func TestExtraPlace(t *testing.T) {
	long := strings.Repeat("a", 250)
	tests := []struct {
		name string
		rel  string
		want string // empty when the file is dropped
	}{
		{"jpg", "folder.jpg", "Artwork/folder.jpg"},
		{"JPG", "folder.JPG", "Artwork/folder.JPG"},
		{"jpeg", "scans/front.jpeg", "Artwork/scans/front.jpeg"},
		{"JPEG", "scans/front.JPEG", "Artwork/scans/front.JPEG"},
		{"png", "scans/back.png", "Artwork/scans/back.png"},
		{"PNG", "scans/back.PNG", "Artwork/scans/back.PNG"},
		{"gif", "disc.gif", "Artwork/disc.gif"},
		{"GIF", "disc.GIF", "Artwork/disc.GIF"},
		{"webp", "disc.webp", "Artwork/disc.webp"},
		{"WEBP", "disc.WEBP", "Artwork/disc.WEBP"},
		{"bmp", "disc.bmp", "Artwork/disc.bmp"},
		{"BMP", "disc.BMP", "Artwork/disc.BMP"},
		{"tif", "disc.tif", "Artwork/disc.tif"},
		{"TIF", "disc.TIF", "Artwork/disc.TIF"},
		{"tiff", "disc.tiff", "Artwork/disc.tiff"},
		{"TIFF", "disc.TIFF", "Artwork/disc.TIFF"},
		{"the cover's name", "cover.jpg", "Artwork/cover.jpg"},
		{"a rip log", "CD1/rip.log", "CD1/rip.log"},
		{"a rip log in upper case", "RIP.LOG", "RIP.LOG"},
		{"a booklet", "booklet.pdf", "booklet.pdf"},
		{"a booklet in upper case", "scans/Booklet.PDF", "scans/Booklet.PDF"},
		{"a cue sheet", "album.cue", ""},
		{"a cue sheet in upper case", "ALBUM.CUE", ""},
		{"a text file", "notes.txt", ""},
		{"no extension", "scans/README", ""},
		{"an image's extension on the directory alone", "art.jpg/README", ""},
		{"a name portability would leave an audio extension", "scans/evil.flac.", ""},
		{"a name portability would leave an image's extension", "scans/front.jpg.", ""},
		{"a long name the cut would leave an audio extension", long + ".flacXXXX", ""},
		{"a long name with an audio extension inside it", long + ".flac.log", long + ".log"},
		{"a long name the cut would shorten the extension of", long + "bbbb.jpeg", "Artwork/" + long + ".jpeg"},
		{"a long name of two-byte runes", strings.Repeat("é", 150) + ".png", "Artwork/" + strings.Repeat("é", 125) + ".png"},
		{"names no portable disk takes", `CON/a:b?/nul.jpg`, "Artwork/CON_/a_b_/nul_.jpg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, kept := ExtraPlace(tt.rel)
			if got != tt.want || kept != (tt.want != "") {
				t.Fatalf("ExtraPlace(%q) = %q, %t; want %q, %t", tt.rel, got, kept, tt.want, tt.want != "")
			}
			if !kept {
				return
			}
			if !fsys.ValidPath(got) {
				t.Errorf("%q is not a path the library may store", got)
			}
			for part := range strings.SplitSeq(got, "/") {
				if len(part) > 255 {
					t.Errorf("component %q is %d bytes, over 255", part, len(part))
				}
			}
		})
	}
}

// TestPlaceTracks: a separate-tracks upload lands under Tracks/ and the
// first 8 hex digits of its id, and under all 32 when an album already
// lies at the shorter directory. Fixture state: an empty collection,
// then one album planted at the first upload's short directory.
func TestPlaceTracks(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "tracks")
	sub := id.ID{0xc0, 0xff, 0xee, 0x00, 0x12, 0x34}
	placed := func() string {
		var dir string
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			var err error
			dir, err = PlaceTracks(ctx, tx, coll, sub)
			return err
		})
		if err != nil {
			t.Fatalf("place: %v", err)
		}
		return dir
	}
	if got := placed(); got != "Tracks/c0ffee00" {
		t.Fatalf("upload at %q, want Tracks/c0ffee00", got)
	}
	plantAlbumAt(t, h, owner, coll, id.ID{0x77}, "Tracks/c0ffee00")
	if got := placed(); got != "Tracks/c0ffee00123400000000000000000000" {
		t.Errorf("upload at %q, want Tracks/c0ffee00123400000000000000000000", got)
	}
}

// TestPlaceAlbumPassesOverTracks: an album whose names lay it at a
// separate-tracks directory takes a suffix, though no unique index
// covers a one-track album's directory. Fixture state: one one-track
// album at Tracks/c0ffee00.
func TestPlaceAlbumPassesOverTracks(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "tracks")
	sub := plantSubmission(t, h, owner, coll)
	var dir string
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		err := AddAlbum(ctx, tx, Album{ID: id.ID{0x77}, Collection: coll, Submission: sub, User: identity.UserID(owner),
			Source: "bought", AlbumKey: bytes.Repeat([]byte{0x77}, 32), RelDir: "Tracks/c0ffee00", Title: "Glory Box",
			Artist: "Portishead", DiscTotal: 1, OneTrack: true}, 1)
		if err != nil {
			return err
		}
		dir, err = PlaceAlbum(ctx, tx, coll, AlbumDir("Tracks", "c0ffee00"), id.ID{0x1a, 0x2b, 0x3c, 0x4d})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if dir != "Tracks/c0ffee00 [1a2b3c4d]" {
		t.Errorf("album at %q, want Tracks/c0ffee00 [1a2b3c4d]", dir)
	}
}

// TestNumberedName proves a numbered name keeps its extension and holds
// at most 255 bytes, cut between characters. Fixture state: a short
// stem, a directory's name, and stems of one-byte and two-byte
// characters as long as a component takes.
//
// Mutation: the stem is kept whole (the long rows are over 255 bytes).
func TestNumberedName(t *testing.T) {
	for _, tt := range []struct {
		name, stem, ext string
		n               int
		want            string
	}{
		{"a file", "front", ".jpg", 2, "front (2).jpg"},
		{"a directory", "1.jpg", "", 3, "1.jpg (3)"},
		{"a long file", strings.Repeat("a", 251), ".log", 101, strings.Repeat("a", 245) + " (101).log"},
		{"a long directory", strings.Repeat("a", 255), "", 2, strings.Repeat("a", 251) + " (2)"},
		{"a long name of two-byte runes", strings.Repeat("é", 127), "", 2, strings.Repeat("é", 125) + " (2)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := NumberedName(tt.stem, tt.ext, tt.n); got != tt.want {
				t.Errorf("NumberedName(%q, %q, %d) = %q, want %q", tt.stem, tt.ext, tt.n, got, tt.want)
			}
		})
	}
}
