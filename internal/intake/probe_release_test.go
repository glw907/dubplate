package intake

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The release ids TestProbeStoresTheRelease serves.
const (
	multiDiscRelease = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	vaRelease        = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	pseudoRelease    = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	actualRelease    = "ffffffff-ffff-4fff-8fff-ffffffffffff"
)

// multiDiscJSON is a two-disc release with one track on each disc, the
// second disc titled.
const multiDiscJSON = `{"id": "` + multiDiscRelease + `", "title": "Two Sides", "status": "Official",
	"date": "2004-05-17", "country": "GB", "barcode": "5021732101234", "asin": "B0001XYZ",
	"text-representation": {"language": "eng", "script": "Latn"},
	"artist-credit": [{"name": "Probe Band", "joinphrase": "", "artist": {"id": "11111111-1111-4111-8111-111111111111",
		"name": "Probe Band", "sort-name": "Band, Probe"}}],
	"label-info": [{"catalog-number": "PB-001", "label": {"name": "Probe Records"}}],
	"release-group": {"id": "22222222-2222-4222-8222-222222222222", "primary-type": "Album",
		"secondary-types": ["Live"], "first-release-date": "1998-03-02"},
	"media": [
		{"position": 1, "title": "", "format": "CD", "track-count": 1, "tracks": [
			{"id": "33333333-3333-4333-8333-333333333331", "position": 1, "number": "1", "title": "Track One",
			"length": 4250, "artist-credit": [],
			"recording": {"id": "44444444-4444-4444-8444-444444444441", "title": "Track One", "length": 4000,
				"video": false, "artist-credit": [{"name": "Probe Band", "joinphrase": "",
				"artist": {"id": "11111111-1111-4111-8111-111111111111", "name": "Probe Band", "sort-name": "Band, Probe"}}]}}]},
		{"position": 2, "title": "The Encore", "format": "CD", "track-count": 1, "tracks": [
			{"id": "33333333-3333-4333-8333-333333333332", "position": 1, "number": "1", "title": "Track Two",
			"length": 3500, "artist-credit": [],
			"recording": {"id": "44444444-4444-4444-8444-444444444442", "title": "Track Two", "length": 3500,
				"video": false, "artist-credit": [{"name": "Probe Band", "joinphrase": "",
				"artist": {"id": "11111111-1111-4111-8111-111111111111", "name": "Probe Band", "sort-name": "Band, Probe"}}]}}]}],
	"relations": []}`

// vaJSON is a various-artists release whose two tracks credit two
// artists, the first under a name other than the artist's own.
const vaJSON = `{"id": "` + vaRelease + `", "title": "Probe Compilation", "status": "Official", "date": "2011",
	"artist-credit": [{"name": "Various Artists", "joinphrase": "", "artist": {"id": "89ad4ac3-39f7-470e-963a-56509c546377",
		"name": "Various Artists", "sort-name": "Various Artists"}}],
	"release-group": {"id": "55555555-5555-4555-8555-555555555555", "primary-type": "Album",
		"secondary-types": ["Compilation"], "first-release-date": "2011"},
	"media": [{"position": 1, "title": "", "format": "Digital Media", "track-count": 2, "tracks": [
		{"id": "66666666-6666-4666-8666-666666666661", "position": 1, "number": "1", "title": "Track One",
		"length": 4000, "artist-credit": [{"name": "Ann Example", "joinphrase": " & ",
			"artist": {"id": "77777777-7777-4777-8777-777777777771", "name": "Anne Example", "sort-name": "Example, Anne"}},
			{"name": "Bo Probe", "joinphrase": "", "artist": {"id": "77777777-7777-4777-8777-777777777772",
			"name": "Bo Probe", "sort-name": "Probe, Bo"}}],
		"recording": {"id": "88888888-8888-4888-8888-888888888881", "title": "Track One", "video": false,
			"artist-credit": []}},
		{"id": "66666666-6666-4666-8666-666666666662", "position": 2, "number": "2", "title": "Track Two",
		"length": 3000, "artist-credit": [],
		"recording": {"id": "88888888-8888-4888-8888-888888888882", "title": "Track Two", "video": false,
			"artist-credit": [{"name": "Cy Sample", "joinphrase": "", "artist": {"id": "77777777-7777-4777-8777-777777777773",
			"name": "Cy Sample", "sort-name": "Sample, Cy"}}]}}]}],
	"relations": []}`

