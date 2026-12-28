package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// RetryStopped implements [ops.Repairs].
func (s *Service) RetryStopped(context.Context, identity.Actor, ops.RetryStoppedRequest) (ops.RetryStoppedResponse, error) {
	return ops.RetryStoppedResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}

// DropStopped implements [ops.Repairs].
func (s *Service) DropStopped(context.Context, identity.Actor, ops.DropStoppedRequest) (ops.DropStoppedResponse, error) {
	return ops.DropStoppedResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
