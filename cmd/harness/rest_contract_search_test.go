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

// TestRestContractSearch proves every search answer, ok and failed,
// validates in both formats: JSON through jsonrule and XML through
// xmlrule, over the pinned OpenAPI document. Fixture state: populated,
// browseLibrary's group collection and the member's private one, so
// each answer below carries artists, albums, and songs, or names why
// it carries none.
func TestRestContractSearch(t *testing.T) {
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
	// payload is the element each answer must carry, so a valid error
	// body cannot pass for a search result.
	tests := []struct{ name, method, query, payload string }{
		{"search3, an artist and its album", "search3", "query=coltrane", "searchResult3"},
		{"search3, a song", "search3", "query=notice", "searchResult3"},
		{"search3, by prefix", "search3", "query=bl", "searchResult3"},
		{"search3, the empty query", "search3", "query=", "searchResult3"},
		{"search3, in a folder", "search3", "query=&musicFolderId=2", "searchResult3"},
		{"search3, nothing found", "search3", "query=nothing+here", "searchResult3"},
		{"search2, an artist and its album", "search2", "query=coltrane", "searchResult2"},
		{"search2, the empty query", "search2", "query=", "searchResult2"},
		{"error 10", "search3", "", "error"},
		{"error 70, an unknown folder", "search3", "query=&musicFolderId=99", "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
					"/dubplate/rest/"+tt.method+".view?f="+f+"&"+tt.query+"&"+signedIn, nil))
				ct := rec.Header().Get("Content-Type")
				if mark := map[string]string{"json": `"` + tt.payload + `":`, "xml": "<" + tt.payload}[f]; !strings.Contains(rec.Body.String(), mark) {
					t.Errorf("%s %s carries no %s:\n%s", f, tt.method, tt.payload, rec.Body)
				}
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