// pseudoJSON is a pseudo-release, a transliterated tracklist of
// actualJSON, which carries the dates, label, and barcode.
const pseudoJSON = `{"id": "` + pseudoRelease + `", "title": "Probe Album", "status": "Pseudo-Release",
	"text-representation": {"language": "jpn", "script": "Latn"},
	"artist-credit": [{"name": "Probe Artist", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
		"name": "Probe Artist", "sort-name": "Artist, Probe"}}],
	"release-group": {"id": "aaaaaaaa-0000-4000-8000-000000000001", "primary-type": "Single",
		"first-release-date": "2009-11-04"},
	"media": [{"position": 1, "title": "", "format": "CD", "track-count": 2, "tracks": [
		{"id": "aaaaaaaa-0000-4000-8000-000000000011", "position": 1, "number": "1", "title": "Track One",
		"length": 2000, "artist-credit": [],
		"recording": {"id": "aaaaaaaa-0000-4000-8000-000000000021", "title": "Torakku Wan", "video": false,
			"artist-credit": [{"name": "Probe Artist", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
			"name": "Probe Artist", "sort-name": "Artist, Probe"}}]}},
		{"id": "aaaaaaaa-0000-4000-8000-000000000012", "position": 2, "number": "2", "title": "Track Two",
		"length": 2500, "artist-credit": [],
		"recording": {"id": "aaaaaaaa-0000-4000-8000-000000000022", "title": "Torakku Tsu", "video": false,
			"artist-credit": [{"name": "Probe Artist", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
			"name": "Probe Artist", "sort-name": "Artist, Probe"}}]}}]}],
	"relations": [{"target-type": "release", "type": "transl-tracklisting", "direction": "backward",
		"release": {"id": "` + actualRelease + `"}}]}`

const actualJSON = `{"id": "` + actualRelease + `", "title": "プローブ・アルバム", "status": "Official",
	"date": "2009-12-09", "country": "JP", "barcode": "4988064123456",
	"text-representation": {"language": "jpn", "script": "Jpan"},
	"artist-credit": [{"name": "プローブ", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
		"name": "Probe Artist", "sort-name": "Artist, Probe"}}],
	"label-info": [{"catalog-number": "AVCD-1", "label": {"name": "Probe Japan"}}],
	"release-group": {"id": "aaaaaaaa-0000-4000-8000-000000000001", "primary-type": "Single",
		"first-release-date": "2009-11-04"},
	"media": [{"position": 1, "title": "", "format": "CD", "track-count": 2, "tracks": [
		{"id": "aaaaaaaa-0000-4000-8000-000000000031", "position": 1, "number": "1", "title": "トラック・ワン",
		"length": 2000, "artist-credit": [],
		"recording": {"id": "aaaaaaaa-0000-4000-8000-000000000021", "title": "Torakku Wan", "video": false,
			"artist-credit": [{"name": "プローブ", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
			"name": "Probe Artist", "sort-name": "Artist, Probe"}}]}},
		{"id": "aaaaaaaa-0000-4000-8000-000000000032", "position": 2, "number": "2", "title": "トラック・ツー",
		"length": 2500, "artist-credit": [],
		"recording": {"id": "aaaaaaaa-0000-4000-8000-000000000022", "title": "Torakku Tsu", "video": false,
			"artist-credit": [{"name": "プローブ", "joinphrase": "", "artist": {"id": "99999999-9999-4999-8999-999999999999",
			"name": "Probe Artist", "sort-name": "Artist, Probe"}}]}}]}],
	"relations": [{"target-type": "url", "type": "discogs", "url": {"resource": "https://www.discogs.com/release/42"}}]}`

// storedRelease is the release under match_candidate's release key, in
// the fields this test reads.
type storedRelease struct {
	Album            string   `json:"album"`
	AlbumArtist      string   `json:"albumartist"`
	AlbumArtistSort  string   `json:"albumartist_sort"`
	AlbumArtists     []string `json:"albumartists"`
	AlbumTypes       []string `json:"albumtypes"`
	Barcode          string   `json:"barcode"`
	CatalogNum       string   `json:"catalognum"`
	Comp             bool     `json:"comp"`
	Country          string   `json:"country"`
	Year             int      `json:"year"`
	Month            int      `json:"month"`
	Day              int      `json:"day"`
	OriginalYear     int      `json:"original_year"`
	DiscTotal        int      `json:"disctotal"`
	Label            string   `json:"label"`
	Script           string   `json:"script"`
	MBAlbumID        string   `json:"mb_albumid"`
	MBReleaseGroupID string   `json:"mb_releasegroupid"`
	Tracks           []storedTrack
}

type storedTrack struct {
	Title            string   `json:"title"`
	Artist           string   `json:"artist"`
	ArtistCredit     string   `json:"artist_credit"`
	ArtistSort       string   `json:"artist_sort"`
	Artists          []string `json:"artists"`
	MBArtistIDs      []string `json:"mb_artistids"`
	MBTrackID        string   `json:"mb_trackid"`
	MBReleaseTrackID string   `json:"mb_releasetrackid"`
	Disc             int      `json:"disc"`
	DiscTitle        string   `json:"disctitle"`
	Track            int      `json:"track"`
	TrackTotal       int      `json:"tracktotal"`
	Media            string   `json:"media"`
	Length           float64  `json:"length"`
}

