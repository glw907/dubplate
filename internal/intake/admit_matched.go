package intake

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
)

// readStoredMatch reads the release and the pairs an accepted album's
// match_candidate stores, the release's text made safe as a name from
// MusicBrainz is (record 0077). A candidate that stores no release, or
// a release whose id is not release, the submission's, can admit
// nothing: the release index keys on that id.
func readStoredMatch(candidate, release string) (*matchCandidate, error) {
	var raw any
	if err := json.Unmarshal([]byte(candidate), &raw); err != nil {
		return nil, fmt.Errorf("read the stored match: %w", err)
	}
	clean, err := json.Marshal(cleanText(raw))
	if err != nil {
		return nil, fmt.Errorf("clean the stored match: %w", err)
	}
	var mc matchCandidate
	if err := json.Unmarshal(clean, &mc); err != nil {
		return nil, fmt.Errorf("read the stored match: %w", err)
	}
	if mc.Release == nil {
		return nil, fmt.Errorf("the stored match of release %s holds no release to tag from", mc.ReleaseID)
	}
	if mc.ReleaseID != release || mc.Release.MBAlbumID != release {
		return nil, fmt.Errorf("the stored match names release %q and tags from %q, the submission's %q",
			mc.ReleaseID, mc.Release.MBAlbumID, release)
	}
	return &mc, nil
}

// cleanText is v, a decoded JSON value, with every string in it passed
// through releaseName, so no control or direction character reaches a
// tag, a row, or a path, and no value is longer than an entered name.
func cleanText(v any) any {
	switch x := v.(type) {
	case string:
		return releaseName(x)
	case []any:
		for i := range x {
			x[i] = cleanText(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = cleanText(x[k])
		}
	}
	return v
}

// matchAlbum sets album a's facts from release rel: its names, dates,
// ids, credits, kinds, genre names, discs, purchase links, and the tracks
// of rel no pair names. Its sort keys fold through translit.
func matchAlbum(a *catalog.Album, mc *matchCandidate, translit func(rune) (string, bool)) {
	rel := mc.Release
	a.Title, a.Artist = rel.Album, rel.AlbumArtist
	a.TitleSortKey = catalog.SortKey(rel.Album, "", translit)
	a.ArtistSortKey = catalog.SortKey(rel.AlbumArtist, rel.AlbumArtistSort, translit)
	a.Year, a.Month, a.Day, a.OriginalYear = positive(rel.Year), positive(rel.Month), positive(rel.Day), positive(rel.OriginalYear)
	a.DiscTotal = cmp.Or(max(rel.DiscTotal, 0), a.DiscTotal)
	a.ReleaseID, a.ReleaseGroupID = rel.MBAlbumID, rel.MBReleaseGroupID
	a.Artists = creditsOf(rel.AlbumArtists, rel.AlbumArtistsSort, rel.MBAlbumArtistIDs, translit)
	a.Links = catalog.PurchaseLinks(rel.Links)
	a.Kind, a.OtherKinds = catalog.KindsOf(rel.AlbumTypes)
	a.Compilation = rel.Comp
	a.Genres = &rel.Genres
	a.DiscTitles = discTitles(rel.Tracks)
	paired := make(map[int]bool, len(mc.Pairs))
	for _, p := range mc.Pairs {
		paired[p.Track] = true
	}
	for i, t := range rel.Tracks {
		// A pregap track sits at position 0, which no upload holds.
		if !paired[i+1] && t.Track > 0 {
			a.MissingTracks = append(a.MissingTracks, catalog.MissingTrack{Disc: t.Disc, Position: t.Track, Title: t.Title, Length: t.Length})
		}
	}
}

// maxDiscTitles is far more discs than a boxed set has. It keeps a hostile
// reply from filling an album's row.
const maxDiscTitles = 500

// discTitles are the titles of the discs tracks lie on, by disc, at most
// [maxDiscTitles] of them. Each track repeats its disc's title, and a
// disc with none is left out, as is one MusicBrainz numbers below 1.
func discTitles(tracks []musicbrainz.AppliedTrack) []catalog.DiscTitle {
	titles := map[int]string{}
	for _, t := range tracks {
		if t.Disc > 0 && t.DiscTitle != "" {
			titles[t.Disc] = t.DiscTitle
		}
	}
	discs := slices.Sorted(maps.Keys(titles))
	var out []catalog.DiscTitle
	for _, disc := range discs[:min(len(discs), maxDiscTitles)] {
		out = append(out, catalog.DiscTitle{Disc: disc, Title: titles[disc]})
	}
	return out
}

// pairedTracks maps each kept audio file, by its index in rel_path
// order, to the release track it matched. A pair that names no file of
// count or no track of the release, or a track another pair names, is
// an error.
func pairedTracks(mc *matchCandidate, count int) (map[int]musicbrainz.AppliedTrack, error) {
	out := make(map[int]musicbrainz.AppliedTrack, len(mc.Pairs))
	taken := make(map[int]bool, len(mc.Pairs))
	for _, p := range mc.Pairs {
		if p.Item < 0 || p.Item >= count || p.Track < 1 || p.Track > len(mc.Release.Tracks) || taken[p.Track] {
			return nil, fmt.Errorf("the stored match pairs file %d with track %d of %d", p.Item, p.Track, len(mc.Release.Tracks))
		}
		taken[p.Track] = true
		out[p.Item] = mc.Release.Tracks[p.Track-1]
	}
	if len(out) != count {
		return nil, fmt.Errorf("the stored match pairs %d of %d files", len(out), count)
	}
	return out, nil
}

// matchTrack sets t's facts and tags from release track tr of album a,
// laying tr's applied fields over file, the tags the file arrived with.
// A track number or disc the release leaves below 1 keeps the file's.
func matchTrack(t *builtTrack, a catalog.Album, rel *musicbrainz.AppliedRelease, tr musicbrainz.AppliedTrack,
	file tagio.TagSet, level catalog.Level, translit func(rune) (string, bool)) {
	tt := &t.track
	tt.Title, tt.Artist = tr.Title, tr.Artist
	tt.TitleSortKey = catalog.SortKey(tr.Title, "", translit)
	tt.Disc, tt.Track = cmp.Or(max(tr.Disc, 0), tt.Disc), cmp.Or(max(tr.Track, 0), tt.Track)
	tt.RecordingID, tt.TrackID = tr.MBTrackID, tr.MBReleaseTrackID
	tt.Artists = creditsOf(tr.Artists, tr.ArtistsSort, tr.MBArtistIDs, translit)
	t.name = catalog.TrackName(tt.Disc, tt.Track, a.DiscTotal, tr.Title)
	t.tags = catalog.MatchedTags(file, rel, tr, level, catalog.Level{Loudness: a.Loudness, TruePeak: a.TruePeak})
}

// creditsOf are the credits of an applied artist list: names, with the
// sort names and MusicBrainz ids kept beside them, each taken only when
// its list is as long as the names.
func creditsOf(names, sorts, ids []string, translit func(rune) (string, bool)) []catalog.Credit {
	var out []catalog.Credit
	for i, name := range names {
		if name == "" {
			continue
		}
		c := catalog.Credit{Name: name, SortName: name}
		if len(sorts) == len(names) && sorts[i] != "" {
			c.SortName = sorts[i]
		}
		if len(ids) == len(names) {
			c.MBID = ids[i]
		}
		c.SortKey = catalog.SortKey(c.Name, c.SortName, translit)
		out = append(out, c)
	}
	return out
}

// positive is n as a fact, nil when the release gives none.
func positive(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}
