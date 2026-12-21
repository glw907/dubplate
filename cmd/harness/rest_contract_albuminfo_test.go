package main

import (
	"context"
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
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// TestRestContractAlbumInfo proves every answer of getAlbumInfo and
// getAlbumInfo2 that TestAlbumInfo names, ok and failed, validates in
// both formats: JSON through jsonrule and XML through xmlrule, over the
// pinned OpenAPI document. Fixture state: populated, the browse library;
// other added Blue Train from vinyl and wrote a two-line note on it, and
// member's Demo Tape, in member's private collection, has no note.
func TestRestContractAlbumInfo(t *testing.T) {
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
	h, _, matched, unlisted, track := browseLibrary(t)
	srv := subsonic.New(subsonic.Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         h,
		Authenticator: storeMembers{h},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE albums SET source = 'vinyl' WHERE id = ?`, matched); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO album_notes (album_id, user_id, body, updated_at)
			SELECT ?, id, 'Pressed in Hackensack.'||char(10)||'A first press.', 1 FROM users WHERE username = 'other'`, matched)
		return err
	}); err != nil {
		t.Fatalf("note Blue Train: %v", err)
	}

	tests := []struct{ name, user, query string }{
		{"a noted album", "member", "id=" + matched.String()},
		{"an unnoted album, its adder", "member", "id=" + unlisted.String()},
		{"error 10, no id", "member", ""},
		{"error 70, another member's private album", "other", "id=" + unlisted.String()},
		{"error 70, an unknown album", "member", "id=" + id.New().String()},
		{"error 70, a song's id", "member", "id=" + track.String()},
		{"error 70, a malformed id", "member", "id=al-1"},
	}
	for _, method := range []string{"getAlbumInfo", "getAlbumInfo2"} {
		for _, tt := range tests {
			t.Run(method+", "+tt.name, func(t *testing.T) {
				for _, f := range []string{"json", "xml"} {
					rec := httptest.NewRecorder()
					srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method+".view?f="+f+"&"+tt.query+
						"&u="+tt.user+"&t=token&s=salt&v=1.16.1&c=contract", nil))
					// A row not named for an error must answer ok, so a
					// refusal, which validates too, cannot stand in for it.
					if failed := strings.Contains(rec.Body.String(), "failed"); failed != strings.HasPrefix(tt.name, "error") {
						t.Errorf("%s %s: answered\n%s", f, tt.name, rec.Body)
					}
					ct := rec.Header().Get("Content-Type")
					if f == "json" {
						got := jsonCheck.Check(http.MethodGet, "/rest/"+method, rec.Code, ct, rec.Body.Bytes())
						if got.Outcome != jsonrule.Valid {
							t.Errorf("json %s: %s %v\n%s", method, got.Outcome, got.Violations, rec.Body)
						}
						continue
					}
					got, err := xmlCheck.Check(t.Context(), method, rec.Code, ct, rec.Body.Bytes())
					if err != nil {
						t.Fatalf("xml %s: %v", method, err)
					}
					if got.Outcome != xmlrule.Valid {
						t.Errorf("xml %s: %s %v\n%s", method, got.Outcome, got.Violations, rec.Body)
					}
				}
			})
		}
	}
}
