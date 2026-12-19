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
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/subsonic"
)

// TestRestContractArt proves every error getCoverArt answers, in both
// formats, meets the contract. Fixture state: populated, browse's two
// collections, so a known id exists beside the unknown one.
//
// The OpenAPI document declares a binary method's error as text/xml
// alone. dubplate answers the envelope in the requested format, as both
// oracles do (ledger L-06), so a JSON error is checked as the envelope
// every method shares, through ping's declared answer, and its one
// declared deviation is the content type.
func TestRestContractArt(t *testing.T) {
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
	h, _, matched, _, _ := browseLibrary(t)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		StateDir:      t.TempDir(),
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	tests := []struct{ name, query, code string }{
		{"error 10, no id", "", "10"},
		{"error 70, an unknown id", "id=" + id.New().String(), "70"},
		{"error 70, a malformed id", "id=al-1", "70"},
		{"error 0, a negative size", "id=" + matched.String() + "&size=-1", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
					"/dubplate/rest/getCoverArt.view?f="+f+"&"+tt.query+"&"+signedIn, nil))
				body := rec.Body.String()
				ct := rec.Header().Get("Content-Type")
				if f == "json" {
					if !strings.Contains(body, `"error":{"code":`+tt.code+`,`) {
						t.Errorf("json answers %s, want error %s", body, tt.code)
					}
					got := jsonCheck.Check(http.MethodGet, "/rest/getCoverArt", rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Invalid || len(got.Violations) != 1 ||
						!strings.Contains(got.Violations[0].Message, "is not declared for the response") {
						t.Errorf("json getCoverArt: %s %v, want only the L-06 content type", got.Outcome, got.Violations)
					}
					got = jsonCheck.Check(http.MethodGet, "/rest/ping", rec.Code, ct, rec.Body.Bytes())
					if got.Outcome != jsonrule.Valid {
						t.Errorf("json envelope: %s %v\n%s", got.Outcome, got.Violations, body)
					}
					continue
				}
				if !strings.Contains(body, `<error code="`+tt.code+`"`) {
					t.Errorf("xml answers %s, want error %s", body, tt.code)
				}
				got, err := xmlCheck.Check(t.Context(), "getCoverArt", rec.Code, ct, rec.Body.Bytes())
				if err != nil {
					t.Fatalf("xml getCoverArt: %v", err)
				}
				if got.Outcome != xmlrule.Valid {
					t.Errorf("xml getCoverArt: %s %v\n%s", got.Outcome, got.Violations, body)
				}
			}
		})
	}
}
