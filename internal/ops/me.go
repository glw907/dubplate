package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
)

// OpGetMe is the operation that tells a page who its reader is.
const OpGetMe Op = "get_me"

// A GetMeRequest asks who the caller is. It carries no fields.
type GetMeRequest struct{}

// A GetMeResponse is the caller as every page's header shows them: their
// display name, and whether they are an admin. It carries no username
// and no address. Waiting counts what [Queue.ListWaiting] lists for the
// caller, and is nil for one who decides nothing.
type GetMeResponse struct {
	DisplayName string `json:"display_name"`
	Admin       bool   `json:"admin"`
	Waiting     *int   `json:"waiting,omitempty"`
}

// Me is what a caller learns who they are through.
type Me interface {
	// GetMe reads the caller's display name. Admin answers from granted,
	// the privilege the caller's session holds.
	GetMe(ctx context.Context, actor identity.Actor, granted Privilege, req GetMeRequest) (GetMeResponse, error)
}
