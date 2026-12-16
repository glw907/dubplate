package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// A Member is one of the group's members as the admin operations carry
// it. UserID is the member's durable id, the name a remove or demote
// request addresses the member by.
type Member struct {
	UserID      id.ID  `json:"user_id"`
	Address     string `json:"address"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username"`
	Admin       bool   `json:"admin"`
}

// A ListMembersRequest lists the live members. It carries no fields.
type ListMembersRequest struct{}

// A ListMembersResponse carries the live members [Admin.ListMembers]
// read.
type ListMembersResponse struct {
	Members []Member `json:"members"`
}

// An AddMemberRequest names the member to add. It carries no admin
// field: the admin grant stays the command line's alone, and a body
// naming one decodes to this request without it.
type AddMemberRequest struct {
	Address     string `json:"address"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username"`
}

// An AddMemberResponse carries the member [Admin.AddMember] added.
type AddMemberResponse struct {
	Member Member `json:"member"`
}

// A RemoveMemberRequest names the member [Admin.RemoveMember]
// removes by UserID.
type RemoveMemberRequest struct {
	UserID id.ID `json:"user_id"`
}

// A RemoveMemberResponse acknowledges a removal. It carries no fields.
type RemoveMemberResponse struct{}

// A DemoteMemberRequest names the member [Admin.DemoteMember]
// demotes by UserID.
type DemoteMemberRequest struct {
	UserID id.ID `json:"user_id"`
}

// A DemoteMemberResponse acknowledges a demotion. It carries no fields.
type DemoteMemberResponse struct{}

// A ListSettingsRequest lists every registered setting. It carries no
// fields.
type ListSettingsRequest struct{}

// A SettingEntry describes one registered key. Kind, Value, Source, and
// SeedValue are set for a store-homed key only, so a nil one means the
// key has no stored state to report, while a pointer to the empty
// string is a stored empty value. A wall or integration key's value
// never appears.
type SettingEntry struct {
	Key         string `json:"key"`
	Home        string `json:"home"`
	Description string `json:"description"`
	Apply       string `json:"apply"`
	Sensitivity string `json:"sensitivity"`
	// Kind is how the value reads, one of the Kind constants, so a page
	// can offer a switch for a yes-or-no key.
	Kind      string  `json:"kind,omitempty"`
	Value     *string `json:"value,omitempty"`
	Source    *string `json:"source,omitempty"`
	SeedValue *string `json:"seed_value,omitempty"`
}

// The kinds a [SettingEntry] names: how a store-homed key's value reads.
const (
	KindInteger  = "integer"
	KindDuration = "duration"
	KindNumber   = "number"
	KindText     = "text"
	KindList     = "list"
	KindBool     = "bool"
)

// The homes a [SettingEntry] names: the store's settings table, which an
// admin edits, or the server's environment, which only an operator with
// box access changes.
const (
	HomeStore       = "store"
	HomeEnvironment = "environment"
)

// The apply modes a [SettingEntry] or a setting write's response names:
// when a changed value takes effect.
const (
	ApplyImmediately   = "immediately"
	ApplyNextOperation = "next_operation"
	ApplyRestart       = "restart"
)

// The sensitivities a [SettingEntry] names. A sensitive key's change is
// held to a fresh sign-in and mailed to every admin.
const (
	Sensitive    = "sensitive"
	NotSensitive = "not_sensitive"
)

// A ListSettingsResponse carries every registered key
// [Admin.ListSettings] read.
type ListSettingsResponse struct {
	Settings []SettingEntry `json:"settings"`
}

// A SetSettingRequest names the key to write and its new value.
type SetSettingRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// A SetSettingResponse names the key written, the apply mode that says
// when the value takes effect, and the source in force afterwards.
type SetSettingResponse struct {
	Key    string `json:"key"`
	Apply  string `json:"apply"`
	Source string `json:"source"`
}

// A ResetSettingRequest names the key whose admin value is removed.
type ResetSettingRequest struct {
	Key string `json:"key"`
}

