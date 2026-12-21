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

// TestRestContractPlayQueue proves every answer of savePlayQueue and
// getPlayQueue TestPlayQueue names, ok and failed, validates in both
// formats: JSON through jsonrule and XML through xmlrule, over the
// pinned OpenAPI document. Fixture state: populated, the browse
// library; member's queue starts empty and other's holds a Blue Train
// song twice, its first place current, 1500 ms in, so the rows read
// both an empty and a saved queue.
func TestRestContractPlayQueue(t *testing.T) {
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
	h, _, _, _, track := browseLibrary(t)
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
	song := track.String()
	if rec := get("other", "savePlayQueue", "json", "id="+song+"&id="+song+"&current="+song+"&position=1500"); !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("savePlayQueue: %s", rec.Body)
	}
	unknown := id.New().String()

	tests := []struct{ name, user, method, query string }{
		{"getPlayQueue, nothing saved", "member", "getPlayQueue", ""},
		{"getPlayQueue, a saved queue", "other", "getPlayQueue", ""},
		{"savePlayQueue", "member", "savePlayQueue", "id=" + song + "&current=" + song + "&position=20"},
		{"savePlayQueue, no id clears", "member", "savePlayQueue", ""},
		{"error 10, ids without current", "member", "savePlayQueue", "id=" + song},
		{"error 0, current outside the ids", "member", "savePlayQueue", "id=" + song + "&current=" + unknown},
		{"error 70, an unknown id", "member", "savePlayQueue", "id=" + song + "&id=" + unknown + "&current=" + song},
		{"error 0, a negative position", "member", "savePlayQueue", "id=" + song + "&current=" + song + "&position=-5"},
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
				if got.Outcome != xmlrule.Valid && !onlyCurrentAsInt(got) {
					t.Errorf("xml %s: %s %v\n%s", tt.method, got.Outcome, got.Violations, rec.Body)
				}
			}
		})
	}
}

// onlyCurrentAsInt reports whether r's one violation is the 1.16.1
// schema's xs:int type on playQueue's current. That schema predates
// string ids: the OpenAPI document types current as a string, as it
// types every song id, and a song's own id attribute in the same answer
// is an xs:string. Any other violation, or a second one, still fails.
func onlyCurrentAsInt(r xmlrule.Result) bool {
	if r.Outcome != xmlrule.Invalid || len(r.Violations) != 1 {
		return false
	}
	v := r.Violations[0]
	return v.Source == xmlrule.SourceXSD && v.Path == "subsonic-response/playQueue/current" &&
		strings.HasSuffix(v.Message, "is not a valid value of the atomic type 'xs:int'.")
}
