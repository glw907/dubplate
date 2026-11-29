// Package autotag is the engine's matching entry point: it fetches
// candidate releases from MusicBrainz and scores them with matcher, as
// beets' tag_album does (autotag/match.py:383-468).
//
// It never imports internal/harness and never reads the clock: every
// evaluation date this package uses is a parameter.
package autotag

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// A Proposal is the matcher's answer for one album: beets' Proposal
// (autotag/match.py:247-249) plus the action beets' own quiet-mode
// mapping would take.
type Proposal struct {
	Candidates     []matcher.Candidate // ascending distance, stable
	Recommendation matcher.Recommendation
	Action         matcher.Action
}

// Album is tag_album (autotag/match.py:383-468).
//
// It issues one release lookup per item-consensus album id, scores what
// comes back, and returns without searching when that match is strong
// and tun.Timid is false. Otherwise it searches, fans out over the
// returned ids in the search response's order, and returns every
// admitted candidate sorted by distance. Requests are issued in beets'
// order: lookups first, then the search, then one lookup per returned
// id.
//
// When nothing was admitted, the Proposal has no candidates and
// recommends [matcher.RecNone]. A lookup that 404s drops that candidate
// silently, reproducing album_for_id's return None
// (beetsplug/musicbrainz.py:777-781). Every other client error is
// returned wrapped.
func Album(ctx context.Context, client *musicbrainz.Client, items []matcher.ItemFields,
	tun matcher.Tunables, evalDate time.Time) (*Proposal, error) {
	if err := tun.Validate(); err != nil {
		return nil, fmt.Errorf("autotag: %w", err)
	}

	likelies, consensus := matcher.MostCommonTags(items)
	cands := matcher.NewCandidates()
	add := func(mbid string) error {
		info, err := client.AlbumForID(ctx, mbid, tun)
		if err != nil {
			if errors.Is(err, musicbrainz.ErrNotFound) {
				return nil
			}
			return fmt.Errorf("autotag: looking up %s: %w", mbid, err)
		}
		if _, err := cands.Add(tun, items, info, evalDate); err != nil {
			return fmt.Errorf("autotag: %w", err)
		}
		return nil
	}

	// match_by_id (match.py:252-266).
	if likelies.MBAlbumID != "" && consensus.MBAlbumID {
		if err := add(likelies.MBAlbumID); err != nil {
			return nil, err
		}

		// beets recommends on the insertion-order list here
		// (match.py:430); with at most one candidate the order is moot.
		if p := propose(tun, cands.All()); !tun.Timid && p.Recommendation == matcher.RecStrong {
			return p, nil
		}
	}

	// The search (match.py:451-463).
	ids, err := client.SearchReleaseIDs(ctx, musicbrainz.NewAlbumSearch(items, tun))
	if err != nil {
		return nil, fmt.Errorf("autotag: searching: %w", err)
	}
	for _, id := range ids {
		if err := add(id); err != nil {
			return nil, err
		}
	}

	return propose(tun, cands.Sorted()), nil
}

// propose returns the Proposal for cands: its recommendation and the
// action quiet mode maps that recommendation to.
func propose(tun matcher.Tunables, cands []matcher.Candidate) *Proposal {
	rec := matcher.Recommend(tun, cands)
	return &Proposal{Candidates: cands, Recommendation: rec, Action: matcher.ActionFor(tun, rec)}
}
