package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// NameRelease implements [ops.Submissions].
func (s *Service) NameRelease(context.Context, identity.Actor, ops.NameReleaseRequest) (ops.NameReleaseResponse, error) {
	return ops.NameReleaseResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
