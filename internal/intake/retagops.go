package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// ChangeRelease implements [ops.Repairs]. It answers once the release is
// checked against the album's files and stored with its track pairs, and
// the repair that applies it asks MusicBrainz nothing.
func (s *Service) ChangeRelease(ctx context.Context, actor identity.Actor, req ops.ChangeReleaseRequest) (ops.ChangeReleaseResponse, error) {
	if err := s.in.cfg.RequireFresh(ctx, actor); err != nil {
		return ops.ChangeReleaseResponse{}, err
	}
	named, err := releaseFromPaste(req.Release)
	if err != nil {
		return ops.ChangeReleaseResponse{}, err
	}
	admin := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.subs.store, admin)
	if err != nil {
		return ops.ChangeReleaseResponse{}, err
	}
	// Whether the change may be asked for is read before MusicBrainz is
	// asked, and again in the write.
	var before catalog.ReleaseBars
	err = s.subs.update(ctx, func(ctx context.Context, tx *store.Tx, _ int64) (err error) {
		before, err = checkChange(ctx, tx, admin, viewer, req)
		return err
	})
	if err != nil {
		return ops.ChangeReleaseResponse{}, writeFault(err)
	}
	candidate, err := s.changeCandidate(ctx, admin, req.AlbumID, before.Collection, named)
	if err != nil {
		return ops.ChangeReleaseResponse{}, err
	}
	err = s.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		now, err := checkChange(ctx, tx, admin, viewer, req)
		if err != nil {
			return err
		}
		if now != before {
			// A repair ran meanwhile, so the pairs may name other files.
			return albumBusy()
		}
		return catalog.QueueRelease(ctx, tx, req.AlbumID, candidate, admin, req.ReportID, at)
	})
	if err != nil {
		return ops.ChangeReleaseResponse{}, writeFault(err)
	}
	nudge(s.subs.admitWake)
	return ops.ChangeReleaseResponse{}, nil
}

func albumBusy() error {
	return ops.NewError(ops.CodeConflict, "another change to this album is unfinished").WithDetail(ops.DetailAlbumBusy)
}

// checkChange returns the refusal of req by admin, who reads the catalog
// as viewer, as tx reads the store. When the album may take a release, it
// returns the album as it found it.
func checkChange(ctx context.Context, tx *store.Tx, admin identity.UserID, viewer catalog.Viewer, req ops.ChangeReleaseRequest) (catalog.ReleaseBars, error) {
	err := roster.CheckAdmin(ctx, tx, admin)
	if errors.Is(err, roster.ErrActorNotAdmin) {
		return catalog.ReleaseBars{}, ops.NewError(ops.CodeForbidden, "only an admin can change an album's release")
	}
	if err != nil {
		return catalog.ReleaseBars{}, err
	}
	_, err = catalog.AlbumAdderIn(ctx, tx, viewer, req.AlbumID)
	if errors.Is(err, catalog.ErrNotFound) {
		return catalog.ReleaseBars{}, ops.NewError(ops.CodeNotFound, "no album you can see has that album_id").WithDetail(ops.DetailAlbumGone)
	}
	if err != nil {
		return catalog.ReleaseBars{}, err
	}
	if req.ReportID != nil {
		open, err := queue.ReportOpenOn(ctx, tx, *req.ReportID, req.AlbumID)
		if err != nil {
			return catalog.ReleaseBars{}, err
		}
		if !open {
			return catalog.ReleaseBars{}, ops.NewError(ops.CodeNotFound, "no open report on this album has that report_id")
		}
	}
	bars, err := catalog.ReadReleaseBars(ctx, tx, req.AlbumID)
	if err != nil {
		return catalog.ReleaseBars{}, err
	}
	switch {
	case bars.Separate:
		return catalog.ReleaseBars{}, ops.NewError(ops.CodeInvalidRequest, "a separate track can't take a release")
	case bars.Busy:
		return catalog.ReleaseBars{}, albumBusy()
	}
	return bars, nil
}

// changeCandidate checks the release named against album's files in the
// library, for admin, and returns it as a repair stores it: a
// [matchCandidate] that pairs each file with a track. album may hold the
// release already.
func (s *Service) changeCandidate(ctx context.Context, admin identity.UserID, album, collection id.ID, named string) (string, error) {
	checking, done, err := s.in.beginCheck(ctx, admin, named)
	if err != nil {
		return "", err
	}
	defer done()
	// The reads run under ctx, so the check's limit passing meets
	// lookRelease's refusal rather than a failed read.
	items, err := s.albumItems(ctx, album)
	if err != nil {
		return "", err
	}
	info, lookup, err := s.in.lookRelease(checking, releaseCheck{release: named, collection: collection, items: items, except: album})
	if err != nil {
		return "", err
	}
	mc, err := s.in.pairRelease(items, info, lookup)
	if err != nil {
		return "", err
	}
	candidate, err := json.Marshal(mc)
	if err != nil {
		return "", fmt.Errorf("store the release: %w", err)
	}
	return string(candidate), nil
}

// pairRelease pairs items with the tracks of info, a release a person
// chose, whatever its score. The caller has read that the two are as
// many.
func (in *Intake) pairRelease(items []matcher.ItemFields, info *matcher.AlbumInfo, lookup musicbrainz.Lookup) (*matchCandidate, error) {
	tun := in.cfg.Probe.Tunables
	// These drop a candidate a probe should not offer.
	tun.Required, tun.Ignored = nil, nil
	cands, err := matcher.NewCandidates(tun)
	if err != nil {
		return nil, fmt.Errorf("pair a named release: %w", err)
	}
	if !cands.Add(items, info, in.cfg.Now()) || !pairsWhole(cands.All()[0]) {
		return nil, fmt.Errorf("release %s doesn't pair with its %d files", info.AlbumID, len(items))
	}
	mc := candidateOf(cands.All()[0])
	mc.Credits, mc.Release = storedCreditsOf(lookup.Credits), lookup.Applied
	return mc, nil
}

// albumItems reads the tags and length of each of album's tracks from
// the library, in the order a repair lists them.
func (s *Service) albumItems(ctx context.Context, album id.ID) ([]matcher.ItemFields, error) {
	lim, err := s.limits(ctx)
	if err != nil {
		return nil, fmt.Errorf("read intake limits: %w", err)
	}
	files, err := catalog.ReleaseFiles(ctx, s.in.cfg.Store, album)
	if err != nil {
		return nil, err
	}
	bounds := tagio.Bounds{TagBytes: lim.policy.MaxTagBytes, PictureBytes: lim.policy.MaxPictureBytes}
	items := make([]matcher.ItemFields, len(files))
	for i, f := range files {
		c, err := tagio.ParseBounded(filepath.Join(s.in.cfg.Library, filepath.FromSlash(f.Path)), bounds)
		if err != nil {
			return nil, fmt.Errorf("read the album's tags: %w", err)
		}
		items[i] = itemFields(c.Tags(), f.Length)
	}
	return items, nil
}
