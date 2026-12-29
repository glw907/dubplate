package intake

import (
	"context"
	"errors"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
)

// RetryStopped implements [ops.Repairs].
func (s *Service) RetryStopped(ctx context.Context, actor identity.Actor, req ops.RetryStoppedRequest) (ops.RetryStoppedResponse, error) {
	if err := namesSubmission(req.SubmissionID); err != nil {
		return ops.RetryStoppedResponse{}, err
	}
	if err := s.subs.retryStopped(ctx, req.SubmissionID, actor.UserID()); err != nil {
		return ops.RetryStoppedResponse{}, stoppedError(err)
	}
	return ops.RetryStoppedResponse{}, nil
}

// DropStopped implements [ops.Repairs].
func (s *Service) DropStopped(ctx context.Context, actor identity.Actor, req ops.DropStoppedRequest) (ops.DropStoppedResponse, error) {
	if err := namesSubmission(req.SubmissionID); err != nil {
		return ops.DropStoppedResponse{}, err
	}
	if err := s.in.cfg.RequireFresh(ctx, actor); err != nil {
		return ops.DropStoppedResponse{}, err
	}
	if err := s.in.dropStopped(ctx, req.SubmissionID, actor.UserID(), fsys.RenameNoReplace); err != nil {
		return ops.DropStoppedResponse{}, stoppedError(err)
	}
	return ops.DropStoppedResponse{}, nil
}

// stoppedError is the answer for err, from a write that settles a
// stopped album.
func stoppedError(err error) error {
	if errors.Is(err, roster.ErrActorNotAdmin) {
		return ops.NewError(ops.CodeForbidden, "only an admin can settle a stopped album")
	}
	return actionError(err)
}
