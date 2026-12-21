package subsonic

import (
	"context"
	"errors"
	"net/url"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// A Credential is what one request presents: a username with the
// legacy salted token, or an API key alone.
type Credential struct {
	Username string
	Token    string
	Salt     string
	APIKey   string
}

// A Member is who a verified credential belongs to. User is the
// member's users.id, which every row of their own state keys on.
// AppPassword is the app password the credential matched, which the
// served volume counts an answer against.
type Member struct {
	User        identity.UserID
	Username    string
	AppPassword id.ID
}

// An Authenticator checks a parsed credential. It returns an error
// wrapping [ErrWrongCredentials] or [ErrInvalidAPIKey] for a credential
// it refuses; any other error is its own failure.
type Authenticator interface {
	Authenticate(ctx context.Context, c Credential) (Member, error)
}

// The refusals an [Authenticator] returns, answered as errors 40 and 44.
var (
	ErrWrongCredentials = errors.New("wrong username or password")
	ErrInvalidAPIKey    = errors.New("invalid API key")
)

// NoAppPasswords is the Authenticator for a server that holds no app
// password yet: it refuses every credential.
type NoAppPasswords struct{}

// Authenticate refuses c.
func (NoAppPasswords) Authenticate(_ context.Context, c Credential) (Member, error) {
	if c.APIKey != "" {
		return Member{}, ErrInvalidAPIKey
	}
	return Member{}, ErrWrongCredentials
}

// A failure is an error element to answer with.
type failure struct {
	code    opensubsonic.Code
	message string
}

// parseCredential reads the credential q carries. A parameter counts as
// sent only when it is non-empty. An API key beside any other credential
// parameter, or a password beside a token, is a conflict (error 43). A
// password alone, plain or "enc:" hex, is refused (error 42): checking
// one would need the server to accept it in the clear. A username with
// no token, or a token with no salt, is missing a parameter (error 10).
func parseCredential(q url.Values) (Credential, *failure) {
	u, t, s, p, key := q.Get("u"), q.Get("t"), q.Get("s"), q.Get("p"), q.Get("apiKey")
	switch {
	case key != "" && (u != "" || t != "" || s != "" || p != ""):
		return Credential{}, &failure{opensubsonic.CodeConflict, "Send an API key alone, without u, t, s, or p."}
	case key != "":
		return Credential{APIKey: key}, nil
	case p != "" && t != "":
		return Credential{}, &failure{opensubsonic.CodeConflict, "Send a token or a password, not both."}
	case p != "":
		return Credential{}, &failure{opensubsonic.CodeMechanism, "Passwords sent with p are not accepted. Sign in with a token and salt, or an API key."}
	case u == "":
		return Credential{}, &failure{opensubsonic.CodeMissingParameter, "Required parameter is missing: u."}
	case t == "":
		return Credential{}, &failure{opensubsonic.CodeMissingParameter, "Required parameter is missing: t."}
	case s == "":
		return Credential{}, &failure{opensubsonic.CodeMissingParameter, "Required parameter is missing: s."}
	}
	return Credential{Username: u, Token: t, Salt: s}, nil
}
