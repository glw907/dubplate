package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/subsonic"
)

// TestRestContractLists proves every body TestAlbumLists names, ok and
// failed, validates in both formats: JSON through jsonrule and XML
// through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, browse's group collection and the member's private one, so
// each list answers at least one entry. An empty list proves no item
// shape, so each list that answers albums or songs is also checked to
// carry one.
func TestRestContractLists(t *testing.T) {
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
	h, _, _, _, _ := browseLibrary(t)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	tests := []struct {
		name, method, query string
		// item is the element each entry of a list that is not empty
		// carries, or "" for an answer with no entries.
		item string
	}{
		{"getAlbumList2, alphabeticalByName", "getAlbumList2", "type=alphabeticalByName", "album"},
		{"getAlbumList2, alphabeticalByArtist", "getAlbumList2", "type=alphabeticalByArtist", "album"},
		{"getAlbumList2, newest", "getAlbumList2", "type=newest&size=1&offset=1", "album"},
		{"getAlbumList2, byYear", "getAlbumList2", "type=byYear&fromYear=1960&toYear=1950", "album"},
		{"getAlbumList2, byGenre", "getAlbumList2", "type=byGenre&genre=Jazz", "album"},
		{"getAlbumList2, random", "getAlbumList2", "type=random&musicFolderId=2", "album"},
		{"getAlbumList2, highest", "getAlbumList2", "type=highest", ""},
		{"getAlbumList2, starred", "getAlbumList2", "type=starred", ""},
		{"getAlbumList, newest", "getAlbumList", "type=newest", "album"},
		{"getAlbumList, byYear", "getAlbumList", "type=byYear&fromYear=1957&toYear=1957", "album"},
		{"getAlbumList, recent", "getAlbumList", "type=recent", ""},
		{"getRandomSongs", "getRandomSongs", "size=500", "song"},
		{"getRandomSongs, narrowed", "getRandomSongs", "genre=Jazz&fromYear=1950&toYear=1960&musicFolderId=1", "song"},
		{"getSongsByGenre", "getSongsByGenre", "genre=Jazz&count=1&offset=1", "song"},
		{"getStarred", "getStarred", "", ""},
		{"getStarred2", "getStarred2", "musicFolderId=1", ""},
		{"error 10, no type", "getAlbumList2", "size=5", ""},
		{"error 10, no genre", "getSongsByGenre", "", ""},
		{"error 0, an unknown type", "getAlbumList", "type=byMood", ""},
		{"error 0, a negative size", "getAlbumList2", "type=newest&size=-1", ""},
		{"error 70, an unknown folder", "getRandomSongs", "musicFolderId=99", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
					"/dubplate/rest/"+tt.method+".view?f="+f+"&"+tt.query+"&"+signedIn, nil))
				body := rec.Body.String()
				if tt.item != "" {
					open := `"` + tt.item + `":[{`
					if f == "xml" {
						open = "<" + tt.item + " "
					}
					if !strings.Contains(body, open) {
						t.Errorf("%s %s answers no %s:\n%s", f, tt.method, tt.item, body)
					}
				}
				ct := rec.Header().Get("Content-Type")
				if f == "json" {
					got := jsonCheck.Check(http.MethodGet, "/rest/"+tt.method, rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Valid {
						t.Errorf("json %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, body)
					}
					continue
				}
				got, err := xmlCheck.Check(t.Context(), tt.method, rec.Code, ct, rec.Body.Bytes())
				if err != nil {
					t.Fatalf("xml %s: %v", tt.method, err)
				}
				if got.Outcome != xmlrule.Valid {
					t.Errorf("xml %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, body)
				}
			}
		})
	}
}
