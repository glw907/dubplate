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

// TestRestContractMedia proves every error body stream and download
// answer validates in both formats: JSON through jsonrule and XML
// through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, browseLibrary's two collections over an empty library
// root, so a track the store names has no file and answers error 0.
//
// One JSON departure is expected and named: the document declares a
// binary method's error as XML alone, and dubplate answers it in the
// requested format, as both oracles do (ledger L-06). Under the method's
// own path the check must report that and nothing else, and the same
// body must validate as ping's error answer, whose JSON is declared.
func TestRestContractMedia(t *testing.T) {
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
	h, artist, matched, _, track := browseLibrary(t)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		LibraryRoot:   t.TempDir(),
		Now:           time.Now,
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	const l06 = `content type "application/json; charset=utf-8" is not declared for the response`
	tests := []struct{ name, method, query, code string }{
		{"stream, error 10", "stream", "", "10"},
		{"stream, error 70", "stream", "id=" + id.New().String(), "70"},
		{"stream, error 50 for an album", "stream", "id=" + matched.String(), "50"},
		{"stream, error 0 for a missing file", "stream", "id=" + track.String(), "0"},
		{"download, error 10", "download", "", "10"},
		{"download, error 70", "download", "id=" + id.New().String(), "70"},
		{"download, error 50 for an artist", "download", "id=" + artist.String(), "50"},
		{"download, error 50 for a music folder", "download", "id=1", "50"},
		{"download, error 0 for a missing file", "download", "id=" + track.String(), "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
					"/dubplate/rest/"+tt.method+".view?f="+f+"&"+tt.query+"&"+signedIn, nil))
				body, ct := rec.Body.String(), rec.Header().Get("Content-Type")
				// The answer must be the error asked for, so a body that
				// validates proves the right one.
				if !strings.Contains(body, `"code":`+tt.code+`,`) && !strings.Contains(body, `code="`+tt.code+`"`) {
					t.Fatalf("%s %s: not error %s:\n%s", f, tt.method, tt.code, body)
				}
				if f == "json" {
					got := jsonCheck.Check(http.MethodGet, "/rest/"+tt.method, rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Invalid || len(got.Violations) != 1 || got.Violations[0].Message != l06 {
						t.Errorf("json %s: %s %v, want L-06 as the one departure\n%s", tt.method, got.Outcome, got.Violations, body)
					}
					got = jsonCheck.Check(http.MethodGet, "/rest/ping", rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Valid {
						t.Errorf("json %s as ping's error: %s %v\n%s", tt.method, got.Outcome, got.Violations, body)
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
