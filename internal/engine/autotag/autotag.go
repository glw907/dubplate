// Package autotag is the engine's matching entry point: it fetches
// candidate releases from MusicBrainz and scores them with matcher, as
// beets' tag_album does (autotag/match.py:383-468).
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
// mapping would take. Credits and Applied hold each looked-up release's
// credits and applied form by its release id, the candidate's
// Info.AlbumID.
type Proposal struct {
	Candidates     []matcher.Candidate // ascending distance, stable
	Recommendation matcher.Recommendation
	Action         matcher.Action
	Credits        map[string]musicbrainz.Credits
	Applied        map[string]*musicbrainz.AppliedRelease
}

// Album is tag_album (autotag/match.py:383-468).
//
// It looks up the items' consensus album id, if they have one, and
// returns without searching when that match is strong and tun.Timid is
// false. Otherwise it searches, looks up each returned id in the search
// response's order, and returns every admitted candidate sorted by
// distance.
//
// When nothing was admitted, the Proposal has no candidates and
// recommends [matcher.RecNone]. A lookup that 404s drops that candidate
// silently, reproducing album_for_id's return None
// (beetsplug/musicbrainz.py:777-781). Every other client error is
// returned wrapped.
func Album(ctx context.Context, client *musicbrainz.Client, items []matcher.ItemFields,
	tun matcher.Tunables, evalDate time.Time) (*Proposal, error) {
	cands, err := matcher.NewCandidates(tun)
	if err != nil {
		return nil, fmt.Errorf("autotag: %w", err)
	}

	likelies, consensus := matcher.MostCommonTags(items)
	found := found{credits: make(map[string]musicbrainz.Credits), applied: make(map[string]*musicbrainz.AppliedRelease)}
	add := func(mbid string) error {
		info, l, err := client.AlbumForID(ctx, mbid, tun)
		if err != nil {
			if errors.Is(err, musicbrainz.ErrNotFound) {
				return nil
			}
			return fmt.Errorf("autotag: looking up %s: %w", mbid, err)
		}
		cands.Add(items, info, evalDate)
		found.credits[info.AlbumID] = l.Credits
		found.applied[info.AlbumID] = l.Applied
		return nil
	}

	// match_by_id (match.py:252-266).
	if likelies.MBAlbumID != "" && consensus.MBAlbumID {
		if err := add(likelies.MBAlbumID); err != nil {
			return nil, err
		}

		// beets recommends on the insertion-order list here
		// (match.py:430); with at most one candidate the order is moot.
		if p := propose(tun, cands.All(), found); !tun.Timid && p.Recommendation == matcher.RecStrong {
			return p, nil
		}
	}

	// The search (match.py:451-463).
	ids, err := client.SearchAlbum(ctx, items, tun)
	if err != nil {
		return nil, fmt.Errorf("autotag: searching: %w", err)
	}
	for _, id := range ids {
		if err := add(id); err != nil {
			return nil, err
		}
	}

	return propose(tun, cands.Sorted(), found), nil
}

// found is what each lookup returned beyond its candidate, by release id.
type found struct {
	credits map[string]musicbrainz.Credits
	applied map[string]*musicbrainz.AppliedRelease
}

// propose returns the Proposal for cands: its recommendation, the
// action quiet mode maps that recommendation to, and what f holds.
func propose(tun matcher.Tunables, cands []matcher.Candidate, f found) *Proposal {
	rec := matcher.Recommend(tun, cands)
	return &Proposal{Candidates: cands, Recommendation: rec, Action: matcher.ActionFor(tun, rec),
		Credits: f.credits, Applied: f.applied}
}
