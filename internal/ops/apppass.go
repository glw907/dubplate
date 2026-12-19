package ops

import (
	"context"
	"encoding/json"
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

// The admin's app password operations, across every member.
const (
	OpListAppPasswords  Op = "list_app_passwords"
	OpRemoveAppPassword Op = "remove_app_password"
	OpSetAppPasswordCap Op = "set_app_password_cap"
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

// A MemberAppPassword is one live app password as the admin's list
// shows it: the member who holds it, and Addresses, the count of
// distinct client addresses it signed in from on the last 7 UTC days,
// today included. Addresses is nil when the server does not count them,
// as [ListAppPasswordsResponse] says.
type MemberAppPassword struct {
	AppPasswordID id.ID      `json:"app_password_id"`
	Name          string     `json:"name"`
	UserID        id.ID      `json:"user_id"`
	Username      string     `json:"username"`
	DisplayName   string     `json:"display_name"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	Readable      bool       `json:"readable"`
	Addresses     *int       `json:"addresses"`
}

// A ListAppPasswordsRequest lists every member's live app passwords. It
// carries no fields.
type ListAppPasswordsRequest struct{}

// A ListAppPasswordsResponse carries every member's live app passwords,
// by username and then oldest first. AddressesCounted is true only when
// the server runs behind a trusted proxy, the one mode in which it knows
// each client's own address; otherwise no app password carries a count.
type ListAppPasswordsResponse struct {
	AppPasswords     []MemberAppPassword `json:"app_passwords"`
	AddressesCounted bool                `json:"addresses_counted"`
}

// A RemoveAppPasswordRequest names any member's live app password by
// AppPasswordID.
type RemoveAppPasswordRequest struct {
	AppPasswordID id.ID `json:"app_password_id"`
}

// A RemoveAppPasswordResponse acknowledges a removal. It carries no
// fields.
type RemoveAppPasswordResponse struct{}

// A SetAppPasswordCapRequest sets how many live app passwords the
// member UserID may hold, from 0 to 100. A null Cap clears the member's
// own cap, so the library's applies, and a request without one sets
// nothing.
type SetAppPasswordCapRequest struct {
	UserID id.ID   `json:"user_id"`
	Cap    CapSent `json:"cap"`
}

// A CapSent is a cap a request must carry: a number, or null to clear.
// It tells a null apart from a field left out, which decodes to the
// zero CapSent, so a request that omits the cap never clears one.
type CapSent struct {
	// Limit is the cap, or nil for null.
	Limit *int
	// Sent reports whether the request carried the field.
	Sent bool
}

// UnmarshalJSON implements [json.Unmarshaler].
func (c *CapSent) UnmarshalJSON(b []byte) error {
	c.Sent = true
	return json.Unmarshal(b, &c.Limit)
}

// A SetAppPasswordCapResponse acknowledges a cap. It carries no fields.
type SetAppPasswordCapResponse struct{}

// AppPasswordAdmin is what an admin reaches every member's app
// passwords through.
type AppPasswordAdmin interface {
	// ListAppPasswords reads every member's live app passwords.
	ListAppPasswords(ctx context.Context, actor identity.Actor, req ListAppPasswordsRequest) (ListAppPasswordsResponse, error)

	// RemoveAppPassword removes any member's live app password, so no
	// app signs in with it again. An id that names none answers
	// [CodeNotFound].
	RemoveAppPassword(ctx context.Context, actor identity.Actor, req RemoveAppPasswordRequest) (RemoveAppPasswordResponse, error)

	// SetAppPasswordCap sets or clears a member's own cap. A member
	// already holding more keeps every app password and makes no other
	// until they hold fewer. A cap outside 0 to 100 answers
	// [CodeInvalidRequest], and a user who is not a live member
	// [CodeNotFound].
	SetAppPasswordCap(ctx context.Context, actor identity.Actor, req SetAppPasswordCapRequest) (SetAppPasswordCapResponse, error)
}