// A ResetSettingResponse names the key reset, the apply mode that says
// when the reset takes effect, and the source in force afterwards.
type ResetSettingResponse SetSettingResponse

// A ListSourceTokensRequest lists the picture sources that take a
// token. It carries no fields.
type ListSourceTokensRequest struct{}

// A SourceToken names one picture source that takes a token and
// whether one is saved for it. It never carries the token.
type SourceToken struct {
	Source string `json:"source"`
	Set    bool   `json:"set"`
}

// A ListSourceTokensResponse carries every source that takes a token,
// and Fresh, whether the caller's sign-in passes the re-authentication
// gate now, so a page can ask for a sign-in before the admin types a
// token rather than after.
type ListSourceTokensResponse struct {
	Fresh  bool          `json:"fresh"`
	Tokens []SourceToken `json:"tokens"`
}

// A SetSourceTokenRequest names a source and the values its service
// takes, by name: "token" for Discogs.
type SetSourceTokenRequest struct {
	Source string            `json:"source"`
	Values map[string]string `json:"values"`
}

// A SetSourceTokenResponse names the source saved.
type SetSourceTokenResponse SourceToken

// A ClearSourceTokenRequest names the source whose token is removed.
type ClearSourceTokenRequest struct {
	Source string `json:"source"`
}

// A ClearSourceTokenResponse names the source cleared.
type ClearSourceTokenResponse SourceToken

// The admin operations.
const (
	OpListMembers  Op = "list_members"
	OpAddMember    Op = "add_member"
	OpRemoveMember Op = "remove_member"
	OpDemoteMember Op = "demote_member"
	OpListSettings Op = "list_settings"
	OpSetSetting   Op = "set_setting"
	OpResetSetting Op = "reset_setting"

	OpListSourceTokens Op = "list_source_tokens"
	OpSetSourceToken   Op = "set_source_token"
	OpClearSourceToken Op = "clear_source_token"
)

// An Admin is what a caller reaches the member, settings, and source
// token operations through. A method that cannot answer returns an error wrapping an
// [*Error]. Each call is admin only; the authorizing layer enforces it
// before any method runs.
type Admin interface {
	// ListMembers lists the live members.
	ListMembers(ctx context.Context, actor identity.Actor, req ListMembersRequest) (ListMembersResponse, error)

	// AddMember adds a member without the admin flag, or reactivates a
	// removed one.
	AddMember(ctx context.Context, actor identity.Actor, req AddMemberRequest) (AddMemberResponse, error)

	// RemoveMember tombstones a member and revokes their sessions.
	RemoveMember(ctx context.Context, actor identity.Actor, req RemoveMemberRequest) (RemoveMemberResponse, error)

	// DemoteMember clears a member's admin flag.
	DemoteMember(ctx context.Context, actor identity.Actor, req DemoteMemberRequest) (DemoteMemberResponse, error)

	// ListSettings reports every registered key.
	ListSettings(ctx context.Context, actor identity.Actor, req ListSettingsRequest) (ListSettingsResponse, error)

	// SetSetting writes a store-homed key's admin value.
	SetSetting(ctx context.Context, actor identity.Actor, req SetSettingRequest) (SetSettingResponse, error)

	// ResetSetting removes a store-homed key's admin value.
	ResetSetting(ctx context.Context, actor identity.Actor, req ResetSettingRequest) (ResetSettingResponse, error)

	// ListSourceTokens reports which picture sources have a token saved.
	ListSourceTokens(ctx context.Context, actor identity.Actor, req ListSourceTokensRequest) (ListSourceTokensResponse, error)

	// SetSourceToken checks a source's values with its service and saves
	// them on its yes.
	SetSourceToken(ctx context.Context, actor identity.Actor, req SetSourceTokenRequest) (SetSourceTokenResponse, error)

	// ClearSourceToken removes a source's saved token.
	ClearSourceToken(ctx context.Context, actor identity.Actor, req ClearSourceTokenRequest) (ClearSourceTokenResponse, error)
}
