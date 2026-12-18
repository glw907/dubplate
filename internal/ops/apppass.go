package ops

import (
	"context"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The app password operations: a member's own credentials for a music
// app (record 0083).
const (
	OpCreateAppPassword   Op = "create_app_password"
	OpListMyAppPasswords  Op = "list_my_app_passwords"
	OpRemoveMyAppPassword Op = "remove_my_app_password"
)

// An AppPassword is one of a member's live app passwords as a list
// shows it, never with its password. LastUsedAt is nil until a music
// app first signs in with it. Readable is false for one sealed under a
// key the server no longer holds, as after a restore onto a new box: it
// signs nothing in, and the member removes it and makes another.
type AppPassword struct {
	AppPasswordID id.ID      `json:"app_password_id"`
	Name          string     `json:"name"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	Readable      bool       `json:"readable"`
}

// A CreateAppPasswordRequest names the new app password, for the member
// to tell their apps apart: 1 to 64 characters, trimmed of surrounding
// space, with no control, format, or other hidden character.
type CreateAppPasswordRequest struct {
	Name string `json:"name"`
}

// A CreateAppPasswordResponse carries the new app password, its
// password, and the username a music app signs in with. This answer is
// the only place the password ever appears.
type CreateAppPasswordResponse struct {
	AppPassword AppPassword `json:"app_password"`
	Password    string      `json:"password"`
	Username    string      `json:"username"`
}

// A ListMyAppPasswordsRequest lists the caller's live app passwords. It
// carries no fields.
type ListMyAppPasswordsRequest struct{}

// A ListMyAppPasswordsResponse carries the caller's live app passwords,
// oldest first, and the most the caller may hold at once.
type ListMyAppPasswordsResponse struct {
	AppPasswords []AppPassword `json:"app_passwords"`
	Cap          int           `json:"cap"`
}

// A RemoveMyAppPasswordRequest names one of the caller's live app
// passwords by AppPasswordID.
type RemoveMyAppPasswordRequest struct {
	AppPasswordID id.ID `json:"app_password_id"`
}

// A RemoveMyAppPasswordResponse acknowledges a removal. It carries no
// fields.
type RemoveMyAppPasswordResponse struct{}

// AppPasswords is what a caller reaches the app password operations
// through. Each acts on the acting member's own app passwords alone:
// another member's answers [CodeNotFound].
type AppPasswords interface {
	// CreateAppPassword makes an app password. A member already holding
	// their cap answers [CodeConflict] with [DetailAppPasswordCap], and
	// a name out of shape [CodeInvalidRequest].
	CreateAppPassword(ctx context.Context, actor identity.Actor, req CreateAppPasswordRequest) (CreateAppPasswordResponse, error)

	// ListMyAppPasswords reads the caller's live app passwords.
	ListMyAppPasswords(ctx context.Context, actor identity.Actor, req ListMyAppPasswordsRequest) (ListMyAppPasswordsResponse, error)

	// RemoveMyAppPassword removes one of the caller's live app
	// passwords, so no app signs in with it again.
	RemoveMyAppPassword(ctx context.Context, actor identity.Actor, req RemoveMyAppPasswordRequest) (RemoveMyAppPasswordResponse, error)
}
