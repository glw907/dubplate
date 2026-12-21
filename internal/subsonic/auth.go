package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/glw907/dubplate/internal/apppass"
)

// AppPasswords is the [Authenticator] over the members' app passwords.
// The sign-in limits key on the client address, which a [Credential]
// does not carry: [AppPasswords.Wrap] puts it in each request's context,
// and a credential checked without it is refused as the check's own
// failure.
type AppPasswords struct {
	verifier *apppass.Verifier
	clientIP func(*http.Request) string
}

// NewAppPasswords returns the Authenticator that signs in through v,
// limiting each client by the address clientIP names.
func NewAppPasswords(v *apppass.Verifier, clientIP func(*http.Request) string) *AppPasswords {
	return &AppPasswords{verifier: v, clientIP: clientIP}
}

// clientAddressKey is the context key of a request's client address.
type clientAddressKey struct{}

// errNoClientAddress is a credential checked outside [AppPasswords.Wrap]:
// a wiring mistake, refused rather than limited under an empty address.
var errNoClientAddress = errors.New("the request carries no client address")

// Wrap returns next with each request's client address in its context,
// where Authenticate reads it.
func (a *AppPasswords) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), clientAddressKey{}, a.clientIP(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Authenticate checks c against the app passwords.
func (a *AppPasswords) Authenticate(ctx context.Context, c Credential) (Member, error) {
	address, ok := ctx.Value(clientAddressKey{}).(string)
	if !ok {
		return Member{}, errNoClientAddress
	}
	signedIn, err := a.verifier.Verify(ctx, apppass.Attempt{
		Username: c.Username, Token: c.Token, Salt: c.Salt, APIKey: c.APIKey, Address: address,
	})
	switch {
	case errors.Is(err, apppass.ErrUnknownKey):
		return Member{}, fmt.Errorf("%w: %w", ErrInvalidAPIKey, err)
	case errors.Is(err, apppass.ErrRefused):
		return Member{}, fmt.Errorf("%w: %w", ErrWrongCredentials, err)
	case err != nil:
		return Member{}, err
	}
	return Member{User: signedIn.User, Username: signedIn.Username, AppPassword: signedIn.AppPassword}, nil
}
