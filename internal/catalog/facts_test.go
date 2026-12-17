package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// plantCollection inserts a group collection at root that owner owns.
func plantCollection(t *testing.T, h *store.Handle, owner []byte, root string) id.ID {
	t.Helper()
	coll := id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, ?, ?, ?, 'group', 'server')`, coll, root, []byte(root), owner)
		return err
	})
	if err != nil {
		t.Fatalf("plant collection: %v", err)
	}
	return coll
}

// plantSubmission inserts an accepted album submission of owner's in
// coll.
func plantSubmission(t *testing.T, h *store.Handle, owner []byte, coll id.ID) id.ID {
	t.Helper()
	sub := id.New()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'accepted', 'bought', 1, 1, 1, 1)`, sub, owner, coll)
		return err
	})
	if err != nil {
		t.Fatalf("plant submission: %v", err)
	}
	return sub
}

// plantAlbumAt adds album at dir in coll through AddAlbum, with
// placeholder facts.
func plantAlbumAt(t *testing.T, h *store.Handle, owner []byte, coll, album id.ID, dir string) {
	t.Helper()
	sub := plantSubmission(t, h, owner, coll)
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		return AddAlbum(ctx, tx, Album{ID: album, Collection: coll, Submission: sub, User: identity.UserID(owner),
			Source: "bought", AlbumKey: bytes.Repeat([]byte{album[0]}, 32), RelDir: dir, Title: "Album", Artist: "Artist",
			DiscTotal: 1}, 1)
	})
	if err != nil {
		t.Fatalf("plant album: %v", err)
	}
}

// designRows are the 17 rows of the catalog design's "What is computed
// at admission", as the research file lists them.
var designRows = []string{
	"the audio key of each track",
	"the album key",
	"length, sample rate, bit depth, and channels",
	"track loudness and true peak",
	"album loudness and true peak",
	"the hash and size of the file as admitted",
	"the path within the collection",
	"the release, release group, recording, and track ids",
	"titles, artist credits, dates, and disc and track numbers",
	"artist sort names and folded sort keys",
	"sort tags and gain tags inside the file",
	"genre",
	"the cover image, its hash, and cover.jpg",
	"added by",
	"the source answer and store link",
	"when it was admitted",
	"where each folder-admitted file came from",
}

// owed names each design row no fact covers yet, with the task that owes
// it.
var owed = map[string]string{
	"the release, release group, recording, and track ids": "admit-matched",
	"the cover image, its hash, and cover.jpg":             "cover-in-files",
	"where each folder-admitted file came from":            "folder-admit",
}

// factsFixture is one admitted album of one track, the tags its file
// carries, and one literal for each fact, keyed by where it lives.
type factsFixture struct {
	name     string
	album    Album
	track    Track
	tags     tagio.TagSet
	unit     string
	expected map[string]any
}

