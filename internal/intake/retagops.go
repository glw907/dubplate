package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// ChangeRelease implements [ops.Repairs].
func (s *Service) ChangeRelease(context.Context, identity.Actor, ops.ChangeReleaseRequest) (ops.ChangeReleaseResponse, error) {
	return ops.ChangeReleaseResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
