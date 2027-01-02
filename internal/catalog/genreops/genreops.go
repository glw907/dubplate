// Package genreops serves the genre list's operations ([ops.Genres])
// over the store. It lives apart from catalog, which holds the list's
// SQL, so that catalog never imports the operations it serves.
package genreops

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// A Service answers the genre list's operations.
type Service struct {
	h *store.Handle
}

var _ ops.Genres = (*Service)(nil)

// New returns the operations over the store h holds.
func New(h *store.Handle) *Service {
	return &Service{h: h}
}

// ListGenres implements [ops.Genres].
func (s *Service) ListGenres(ctx context.Context, actor identity.Actor, _ ops.ListGenresRequest) (ops.ListGenresResponse, error) {
	viewer, err := catalog.ViewerOf(ctx, s.h, actor.UserID())
	if err != nil {
		return ops.ListGenresResponse{}, err
	}
	listed, err := catalog.ListGenres(ctx, s.h, viewer)
	if err != nil {
		return ops.ListGenresResponse{}, err
	}
	out := make([]ops.Genre, len(listed))
	for i, g := range listed {
		out[i] = answer(g)
	}
	return ops.ListGenresResponse{Genres: out}, nil
}

// AddGenre implements [ops.Genres].
func (s *Service) AddGenre(ctx context.Context, actor identity.Actor, req ops.AddGenreRequest) (ops.AddGenreResponse, error) {
	viewer, err := catalog.ViewerOf(ctx, s.h, actor.UserID())
	if err != nil {
		return ops.AddGenreResponse{}, err
	}
	var added catalog.GenreRow
	err = s.write(ctx, actor.UserID(), func(ctx context.Context, tx *store.Tx) error {
		added, err = catalog.AddGenre(ctx, tx, viewer, req.Name, req.GenreID)
		return err
	})
	if err != nil {
		return ops.AddGenreResponse{}, err
	}
	return ops.AddGenreResponse{Genre: answer(added)}, nil
}

// SetStyleTicked implements [ops.Genres].
func (s *Service) SetStyleTicked(ctx context.Context, actor identity.Actor, req ops.SetStyleTickedRequest) (ops.SetStyleTickedResponse, error) {
	return ops.SetStyleTickedResponse{}, s.write(ctx, actor.UserID(), func(ctx context.Context, tx *store.Tx) error {
		return catalog.SetStyleTicked(ctx, tx, req.StyleID, req.Ticked)
	})
}

// write runs change in one transaction, where admin must still be an
// admin, and answers its refusal.
func (s *Service) write(ctx context.Context, admin identity.UserID, change func(context.Context, *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return refusal(s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := member.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		return change(ctx, tx)
	}))
}

func answer(g catalog.GenreRow) ops.Genre {
	return ops.Genre{ID: g.ID, Name: g.Name, GenreID: g.GenreID, Ticked: g.Ticked, Albums: g.Albums}
}

// refusal returns err with the answer the caller gets, or err itself
// when it is no refusal.
func refusal(err error) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, catalog.ErrGenreName):
		answer = ops.NewError(ops.CodeInvalidRequest, "that name can't be used").WithDetail(ops.DetailInvalidGenreName)
	case errors.Is(err, catalog.ErrGenreListFull):
		answer = ops.NewError(ops.CodeInvalidRequest, "the genre list is full").WithDetail(ops.DetailGenreListFull)
	case errors.Is(err, catalog.ErrNotGenre):
		answer = ops.NewError(ops.CodeInvalidRequest, "genre_id is not a genre")
	case errors.Is(err, catalog.ErrNotStyle):
		answer = ops.NewError(ops.CodeInvalidRequest, "style_id is not a style")
	case errors.Is(err, member.ErrActorNotAdmin):
		answer = ops.NewError(ops.CodeForbidden, "only an admin can change the genre list")
	case errors.Is(err, store.ErrWriteBusy), errors.Is(err, context.DeadlineExceeded):
		answer = ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
