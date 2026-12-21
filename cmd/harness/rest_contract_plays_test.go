package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// appPasswordMembers signs in a member of the store by username, with
// the token "token" and the salt "salt", as the users.id the store holds
// for them and the app password it holds for them, which a play names.
type appPasswordMembers struct{ h *store.Handle }

func (m appPasswordMembers) Authenticate(ctx context.Context, c subsonic.Credential) (subsonic.Member, error) {
	var member subsonic.Member
	if c.Token != "token" || c.Salt != "salt" ||
		m.h.QueryRow(ctx, `SELECT u.id, p.id FROM users u JOIN app_passwords p ON p.user_id = u.id
			WHERE u.username = ?`, c.Username).Scan(&member.User, &member.AppPassword) != nil {
		return subsonic.Member{}, subsonic.ErrWrongCredentials
	}
	member.Username = c.Username
	return member, nil
}

// TestRestContractPlays proves every answer of scrobble and
// getNowPlaying that TestScrobble and TestNowPlaying name, ok and
// failed, validates in both formats: JSON through jsonrule and XML
// through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, the browse library, each member with one app password;
// member has reported Blue Train playing, and other has reported
// nothing.
func TestRestContractPlays(t *testing.T) {
	paths, err := defaultSubsonicPaths()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(paths.openAPI, "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	jsonCheck, err := jsonrule.New(doc)
	if err != nil {
		t.Fatalf("jsonrule.New: %v", err)
	}
	xmlCheck, err := xmlrule.New(doc)
	if err != nil {
		t.Fatalf("xmlrule.New: %v", err)
	}
	h, _, _, unlisted, track := browseLibrary(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, name := range []string{"member", "other"} {
			var user identity.UserID
			if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = ?`, name).Scan(&user); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
				VALUES (?, ?, 'Amperfy', zeroblob(52), randomblob(32), zeroblob(8), 1)`, id.New(), user); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("add the app passwords: %v", err)
	}
	var hoot id.ID
	if err := h.QueryRow(t.Context(), `SELECT id FROM tracks WHERE album_id = ?`, unlisted).Scan(&hoot); err != nil {
		t.Fatalf("read the Demo Tape's song: %v", err)
	}
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		Now:           func() time.Time { return now },
		Authenticator: appPasswordMembers{h},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
	get := func(user, method, f, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method+".view?f="+f+"&"+query+
			"&u="+user+"&t=token&s=salt&v=1.16.1&c=contract", nil))
		return rec
	}
	if rec := get("member", "scrobble", "json", "submission=false&id="+track.String()); strings.Contains(rec.Body.String(), "failed") {
		t.Fatalf("report Blue Train playing: %s", rec.Body)
	}

	tests := []struct{ name, user, method, query string }{
		{"scrobble, a play", "member", "scrobble", "id=" + track.String() + "&id=" + hoot.String() + "&time=1797757200000&time=1797757500000"},
		{"scrobble, now playing", "member", "scrobble", "submission=false&id=" + track.String()},
		{"getNowPlaying, a song playing", "member", "getNowPlaying", ""},
		{"getNowPlaying, idle", "other", "getNowPlaying", ""},
		{"error 0, a time count off", "member", "scrobble", "id=" + track.String() + "&time=1&time=2"},
		{"error 0, an unparseable submission", "member", "scrobble", "submission=maybe&id=" + track.String()},
		{"error 10, no id", "member", "scrobble", ""},
		{"error 70, an unknown song", "member", "scrobble", "id=" + id.New().String()},
		{"error 70, a hidden song", "other", "scrobble", "id=" + hoot.String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := get(tt.user, tt.method, f, tt.query)
				// A row not named for an error must answer ok, so a
				// refusal, which validates too, cannot stand in for it.
				if failed := strings.Contains(rec.Body.String(), "failed"); failed != strings.HasPrefix(tt.name, "error") {
					t.Errorf("%s %s: answered\n%s", f, tt.name, rec.Body)
				}
				// The row with a song playing must carry an entry, so an
				// empty list, which validates too, cannot stand in for it.
				if tt.name == "getNowPlaying, a song playing" && !strings.Contains(rec.Body.String(), "Blue Train") {
					t.Errorf("%s %s: no entry in\n%s", f, tt.name, rec.Body)
				}
				ct := rec.Header().Get("Content-Type")
				if f == "json" {
					got := jsonCheck.Check(http.MethodGet, "/rest/"+tt.method, rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Valid {
						t.Errorf("json %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
					}
					continue
				}
				got, err := xmlCheck.Check(t.Context(), tt.method, rec.Code, ct, rec.Body.Bytes())
				if err != nil {
					t.Fatalf("xml %s: %v", tt.method, err)
				}
				if got.Outcome != xmlrule.Valid {
					t.Errorf("xml %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
				}
			}
		})
	}
}
