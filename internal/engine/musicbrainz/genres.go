package musicbrainz

import (
	"cmp"
	"encoding/json"
	"slices"
)

// The bounds on one stored genre list, so a hostile body can't grow the
// row that stores it. maxGenreCount keeps every sum exact as a float64, the
// type a count takes when a reader decodes the row as plain JSON.
const (
	maxGenres     = 50
	maxGenreBytes = 64
	maxGenreCount = 1 << 30
)

// Genres are the genre names MusicBrainz's users voted for on a release
// and on its artists. Each list holds the most votes first, then by name,
// at most maxGenres of them, each with at least one vote. The names are
// MusicBrainz's text.
type Genres struct {
	// Album adds the release group's votes and the release's.
	Album []GenreCount `json:"album"`
	// Artist adds the credited artists' votes. It is empty for a release
	// credited to Various Artists, whose votes describe no one album.
	Artist []GenreCount `json:"artist"`
}

// A GenreCount is one genre name and its votes.
type GenreCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// A genreList is a genres array in a reply. One that doesn't decode is
// empty and no error, because a genre is no part of a match and must not
// cost the release its lookup.
type genreList []GenreCount

func (l *genreList) UnmarshalJSON(data []byte) error {
	var counts []GenreCount
	if err := json.Unmarshal(data, &counts); err != nil {
		counts = nil
	}
	*l = counts
	return nil
}

// genresOf are rel's genres; comp says it is credited to Various Artists.
func genresOf(rel *Release, comp bool) Genres {
	g := Genres{Album: genreCounts(rel.ReleaseGroup.Genres, rel.Genres)}
	if !comp {
		var lists [][]GenreCount
		for _, p := range rel.ArtistCredit {
			lists = append(lists, p.Artist.Genres)
		}
		g.Artist = genreCounts(lists...)
	}
	return g
}

// genreCounts adds lists up by name and returns the names worth storing.
// A downvoted name counts below zero, so it is dropped only once its
// votes are added.
func genreCounts(lists ...[]GenreCount) []GenreCount {
	votes := make(map[string]int)
	for _, list := range lists {
		for _, g := range list {
			if g.Name != "" && len(g.Name) <= maxGenreBytes {
				votes[g.Name] += max(-maxGenreCount, min(g.Count, maxGenreCount))
			}
		}
	}
	var out []GenreCount
	for name, n := range votes {
		if n >= 1 {
			out = append(out, GenreCount{Name: name, Count: n})
		}
	}
	slices.SortFunc(out, func(a, b GenreCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxGenres)]
}
