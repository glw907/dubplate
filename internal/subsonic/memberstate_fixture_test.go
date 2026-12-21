package subsonic

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// fixtureMembers signs in each member it names by username, with the
// token "token" and the salt "salt", as the member it holds for them,
// and refuses every other credential.
type fixtureMembers map[string]Member

func (m fixtureMembers) Authenticate(_ context.Context, c Credential) (Member, error) {
	member, ok := m[c.Username]
	if !ok || c.Token != "token" || c.Salt != "salt" {
		return Member{}, ErrWrongCredentials
	}
	return member, nil
}

// A memberState is the browse fixture's library with its two members,
// member and other, each signing in to server by the users.id the
// store holds for them and through a live app password of their own,
// which a play and a now-playing row name. It is the fixture the
// member-state handler tests share: member owns the Demo Tape shelf,
// other the Library and the Secret shelf.
type memberState struct {
	*library
	server                              *Server
	member, other                       identity.UserID
	memberAppPassword, otherAppPassword id.ID
}

func openMemberState(t *testing.T) *memberState {
	t.Helper()
	l := openLibrary(t)
	ms := &memberState{
		library:           l,
		memberAppPassword: mustID("7a000000000000000000000000000001"),
		otherAppPassword:  mustID("7a000000000000000000000000000002"),
	}
	members := fixtureMembers{}
	for _, m := range []struct {
		username    string
		user        *identity.UserID
		appPassword id.ID
	}{{"member", &ms.member, ms.memberAppPassword}, {"other", &ms.other, ms.otherAppPassword}} {
		if err := l.h.QueryRow(t.Context(), `SELECT id FROM users WHERE username = ?`, m.username).Scan(m.user); err != nil {
			t.Fatalf("read %s's id: %v", m.username, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		err := l.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
				VALUES (?, ?, 'Amperfy', zeroblob(52), randomblob(32), zeroblob(8), 1)`, m.appPassword, *m.user)
			return err
		})
		cancel()
		if err != nil {
			t.Fatalf("add %s's app password: %v", m.username, err)
		}
		members[m.username] = Member{User: *m.user, Username: m.username, AppPassword: m.appPassword}
	}
	ms.server = New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         l.h,
		Now:           time.Now,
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
