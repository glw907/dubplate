package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// DecideAsk implements [ops.Submissions].
func (s *Service) DecideAsk(context.Context, identity.Actor, ops.DecideAskRequest) (ops.DecideAskResponse, error) {
	return ops.DecideAskResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