// TestAdmissionFacts is generated from admissionFacts: each fact must
// have a literal in each fixture below, and each admitted fixture must
// hold it. Fixture states: an unlisted album of one track, admitted at
// 1700000000000000 by a member with a store link, its track measured and
// its album measured, its file arriving with a genre, a comment, and a
// stale release id; and one track of a separate-tracks upload, admitted
// at 1700000000000000 as an album of its own under the upload's Tracks
// directory, with no year, no store link, and its track's level as the
// album's.
func TestAdmissionFacts(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "facts")
	f := func(v float64) *float64 { return &v }
	year := 1994
	comment, stale := "ripped with care", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"

	fixtures := []factsFixture{
		{
			name: "unlisted album",
			unit: "album",
			album: Album{
				ID: id.ID{0xa1}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "bought", StoreURL: "https://shop.example.invalid/dummy",
				AlbumKey: bytes.Repeat([]byte{0x11}, 32), RelDir: "Portishead/Dummy",
				Title: "Dummy", Artist: "Portishead", Year: &year, DiscTotal: 1,
				Loudness: f(-19.00), TruePeak: f(-0.50),
			},
			track: Track{
				ID: id.ID{0xb1}, RelPath: "Portishead/Dummy/01 Mysterons.flac", Disc: 1, Track: 1,
				Title: "Mysterons", Artist: "Portishead", Genre: "Trip Hop",
				AudioKey: bytes.Repeat([]byte{0x22}, 16), FileHash: bytes.Repeat([]byte{0x33}, 32), Size: 4096,
				SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 441000,
				Loudness: f(-20.05), TruePeak: f(-1.20),
			},
			tags: UnlistedTags(tagio.TagSet{Comments: &comment, MBAlbumID: &stale, Genres: []string{"Trip Hop"}},
				Names{Album: "Dummy", AlbumArtist: "Portishead", Artist: "Portishead", Title: "Mysterons", Year: &year,
					Disc: 1, Track: 1, TrackTotal: 1, DiscTotal: 1},
				Level{Loudness: f(-20.05), TruePeak: f(-1.20)}, Level{Loudness: f(-19.00), TruePeak: f(-0.50)}),
			expected: map[string]any{
				"tracks.audio_key":       bytes.Repeat([]byte{0x22}, 16),
				"albums.album_key":       bytes.Repeat([]byte{0x11}, 32),
				"tracks.samples":         int64(441000),
				"tracks.sample_rate":     int64(44100),
				"tracks.bits_per_sample": int64(16),
				"tracks.channels":        int64(2),
				"tracks.loudness":        -20.05,
				"tracks.true_peak":       -1.20,
				"albums.loudness":        -19.00,
				"albums.true_peak":       -0.50,
				"tracks.file_hash":       bytes.Repeat([]byte{0x33}, 32),
				"tracks.size":            int64(4096),
				"albums.rel_dir":         []byte("Portishead/Dummy"),
				"tracks.rel_path":        []byte("Portishead/Dummy/01 Mysterons.flac"),
				"albums.title":           "Dummy",
				"albums.artist":          "Portishead",
				"albums.year":            int64(1994),
				"albums.disc_total":      int64(1),
				"tracks.title":           "Mysterons",
				"tracks.artist":          "Portishead",
				"tracks.disc":            int64(1),
				"tracks.track":           int64(1),
				"albums.title_sort_key":  "dummy",
				"albums.artist_sort_key": "portishead",
				"tracks.title_sort_key":  "mysterons",
				"tag.album":              "Dummy",
				"tag.albumartist":        "Portishead",
				"tag.artist":             "Portishead",
				"tag.title":              "Mysterons",
				"tag.year":               1994.0,
				"tag.mb_albumid":         nil,
				"tag.comments":           "ripped with care",
				"tag.rg_track_gain":      2.05,
				"tag.rg_track_peak":      0.870964,
				"tag.rg_album_gain":      1.00,
				"tag.rg_album_peak":      0.944061,
				"tag.r128_track_gain":    nil,
				"tag.r128_album_gain":    nil,
				"tracks.genre":           "Trip Hop",
				"albums.user_id":         owner,
				"albums.source":          "bought",
				"albums.store_url":       "https://shop.example.invalid/dummy",
				"albums.admitted_at":     int64(1700000000000000),
			},
		},
		{
			name: "separate track",
			unit: "track",
			album: Album{
				ID: id.ID{0xa2}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "cd", OneTrack: true,
				AlbumKey: bytes.Repeat([]byte{0x44}, 32), RelDir: "Tracks/c0ffee00",
				Title: "Glory Box", Artist: "Portishead", DiscTotal: 1,
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			track: Track{
				ID: id.ID{0xb2}, RelPath: "Tracks/c0ffee00/01 Glory Box.flac", Disc: 1, Track: 1,
				Title: "Glory Box", Artist: "Portishead",
				AudioKey: bytes.Repeat([]byte{0x55}, 16), FileHash: bytes.Repeat([]byte{0x66}, 32), Size: 8192,
				SampleRate: 48000, BitsPerSample: 24, Channels: 2, Samples: 960000,
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			tags: UnlistedTags(tagio.TagSet{MBAlbumID: &stale},
				Names{Album: "Glory Box", AlbumArtist: "Portishead", Artist: "Portishead", Title: "Glory Box",
					Disc: 1, Track: 1, TrackTotal: 1, DiscTotal: 1},
				Level{Loudness: f(-16.40), TruePeak: f(-0.10)}, Level{Loudness: f(-16.40), TruePeak: f(-0.10)}),
			expected: map[string]any{
				"tracks.audio_key":       bytes.Repeat([]byte{0x55}, 16),
				"albums.album_key":       bytes.Repeat([]byte{0x44}, 32),
				"tracks.samples":         int64(960000),
				"tracks.sample_rate":     int64(48000),
				"tracks.bits_per_sample": int64(24),
				"tracks.channels":        int64(2),
				"tracks.loudness":        -16.40,
				"tracks.true_peak":       -0.10,
				"albums.loudness":        -16.40,
				"albums.true_peak":       -0.10,
				"tracks.file_hash":       bytes.Repeat([]byte{0x66}, 32),
				"tracks.size":            int64(8192),
				"albums.rel_dir":         []byte("Tracks/c0ffee00"),
				"tracks.rel_path":        []byte("Tracks/c0ffee00/01 Glory Box.flac"),
				"albums.title":           "Glory Box",
				"albums.artist":          "Portishead",
				"albums.year":            nil,
				"albums.disc_total":      int64(1),
				"tracks.title":           "Glory Box",
				"tracks.artist":          "Portishead",
				"tracks.disc":            int64(1),
				"tracks.track":           int64(1),
				"albums.title_sort_key":  "glory box",
				"albums.artist_sort_key": "portishead",
				"tracks.title_sort_key":  "glory box",
				"tag.album":              "Glory Box",
				"tag.albumartist":        "Portishead",
				"tag.artist":             "Portishead",
				"tag.title":              "Glory Box",
				"tag.year":               nil,
				"tag.mb_albumid":         nil,
				"tag.comments":           nil,
				"tag.rg_track_gain":      -1.60,
				"tag.rg_track_peak":      0.988553,
				"tag.rg_album_gain":      -1.60,
				"tag.rg_album_peak":      0.988553,
				"tag.r128_track_gain":    nil,
				"tag.r128_album_gain":    nil,
				"tracks.genre":           nil,
				"albums.user_id":         owner,
				"albums.source":          "cd",
				"albums.store_url":       nil,
				"albums.admitted_at":     int64(1700000000000000),
			},
		},
	}

	if len(admissionFacts) == 0 {
		t.Fatal("admissionFacts is empty")
	}
	for _, fx := range fixtures {
		t.Run(fx.name, func(t *testing.T) {
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				if err := AddAlbum(ctx, tx, fx.album, 1700000000000000); err != nil {
					return err
				}
				return AddTrack(ctx, tx, fx.album, fx.track)
			})
			if err != nil {
				t.Fatalf("admit the fixture: %v", err)
			}
			if got := readColumn(t, h, `SELECT unit FROM albums WHERE id = ?`, fx.album.ID); got != fx.unit {
				t.Errorf("albums.unit = %#v, want %q", got, fx.unit)
			}
			tagValues := tagMap(t, fx.tags)
			for _, fact := range admissionFacts {
				want, ok := fx.expected[fact.where]
				if !ok {
					t.Errorf("fact %s (%s) has no expected literal in this fixture", fact.where, fact.row)
					continue
				}
				var got any
				table, column, _ := strings.Cut(fact.where, ".")
				switch table {
				case "albums":
					got = readColumn(t, h, `SELECT `+column+` FROM albums WHERE id = ?`, fx.album.ID)
				case "tracks":
					got = readColumn(t, h, `SELECT `+column+` FROM tracks WHERE id = ?`, fx.track.ID)
				case "tag":
					got = tagValues[column]
				default:
					t.Errorf("fact %s lives in %q, which this test cannot read", fact.where, table)
					continue
				}
				if !equalValue(got, want) {
					t.Errorf("%s = %#v, want %#v", fact.where, got, want)
				}
			}
		})
	}

	for _, fact := range admissionFacts {
		if !slices.Contains(designRows, fact.row) {
			t.Errorf("fact %s names %q, which is no design row", fact.where, fact.row)
		}
	}
	for _, row := range designRows {
		covered := slices.ContainsFunc(admissionFacts, func(f fact) bool { return f.row == row })
		task, isOwed := owed[row]
		switch {
		case isOwed && covered:
			t.Errorf("design row %q is owed by %s but has a fact; drop it from owed", row, task)
		case !isOwed && !covered:
			t.Errorf("design row %q has no fact in admissionFacts and is not owed", row)
		}
	}
	if len(owed) != 3 {
		t.Errorf("%d rows owed, want 3", len(owed))
	}
}

// readColumn reads one column of one row.
func readColumn(t *testing.T, h *store.Handle, query string, key id.ID) any {
	t.Helper()
	var v any
	if err := h.QueryRow(deadline(t), query, key).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

// tagMap is ts as the JSON object its field names key.
func tagMap(t *testing.T, ts tagio.TagSet) map[string]any {
	t.Helper()
	b, err := json.Marshal(ts)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// equalValue compares a stored or tagged value with a literal; a float
// matches to six decimals, the precision the gain literals carry.
func equalValue(got, want any) bool {
	switch w := want.(type) {
	case []byte:
		g, ok := got.([]byte)
		return ok && bytes.Equal(g, w)
	case float64:
		g, ok := got.(float64)
		return ok && fmt.Sprintf("%.6f", g) == fmt.Sprintf("%.6f", w)
	default:
		return got == want
	}
}
