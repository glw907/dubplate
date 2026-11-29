package matcher

import (
	"cmp"
	"slices"
)

// A Pair is one item index matched to one track index.
//
// Indexes rather than values, because beets keys its mapping on object
// identity (id(item), derive_oracle.py:184-189) while Go ItemFields is a
// comparable struct value, so two identical items would collapse into
// one map key. The index form is also what cassette.Expected.Assignment
// grades (cassette.go:84).
type Pair struct {
	Item  int
	Track int
}

// An Assignment is one solved item-to-track matching, in beets' own
// output shape (autotag/match.py:53-81).
//
// Pairs is in ASCENDING TRACK INDEX order, not item order. beets builds
// its mapping by zipping the solver's track-indexed result with the
// track list (match.py:72-76), and distance() then walks that dict to
// build both dist.tracks and the "tracks" penalty list
// (autotag/distance.py:527-530). Float addition is not associative, so
// the order fixes both the graded Tracks vector and the summed
// distance, and a pair list in item order is wrong in two ways at once.
type Assignment struct {
	Pairs       []Pair
	ExtraItems  []int // item indexes, sorted by (disc, track, title)
	ExtraTracks []int // track indexes, sorted by (index, title)
}

// assignItems solves beets' track assignment (autotag/match.py:53-81):
// the minimum-cost matching between items and a candidate's tracks,
// where cell (i, t) is the normalized track distance between them.
//
// The cost is TrackDistance with inclArtist FALSE for every cell,
// unconditionally, including on a various-artists release. beets'
// assignment objective uses track_distance's own default
// (autotag/distance.py:383-385) while the final per-track distances a
// user sees pass album_info.va (distance.py:529). The two objectives
// disagree exactly on VA releases, and no committed corpus case
// discriminates them, so the hand-authored fixture in assign_test.go,
// TestAssignItemsUsesInclArtistFalseOnAVariousArtistsRelease, is what
// proves this line right: the index component makes the identity the
// unique optimum with the artist excluded, and including the artist
// flips the unique optimum to the swap.
//
// Exactly min(len(items), len(tracks)) pairs are returned, so at most
// one of ExtraItems and ExtraTracks is non-empty.
//
// The extras carry beets' own sort keys, (disc, track, title) for items
// and (index, title) for tracks (match.py:77-80). beets sorts a Python
// set of identity-hashed objects, whose pre-sort order derives from
// addresses and lies outside PYTHONHASHSEED's reach, so a committed
// record is reproducible only while its sort key is total over that
// case's extras. The track key is total by construction, because
// album_info renumbers every track 1..n across the release
// (beetsplug/musicbrainz.py:645-646). The item key is total as a fact
// of today's corpus rather than a guarantee: no committed case holds
// two extra items sharing (disc, track, title). Both sorts are stable
// so that the port stays faithful the day one does.
//
// An empty items or tracks slice returns an Assignment with no pairs
// and the whole non-empty side as extras, never a panic. beets never
// reaches that shape: _add_candidate's first gate drops a zero-track
// candidate before assign_items runs (match.py:345-347), and an album
// with no items is not an import. The behavior is defined anyway so a
// later caller outside that gate finds an answer rather than an index
// out of range.
func assignItems(tun Tunables, items []ItemFields, tracks []TrackInfo) Assignment {
	var a Assignment
	if len(items) > 0 && len(tracks) > 0 {
		costs := make([][]float64, len(items))
		for i := range costs {
			costs[i] = make([]float64, len(tracks))
			for t := range costs[i] {
				costs[i][t] = TrackDistance(tun, items[i], &tracks[t], false).Distance()
			}
		}
		for t, item := range solveLAP(costs) {
			if item >= 0 {
				a.Pairs = append(a.Pairs, Pair{Item: item, Track: t})
			}
		}
	}

	matchedItem := make([]bool, len(items))
	matchedTrack := make([]bool, len(tracks))
	for _, p := range a.Pairs {
		matchedItem[p.Item] = true
		matchedTrack[p.Track] = true
	}
	for i, matched := range matchedItem {
		if !matched {
			a.ExtraItems = append(a.ExtraItems, i)
		}
	}
	for t, matched := range matchedTrack {
		if !matched {
			a.ExtraTracks = append(a.ExtraTracks, t)
		}
	}
	slices.SortStableFunc(a.ExtraItems, func(x, y int) int {
		return cmp.Or(
			cmp.Compare(items[x].Disc, items[y].Disc),
			cmp.Compare(items[x].Track, items[y].Track),
			cmp.Compare(items[x].Title, items[y].Title),
		)
	})
	slices.SortStableFunc(a.ExtraTracks, func(x, y int) int {
		return cmp.Or(
			cmp.Compare(tracks[x].Index, tracks[y].Index),
			cmp.Compare(tracks[x].Title, tracks[y].Title),
		)
	})
	return a
}

// albumPairsFor projects an assignment onto the pairing distanceForAlbum
// consumes, preserving track order.
func albumPairsFor(a Assignment, items []ItemFields, info *AlbumInfo) []albumPair {
	pairs := make([]albumPair, len(a.Pairs))
	for k, p := range a.Pairs {
		pairs[k] = albumPair{Item: items[p.Item], Info: &info.Tracks[p.Track]}
	}
	return pairs
}
