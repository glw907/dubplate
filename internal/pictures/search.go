package pictures

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/tokens"
)

// maxSearches bounds the searches that run at once across the process's
// members. Each holds up to maxCandidates of a source's images, each up
// to maxBytes, while they wait for the one decode slot, so the bound
// keeps those copies near 160 MB. A search past it waits as a decode
// does, then answers busy.
const maxSearches = 4

// SearchPictures implements [ops.Pictures]. The caller's right to
// change the picture is checked before any source is asked, so a member
// with no right starts no fetch.
func (v *Service) SearchPictures(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.SearchPicturesRequest) (ops.SearchPicturesResponse, error) {
	t, err := v.changeable(ctx, actor, granted == ops.PrivilegeAdmin, req.Kind, req.SubmissionID, req.ArtistID)
	if err != nil {
		return ops.SearchPicturesResponse{}, err
	}
	src, err := v.searchSource(ctx, t, req.Source)
	if err != nil {
		return ops.SearchPicturesResponse{}, err
	}
	release, err := v.acquireSearch(ctx)
	if err != nil {
		return ops.SearchPicturesResponse{}, err
	}
	defer release()
	// The fallback's bytes are read under the search's place, so a member
	// who posts many searches at once holds no more than the places allow.
	var fb *cached
	if t.kind() == kindPhoto {
		if fb, err = v.fallback(ctx, t); err != nil {
			return ops.SearchPicturesResponse{}, err
		}
	}
	st, err := v.sourceTarget(ctx, t)
	if err != nil {
		return ops.SearchPicturesResponse{}, err
	}
	cands, err := src.find(ctx, st, modePicker)
	if ctx.Err() != nil {
		return ops.SearchPicturesResponse{}, ctx.Err()
	}
	if err != nil {
		v.log.Warn("picture search source failed", "source", req.Source, "error", err)
		return ops.SearchPicturesResponse{}, ops.NewError(ops.CodeUnavailable, "the source did not answer; try again")
	}
	floor := coverFloor
	if t.kind() == kindPhoto {
		floor = photoFloor
	}
	cache := candidatesOf(v.store)
	resp := ops.SearchPicturesResponse{Candidates: []ops.Candidate{}}
	for _, c := range cands[:min(len(cands), maxCandidates)] {
		// A candidate under the walk's floor, or that is no image the
		// server takes, is passed over, as a walk passes it over.
		if short, ok := shorterSide(c.data); !ok || short < floor {
			continue
		}
		n, err := v.normalize(ctx, c.data)
		if ctx.Err() != nil {
			return ops.SearchPicturesResponse{}, ctx.Err()
		}
		if errors.Is(err, ops.CodeUnavailable) {
			return ops.SearchPicturesResponse{}, err
		}
		if err != nil {
			v.log.Info("picture search passed over a candidate", "source", req.Source, "error", err)
			continue
		}
		resp.Candidates = append(resp.Candidates, hold(cache, actor.UserID(), t, cached{pic: n, source: req.Source,
			credit: cleanText(c.credit), license: cleanText(c.license), page: cleanURL(c.sourceURL)}))
	}
	if fb != nil {
		resp.Candidates = append(resp.Candidates, hold(cache, actor.UserID(), t, *fb))
	}
	return resp, nil
}

// hold puts c in cache for owner and t's row, and returns it as the
// wire shows it.
func hold(cache *candidateCache, owner identity.UserID, t changeTarget, c cached) ops.Candidate {
	c.owner, c.target = owner, t.key()
	inUse := bytes.Equal(t.row.hash, c.pic.hash[:]) || (c.fallback && t.row.hash == nil && t.row.state == stateNone)
	return ops.Candidate{CandidateID: cache.put(c), Width: c.pic.width, Height: c.pic.height,
		Credit: nonEmpty(c.credit), License: nonEmpty(c.license), InUse: inUse, Fallback: c.fallback}
}

// nonEmpty is s as the wire carries an optional string: nil when empty.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// strOr is the string p points to, or empty when p is nil.
func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// searchSource builds the source named name when it is turned on for
// t's kind, in the plan a walk would ask, and refuses it otherwise.
func (v *Service) searchSource(ctx context.Context, t changeTarget, name string) (source, error) {
	noun := "photos"
	if t.kind() == kindCover {
		noun = "covers"
	}
	plan, err := newPlanner(v.store.h, tokens.Leaf(v.store.stateDir())).sources(ctx, t.kind())
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(plan, func(p planned) bool { return p.name == name })
	build, ok := adapters[name]
	if i < 0 || !ok {
		return nil, ops.NewError(ops.CodeInvalidRequest, "the source is not turned on for "+noun)
	}
	return build(sourceDeps{fetch: v.store.processFetcher(), values: plan[i].values, log: v.log}), nil
}

