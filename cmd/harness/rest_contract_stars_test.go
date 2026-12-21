package main

import (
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
	"github.com/glw907/dubplate/internal/subsonic"
)

// TestRestContractStars proves every answer of the stars methods
// TestStars names, ok and failed, validates in both formats: JSON
// through jsonrule and XML through xmlrule, over the pinned OpenAPI
// document. Fixture state: populated, the browse library; before the
// rows run, member stars a Blue Train song, the album, its artist, and
// their private Demo Tape, and rates the song 4 and the album 3, so the
// lists and the annotated answers carry starred and userRating.
func TestRestContractStars(t *testing.T) {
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
	h, artist, matched, unlisted, track := browseLibrary(t)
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
	get := func(user, method, f, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method+".view?f="+f+"&"+query+
			"&u="+user+"&t=token&s=salt&v=1.16.1&c=contract", nil))
		return rec
	}
	for _, setup := range []struct{ method, query string }{
		{"star", "id=" + track.String() + "&albumId=" + matched.String() + "&artistId=" + artist.String() +
			"&id=" + unlisted.String()},
		{"setRating", "id=" + track.String() + "&rating=4"},
		{"setRating", "id=" + matched.String() + "&rating=3"},
	} {
		if rec := get("member", setup.method, "json", setup.query); !strings.Contains(rec.Body.String(), `"status":"ok"`) {
			t.Fatalf("%s: %s", setup.method, rec.Body)
		}
	}
	unknown := id.New().String()

	tests := []struct{ name, user, method, query string }{
		{"star", "member", "star", "id=" + track.String()},
		{"star, an album and an artist", "member", "star", "albumId=" + matched.String() + "&artistId=" + artist.String()},
		{"unstar", "other", "unstar", "id=" + track.String()},
		{"setRating", "other", "setRating", "id=" + track.String() + "&rating=5"},
		{"setRating, a clear", "other", "setRating", "id=" + track.String() + "&rating=0"},
		{"getStarred", "member", "getStarred", ""},
		{"getStarred, a folder", "member", "getStarred", "musicFolderId=1"},
		{"getStarred2", "member", "getStarred2", ""},
		{"getStarred2, none", "other", "getStarred2", ""},
		{"getAlbumList, starred", "member", "getAlbumList", "type=starred"},
		{"getAlbumList2, highest", "member", "getAlbumList2", "type=highest"},
		{"getAlbum, starred and rated", "member", "getAlbum", "id=" + matched.String()},
		{"getArtist, starred", "member", "getArtist", "id=" + artist.String()},
		{"getSong, starred and rated", "member", "getSong", "id=" + track.String()},
		{"error 10, star with no id", "member", "star", ""},
		{"error 10, setRating with no rating", "member", "setRating", "id=" + track.String()},
		{"error 70, an unknown id", "member", "star", "id=" + track.String() + "&id=" + unknown},
		{"error 70, a private album", "other", "star", "albumId=" + unlisted.String()},
		{"error 70, setRating of a private album", "other", "setRating", "id=" + unlisted.String() + "&rating=2"},
		{"error 0, rating 6", "member", "setRating", "id=" + track.String() + "&rating=6"},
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
