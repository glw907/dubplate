package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// AskAdmin implements [ops.Submissions].
func (s *Service) AskAdmin(context.Context, identity.Actor, ops.AskAdminRequest) (ops.AskAdminResponse, error) {
	return ops.AskAdminResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
