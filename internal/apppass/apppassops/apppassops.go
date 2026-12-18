// Package apppassops serves the member's app password operations
// ([ops.AppPasswords]) and the admin's ([ops.AppPasswordAdmin]) over an
// [apppass.Store]. It lives apart from
// apppass so that the music API, which signs in through apppass, never
// imports the operation vocabulary.
package apppassops

import (
	"context"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// A Service answers the app password operations.
type Service struct {
	s       *apppass.Store
	counted bool
}

// New returns the operations over s. counted is whether serve runs
// behind a trusted proxy: only then does the admin's list carry the
// count of addresses each app password signed in from.
func New(s *apppass.Store, counted bool) *Service {
	return &Service{s: s, counted: counted}
}

// CreateAppPassword implements [ops.AppPasswords].
func (v *Service) CreateAppPassword(ctx context.Context, actor identity.Actor, req ops.CreateAppPasswordRequest) (ops.CreateAppPasswordResponse, error) {
	made, err := v.s.Create(ctx, actor, req.Name)
	if err != nil {
		return ops.CreateAppPasswordResponse{}, refusal(err)
	}
	return ops.CreateAppPasswordResponse{AppPassword: wire(made.Credential), Password: made.Password, Username: made.Username}, nil
}

// ListMyAppPasswords implements [ops.AppPasswords].
func (v *Service) ListMyAppPasswords(ctx context.Context, actor identity.Actor, _ ops.ListMyAppPasswordsRequest) (ops.ListMyAppPasswordsResponse, error) {
	creds, err := v.s.List(ctx, actor)
	if err != nil {
		return ops.ListMyAppPasswordsResponse{}, err
	}
	limit, err := v.s.Cap(ctx, actor)
	if err != nil {
		return ops.ListMyAppPasswordsResponse{}, err
	}
	resp := ops.ListMyAppPasswordsResponse{AppPasswords: make([]ops.AppPassword, 0, len(creds)), Cap: limit}
	for _, c := range creds {
		resp.AppPasswords = append(resp.AppPasswords, wire(c))
	}
	return resp, nil
}

// RemoveMyAppPassword implements [ops.AppPasswords].
func (v *Service) RemoveMyAppPassword(ctx context.Context, actor identity.Actor, req ops.RemoveMyAppPasswordRequest) (ops.RemoveMyAppPasswordResponse, error) {
	if err := v.s.Remove(ctx, actor, req.AppPasswordID); err != nil {
		return ops.RemoveMyAppPasswordResponse{}, refusal(err)
	}
	return ops.RemoveMyAppPasswordResponse{}, nil
}

// wire is c as the operations carry it.
func wire(c apppass.Credential) ops.AppPassword {
	a := ops.AppPassword{AppPasswordID: c.ID, Name: c.Name, CreatedAt: c.CreatedAt, Readable: c.Readable}
	if !c.LastUsedAt.IsZero() {
		a.LastUsedAt = new(c.LastUsedAt)
	}
	return a
}

// refusal maps a store refusal to its answer, wrapped around err so the
// log keeps the cause. An error no case names answers internal.
func refusal(err error) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, apppass.ErrCap):
		answer = ops.NewError(ops.CodeConflict, "you hold the most app passwords allowed").WithDetail(ops.DetailAppPasswordCap)
	case errors.Is(err, apppass.ErrName):
		answer = ops.NewError(ops.CodeInvalidRequest, "the name is blank, longer than 64 characters, or carries a hidden character")
	case errors.Is(err, apppass.ErrNotFound):
		answer = ops.NewError(ops.CodeNotFound, "no app password of yours has that app_password_id")
	case errors.Is(err, apppass.ErrNoMember):
		answer = ops.NewError(ops.CodeForbidden, "you are no longer a member")
	case errors.Is(err, store.ErrWriteBusy), errors.Is(err, context.DeadlineExceeded):
		answer = ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
