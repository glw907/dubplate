package tag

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

// Album is tag_album (autotag/match.py:383-468): the matcher's whole
// public entry point.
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
	tun matcher.Tunables, compat matcher.Compat, evalDate time.Time) (*Proposal, error) {
	tun = compat.Apply(tun)
	if err := tun.Validate(); err != nil {
		return nil, fmt.Errorf("tag: %w", err)
	}

	likelies, consensus := matcher.MostCommonTags(items)
	cands := matcher.NewCandidates()
	add := func(mbid string) error {
		info, err := client.AlbumForID(ctx, mbid, tun)
		if err != nil {
			if errors.Is(err, musicbrainz.ErrNotFound) {
				return nil
			}
			return fmt.Errorf("tag: looking up %s: %w", mbid, err)
		}
		if _, err := cands.Add(tun, items, info, evalDate); err != nil {
			return fmt.Errorf("tag: %w", err)
		}
		return nil
	}

	// match_by_id (match.py:252-266): fires only on a unanimous
	// mb_albumid consensus.
	if likelies.MBAlbumID != "" && consensus.MBAlbumID {
		if err := add(likelies.MBAlbumID); err != nil {
			return nil, err
		}

		// The early return: _recommendation is called on the
		// UNSORTED insertion-order slice at match.py:430, and the
		// early return at :432-441 ships that unsorted list.
		// Harmless in practice only because match_by_id yields at
		// most one candidate here, so sorting first could never
		// change the outcome.
		if p := propose(tun, cands.All()); !tun.Timid && p.Recommendation == matcher.RecStrong {
			return p, nil
		}
	}

	// The search (match.py:451-463).
	ids, err := client.SearchReleaseIDs(ctx, musicbrainz.NewAlbumSearch(items, tun))
	if err != nil {
		return nil, fmt.Errorf("tag: searching: %w", err)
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
