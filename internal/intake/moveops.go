package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// MoveAlbum implements [ops.Repairs].
func (s *Service) MoveAlbum(context.Context, identity.Actor, ops.MoveAlbumRequest) (ops.MoveAlbumResponse, error) {
	return ops.MoveAlbumResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
