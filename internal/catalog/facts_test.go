package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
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

// factsFixture is one admitted album of one track, the tags its file
// carries, and one literal for each fact, keyed by where it lives.
type factsFixture struct {
	name     string
	album    Album
	track    Track
	tags     tagio.TagSet
	unit     string
	expected map[string]any
	// genres are the album's genres and styles by position, where the
	// fact in expected is the first alone.
	genres []string
}

// TestAdmissionFacts is generated from admissionFacts: each fact must
// have a literal in each fixture below, and each admitted fixture must
// hold it. Fixture states: an unlisted album of one track, admitted at
// 1700000000000000 by a member with a store link, its track measured and
// its album measured, its file arriving with the genre Trip Hop, a comment, and a
// stale release id, and its files carrying a kept cover; and one track of a separate-tracks upload, admitted
// at 1700000000000000 as an album of its own under the upload's Tracks
// directory, with no year, no store link, and its track's level as the
// album's; a matched album of two discs, its one file the second disc's
// track, the first missing, its release sold at one https link and one
// http link and listed at
// another, its artist with a sort name that differs from the name, its
// file arriving with a lyric, a stale release id, a stale disambiguation,
// and a compilation flag, and its one genre name leading to Rock; and a
// matched various-artists album with no genre name whose one
// track credits two artists, the first named with letters the folding
// table maps, its file arriving flagged as no compilation; and a
// folder-admitted album of one track, unmeasured, with no year, its album
// and track naming the directory and the file a run read.
//
// Mutation: SortKey folds the name and never the sort name.
// Mutation: PurchaseLinks keeps every link.
// Mutation: PurchaseLinks keeps an http link.
// Mutation: AddTrack writes no credit rows.
// Mutation: AddAlbum writes no cover hash.
func TestAdmissionFacts(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "facts")
	f := func(v float64) *float64 { return &v }
	year := 1994
	comment, stale := "ripped with care", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	lyric, staleNote, yes, no := "la la la", "a stale disambiguation", true, false
	matchedYear, march, second, vaYear := 1998, 3, 2, 2011
	lookup := func(r rune) (string, bool) {
		ascii, ok := map[rune]string{'ö': "o", 'ó': "o"}[r]
		return ascii, ok
	}
	probeBand := Credit{MBID: "11111111-1111-4111-8111-111111111111", Name: "Probe Band", SortName: "Band, Probe",
		SortKey: SortKey("Probe Band", "Band, Probe", lookup)}
	variousArtists := Credit{MBID: "89ad4ac3-39f7-470e-963a-56509c546377", Name: "Various Artists",
		SortName: "Various Artists", SortKey: SortKey("Various Artists", "Various Artists", lookup)}
	bjork := Credit{MBID: "77777777-7777-4777-8777-777777777771", Name: "Björk", SortName: "Björk",
		SortKey: SortKey("Björk", "Björk", lookup)}
	boProbe := Credit{MBID: "77777777-7777-4777-8777-777777777772", Name: "Bo Probe", SortName: "Probe, Bo",
		SortKey: SortKey("Bo Probe", "Probe, Bo", lookup)}
	twoSides := musicbrainz.AppliedRelease{
		Album: "Two Sides", AlbumArtist: "Probe Band", AlbumArtistCredit: "Probe Band", AlbumArtistSort: "Band, Probe",
		AlbumArtists: []string{"Probe Band"}, AlbumArtistsCredit: []string{"Probe Band"}, AlbumArtistsSort: []string{"Band, Probe"},
		AlbumStatus: "Official", AlbumType: "album", AlbumTypes: []string{"album"}, Country: "GB",
		Year: 1998, Month: 3, Day: 2, OriginalYear: 1998, OriginalMonth: 3, OriginalDay: 2, DiscTotal: 2,
		MBAlbumArtistID: "11111111-1111-4111-8111-111111111111", MBAlbumArtistIDs: []string{"11111111-1111-4111-8111-111111111111"},
		MBAlbumID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", MBReleaseGroupID: "22222222-2222-4222-8222-222222222222",
		Tracks: []musicbrainz.AppliedTrack{
			{Title: "Track One", Artist: "Probe Band", ArtistSort: "Band, Probe", Disc: 1, Track: 1, TrackTotal: 1, Length: 4.25},
			{Title: "Track Two", Artist: "Probe Band", ArtistCredit: "Probe Band", ArtistSort: "Band, Probe",
				Artists: []string{"Probe Band"}, ArtistsSort: []string{"Band, Probe"},
				MBArtistID: "11111111-1111-4111-8111-111111111111", MBArtistIDs: []string{"11111111-1111-4111-8111-111111111111"},
				MBTrackID: "44444444-4444-4444-8444-444444444442", MBReleaseTrackID: "33333333-3333-4333-8333-333333333332",
				Disc: 2, DiscTitle: "The Encore", Media: "CD", Track: 1, TrackTotal: 1, Length: 3.5},
		},
	}
	compilation := musicbrainz.AppliedRelease{
		Album: "Probe Compilation", AlbumArtist: "Various Artists", AlbumArtistSort: "Various Artists",
		AlbumArtists: []string{"Various Artists"}, AlbumArtistsSort: []string{"Various Artists"}, Comp: true,
		Year: 2011, OriginalYear: 2011, DiscTotal: 1,
		MBAlbumArtistID: "89ad4ac3-39f7-470e-963a-56509c546377", MBAlbumID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
		MBReleaseGroupID: "55555555-5555-4555-8555-555555555555",
		Tracks: []musicbrainz.AppliedTrack{{Title: "Jóga", Artist: "Björk & Bo Probe", ArtistSort: "Björk & Probe, Bo",
			Artists: []string{"Björk", "Bo Probe"}, MBTrackID: "88888888-8888-4888-8888-888888888881",
			MBReleaseTrackID: "66666666-6666-4666-8666-666666666661", Disc: 1, Track: 1, TrackTotal: 1}},
	}

	fixtures := []factsFixture{
		{
			name:   "unlisted album",
			unit:   "album",
			genres: []string{"Electronic", "Trip Hop"},
			album: Album{
				ID: id.ID{0xa1}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "bought", StoreURL: "https://shop.example.invalid/dummy",
				AlbumKey: bytes.Repeat([]byte{0x11}, 32), RelDir: "Portishead/Dummy",
				Title: "Dummy", Artist: "Portishead", Year: &year, DiscTotal: 1,
				TitleSortKey: SortKey("Dummy", "", nil), ArtistSortKey: SortKey("Portishead", "", nil),
				Loudness: f(-19.00), TruePeak: f(-0.50), CoverHash: bytes.Repeat([]byte{0x44}, 32),
			},
			track: Track{
				ID: id.ID{0xb1}, RelPath: "Portishead/Dummy/01 Mysterons.flac", Disc: 1, Track: 1,
				Title: "Mysterons", Artist: "Portishead", Genre: "Trip Hop", TitleSortKey: SortKey("Mysterons", "", nil),
				AudioKey: bytes.Repeat([]byte{0x22}, 16), FileHash: bytes.Repeat([]byte{0x33}, 32), Size: 4096,
				SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 441000,
				Loudness: f(-20.05), TruePeak: f(-1.20),
			},
			tags: UnlistedTags(tagio.TagSet{Comments: &comment, MBAlbumID: &stale, Genres: []string{"Trip Hop"}},
				Names{Album: "Dummy", AlbumArtist: "Portishead", Artist: "Portishead", Title: "Mysterons", Year: &year,
					Disc: 1, Track: 1, TrackTotal: 1, DiscTotal: 1},
				Level{Loudness: f(-20.05), TruePeak: f(-1.20)}, Level{Loudness: f(-19.00), TruePeak: f(-0.50)}),
			expected: map[string]any{
				"tracks.audio_key":           bytes.Repeat([]byte{0x22}, 16),
				"albums.album_key":           bytes.Repeat([]byte{0x11}, 32),
				"tracks.samples":             int64(441000),
				"tracks.sample_rate":         int64(44100),
				"tracks.bits_per_sample":     int64(16),
				"tracks.channels":            int64(2),
				"tracks.loudness":            -20.05,
				"tracks.true_peak":           -1.20,
				"albums.loudness":            -19.00,
				"albums.true_peak":           -0.50,
				"tracks.file_hash":           bytes.Repeat([]byte{0x33}, 32),
				"tracks.size":                int64(4096),
				"albums.rel_dir":             []byte("Portishead/Dummy"),
				"tracks.rel_path":            []byte("Portishead/Dummy/01 Mysterons.flac"),
				"albums.title":               "Dummy",
				"albums.artist":              "Portishead",
				"albums.year":                int64(1994),
				"albums.disc_total":          int64(1),
				"tracks.title":               "Mysterons",
				"tracks.artist":              "Portishead",
				"tracks.disc":                int64(1),
				"tracks.track":               int64(1),
				"albums.title_sort_key":      "dummy",
				"albums.artist_sort_key":     "portishead",
				"tracks.title_sort_key":      "mysterons",
				"tag.album":                  "Dummy",
				"tag.albumartist":            "Portishead",
				"tag.artist":                 "Portishead",
				"tag.title":                  "Mysterons",
				"tag.year":                   1994.0,
				"tag.mb_albumid":             nil,
				"tag.comments":               "ripped with care",
				"tag.rg_track_gain":          2.05,
				"tag.rg_track_peak":          0.870964,
				"tag.rg_album_gain":          1.00,
				"tag.rg_album_peak":          0.944061,
				"tag.r128_track_gain":        nil,
				"tag.r128_album_gain":        nil,
				"tracks.genre":               "Trip Hop",
				"albums.mb_genres":           nil,
				"album_genres.genre_id":      int64(5),
				"albums.user_id":             owner,
				"albums.source":              "bought",
				"albums.store_url":           "https://shop.example.invalid/dummy",
				"albums.admitted_at":         int64(1700000000000000),
				"albums.origin_dir":          nil,
				"tracks.origin_path":         nil,
				"albums.cover_hash":          bytes.Repeat([]byte{0x44}, 32),
				"albums.mb_release_id":       nil,
				"albums.mb_release_group_id": nil,
				"albums.month":               nil,
				"albums.day":                 nil,
				"albums.original_year":       nil,
				"albums.missing_tracks":      nil,
				"albums.kind":                "album",
				"albums.other_kinds":         `[]`,
				"albums.compilation":         int64(0),
				"albums.disc_titles":         `[]`,
				"albums.release_links":       nil,
				"tracks.mb_recording_id":     nil,
				"tracks.mb_track_id":         nil,
				"album_artists.mb_artist_id": nil,
				"album_artists.name":         "Portishead",
				"album_artists.sort_name":    "Portishead",
				"album_artists.sort_key":     "portishead",
				"track_artists.mb_artist_id": nil,
				"track_artists.name":         nil,
				"track_artists.sort_name":    nil,
				"track_artists.sort_key":     nil,
				"tag.albumartist_sort":       nil,
				"tag.artist_sort":            nil,
				"tag.comp":                   nil,
				"tag.mb_releasegroupid":      nil,
				"tag.lyrics":                 nil,
			},
		},
		{
			name: "separate track",
			unit: "track",
			album: Album{
				ID: id.ID{0xa2}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "cd", OneTrack: true, Kind: "single", OtherKinds: []string{"live"},
				AlbumKey: bytes.Repeat([]byte{0x44}, 32), RelDir: "Tracks/c0ffee00",
				Title: "Glory Box", Artist: "Portishead", DiscTotal: 1,
				TitleSortKey: SortKey("Glory Box", "", nil), ArtistSortKey: SortKey("Portishead", "", nil),
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			track: Track{
				ID: id.ID{0xb2}, RelPath: "Tracks/c0ffee00/01 Glory Box.flac", Disc: 1, Track: 1,
				Title: "Glory Box", Artist: "Portishead", TitleSortKey: SortKey("Glory Box", "", nil),
				AudioKey: bytes.Repeat([]byte{0x55}, 16), FileHash: bytes.Repeat([]byte{0x66}, 32), Size: 8192,
				SampleRate: 48000, BitsPerSample: 24, Channels: 2, Samples: 960000,
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			tags: UnlistedTags(tagio.TagSet{MBAlbumID: &stale},
				Names{Album: "Glory Box", AlbumArtist: "Portishead", Artist: "Portishead", Title: "Glory Box",
					Disc: 1, Track: 1, TrackTotal: 1, DiscTotal: 1},
				Level{Loudness: f(-16.40), TruePeak: f(-0.10)}, Level{Loudness: f(-16.40), TruePeak: f(-0.10)}),
			expected: map[string]any{
				"tracks.audio_key":           bytes.Repeat([]byte{0x55}, 16),
				"albums.album_key":           bytes.Repeat([]byte{0x44}, 32),
				"tracks.samples":             int64(960000),
				"tracks.sample_rate":         int64(48000),
				"tracks.bits_per_sample":     int64(24),
				"tracks.channels":            int64(2),
				"tracks.loudness":            -16.40,
				"tracks.true_peak":           -0.10,
				"albums.loudness":            -16.40,
				"albums.true_peak":           -0.10,
				"tracks.file_hash":           bytes.Repeat([]byte{0x66}, 32),
				"tracks.size":                int64(8192),
				"albums.rel_dir":             []byte("Tracks/c0ffee00"),
				"tracks.rel_path":            []byte("Tracks/c0ffee00/01 Glory Box.flac"),
				"albums.title":               "Glory Box",
				"albums.artist":              "Portishead",
				"albums.year":                nil,
				"albums.disc_total":          int64(1),
				"tracks.title":               "Glory Box",
				"tracks.artist":              "Portishead",
				"tracks.disc":                int64(1),
				"tracks.track":               int64(1),
				"albums.title_sort_key":      "glory box",
				"albums.artist_sort_key":     "portishead",
				"tracks.title_sort_key":      "glory box",
				"tag.album":                  "Glory Box",
				"tag.albumartist":            "Portishead",
				"tag.artist":                 "Portishead",
				"tag.title":                  "Glory Box",
				"tag.year":                   nil,
				"tag.mb_albumid":             nil,
				"tag.comments":               nil,
				"tag.rg_track_gain":          -1.60,
				"tag.rg_track_peak":          0.988553,
				"tag.rg_album_gain":          -1.60,
				"tag.rg_album_peak":          0.988553,
				"tag.r128_track_gain":        nil,
				"tag.r128_album_gain":        nil,
				"tracks.genre":               nil,
				"albums.mb_genres":           nil,
				"album_genres.genre_id":      nil,
				"albums.user_id":             owner,
				"albums.source":              "cd",
				"albums.store_url":           nil,
				"albums.admitted_at":         int64(1700000000000000),
				"albums.origin_dir":          nil,
				"tracks.origin_path":         nil,
				"albums.cover_hash":          nil,
				"albums.mb_release_id":       nil,
				"albums.mb_release_group_id": nil,
				"albums.month":               nil,
				"albums.day":                 nil,
				"albums.original_year":       nil,
				"albums.missing_tracks":      nil,
				"albums.kind":                "song",
				"albums.other_kinds":         `[]`,
				"albums.compilation":         int64(0),
				"albums.disc_titles":         `[]`,
				"albums.release_links":       nil,
				"tracks.mb_recording_id":     nil,
				"tracks.mb_track_id":         nil,
				"album_artists.mb_artist_id": nil,
				"album_artists.name":         "Portishead",
				"album_artists.sort_name":    "Portishead",
				"album_artists.sort_key":     "portishead",
				"track_artists.mb_artist_id": nil,
				"track_artists.name":         nil,
				"track_artists.sort_name":    nil,
				"track_artists.sort_key":     nil,
				"tag.albumartist_sort":       nil,
				"tag.artist_sort":            nil,
				"tag.comp":                   nil,
				"tag.mb_releasegroupid":      nil,
				"tag.lyrics":                 nil,
			},
		},
		{
			name:   "matched multi-disc album",
			unit:   "album",
			genres: []string{"Rock", "Heavy Metal", "Metal"},
			album: Album{
				ID: id.ID{0xa3}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "bought", AlbumKey: bytes.Repeat([]byte{0x77}, 32), RelDir: "Probe Band/Two Sides",
				Title: "Two Sides", Artist: "Probe Band", Year: &matchedYear, Month: &march, Day: &second,
				OriginalYear: &matchedYear, DiscTotal: 2,
				TitleSortKey: SortKey("Two Sides", "", lookup), ArtistSortKey: SortKey("Probe Band", "Band, Probe", lookup),
				ReleaseID: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", ReleaseGroupID: "22222222-2222-4222-8222-222222222222",
				MissingTracks: []MissingTrack{{Disc: 1, Position: 1, Title: "Track One", Length: 4.25}},
				Kind:          "album", DiscTitles: []DiscTitle{{Disc: 2, Title: "The Encore"}},
				Genres: &musicbrainz.Genres{Album: []musicbrainz.GenreCount{{Name: "heavy metal", Count: 3}}},
				Links: PurchaseLinks([]musicbrainz.ArtistLink{
					{Type: "discogs", URL: "https://www.discogs.com/release/42"},
					{Type: "purchase for download", URL: "https://shop.example.invalid/two-sides"},
					{Type: "purchase for mail-order", URL: "http://shop.example.invalid/two-sides-cd"},
				}),
				Artists:  []Credit{probeBand},
				Loudness: f(-19.00), TruePeak: f(-0.50),
			},
			track: Track{
				ID: id.ID{0xb3}, RelPath: "Probe Band/Two Sides/2-01 Track Two.flac", Disc: 2, Track: 1,
				Title: "Track Two", Artist: "Probe Band", Genre: "Rock", TitleSortKey: SortKey("Track Two", "", lookup),
				RecordingID: "44444444-4444-4444-8444-444444444442", TrackID: "33333333-3333-4333-8333-333333333332",
				Artists:  []Credit{probeBand},
				AudioKey: bytes.Repeat([]byte{0x88}, 16), FileHash: bytes.Repeat([]byte{0x99}, 32), Size: 2048,
				SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 154350,
				Loudness: f(-20.05), TruePeak: f(-1.20),
			},
			tags: MatchedTags(tagio.TagSet{Comments: &comment, Lyrics: &lyric, MBAlbumID: &stale, AlbumDisambig: &staleNote,
				Comp: &yes, Genres: []string{"Rock"}}, &twoSides, twoSides.Tracks[1],
				Level{Loudness: f(-20.05), TruePeak: f(-1.20)}, Level{Loudness: f(-19.00), TruePeak: f(-0.50)}),
			expected: map[string]any{
				"tracks.audio_key":           bytes.Repeat([]byte{0x88}, 16),
				"albums.album_key":           bytes.Repeat([]byte{0x77}, 32),
				"tracks.samples":             int64(154350),
				"tracks.sample_rate":         int64(44100),
				"tracks.bits_per_sample":     int64(16),
				"tracks.channels":            int64(2),
				"tracks.loudness":            -20.05,
				"tracks.true_peak":           -1.20,
				"albums.loudness":            -19.00,
				"albums.true_peak":           -0.50,
				"tracks.file_hash":           bytes.Repeat([]byte{0x99}, 32),
				"tracks.size":                int64(2048),
				"albums.rel_dir":             []byte("Probe Band/Two Sides"),
				"tracks.rel_path":            []byte("Probe Band/Two Sides/2-01 Track Two.flac"),
				"albums.title":               "Two Sides",
				"albums.artist":              "Probe Band",
				"albums.year":                int64(1998),
				"albums.disc_total":          int64(2),
				"tracks.title":               "Track Two",
				"tracks.artist":              "Probe Band",
				"tracks.disc":                int64(2),
				"tracks.track":               int64(1),
				"albums.title_sort_key":      "two sides",
				"albums.artist_sort_key":     "band, probe",
				"tracks.title_sort_key":      "track two",
				"tag.album":                  "Two Sides",
				"tag.albumartist":            "Probe Band",
				"tag.artist":                 "Probe Band",
				"tag.title":                  "Track Two",
				"tag.year":                   1998.0,
				"tag.mb_albumid":             "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
				"tag.comments":               "ripped with care",
				"tag.rg_track_gain":          2.05,
				"tag.rg_track_peak":          0.870964,
				"tag.rg_album_gain":          1.00,
				"tag.rg_album_peak":          0.944061,
				"tag.r128_track_gain":        nil,
				"tag.r128_album_gain":        nil,
				"tracks.genre":               "Rock",
				"albums.mb_genres":           `{"album":[{"name":"heavy metal","count":3}],"artist":[]}`,
				"album_genres.genre_id":      int64(14),
				"albums.user_id":             owner,
				"albums.source":              "bought",
				"albums.store_url":           nil,
				"albums.admitted_at":         int64(1700000000000000),
				"albums.origin_dir":          nil,
				"tracks.origin_path":         nil,
				"albums.cover_hash":          nil,
				"albums.mb_release_id":       "cccccccc-cccc-4ccc-8ccc-cccccccccccc",
				"albums.mb_release_group_id": "22222222-2222-4222-8222-222222222222",
				"albums.month":               int64(3),
				"albums.day":                 int64(2),
				"albums.original_year":       int64(1998),
				"albums.missing_tracks":      `[{"disc":1,"position":1,"title":"Track One","length":4.25}]`,
				"albums.kind":                "album",
				"albums.other_kinds":         `[]`,
				"albums.compilation":         int64(0),
				"albums.disc_titles":         `[{"disc":2,"title":"The Encore"}]`,
				"albums.release_links":       `[{"type":"purchase for download","url":"https://shop.example.invalid/two-sides"}]`,
				"tracks.mb_recording_id":     "44444444-4444-4444-8444-444444444442",
				"tracks.mb_track_id":         "33333333-3333-4333-8333-333333333332",
				"album_artists.mb_artist_id": "11111111-1111-4111-8111-111111111111",
				"album_artists.name":         "Probe Band",
				"album_artists.sort_name":    "Band, Probe",
				"album_artists.sort_key":     "band, probe",
				"track_artists.mb_artist_id": "11111111-1111-4111-8111-111111111111",
				"track_artists.name":         "Probe Band",
				"track_artists.sort_name":    "Band, Probe",
				"track_artists.sort_key":     "band, probe",
				"tag.albumartist_sort":       "Band, Probe",
				"tag.artist_sort":            "Band, Probe",
				"tag.comp":                   nil,
				"tag.mb_releasegroupid":      "22222222-2222-4222-8222-222222222222",
				"tag.lyrics":                 "la la la",
			},
		},
		{
			name: "matched various-artists album",
			unit: "album",
			album: Album{
				ID: id.ID{0xa4}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "cd", AlbumKey: bytes.Repeat([]byte{0xaa}, 32), RelDir: "Various Artists/Probe Compilation",
				Title: "Probe Compilation", Artist: "Various Artists", Year: &vaYear, OriginalYear: &vaYear, DiscTotal: 1,
				TitleSortKey:  SortKey("Probe Compilation", "", lookup),
				ArtistSortKey: SortKey("Various Artists", "Various Artists", lookup),
				ReleaseID:     "dddddddd-dddd-4ddd-8ddd-dddddddddddd", ReleaseGroupID: "55555555-5555-4555-8555-555555555555",
				Kind: "compilation", OtherKinds: []string{"album"}, Compilation: true,
				Genres:   &musicbrainz.Genres{},
				Artists:  []Credit{variousArtists},
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			track: Track{
				ID: id.ID{0xb4}, RelPath: "Various Artists/Probe Compilation/01 Jóga.flac", Disc: 1, Track: 1,
				Title: "Jóga", Artist: "Björk & Bo Probe", TitleSortKey: SortKey("Jóga", "", lookup),
				RecordingID: "88888888-8888-4888-8888-888888888881", TrackID: "66666666-6666-4666-8666-666666666661",
				Artists:  []Credit{bjork, boProbe},
				AudioKey: bytes.Repeat([]byte{0xbb}, 16), FileHash: bytes.Repeat([]byte{0xcc}, 32), Size: 1024,
				SampleRate: 48000, BitsPerSample: 24, Channels: 2, Samples: 192000,
				Loudness: f(-16.40), TruePeak: f(-0.10),
			},
			tags: MatchedTags(tagio.TagSet{MBAlbumID: &stale, Comp: &no}, &compilation, compilation.Tracks[0],
				Level{Loudness: f(-16.40), TruePeak: f(-0.10)}, Level{Loudness: f(-16.40), TruePeak: f(-0.10)}),
			expected: map[string]any{
				"tracks.audio_key":           bytes.Repeat([]byte{0xbb}, 16),
				"albums.album_key":           bytes.Repeat([]byte{0xaa}, 32),
				"tracks.samples":             int64(192000),
				"tracks.sample_rate":         int64(48000),
				"tracks.bits_per_sample":     int64(24),
				"tracks.channels":            int64(2),
				"tracks.loudness":            -16.40,
				"tracks.true_peak":           -0.10,
				"albums.loudness":            -16.40,
				"albums.true_peak":           -0.10,
				"tracks.file_hash":           bytes.Repeat([]byte{0xcc}, 32),
				"tracks.size":                int64(1024),
				"albums.rel_dir":             []byte("Various Artists/Probe Compilation"),
				"tracks.rel_path":            []byte("Various Artists/Probe Compilation/01 Jóga.flac"),
				"albums.title":               "Probe Compilation",
				"albums.artist":              "Various Artists",
				"albums.year":                int64(2011),
				"albums.disc_total":          int64(1),
				"tracks.title":               "Jóga",
				"tracks.artist":              "Björk & Bo Probe",
				"tracks.disc":                int64(1),
				"tracks.track":               int64(1),
				"albums.title_sort_key":      "probe compilation",
				"albums.artist_sort_key":     "various artists",
				"tracks.title_sort_key":      "joga",
				"tag.album":                  "Probe Compilation",
				"tag.albumartist":            "Various Artists",
				"tag.artist":                 "Björk & Bo Probe",
				"tag.title":                  "Jóga",
				"tag.year":                   2011.0,
				"tag.mb_albumid":             "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
				"tag.comments":               nil,
				"tag.rg_track_gain":          -1.60,
				"tag.rg_track_peak":          0.988553,
				"tag.rg_album_gain":          -1.60,
				"tag.rg_album_peak":          0.988553,
				"tag.r128_track_gain":        nil,
				"tag.r128_album_gain":        nil,
				"tracks.genre":               nil,
				"albums.mb_genres":           `{"album":[],"artist":[]}`,
				"album_genres.genre_id":      nil,
				"albums.user_id":             owner,
				"albums.source":              "cd",
				"albums.store_url":           nil,
				"albums.admitted_at":         int64(1700000000000000),
				"albums.origin_dir":          nil,
				"tracks.origin_path":         nil,
				"albums.cover_hash":          nil,
				"albums.mb_release_id":       "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
				"albums.mb_release_group_id": "55555555-5555-4555-8555-555555555555",
				"albums.month":               nil,
				"albums.day":                 nil,
				"albums.original_year":       int64(2011),
				"albums.missing_tracks":      nil,
				"albums.kind":                "compilation",
				"albums.other_kinds":         `["album"]`,
				"albums.compilation":         int64(1),
				"albums.disc_titles":         `[]`,
				"albums.release_links":       nil,
				"tracks.mb_recording_id":     "88888888-8888-4888-8888-888888888881",
				"tracks.mb_track_id":         "66666666-6666-4666-8666-666666666661",
				"album_artists.mb_artist_id": "89ad4ac3-39f7-470e-963a-56509c546377",
				"album_artists.name":         "Various Artists",
				"album_artists.sort_name":    "Various Artists",
				"album_artists.sort_key":     "various artists",
				"track_artists.mb_artist_id": "77777777-7777-4777-8777-777777777771",
				"track_artists.name":         "Björk",
				"track_artists.sort_name":    "Björk",
				"track_artists.sort_key":     "bjork",
				"tag.albumartist_sort":       "Various Artists",
				"tag.artist_sort":            "Björk & Probe, Bo",
				"tag.comp":                   true,
				"tag.mb_releasegroupid":      "55555555-5555-4555-8555-555555555555",
				"tag.lyrics":                 nil,
			},
		},
		{
			name: "folder-admitted album",
			unit: "album",
			album: Album{
				ID: id.ID{0xa5}, Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "folder_admit", AlbumKey: bytes.Repeat([]byte{0x15}, 32), RelDir: "Portishead/Portishead",
				Title: "Portishead", Artist: "Portishead", DiscTotal: 1,
				TitleSortKey: SortKey("Portishead", "", nil), ArtistSortKey: SortKey("Portishead", "", nil),
				OriginDir: "/srv/music/Portishead (1997)",
			},
			track: Track{
				ID: id.ID{0xb5}, RelPath: "Portishead/Portishead/01 Cowboys.flac", Disc: 1, Track: 1,
				Title: "Cowboys", Artist: "Portishead", TitleSortKey: SortKey("Cowboys", "", nil),
				AudioKey: bytes.Repeat([]byte{0x25}, 16), FileHash: bytes.Repeat([]byte{0x35}, 32), Size: 2048,
				SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 220500,
				OriginPath: "/srv/music/Portishead (1997)/01 - Cowboys.flac",
			},
			tags: UnlistedTags(tagio.TagSet{},
				Names{Album: "Portishead", AlbumArtist: "Portishead", Artist: "Portishead", Title: "Cowboys",
					Disc: 1, Track: 1, TrackTotal: 1, DiscTotal: 1},
				Level{}, Level{}),
			expected: map[string]any{
				"tracks.audio_key":           bytes.Repeat([]byte{0x25}, 16),
				"albums.album_key":           bytes.Repeat([]byte{0x15}, 32),
				"tracks.samples":             int64(220500),
				"tracks.sample_rate":         int64(44100),
				"tracks.bits_per_sample":     int64(16),
				"tracks.channels":            int64(2),
				"tracks.loudness":            nil,
				"tracks.true_peak":           nil,
				"albums.loudness":            nil,
				"albums.true_peak":           nil,
				"tracks.file_hash":           bytes.Repeat([]byte{0x35}, 32),
				"tracks.size":                int64(2048),
				"albums.rel_dir":             []byte("Portishead/Portishead"),
				"tracks.rel_path":            []byte("Portishead/Portishead/01 Cowboys.flac"),
				"albums.title":               "Portishead",
				"albums.artist":              "Portishead",
				"albums.year":                nil,
				"albums.disc_total":          int64(1),
				"tracks.title":               "Cowboys",
				"tracks.artist":              "Portishead",
				"tracks.disc":                int64(1),
				"tracks.track":               int64(1),
				"albums.title_sort_key":      "portishead",
				"albums.artist_sort_key":     "portishead",
				"tracks.title_sort_key":      "cowboys",
				"tag.album":                  "Portishead",
				"tag.albumartist":            "Portishead",
				"tag.artist":                 "Portishead",
				"tag.title":                  "Cowboys",
				"tag.year":                   nil,
				"tag.mb_albumid":             nil,
				"tag.comments":               nil,
				"tag.rg_track_gain":          nil,
				"tag.rg_track_peak":          nil,
				"tag.rg_album_gain":          nil,
				"tag.rg_album_peak":          nil,
				"tag.r128_track_gain":        nil,
				"tag.r128_album_gain":        nil,
				"tracks.genre":               nil,
				"albums.mb_genres":           nil,
				"album_genres.genre_id":      nil,
				"albums.user_id":             owner,
				"albums.source":              "folder_admit",
				"albums.store_url":           nil,
				"albums.admitted_at":         int64(1700000000000000),
				"albums.origin_dir":          []byte("/srv/music/Portishead (1997)"),
				"tracks.origin_path":         []byte("/srv/music/Portishead (1997)/01 - Cowboys.flac"),
				"albums.cover_hash":          nil,
				"albums.mb_release_id":       nil,
				"albums.mb_release_group_id": nil,
				"albums.month":               nil,
				"albums.day":                 nil,
				"albums.original_year":       nil,
				"albums.missing_tracks":      nil,
				"albums.kind":                "album",
				"albums.other_kinds":         `[]`,
				"albums.compilation":         int64(0),
				"albums.disc_titles":         `[]`,
				"albums.release_links":       nil,
				"tracks.mb_recording_id":     nil,
				"tracks.mb_track_id":         nil,
				"album_artists.mb_artist_id": nil,
				"album_artists.name":         "Portishead",
				"album_artists.sort_name":    "Portishead",
				"album_artists.sort_key":     "portishead",
				"track_artists.mb_artist_id": nil,
				"track_artists.name":         nil,
				"track_artists.sort_name":    nil,
				"track_artists.sort_key":     nil,
				"tag.albumartist_sort":       nil,
				"tag.artist_sort":            nil,
				"tag.comp":                   nil,
				"tag.mb_releasegroupid":      nil,
				"tag.lyrics":                 nil,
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
				if err := AddTrack(ctx, tx, fx.album, fx.track); err != nil {
					return err
				}
				return FillGenres(ctx, tx, fx.album.ID)
			})
			if err != nil {
				t.Fatalf("admit the fixture: %v", err)
			}
			if got := readColumn(t, h, `SELECT unit FROM albums WHERE id = ?`, fx.album.ID); got != fx.unit {
				t.Errorf("albums.unit = %#v, want %q", got, fx.unit)
			}
			if got := albumGenres(t, h, fx.album.ID); !slices.Equal(got, fx.genres) {
				t.Errorf("the album's genres = %q, want %q", got, fx.genres)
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
				case "album_artists":
					got = firstRow(t, h, `SELECT ar.`+column+` FROM album_artists c JOIN artists ar ON ar.id = c.artist_id
						WHERE c.album_id = ? AND c.position = 0`, fx.album.ID)
				case "album_genres":
					got = firstRow(t, h, `SELECT `+column+` FROM album_genres WHERE album_id = ? AND position = 1`, fx.album.ID)
				case "track_artists":
					got = firstRow(t, h, `SELECT ar.`+column+` FROM track_artists c JOIN artists ar ON ar.id = c.artist_id
						WHERE c.track_id = ? AND c.position = 0`, fx.track.ID)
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
		if !slices.ContainsFunc(admissionFacts, func(f fact) bool { return f.row == row }) {
			t.Errorf("design row %q has no fact in admissionFacts", row)
		}
	}
}

// firstRow reads one column of an album's or a track's first credited
// artist, or of an album's first genre, nil when it has none.
func firstRow(t *testing.T, h *store.Handle, query string, key id.ID) any {
	t.Helper()
	var v any
	err := h.QueryRow(deadline(t), query, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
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
