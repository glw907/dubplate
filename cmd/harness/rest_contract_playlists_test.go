package main

import (
	"context"
	"encoding/json"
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

// storeMembers signs in a member of the store by username, with the
// token "token" and the salt "salt", as the users.id the store holds
// for them, which the playlist methods key on.
type storeMembers struct{ h *store.Handle }

func (m storeMembers) Authenticate(ctx context.Context, c subsonic.Credential) (subsonic.Member, error) {
	var user identity.UserID
	if c.Token != "token" || c.Salt != "salt" ||
		m.h.QueryRow(ctx, `SELECT id FROM users WHERE username = ?`, c.Username).Scan(&user) != nil {
		return subsonic.Member{}, subsonic.ErrWrongCredentials
	}
	return subsonic.Member{User: user, Username: c.Username}, nil
}

// TestRestContractPlaylists proves every answer of the playlist methods
// TestPlaylists, TestPlaylistVisibility, and TestPlaylistEdits name, ok
// and failed, validates in both formats: JSON through jsonrule and XML
// through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, the browse library, with other's display name set apart
// from their username; member owns a public playlist holding their
// private Demo Tape's song ahead of Blue Train, and other owns a private
// playlist, a public one, and a private one that names member its
// editor.
func TestRestContractPlaylists(t *testing.T) {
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
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		Now:           func() time.Time { return now },
		Authenticator: storeMembers{h},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
	exec := func(query string, args ...any) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		if err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, query, args...)
			return err
		}); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`UPDATE users SET display_name = 'Ana Rivera' WHERE username = 'other'`)
	var hoot id.ID
	if err := h.QueryRow(t.Context(), `SELECT id FROM tracks WHERE album_id = ?`, unlisted).Scan(&hoot); err != nil {
		t.Fatalf("read the Demo Tape's song: %v", err)
	}

	get := func(user, method, f, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method+".view?f="+f+"&"+query+
			"&u="+user+"&t=token&s=salt&v=1.16.1&c=contract", nil))
		return rec
	}
	// create makes user's playlist name of songs, public when asked, and
	// returns its id.
	create := func(t *testing.T, user, name string, public bool, songs ...id.ID) string {
		t.Helper()
		q := "name=" + name
		for _, s := range songs {
			q += "&songId=" + s.String()
		}
		rec := get(user, "createPlaylist", "json", q)
		var made struct {
			Response struct {
				Playlist struct {
					ID string `json:"id"`
				} `json:"playlist"`
			} `json:"subsonic-response"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Response.Playlist.ID == "" {
			t.Fatalf("createPlaylist: %v\n%s", err, rec.Body)
		}
		if public {
			exec(`UPDATE playlists SET public = 1 WHERE id = ?`, mustParse(t, made.Response.Playlist.ID))
		}
		return made.Response.Playlist.ID
	}
	mine := create(t, "member", "Sunday+dub", true, hoot, track)
	theirs := create(t, "other", "Rockers", true, track)
	hidden := create(t, "other", "Private", false, track)
	edited := create(t, "other", "Edited", false, track)
	exec(`INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at)
		SELECT ?, ?, id, 1 FROM users WHERE username = 'member'`, id.New(), mustParse(t, edited))

	// fresh marks a row whose query names a playlist member made just
	// before each format's request, so deletePlaylist answers ok in both.
	tests := []struct {
		name, user, method, query string
		fresh                     bool
	}{
		{"createPlaylist", "member", "createPlaylist", "name=Two+songs&songId=" + track.String() + "&songId=" + hoot.String(), false},
		{"createPlaylist, a replace", "member", "createPlaylist", "playlistId=" + mine + "&songId=" + hoot.String() + "&songId=" + track.String(), false},
		{"getPlaylists", "member", "getPlaylists", "", false},
		{"getPlaylists, another member's view", "other", "getPlaylists", "", false},
		{"getPlaylist, the owner's", "member", "getPlaylist", "id=" + mine, false},
		{"getPlaylist, a public one by display name", "member", "getPlaylist", "id=" + theirs, false},
		{"getPlaylist, a hidden song left out", "other", "getPlaylist", "id=" + mine, false},
		{"deletePlaylist", "member", "deletePlaylist", "", true},
		{"error 10, createPlaylist with no name", "member", "createPlaylist", "songId=" + track.String(), false},
		{"error 10, getPlaylist", "member", "getPlaylist", "", false},
		{"error 50, another member's delete", "member", "deletePlaylist", "id=" + theirs, false},
		{"error 50, another member's replace", "member", "createPlaylist", "playlistId=" + theirs + "&songId=" + track.String(), false},
		{"error 50, another member's list", "member", "getPlaylists", "username=other", false},
		{"error 70, a private playlist", "member", "getPlaylist", "id=" + hidden, false},
		{"error 70, a private playlist's delete", "member", "deletePlaylist", "id=" + hidden, false},
		{"error 70, a private playlist's replace", "member", "createPlaylist", "playlistId=" + hidden + "&songId=" + track.String(), false},
		{"error 70, an unknown playlist", "member", "getPlaylist", "id=" + id.New().String(), false},
		{"error 70, an unknown song", "member", "createPlaylist", "name=Odd&songId=" + id.New().String(), false},
		{"error 70, a hidden song", "other", "createPlaylist", "name=Leak&songId=" + hoot.String(), false},
		{"updatePlaylist, the owner's", "member", "updatePlaylist", "playlistId=" + mine + "&name=Monday+dub&comment=For+the+drive&public=true&songIndexToRemove=0&songIdToAdd=" + track.String(), false},
		{"updatePlaylist, an editor's add", "member", "updatePlaylist", "playlistId=" + edited + "&songIdToAdd=" + track.String(), false},
		{"createPlaylist, an editor's replace", "member", "createPlaylist", "playlistId=" + edited + "&songId=" + track.String(), false},
		{"getPlaylist, an editor's", "member", "getPlaylist", "id=" + edited, false},
		{"error 0, an index past the end", "member", "updatePlaylist", "playlistId=" + mine + "&songIndexToRemove=99", false},
		{"error 0, public neither true nor false", "member", "updatePlaylist", "playlistId=" + mine + "&public=maybe", false},
		{"error 10, updatePlaylist with no playlistId", "member", "updatePlaylist", "songIdToAdd=" + track.String(), false},
		{"error 50, an editor's rename", "member", "updatePlaylist", "playlistId=" + edited + "&name=Mine", false},
		{"error 50, another member's update", "member", "updatePlaylist", "playlistId=" + theirs + "&songIdToAdd=" + track.String(), false},
		{"error 70, a private playlist's update", "member", "updatePlaylist", "playlistId=" + hidden + "&songIdToAdd=" + track.String(), false},
		{"error 70, an unknown song to add", "member", "updatePlaylist", "playlistId=" + mine + "&songIdToAdd=" + id.New().String(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				query := tt.query
				if tt.fresh {
					query = "id=" + create(t, "member", "Fresh", false, track)
				}
				rec := get(tt.user, tt.method, f, query)
				// A row not named for an error must answer ok, so a
				// refusal, which validates too, cannot stand in for it.
				if failed := strings.Contains(rec.Body.String(), "failed"); failed != strings.HasPrefix(tt.name, "error") {
					t.Errorf("%s %s: answered\n%s", f, tt.name, rec.Body)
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

// mustParse is the playlist id an answer carried, as the store keys it.
func mustParse(t *testing.T, raw string) id.ID {
	t.Helper()
	v, err := id.Parse(raw)
	if err != nil {
		t.Fatalf("createPlaylist answered id %q: %v", raw, err)
	}
	return v
}
