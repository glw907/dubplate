package musicbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// researchRelease is the release lookup recorded in the intake web and
// pictures research ("Fixture bodies"), with each relation's
// target-type, which a WS/2 body always carries and validate requires.
const researchRelease = `{"id":"76df3287-6cda-33eb-8e9a-044b5e15ffdd","title":"Dummy","barcode":"042282855329",
"artist-credit":[{"name":"Portishead","joinphrase":"","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}],
"media":[{"position":1,"tracks":[{"position":1,"title":"Mysterons","artist-credit":[{"name":"Portishead","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}]}]}],
"relations":[{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/581216"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/6654135"}}]}`

// compilationRelease is a various-artists release of 14 tracks by 13
// artists, the seventh of them on two tracks. Odd tracks carry their
// credit on the track and even ones only on the recording.
func compilationRelease() string {
	const va = `[{"name":"Various Artists","joinphrase":"","artist":{"id":"89ad4ac3-39f7-470e-963a-56509c546377","name":"Various Artists"}}]`
	tracks := make([]string, 14)
	for i := range tracks {
		n := i + 1
		if n == 14 {
			n = 7
		}
		credit := fmt.Sprintf(`[{"name":"Artist %d","joinphrase":"","artist":{"id":"00000000-0000-4000-8000-0000000000%02d","name":"Artist %d"}}]`, n, n, n)
		trackCredit, recordingCredit := credit, "[]"
		if i%2 == 1 {
			trackCredit, recordingCredit = "[]", credit
		}
		tracks[i] = fmt.Sprintf(`{"position":%d,"title":"Song %d","artist-credit":%s,"recording":{"id":"rec-%d","title":"Song %d","artist-credit":%s}}`,
			i+1, i+1, trackCredit, i+1, i+1, recordingCredit)
	}
	return fmt.Sprintf(`{"id":"cccccccc-cccc-4ccc-8ccc-cccccccccccc","title":"Hits","barcode":"5099902894225","artist-credit":%s,
		"media":[{"position":1,"tracks":[%s]}],
		"relations":[{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/2"}}]}`,
		va, strings.Join(tracks, ","))
}

// compilationArtists are compilationRelease's artists as Credits lists
// them, written out rather than built from the fixture's loop.
var compilationArtists = []CreditedArtist{
	{ID: "89ad4ac3-39f7-470e-963a-56509c546377", Name: "Various Artists"},
	{ID: "00000000-0000-4000-8000-000000000001", Name: "Artist 1"},
	{ID: "00000000-0000-4000-8000-000000000002", Name: "Artist 2"},
	{ID: "00000000-0000-4000-8000-000000000003", Name: "Artist 3"},
	{ID: "00000000-0000-4000-8000-000000000004", Name: "Artist 4"},
	{ID: "00000000-0000-4000-8000-000000000005", Name: "Artist 5"},
	{ID: "00000000-0000-4000-8000-000000000006", Name: "Artist 6"},
	{ID: "00000000-0000-4000-8000-000000000007", Name: "Artist 7"},
	{ID: "00000000-0000-4000-8000-000000000008", Name: "Artist 8"},
	{ID: "00000000-0000-4000-8000-000000000009", Name: "Artist 9"},
	{ID: "00000000-0000-4000-8000-000000000010", Name: "Artist 10"},
	{ID: "00000000-0000-4000-8000-000000000011", Name: "Artist 11"},
	{ID: "00000000-0000-4000-8000-000000000012", Name: "Artist 12"},
	{ID: "00000000-0000-4000-8000-000000000013", Name: "Artist 13"},
}

// hostileRelease carries a value of the wrong shape in every place
// Credits reads: a barcode with a letter, an artist with no MusicBrainz
// id, an uppercase id, a track credit naming the release's artist
// again, and Discogs links to a master, another host, a lookalike host,
// a release with a slug, a duplicate, and a non-Discogs relation.
const hostileRelease = `{"id":"dddddddd-dddd-4ddd-8ddd-dddddddddddd","title":"Odd","barcode":"04228x",
"artist-credit":[{"name":"A","joinphrase":" & ","artist":{"id":"artist-1","name":"A"}},
{"name":"B","joinphrase":"","artist":{"id":"11111111-1111-4111-8111-111111111111","name":"B"}}],
"media":[{"position":1,"tracks":[
{"position":1,"title":"x","artist-credit":[{"name":"C","artist":{"id":"2222222A-2222-4222-8222-222222222222","name":"C"}}]},
{"position":2,"title":"y","artist-credit":[{"name":"B","artist":{"id":"11111111-1111-4111-8111-111111111111","name":"B"}}]}]}],
"relations":[
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/master/7"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://evil.example/release/8"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com.evil.example/release/9"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/10-Some-Title"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://discogs.com/release/11"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/11"}},
{"target-type":"url","type":"amazon asin","url":{"resource":"https://www.discogs.com/release/12"}},
{"target-type":"url","type":"discogs"}]}`

// TestCreditsOf reads each release's credits: the barcode, every
// artist once in credit order, and the Discogs release ids, dropping
// each value of the wrong shape.
//
// Mutation: creditsOf keeps a barcode that is not all digits.
// Mutation: creditsOf skips the tracks' credits.
// Mutation: creditsOf reads only the track's own credit, never the recording's.
// Mutation: creditsOf keeps a duplicate artist.
// Mutation: creditsOf keeps an artist id that is not a MusicBrainz id.
// Mutation: creditsOf keeps a Discogs link on any host.
func TestCreditsOf(t *testing.T) {
	tests := []struct {
		name string
		body string
		want Credits
	}{
		{"the research fixture", researchRelease, Credits{
			Barcode:    "042282855329",
			Artists:    []CreditedArtist{{ID: "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", Name: "Portishead"}},
			DiscogsIDs: []string{"581216", "6654135"},
		}},
		{"a 14-artist compilation", compilationRelease(), Credits{
			Barcode: "5099902894225", Artists: compilationArtists, DiscogsIDs: []string{"2"},
		}},
		{"values of the wrong shape", hostileRelease, Credits{
			Artists:    []CreditedArtist{{ID: "11111111-1111-4111-8111-111111111111", Name: "B"}},
			DiscogsIDs: []string{"10", "11"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rel Release
			if err := json.Unmarshal([]byte(tt.body), &rel); err != nil {
				t.Fatal(err)
			}
			if got := creditsOf(&rel); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("creditsOf() = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// TestAlbumForIDReturnsTheCredits: the credits come from the lookup's
// own request, so a release costs one request.
//
// Mutation: AlbumForID returns empty credits.
func TestAlbumForIDReturnsTheCredits(t *testing.T) {
	var requests atomic.Int32
	rt := roundTripperFunc(func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(researchRelease))}, nil
	})
	c := newTestClient(t, rt)

	_, got, err := c.AlbumForID(context.Background(), "76df3287-6cda-33eb-8e9a-044b5e15ffdd", matcher.DefaultTunables())
	if err != nil {
		t.Fatalf("AlbumForID: %v", err)
	}
	want := Credits{
		Barcode:    "042282855329",
		Artists:    []CreditedArtist{{ID: "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", Name: "Portishead"}},
		DiscogsIDs: []string{"581216", "6654135"},
	}
	if !reflect.DeepEqual(got.Credits, want) {
		t.Errorf("credits = %+v, want %+v", got.Credits, want)
	}
	if got.Applied == nil || got.Applied.MBAlbumID != "76df3287-6cda-33eb-8e9a-044b5e15ffdd" {
		t.Errorf("applied = %+v, want release 76df3287-6cda-33eb-8e9a-044b5e15ffdd", got.Applied)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
}
