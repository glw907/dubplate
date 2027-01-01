package intake

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// genresReply is an invented reply for strongRelease whose release group,
// release, and artist each carry genres.
const genresReply = `{
	"id": "` + strongRelease + `", "title": "Probe Album", "status": "Official",
	"genres": [{"id": "g-1", "name": "trip hop", "disambiguation": "", "count": 3}],
	"artist-credit": [{"name": "Probe Artist", "joinphrase": "", "artist": {
		"id": "artist-1", "name": "Probe Artist", "sort-name": "Probe Artist",
		"genres": [{"id": "g-3", "name": "dub", "disambiguation": "", "count": 6}]}}],
	"release-group": {"id": "rg-1", "title": "Probe Album", "genres": [
		{"id": "g-2", "name": "electronic", "disambiguation": "", "count": 5},
		{"id": "g-1", "name": "trip hop", "disambiguation": "", "count": 4},
		{"id": "g-4", "name": "rock", "disambiguation": "", "count": 0}]},
	"media": [{"position": 1, "title": "", "track-count": 2, "tracks": [
		{"id": "track-1", "position": 1, "title": "Track One", "recording": {"id": "rec-1", "title": "Track One",
			"artist-credit": [{"name": "Probe Artist", "artist": {"id": "artist-1", "name": "Probe Artist"}}]}},
		{"id": "track-2", "position": 2, "title": "Track Two", "recording": {"id": "rec-2", "title": "Track Two",
			"artist-credit": [{"name": "Probe Artist", "artist": {"id": "artist-1", "name": "Probe Artist"}}]}}]}],
	"relations": []}`

// An accepted album's stored match holds its release's genre names, and
// readStoredMatch returns them.
//
// Mutation: AppliedRelease's Genres is left out of its JSON.
func TestProbeStoresGenres(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: map[string]string{strongRelease: genresReply}})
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
