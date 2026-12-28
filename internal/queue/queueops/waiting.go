package queueops

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// ListWaiting implements [ops.Queue].
func (s *Service) ListWaiting(context.Context, identity.Actor, ops.Privilege, ops.ListWaitingRequest) (ops.ListWaitingResponse, error) {
	return ops.ListWaitingResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
