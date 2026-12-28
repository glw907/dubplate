package admin

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
)

// RequireFresh refuses unless actor holds a member's session signed in
// within the re-authentication window in force. It is the check the
// admin operations make, for a seam in another package to make too.
func (s *Service) RequireFresh(ctx context.Context, actor identity.Actor) error {
	return s.requireFresh(ctx, actor)
}
