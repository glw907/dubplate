package matcher

import (
	"math"
	"slices"
	"strings"
)

// TrackDistance is the Go port of beets' track_distance
// (autotag/distance.py:395-438): the significance of one candidate
// track's metadata against the item proposed to match it. The calls
// run in beets' own order, which fixes [Distance]'s summation order.
//
// inclArtist is a parameter, not a config read, because beets' two call
// sites disagree on it: the assignment solve passes false for every
// track (track_distance's own default, autotag/distance.py:395-397),
// while the final per-track distances a user sees pass album_info.va
// (distance.py:538). The two diverge exactly on VA albums, where the
// solve wants every track scored the same way regardless of artist
// credit but the final distance should still catch a mismatched one.
func TrackDistance(tun Tunables, item ItemFields, info *TrackInfo, inclArtist bool) *Distance {
	dist := NewDistance(tun)
	addTrackLength(dist, tun.TrackLengthGrace, tun.TrackLengthMax, item, info)
	addTrackTitle(dist, item, info)
	addTrackArtist(dist, item, info, inclArtist)
	addTrackIndex(dist, item, info)
	addTrackID(dist, item, info)
	addTrackMedium(dist, item, info)
	addTrackDataSource(dist, item, info)
	return dist
}

// addTrackLength is track_distance's length component
// (autotag/distance.py:408-411): it grades the part of the gap beyond
// grace, ratioed against maxDiff. A candidate with an unknown length
// contributes nothing, not even a 0.0 penalty, rather than being scored
// against a made-up zero.
func addTrackLength(dist *Distance, grace, maxDiff float64, item ItemFields, info *TrackInfo) {
	if info.Length == 0 {
		return
	}
	diff := math.Abs(item.Length-info.Length) - grace
	dist.AddRatio("track_length", diff, maxDiff)
}

// addTrackTitle is track_distance's title component
// (autotag/distance.py:413-414): it always adds, because a track's
// title is never optional the way its length or artist credit are.
func addTrackTitle(dist *Distance, item ItemFields, info *TrackInfo) {
	dist.AddString("track_title", item.Title, info.Title)
}

// addTrackArtist is track_distance's artist component
// (autotag/distance.py:416-422): it fires only when the caller asked
// for it (inclArtist), the candidate carries an artist credit, and the
// item's own credit is not one of VA_ARTISTS.
func addTrackArtist(dist *Distance, item ItemFields, info *TrackInfo, inclArtist bool) {
	if !inclArtist || info.Artist == "" || IsVariousArtistsName(item.Artist) {
		return
	}
	dist.AddString("track_artist", item.Artist, info.Artist)
}

// vaArtists is VA_ARTISTS (autotag/distance.py:30): artist credits
// that mark a various-artists release or track.
var vaArtists = []string{"", "various artists", "various", "va", "unknown"}

// IsVariousArtistsName reports whether credit is one of beets'
// VA_ARTISTS (autotag/distance.py:30), compared case-insensitively.
func IsVariousArtistsName(credit string) bool {
	return slices.Contains(vaArtists, strings.ToLower(credit))
}

// addTrackIndex is track_distance's index component
// (autotag/distance.py:424-426): it fires only when both the
// candidate's own index and the item's track number are known, and
// track_index_changed (distance.py:388-392) accepts the item's track
// number against either the per-disc or the absolute index.
func addTrackIndex(dist *Distance, item ItemFields, info *TrackInfo) {
	if info.Index == 0 || item.Track == 0 {
		return
	}
	changed := item.Track != info.MediumIndex && item.Track != info.Index
	dist.AddExpr("track_index", changed)
}

// addTrackID is track_distance's ID component
// (autotag/distance.py:428-430): it fires only when the item carries
// its own MusicBrainz track ID, since a track never tagged with one has
// nothing to compare against the candidate's.
func addTrackID(dist *Distance, item ItemFields, info *TrackInfo) {
	if item.MBTrackID == "" {
		return
	}
	dist.AddExpr("track_id", item.MBTrackID != info.TrackID)
}

// addTrackMedium is track_distance's disc component
// (autotag/distance.py:432-434): it fires only when both the
// candidate's medium and the item's disc number are known, penalizing a
// mismatch between the two.
func addTrackMedium(dist *Distance, item ItemFields, info *TrackInfo) {
	if info.Medium == 0 || item.Disc == 0 {
		return
	}
	dist.AddExpr("medium", item.Disc != info.Medium)
}

// addTrackDataSource is track_distance's data-source component
// (autotag/distance.py:436). AddDataSource carries its own fire
// condition inside the accumulator rather than here.
func addTrackDataSource(dist *Distance, item ItemFields, info *TrackInfo) {
	dist.AddDataSource(item.DataSource, info.DataSource)
}
