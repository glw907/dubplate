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

// acceptMemberOrKey admits u=member, t=token, s=salt and the API key
// "key", refusing any other key as error 44 and any other credential as
// error 40, so the contract test reaches every sign-in answer.
type acceptMemberOrKey struct{}

func (acceptMemberOrKey) Authenticate(ctx context.Context, c subsonic.Credential) (subsonic.Member, error) {
	switch {
	case c.APIKey == "key":
		return subsonic.Member{Username: "member"}, nil
	case c.APIKey != "":
		return subsonic.Member{}, subsonic.ErrInvalidAPIKey
	}
	return acceptMember{}.Authenticate(ctx, c)
}

// TestRestContractUser proves every answer of the sign-in and the user
// methods that TestSignIn names, ok and failed, validates in both
// formats: JSON through jsonrule and XML through xmlrule, over the
// pinned OpenAPI document.
func TestRestContractUser(t *testing.T) {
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
		Authenticator: acceptMemberOrKey{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const (
		legacy = "u=member&t=token&s=salt&v=1.16.1&c=contract"
		byKey  = "apiKey=key&v=1.16.1&c=contract"
	)
	// xmlUnvalidated marks an ok payload the Subsonic XSD does not
	// declare: tokenInfo is an OpenSubsonic addition, whose XML shape the
	// tier declares unvalidated by design. Its JSON form is validated.
	tests := []struct {
		name, method, query string
		xmlUnvalidated      bool
	}{
		{"legacy", "ping", legacy, false},
		{"apiKey", "ping", byKey, false},
		{"tokenInfo", "tokenInfo", byKey, true},
		{"getUser", "getUser", "username=member&" + legacy, false},
		{"getUser, another member", "getUser", "username=other&" + legacy, false},
		{"getUser, no username", "getUser", legacy, false},
		{"error 10", "ping", "t=token&s=salt", false},
		{"error 40", "ping", "u=member&t=wrong&s=salt", false},
		{"error 42", "ping", "u=member&p=secret", false},
		{"error 43", "ping", "apiKey=key&u=member", false},
		{"error 44", "ping", "apiKey=wrong", false},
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
