package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/subsonic"
)

// shareStoreToken derives a share's token as record 0093 does, under a
// key of 32 bytes of 0x5a.
func shareStoreToken(share id.ID) [16]byte {
	mac := hmac.New(sha256.New, bytes.Repeat([]byte{0x5a}, 32))
	mac.Write(share[:])
	return [16]byte(mac.Sum(nil))
}

// TestRestContractShares proves every answer of the four share methods,
// ok and failed, validates in both formats: JSON through jsonrule and
// XML through xmlrule, over the pinned OpenAPI document. Fixture state:
// populated, the browse library, with one album share and one song share
// member made before the table runs, so getShares lists two shares that
// carry entries.
func TestRestContractShares(t *testing.T) {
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
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		PublicURL:     "https://music.example.invalid",
		Store:         h,
		Now:           func() time.Time { return now },
		ShareToken:    shareStoreToken,
		Authenticator: acceptMember{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	const signedIn = "u=member&t=token&s=salt&v=1.16.1&c=contract"
	get := func(method, f, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
			"/dubplate/rest/"+method+".view?f="+f+"&"+query+"&"+signedIn, nil))
		return rec
	}
	// create makes a share of item and returns its id.
	create := func(t *testing.T, item string) string {
		t.Helper()
		rec := get("createShare", "json", "id="+item+"&description=Liner+notes")
		var made struct {
			Response struct {
				Shares struct {
					Share []struct {
						ID string `json:"id"`
					} `json:"share"`
				} `json:"shares"`
			} `json:"subsonic-response"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || len(made.Response.Shares.Share) != 1 {
			t.Fatalf("createShare: %v\n%s", err, rec.Body)
		}
		return made.Response.Shares.Share[0].ID
	}
	share := create(t, matched.String())
	create(t, unlisted.String())

	// fresh marks a row whose query names a share made just before each
	// format's request, so deleteShare answers ok in both.
	tests := []struct {
		name, method, query string
		fresh               bool
	}{
		{"createShare, a song", "createShare", "id=" + track.String() + "&expires=1", false},
		{"createShare, an album", "createShare", "id=" + matched.String() + "&description=For+the+road", false},
		{"getShares", "getShares", "", false},
		{"updateShare", "updateShare", "id=" + share + "&description=Side+one", false},
		{"deleteShare", "deleteShare", "", true},
		{"error 10", "createShare", "", false},
		{"error 50, an artist", "createShare", "id=" + artist.String(), false},
		{"error 50, two ids", "createShare", "id=" + track.String() + "&id=" + matched.String(), false},
		{"error 70, an unknown id", "createShare", "id=" + id.New().String(), false},
		{"error 70, an unknown share", "updateShare", "id=" + id.New().String(), false},
		{"error 10, updateShare", "updateShare", "", false},
		{"error 10, deleteShare", "deleteShare", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				query := tt.query
				if tt.fresh {
					query = "id=" + create(t, track.String())
				}
				rec := get(tt.method, f, query)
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
