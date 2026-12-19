package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/subsonic"
)

// acceptMember admits the credential u=member, t=token, s=salt, so the
// contract test reaches each method's ok answer.
type acceptMember struct{}

func (acceptMember) Authenticate(_ context.Context, c subsonic.Credential) (subsonic.Member, error) {
	if c.Username == "member" && c.Token == "token" && c.Salt == "salt" {
		return subsonic.Member{Username: c.Username}, nil
	}
	return subsonic.Member{}, subsonic.ErrWrongCredentials
}

// TestRestContractSystem proves every answer the system methods give,
// and every answer of the empty-success set, ok and failed, validates
// in both formats: JSON through jsonrule and XML through xmlrule, over
// the pinned OpenAPI document.
func TestRestContractSystem(t *testing.T) {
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
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	// xmlUnvalidated marks an ok payload the Subsonic XSD does not
	// declare: an OpenSubsonic addition, whose XML shape the tier
	// declares unvalidated by design. Its JSON form is still validated.
	tests := []struct {
		name, method, query string
		xmlUnvalidated      bool
	}{
		{"ping ok", "ping", signedIn, false},
		{"license ok", "getLicense", signedIn, false},
		{"extensions ok", "getOpenSubsonicExtensions", "", true},
		{"error 10", "ping", "", false},
		{"error 40", "ping", "u=member&t=wrong&s=salt", false},
		{"error 42", "getLicense", "u=member&p=secret", false},
		{"error 43", "ping", "apiKey=k&u=member", false},
		{"error 0", "jukeboxControl", signedIn, false},
		{"indexes empty", "getIndexes", signedIn, false},
		{"artist info empty", "getArtistInfo", signedIn, false},
		{"artist info 2 empty", "getArtistInfo2", signedIn, false},
		{"top songs empty", "getTopSongs", signedIn, false},
		{"similar songs empty", "getSimilarSongs", signedIn, false},
		{"similar songs 2 empty", "getSimilarSongs2", signedIn, false},
		{"radio empty", "getInternetRadioStations", signedIn, false},
		{"podcasts empty", "getPodcasts", signedIn, false},
		{"newest podcasts empty", "getNewestPodcasts", signedIn, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				rec := httptest.NewRecorder()
				srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+tt.method+".view?f="+f+"&"+tt.query, nil))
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
				want := xmlrule.Valid
				if tt.xmlUnvalidated && rec.Code == http.StatusOK {
					want = xmlrule.Unvalidated
				}
				if got.Outcome != want {
					t.Errorf("xml %s: %s %v, want %s\n%s", tt.method, got.Outcome, got.Violations, want, rec.Body)
				}
			}
		})
	}
}
