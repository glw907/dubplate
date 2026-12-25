package subsonic

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

// TestRefusedUsernameNotLogged proves a refused sign-in logs a hash of
// the username typed and never the text, which may be a password pasted
// into the wrong field. Fixture state: a server that refuses the typed
// name, logging every level as JSON.
//
// Mutation: username-typed (the record holds the text).
func TestRefusedUsernameNotLogged(t *testing.T) {
	const typed = "pasted-secret-value"
	var logs bytes.Buffer
	s := testServer(t, nil)
	s.cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	rec := serve(s, http.MethodGet, "/dubplate/rest/ping?f=json&u="+typed+"&t=x&s=y")
	if want := jsonFailed("40", "Wrong username or password."); rec.Body.String() != want {
		t.Fatalf("the sign-in = %s, want %s", rec.Body, want)
	}
	if strings.Contains(logs.String(), typed) {
		t.Errorf("the log holds the typed username: %s", logs.String())
	}
	var record struct {
		Level string `json:"level"`
		Hash  string `json:"username_sha256"`
	}
	// Unmarshal refuses a second record after the first.
	if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
		t.Fatalf("want one log record, got %q: %v", logs.String(), err)
	}
	if record.Level != "INFO" || record.Hash != "547e4d5c6428" {
		t.Errorf("logged level %q, username_sha256 %q; want INFO, 547e4d5c6428", record.Level, record.Hash)
	}
}
