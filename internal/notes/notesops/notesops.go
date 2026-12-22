// Package notesops serves the album note operations ([ops.AlbumNotes])
// and the caller's own name ([ops.Me]) over the store. It lives apart
// from notes so that the music API, which reads notes through that
// package, never imports the operation vocabulary.
package notesops

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/notes"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// pageSize is how many albums one answer lists.
const pageSize = 50

// A Service answers the album note operations and [ops.OpGetMe].
type Service struct {
	h   *store.Handle
	now func() time.Time
}

// New returns the operations over the store h holds. now stamps each
// note written.
func New(h *store.Handle, now func() time.Time) *Service {
	return &Service{h: h, now: now}
}

// GetMe implements [ops.Me].
func (s *Service) GetMe(ctx context.Context, actor identity.Actor, granted ops.Privilege, _ ops.GetMeRequest) (ops.GetMeResponse, error) {
	name, err := member.DisplayName(ctx, s.h, actor.UserID())
	if err != nil {
		return ops.GetMeResponse{}, err
	}
	return ops.GetMeResponse{DisplayName: name, Admin: granted == ops.PrivilegeAdmin}, nil
}

// ListMyAlbums implements [ops.AlbumNotes].
func (s *Service) ListMyAlbums(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.ListMyAlbumsRequest) (ops.ListMyAlbumsResponse, error) {
	switch {
	case req.All && granted != ops.PrivilegeAdmin:
		return ops.ListMyAlbumsResponse{}, ops.NewError(ops.CodeForbidden, "only an admin lists every album")
	case !req.All && req.Search != "":
		return ops.ListMyAlbumsResponse{}, ops.NewError(ops.CodeInvalidRequest, "search needs all")
	case req.Offset < 0:
		return ops.ListMyAlbumsResponse{}, ops.NewError(ops.CodeInvalidRequest, "offset is negative")
	}
	caller := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.h, caller)
	if err != nil {
		return ops.ListMyAlbumsResponse{}, err
	}
	albums, total, err := catalog.AddedAlbums(ctx, s.h, viewer, catalog.AddedQuery{
		User: caller, All: req.All, Text: searchText(req.Search), Page: catalog.Page{Count: pageSize, Offset: req.Offset},
	})
	if err != nil {
		return ops.ListMyAlbumsResponse{}, err
	}
	ids := make([]id.ID, len(albums))
	for i, a := range albums {
		ids[i] = a.ID
	}
	written, err := notes.ForAlbums(ctx, s.h, caller, ids)
	if err != nil {
		return ops.ListMyAlbumsResponse{}, err
	}

	// A JSON client reads an empty list, never null.
	resp := ops.ListMyAlbumsResponse{Albums: make([]ops.NotedAlbum, 0, len(albums)), Total: total}
	for _, a := range albums {
		row := ops.NotedAlbum{
			AlbumID: a.ID, Title: a.Title, Artist: a.Artist, AddedAt: a.Admitted, Source: a.Adder.Source,
			Note: written[a.ID], Yours: a.Adder.User == caller,
		}
		if a.Cover != nil {
			row.CoverHash = new(hex.EncodeToString(a.Cover))
		}
		if req.All {
			row.AdderDisplayName = new(a.Adder.Name)
		}
		resp.Albums = append(resp.Albums, row)
	}
	return resp, nil
}

// searchText is a search as the catalog reads it. The index's query
// language ends at a NUL, so a control character becomes a space.
func searchText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// SetAlbumNote implements [ops.AlbumNotes].
func (s *Service) SetAlbumNote(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.SetAlbumNoteRequest) (ops.SetAlbumNoteResponse, error) {
	if req.Note == nil {
		return ops.SetAlbumNoteResponse{}, ops.NewError(ops.CodeInvalidRequest, "note is required")
	}
	caller := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.h, caller)
	if err != nil {
		return ops.SetAlbumNoteResponse{}, err
	}
	adder, err := catalog.AlbumAdder(ctx, s.h, viewer, req.AlbumID)
	if errors.Is(err, catalog.ErrNotFound) {
		return ops.SetAlbumNoteResponse{}, ops.NewError(ops.CodeNotFound, "no album you can see has that album_id")
	}
	if err != nil {
		return ops.SetAlbumNoteResponse{}, err
	}
	if adder.User != caller && granted != ops.PrivilegeAdmin {
		return ops.SetAlbumNoteResponse{}, ops.NewError(ops.CodeForbidden, "only the member who added the album or an admin writes its note")
	}
	if err := notes.Write(ctx, s.h, caller, req.AlbumID, *req.Note, s.now()); err != nil {
		return ops.SetAlbumNoteResponse{}, refusal(err)
	}
	return ops.SetAlbumNoteResponse{}, nil
}

// refusal maps a failed write to its answer, wrapped around err so the
// log keeps the cause. An error no case names answers internal.
func refusal(err error) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, notes.ErrTooLong):
		answer = ops.NewError(ops.CodeInvalidRequest, fmt.Sprintf("the note is longer than %d characters", notes.MaxLength)).WithDetail(ops.DetailNoteTooLong)
	case errors.Is(err, store.ErrWriteBusy), errors.Is(err, context.DeadlineExceeded):
		answer = ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
