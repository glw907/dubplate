package intake

import (
	"context"
	"errors"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// MoveAlbum implements [ops.Repairs].
func (s *Service) MoveAlbum(ctx context.Context, actor identity.Actor, req ops.MoveAlbumRequest) (ops.MoveAlbumResponse, error) {
	if err := s.in.cfg.RequireFresh(ctx, actor); err != nil {
		return ops.MoveAlbumResponse{}, err
	}
	admin := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.subs.store, admin)
	if err != nil {
		return ops.MoveAlbumResponse{}, err
	}
	err = s.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		if err := checkMove(ctx, tx, viewer, req); err != nil {
			return err
		}
		return catalog.QueueMove(ctx, tx, req.AlbumID, req.CollectionID, admin, req.ReportID, at)
	})
	if errors.Is(err, roster.ErrActorNotAdmin) {
		return ops.MoveAlbumResponse{}, ops.NewError(ops.CodeForbidden, "only an admin can move an album")
	}
	if err != nil {
		return ops.MoveAlbumResponse{}, writeFault(err)
	}
	nudge(s.subs.admitWake)
	return ops.MoveAlbumResponse{}, nil
}

// checkMove returns the refusal of req by the admin who reads the
// catalog as viewer, as tx reads the store, and nil when the move may
// wait its turn.
func checkMove(ctx context.Context, tx *store.Tx, viewer catalog.Viewer, req ops.MoveAlbumRequest) error {
	if err := checkAlbumSeen(ctx, tx, viewer, req.AlbumID); err != nil {
		return err
	}
	bars, err := catalog.ReadMoveBars(ctx, tx, req.AlbumID, req.CollectionID)
	if errors.Is(err, catalog.ErrNotFound) {
		return ops.NewError(ops.CodeNotFound, "collection_id must name the Library or Unlisted music")
	}
	if err != nil {
		return err
	}
	if err := checkReportOpen(ctx, tx, req.ReportID, req.AlbumID); err != nil {
		return err
	}
	switch {
	case bars.Separate:
		return ops.NewError(ops.CodeInvalidRequest, "a separate track can't be moved")
	case bars.Same:
		return ops.NewError(ops.CodeInvalidRequest, "the album is already in that collection")
	case bars.Busy:
		return albumBusy()
	case bars.NeedsRelease:
		return ops.NewError(ops.CodeInvalidRequest, "the Library takes only an album with a release").WithDetail(ops.DetailNeedsRelease)
	case bars.Held:
		return ops.NewError(ops.CodeConflict, "that collection already has this album").WithDetail(ops.DetailReleaseHeld)
	}
	return nil
}

// checkAlbumSeen refuses an admin's repair of an album that viewer can't
// see.
func checkAlbumSeen(ctx context.Context, tx *store.Tx, viewer catalog.Viewer, album id.ID) error {
	_, err := catalog.AlbumAdderIn(ctx, tx, viewer, album)
	if errors.Is(err, catalog.ErrNotFound) {
		return ops.NewError(ops.CodeNotFound, "no album you can see has that album_id").WithDetail(ops.DetailAlbumGone)
	}
	return err
}

// checkReportOpen refuses an admin's repair of album from report, unless
// report is nil or an open report on that album.
func checkReportOpen(ctx context.Context, tx *store.Tx, report *id.ID, album id.ID) error {
	if report == nil {
		return nil
	}
	open, err := queue.ReportOpenOn(ctx, tx, *report, album)
	if err == nil && !open {
		return ops.NewError(ops.CodeNotFound, "no open report on this album has that report_id")
	}
	return err
}

func albumBusy() error {
	return ops.NewError(ops.CodeConflict, "another change to this album is unfinished").WithDetail(ops.DetailAlbumBusy)
}