// acquireSearch takes one of the process's search places, waiting at
// most v.wait, and returns the function that frees it.
func (v *Service) acquireSearch(ctx context.Context) (func(), error) {
	waitCtx, cancel := context.WithTimeout(ctx, v.wait)
	defer cancel()
	select {
	case v.searches <- struct{}{}:
		return func() { <-v.searches }, nil
	case <-waitCtx.Done():
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, busy("too many picture searches at once; try again")
	}
}

// sourceTarget is what a source looks t's picture up by: the album's
// release ids and staged files for a cover, or the artist's name and
// stored links for a photo.
func (v *Service) sourceTarget(ctx context.Context, t changeTarget) (target, error) {
	if t.kind() == kindPhoto {
		st := target{kind: kindPhoto, name: t.name}
		// A row whose links don't decode searches with none, which
		// leaves an adapter its search by name.
		if t.links.Valid && json.Unmarshal([]byte(t.links.String), &st.links) != nil {
			v.log.Warn("picture search read no links from an artist row", "artist_row", t.row.id.String())
			st.links = nil
		}
		return st, nil
	}
	albums, err := intake.AcceptedAlbums(ctx, v.store.h, v.staging, func(sub id.ID, _ string) bool { return sub == t.sub.id })
	if err != nil {
		return target{}, err
	}
	if len(albums) != 1 {
		return target{kind: kindCover, releaseID: t.sub.release}, nil
	}
	a := albums[0]
	return target{kind: kindCover, releaseID: a.ReleaseID, barcode: a.Barcode, discogsIDs: a.DiscogsIDs,
		extras: a.Extras, audio: a.Audio}, nil
}

// fallback is the cover of the album that first carried t's artist,
// offered as a photo with that cover's source, credit, license, and
// page, or nil when that cover has no picture. Its bytes are the stored
// picture's, already normalized.
func (v *Service) fallback(ctx context.Context, t changeTarget) (*cached, error) {
	a, err := v.accepted(ctx, t.carrier)
	if err != nil || a == nil {
		return nil, err
	}
	row, err := v.cover(ctx, a.ReleaseID, t.carrier)
	if err != nil || row == nil || row.hash == nil {
		return nil, err
	}
	n := normalized{}
	copy(n.hash[:], row.hash)
	if err := v.store.h.QueryRow(ctx, `SELECT width, height FROM pictures WHERE hash = ?`, row.hash).Scan(&n.width, &n.height); err != nil {
		return nil, fmt.Errorf("read the fallback picture's size: %w", err)
	}
	// A stored file that is gone leaves the search without its fallback,
	// as the picture route answers such a file as absent.
	n.jpeg, err = os.ReadFile(v.store.path(hex.EncodeToString(row.hash)))
	if errors.Is(err, fs.ErrNotExist) {
		v.log.Warn("picture search found no file for the fallback cover", "picture", hex.EncodeToString(row.hash))
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the fallback picture: %w", err)
	}
	return &cached{pic: n, source: strOr(row.source), fallback: true,
		credit: strOr(row.credit), license: strOr(row.license), page: strOr(row.sourceAt)}, nil
}

// SetPicture implements [ops.Pictures]. The caller's right is checked
// before the candidate is looked up, and a candidate answers only the
// member whose search found it, for the row it was found for.
func (v *Service) SetPicture(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.SetPictureRequest) (ops.SetPictureResponse, error) {
	t, err := v.changeable(ctx, actor, granted == ops.PrivilegeAdmin, req.Kind, req.SubmissionID, req.ArtistID)
	if err != nil {
		return ops.SetPictureResponse{}, err
	}
	c, ok := candidatesOf(v.store).get(req.CandidateID, actor.UserID())
	if !ok || c.target != t.key() {
		return ops.SetPictureResponse{}, ops.NewError(ops.CodeNotFound, "no such candidate; search again")
	}
	if err := v.setPicture(ctx, t, c.pic, c.source, c.cleaned); err != nil {
		return ops.SetPictureResponse{}, err
	}
	return ops.SetPictureResponse{Picture: ops.Picture{State: ops.PictureFound, Hash: new(hex.EncodeToString(c.pic.hash[:])),
		Source: nonEmpty(c.source), Credit: nonEmpty(c.credit), License: nonEmpty(c.license), SourceURL: nonEmpty(c.page),
		CanChange: true}}, nil
}
