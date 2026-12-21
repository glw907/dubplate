package subsonic

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/identity"
)

// fixtureMembers signs in each member it names by username, with the
// token "token" and the salt "salt", as the users.id it holds for them,
// and refuses every other credential.
type fixtureMembers map[string]identity.UserID

func (m fixtureMembers) Authenticate(_ context.Context, c Credential) (Member, error) {
	user, ok := m[c.Username]
	if !ok || c.Token != "token" || c.Salt != "salt" {
		return Member{}, ErrWrongCredentials
	}
	return Member{Username: c.Username, User: user}, nil
}

// A memberState is the browse fixture's library with its two members,
// member and other, each signing in to server by the users.id the
// store holds for them. It is the fixture the member-state handler
// tests share: member owns the Demo Tape shelf, other the Library and
// the Secret shelf.
type memberState struct {
	*library
	server        *Server
	member, other identity.UserID
}

func openMemberState(t *testing.T) *memberState {
	t.Helper()
	l := openLibrary(t)
	ms := &memberState{library: l}
	members := fixtureMembers{}
	for _, m := range []struct {
		username string
		user     *identity.UserID
	}{{"member", &ms.member}, {"other", &ms.other}} {
		if err := l.h.QueryRow(t.Context(), `SELECT id FROM users WHERE username = ?`, m.username).Scan(m.user); err != nil {
			t.Fatalf("read %s's id: %v", m.username, err)
		}
		members[m.username] = *m.user
	}
	ms.server = New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         l.h,
		Authenticator: members,
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
	return ms
}

// as answers method, with its query, for the member username: as(
// "other", "getStarred2?f=json") reads other's stars as JSON.
func (ms *memberState) as(username, method string) string {
	sep := "?"
	if strings.Contains(method, "?") {
		sep = "&"
	}
	target := "/dubplate/rest/" + method + sep + "u=" + username + "&t=token&s=salt&v=1.16.1&c=test"
	rec := httptest.NewRecorder()
	ms.server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec.Body.String()
}
