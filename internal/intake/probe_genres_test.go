package intake

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// genresReply is strongRelease's reply with invented genres on its
// release, its release group, and its artist.
func genresReply() string {
	return strings.NewReplacer(
		`"status": "Official"`, `"status": "Official", "genres": [{"name": "trip hop", "count": 3}]`,
		`"id": "rg-1"`, `"id": "rg-1", "genres": [{"name": "electronic", "count": 5},
			{"name": "trip hop", "count": 4}, {"name": "rock", "count": 0}]`,
		`"id": "artist-1"`, `"id": "artist-1", "genres": [{"name": "dub", "count": 6}]`,
	).Replace(probeReleases()[strongRelease])
}

// An accepted album's stored match holds its release's genre names, and
// readStoredMatch returns them.
//
// Mutation: AppliedRelease's Genres is left out of its JSON.
func TestProbeStoresGenres(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: map[string]string{strongRelease: genresReply()}})
	f, _ := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "accepted" {
		t.Fatalf("state = %q, want accepted", got)
	}
	stored := matchOf(t, f, sub).candidate.String
	var raw struct {
		Release struct {
			Genres json.RawMessage `json:"genres"`
		} `json:"release"`
	}
	if err := json.Unmarshal([]byte(stored), &raw); err != nil {
		t.Fatalf("match_candidate %q: %v", stored, err)
	}
	const want = `{"album":[{"name":"trip hop","count":7},{"name":"electronic","count":5}],"artist":[{"name":"dub","count":6}]}`
	if got := string(raw.Release.Genres); got != want {
		t.Errorf("stored release.genres = %s, want %s", got, want)
	}

	mc, err := readStoredMatch(stored, strongRelease)
	if err != nil {
		t.Fatal(err)
	}
	if want := []musicbrainz.GenreCount{{Name: "trip hop", Count: 7}, {Name: "electronic", Count: 5}}; !slices.Equal(mc.Release.Genres.Album, want) {
		t.Errorf("read album genres = %v, want %v", mc.Release.Genres.Album, want)
	}
	if want := []musicbrainz.GenreCount{{Name: "dub", Count: 6}}; !slices.Equal(mc.Release.Genres.Artist, want) {
		t.Errorf("read artist genres = %v, want %v", mc.Release.Genres.Artist, want)
	}
}