// A strong match whose release carries too much credit text to store is
// not accepted: admission would have nothing to tag it from. The bulk is
// in the sort names, which the matcher never scores, so the match itself
// stays strong.
//
// Mutation: the probe accepts a match with no stored release (the state
// is accepted).
func TestProbeRefusesAReleaseTooLargeToStore(t *testing.T) {
	huge := fmt.Sprintf(`"sort-name": %q`, strings.Repeat("Artist, Probe ", 30_000))
	body := strings.ReplaceAll(releaseJSON(strongRelease, "Probe Artist", "Probe Album", "Track One", "Track Two"),
		`"sort-name": "Probe Artist"`, huge)
	fake := newMBFake(t, &mbFake{releases: map[string]string{strongRelease: body}})
	f, _ := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "match_unavailable" {
		t.Errorf("state = %q (%s), want match_unavailable", got, eventKinds(t, f.h, sub))
	}
}

// An accepted album's match_candidate holds the release as its tags
// will be written, every track with its length, from one request a
// release: for a pseudo-release, its actual release's dates, label,
// barcode, and credits beside its own titles.
//
// Mutation: the probe stores no release (every case fails); the probe
// stores a pseudo-release's own credits (pseudo fails on the barcode).
func TestProbeStoresTheRelease(t *testing.T) {
	tests := []struct {
		name     string
		releases map[string]string
		tracks   func(*testing.T) [][]byte
		want     storedRelease
		barcode  string
		requests []string
	}{
		{
			name:     "multi-disc",
			releases: map[string]string{multiDiscRelease: multiDiscJSON},
			tracks: func(t *testing.T) [][]byte {
				return taggedAlbum(t, "Probe Band", "Two Sides", [2]string{"MUSICBRAINZ_ALBUMID", multiDiscRelease})
			},
			want: storedRelease{
				Album: "Two Sides", AlbumArtist: "Probe Band", AlbumArtistSort: "Band, Probe",
				AlbumArtists: []string{"Probe Band"}, AlbumTypes: []string{"album", "live"},
				Barcode: "5021732101234", CatalogNum: "PB-001", Country: "GB",
				Year: 1998, Month: 3, Day: 2, OriginalYear: 1998, DiscTotal: 2, Label: "Probe Records", Script: "Latn",
				MBAlbumID: multiDiscRelease, MBReleaseGroupID: "22222222-2222-4222-8222-222222222222",
				Tracks: []storedTrack{
					{Title: "Track One", Artist: "Probe Band", ArtistCredit: "Probe Band", ArtistSort: "Band, Probe",
						Artists: []string{"Probe Band"}, MBArtistIDs: []string{"11111111-1111-4111-8111-111111111111"},
						MBTrackID: "44444444-4444-4444-8444-444444444441", MBReleaseTrackID: "33333333-3333-4333-8333-333333333331",
						Disc: 1, Track: 1, TrackTotal: 1, Media: "CD", Length: 4.25},
					{Title: "Track Two", Artist: "Probe Band", ArtistCredit: "Probe Band", ArtistSort: "Band, Probe",
						Artists: []string{"Probe Band"}, MBArtistIDs: []string{"11111111-1111-4111-8111-111111111111"},
						MBTrackID: "44444444-4444-4444-8444-444444444442", MBReleaseTrackID: "33333333-3333-4333-8333-333333333332",
						Disc: 2, DiscTitle: "The Encore", Track: 1, TrackTotal: 1, Media: "CD", Length: 3.5},
				},
			},
			barcode:  "5021732101234",
			requests: []string{"/ws/2/release/" + multiDiscRelease},
		},
		{
			name:     "various artists",
			releases: map[string]string{vaRelease: vaJSON},
			tracks: func(t *testing.T) [][]byte {
				return taggedAlbum(t, "Various Artists", "Probe Compilation", [2]string{"MUSICBRAINZ_ALBUMID", vaRelease})
			},
			want: storedRelease{
				Album: "Probe Compilation", AlbumArtist: "Various Artists", AlbumArtistSort: "Various Artists",
				AlbumArtists: []string{"Various Artists"}, AlbumTypes: []string{"album", "compilation"}, Comp: true,
				Year: 2011, OriginalYear: 2011, DiscTotal: 1,
				MBAlbumID: vaRelease, MBReleaseGroupID: "55555555-5555-4555-8555-555555555555",
				Tracks: []storedTrack{
					{Title: "Track One", Artist: "Anne Example & Bo Probe", ArtistCredit: "Ann Example & Bo Probe",
						ArtistSort: "Example, Anne & Probe, Bo", Artists: []string{"Anne Example", "Bo Probe"},
						MBArtistIDs: []string{"77777777-7777-4777-8777-777777777771", "77777777-7777-4777-8777-777777777772"},
						MBTrackID:   "88888888-8888-4888-8888-888888888881", MBReleaseTrackID: "66666666-6666-4666-8666-666666666661",
						Disc: 1, Track: 1, TrackTotal: 2, Media: "Digital Media", Length: 4},
					{Title: "Track Two", Artist: "Cy Sample", ArtistCredit: "Cy Sample", ArtistSort: "Sample, Cy",
						Artists: []string{"Cy Sample"}, MBArtistIDs: []string{"77777777-7777-4777-8777-777777777773"},
						MBTrackID: "88888888-8888-4888-8888-888888888882", MBReleaseTrackID: "66666666-6666-4666-8666-666666666662",
						Disc: 1, Track: 2, TrackTotal: 2, Media: "Digital Media", Length: 3},
				},
			},
			requests: []string{"/ws/2/release/" + vaRelease},
		},
		{
			name:     "pseudo-release",
			releases: map[string]string{pseudoRelease: pseudoJSON, actualRelease: actualJSON},
			tracks: func(t *testing.T) [][]byte {
				return taggedAlbum(t, "Probe Artist", "Probe Album", [2]string{"MUSICBRAINZ_ALBUMID", pseudoRelease})
			},
			want: storedRelease{
				Album: "Probe Album", AlbumArtist: "Probe Artist", AlbumArtistSort: "Artist, Probe",
				AlbumArtists: []string{"Probe Artist"}, AlbumTypes: []string{"single"},
				Barcode: "4988064123456", CatalogNum: "AVCD-1", Country: "JP",
				Year: 2009, Month: 11, Day: 4, OriginalYear: 2009, DiscTotal: 1, Label: "Probe Japan", Script: "Latn",
				MBAlbumID: pseudoRelease, MBReleaseGroupID: "aaaaaaaa-0000-4000-8000-000000000001",
				Tracks: []storedTrack{
					{Title: "Track One", Artist: "Probe Artist", ArtistCredit: "Probe Artist", ArtistSort: "Artist, Probe",
						Artists: []string{"Probe Artist"}, MBArtistIDs: []string{"99999999-9999-4999-8999-999999999999"},
						MBTrackID: "aaaaaaaa-0000-4000-8000-000000000021", MBReleaseTrackID: "aaaaaaaa-0000-4000-8000-000000000011",
						Disc: 1, Track: 1, TrackTotal: 2, Media: "CD", Length: 2},
					{Title: "Track Two", Artist: "Probe Artist", ArtistCredit: "Probe Artist", ArtistSort: "Artist, Probe",
						Artists: []string{"Probe Artist"}, MBArtistIDs: []string{"99999999-9999-4999-8999-999999999999"},
						MBTrackID: "aaaaaaaa-0000-4000-8000-000000000022", MBReleaseTrackID: "aaaaaaaa-0000-4000-8000-000000000012",
						Disc: 1, Track: 2, TrackTotal: 2, Media: "CD", Length: 2.5},
				},
			},
			barcode:  "4988064123456",
			requests: []string{"/ws/2/release/" + pseudoRelease, "/ws/2/release/" + actualRelease},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newMBFake(t, &mbFake{releases: tt.releases})
			f, _ := probeFixture(t, fake)
			sub := f.matchingAlbum(t, member(t, f.h), false, tt.tracks(t))

			f.in.probe(deadline(t), sub)

			if got := stateOf(t, f.h, sub); got != "accepted" {
				t.Fatalf("state = %q (%s), want accepted", got, eventKinds(t, f.h, sub))
			}
			if got := fake.requests(); !slices.Equal(got, tt.requests) {
				t.Errorf("requests = %q, want %q", got, tt.requests)
			}
			var mc struct {
				Release *storedRelease `json:"release"`
				Credits struct {
					Barcode string `json:"barcode"`
				} `json:"credits"`
			}
			if err := json.Unmarshal([]byte(matchOf(t, f, sub).candidate.String), &mc); err != nil {
				t.Fatal(err)
			}
			if mc.Release == nil {
				t.Fatal("match_candidate holds no release")
			}
			if !reflect.DeepEqual(*mc.Release, tt.want) {
				t.Errorf("release =\n%+v\nwant\n%+v", *mc.Release, tt.want)
			}
			if mc.Credits.Barcode != tt.barcode {
				t.Errorf("credits barcode = %q, want %q", mc.Credits.Barcode, tt.barcode)
			}
		})
	}
}
