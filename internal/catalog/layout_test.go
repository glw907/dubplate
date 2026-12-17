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

// TestLayout holds record 0081's layout and hook 12's portable names.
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
		{"an extra that would end in an audio extension", ExtraPath("scans/evil.flac."), "scans/evil.flac_"},
		{"an extra with a plain name", ExtraPath("scans/front.jpg"), "scans/front.jpg"},
		{"an extra cut into an audio extension", ExtraPath(strings.Repeat("a", 250) + ".flacXXXX"), strings.Repeat("a", 250) + ".fla_"},
		{"an extra cut just after a dot", ExtraPath(strings.Repeat("a", 250) + ".flac.b"), strings.Repeat("a", 250) + ".fla_"},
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
	})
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
