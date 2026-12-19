package apppassops

import (
	"context"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// ListAppPasswords implements [ops.AppPasswordAdmin].
func (v *Service) ListAppPasswords(ctx context.Context, _ identity.Actor, _ ops.ListAppPasswordsRequest) (ops.ListAppPasswordsResponse, error) {
	creds, err := v.s.ListAll(ctx)
	if err != nil {
		return ops.ListAppPasswordsResponse{}, err
	}
	resp := ops.ListAppPasswordsResponse{AppPasswords: make([]ops.MemberAppPassword, 0, len(creds)), AddressesCounted: v.counted}
	for _, c := range creds {
		own := wire(c.Credential)
		a := ops.MemberAppPassword{
			AppPasswordID: own.AppPasswordID, Name: own.Name, UserID: id.ID(c.UserID), Username: c.Username,
			DisplayName: c.DisplayName, CreatedAt: own.CreatedAt, LastUsedAt: own.LastUsedAt, Readable: own.Readable,
		}
		if v.counted {
			a.Addresses = new(c.Addresses)
		}
		resp.AppPasswords = append(resp.AppPasswords, a)
	}
	return resp, nil
}

// RemoveAppPassword implements [ops.AppPasswordAdmin].
func (v *Service) RemoveAppPassword(ctx context.Context, actor identity.Actor, req ops.RemoveAppPasswordRequest) (ops.RemoveAppPasswordResponse, error) {
	if err := v.s.RemoveAny(ctx, actor, req.AppPasswordID); err != nil {
		if errors.Is(err, apppass.ErrNotFound) {
			return ops.RemoveAppPasswordResponse{}, fmt.Errorf("%w: %w", ops.NewError(ops.CodeNotFound, "no live app password has that app_password_id"), err)
		}
		return ops.RemoveAppPasswordResponse{}, refusal(err)
	}
	return ops.RemoveAppPasswordResponse{}, nil
}

// SetAppPasswordCap implements [ops.AppPasswordAdmin].
func (v *Service) SetAppPasswordCap(ctx context.Context, actor identity.Actor, req ops.SetAppPasswordCapRequest) (ops.SetAppPasswordCapResponse, error) {
	if !req.Cap.Sent {
		return ops.SetAppPasswordCapResponse{}, ops.NewError(ops.CodeInvalidRequest, "cap is required: a number from 0 to 100, or null for the library's")
	}
	err := v.s.SetCap(ctx, actor, identity.UserID(req.UserID), req.Cap.Limit)
	switch {
	case err == nil:
		return ops.SetAppPasswordCapResponse{}, nil
	case errors.Is(err, apppass.ErrCapRange):
		return ops.SetAppPasswordCapResponse{}, fmt.Errorf("%w: %w", ops.NewError(ops.CodeInvalidRequest, "cap must be from 0 to 100, or null for the library's"), err)
	case errors.Is(err, apppass.ErrNoSuchMember):
		return ops.SetAppPasswordCapResponse{}, fmt.Errorf("%w: %w", ops.NewError(ops.CodeNotFound, "no live member has that user_id"), err)
	}
	return ops.SetAppPasswordCapResponse{}, refusal(err)
}
