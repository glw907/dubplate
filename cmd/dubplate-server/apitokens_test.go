package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	adminops "github.com/glw907/dubplate/internal/ops/admin"
	"github.com/glw907/dubplate/internal/settings"
)

// apiDiscogsToken is a Discogs-shaped token: 40 letters and digits.
const apiDiscogsToken = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"

// A fakeDiscogs stands in for Discogs on [http.DefaultTransport], which
// a token check sends through. It answers by answer and records each
// request's URL.
type fakeDiscogs struct {
	answer func(r *http.Request) (*http.Response, error)

	mu   sync.Mutex
	urls []string
}

func (f *fakeDiscogs) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.urls = append(f.urls, r.URL.String())
	f.mu.Unlock()
	return f.answer(r)
}

func (f *fakeDiscogs) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.urls...)
}

// discogsAnswer is a response of status to r.
func discogsAnswer(r *http.Request, status int, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("{}")), Request: r}
}

// discogsTaking answers Discogs' identity endpoint 200 for want and 401
// for any other token.
func discogsTaking(want string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://api.discogs.com/oauth/identity" && r.Header.Get("Authorization") == "Discogs token="+want {
			return discogsAnswer(r, http.StatusOK, nil), nil
		}
		return discogsAnswer(r, http.StatusUnauthorized, nil), nil
	}
}

// standInDiscogs swaps [http.DefaultTransport] for a fakeDiscogs until
// t ends. No test in this package runs in parallel.
func standInDiscogs(t *testing.T, answer func(r *http.Request) (*http.Response, error)) *fakeDiscogs {
	t.Helper()
	fake := &fakeDiscogs{answer: answer}
	orig := http.DefaultTransport
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = orig })
	return fake
}

// discogsFile is the path of Discogs' token file under a's state
// directory.
func (a *apiHarness) discogsFile() string {
	return filepath.Join(environValue(a.environ, "DUBPLATE_STATE_DIR"), "tokens", "discogs")
}

// tokenFileExists reports whether path is on disk.
func tokenFileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// setDiscogsBody is a set_source_token body saving token for Discogs.
func setDiscogsBody(token string) string {
	return `{"source":"discogs","values":{"token":"` + token + `"}}`
}

func TestAPI_SourceTokens(t *testing.T) {
	a := newAPIHarness(t, apiMembers, nil)
	admin := a.session("admin@example.com", time.Now())
	stale := a.session("admin@example.com", time.Now().Add(-3*time.Hour))
	member := a.session("member@example.com", time.Now())
	path := a.discogsFile()

	refusals := []struct {
		name    string
		session string
		answer  func(r *http.Request) (*http.Response, error)
		status  int
		code    string
	}{
		{"a member", member, discogsTaking(apiDiscogsToken), http.StatusForbidden, "forbidden"},
		{"an admin whose sign-in is older than the window", stale, discogsTaking(apiDiscogsToken), http.StatusForbidden, "reauthentication_required"},
		{"a token the service answers 401 to", admin, discogsTaking("someone else's"), http.StatusBadRequest, "invalid_request"},
		{"a service that answers 503", admin, func(r *http.Request) (*http.Response, error) {
			return discogsAnswer(r, http.StatusServiceUnavailable, nil), nil
		}, http.StatusServiceUnavailable, "unavailable"},
		{"a service that answers nothing", admin, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: i/o timeout")
		}, http.StatusServiceUnavailable, "unavailable"},
		{"a check that meets a redirect", admin, func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "api.discogs.com" {
				return discogsAnswer(r, http.StatusOK, nil), nil
			}
			return discogsAnswer(r, http.StatusFound, http.Header{"Location": {"https://elsewhere.example/oauth/identity"}}), nil
		}, http.StatusServiceUnavailable, "unavailable"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			fake := standInDiscogs(t, tt.answer)
			rec := a.call("set_source_token", tt.session, setDiscogsBody(apiDiscogsToken))
			if rec.Code != tt.status || errorCode(t, rec) != tt.code {
				t.Errorf("set_source_token = %d %s, want %d %s", rec.Code, rec.Body, tt.status, tt.code)
			}
			if tokenFileExists(t, path) {
				t.Error("a refused save wrote the token file")
			}
			for _, u := range fake.sent() {
				if u != "https://api.discogs.com/oauth/identity" {
					t.Errorf("the check sent a request to %s, want Discogs' identity endpoint alone", u)
				}
			}
		})
	}

	t.Run("a fresh admin whose token the service takes", func(t *testing.T) {
		standInDiscogs(t, discogsTaking(apiDiscogsToken))
		rec := a.call("set_source_token", admin, setDiscogsBody(apiDiscogsToken))
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"source":"discogs","set":true}` {
			t.Fatalf("set_source_token = %d %s, want 200 discogs set", rec.Code, rec.Body)
		}
		if !tokenFileExists(t, path) {
			t.Fatal("no token file after the save")
		}
		list := a.call("list_source_tokens", admin, `{}`)
		if got := strings.TrimSpace(list.Body.String()); got != `{"fresh":true,"tokens":[{"source":"discogs","set":true},{"source":"spotify","set":false}]}` {
			t.Errorf("list_source_tokens = %d %s, want fresh, discogs set, and spotify unset", list.Code, got)
		}
		staleList := a.call("list_source_tokens", stale, `{}`)
		if got := strings.TrimSpace(staleList.Body.String()); got != `{"fresh":false,"tokens":[{"source":"discogs","set":true},{"source":"spotify","set":false}]}` {
			t.Errorf("list_source_tokens for a stale admin = %d %s, want fresh false", staleList.Code, got)
		}

		if rec := a.call("clear_source_token", stale, `{"source":"discogs"}`); errorCode(t, rec) != "reauthentication_required" {
			t.Errorf("a stale clear = %d %s, want reauthentication_required", rec.Code, rec.Body)
		}
		if rec := a.call("clear_source_token", member, `{"source":"discogs"}`); errorCode(t, rec) != "forbidden" {
			t.Errorf("a member's clear = %d %s, want forbidden", rec.Code, rec.Body)
		}
		if !tokenFileExists(t, path) {
			t.Fatal("a refused clear removed the token file")
		}
		cleared := a.call("clear_source_token", admin, `{"source":"discogs"}`)
		if cleared.Code != http.StatusOK || strings.TrimSpace(cleared.Body.String()) != `{"source":"discogs","set":false}` {
			t.Errorf("clear_source_token = %d %s, want 200 discogs unset", cleared.Code, cleared.Body)
		}
		if tokenFileExists(t, path) {
			t.Error("the token file is still there after the clear")
		}
	})

	t.Run("a command-line actor", func(t *testing.T) {
		// No session carries a command-line actor to the mount, so the
		// serving build's admin service is called with one directly.
		standInDiscogs(t, discogsTaking(apiDiscogsToken))
		reg := productionRegistry()
		service := adminops.New(adminops.Config{
			Store: a.h, Registry: reg, Environ: a.environ, Settings: settings.NewAccessor(a.h, reg),
			Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		})
		_, err := service.SetSourceToken(t.Context(), identity.LocalActor("operator"),
			ops.SetSourceTokenRequest{Source: "discogs", Values: map[string]string{"token": apiDiscogsToken}})
		if ops.CodeOf(err) != ops.CodeForbidden {
			t.Errorf("SetSourceToken as a command-line actor = %v, want forbidden", err)
		}
		if tokenFileExists(t, path) {
			t.Error("a command-line actor's save wrote the token file")
		}
	})

	t.Run("a member is refused the list", func(t *testing.T) {
		if rec := a.call("list_source_tokens", member, `{}`); errorCode(t, rec) != "forbidden" {
			t.Errorf("a member's list = %d %s, want forbidden", rec.Code, rec.Body)
		}
	})
}

// TestTokenIsNeverShown saves a marker token through the operation and
// reads every place a value could leak: each operation's answer, the
// refusals for a bad token, the log, doctor's output, settings reset's
// output, the settings and settings_audit rows, and every byte of the
// store's files. The token file holds the marker, so the search is not
// vacuous.
func TestTokenIsNeverShown(t *testing.T) {
	const marker = "MarkerToken0123456789MarkerToken01234567"
	a := newAPIHarness(t, apiMembers, func(environ []string) []string {
		return replaceKey(environ, "DUBPLATE_PICTURES_COVER_SOURCES", "cover_art_archive,files,discogs")
	})
	admin := a.session("admin@example.com", time.Now())
	stale := a.session("admin@example.com", time.Now().Add(-3*time.Hour))

	standInDiscogs(t, discogsTaking(marker))
	var seen []string
	save := a.call("set_source_token", admin, setDiscogsBody(marker))
	if save.Code != http.StatusOK {
		t.Fatalf("set_source_token = %d %s, want 200", save.Code, save.Body)
	}
	data, err := os.ReadFile(a.discogsFile())
	if err != nil || !strings.Contains(string(data), marker) {
		t.Fatalf("the token file holds %q (%v), want the marker", data, err)
	}
	seen = append(seen, save.Body.String())
	for _, rec := range []struct{ op, session, body string }{
		{"list_source_tokens", admin, `{}`},
		{"list_settings", admin, `{}`},
		{"set_source_token", admin, setDiscogsBody(marker + "x")},
		{"set_source_token", admin, setDiscogsBody(marker[:39] + "!")},
		{"set_source_token", admin, `{"source":"` + marker + `","values":{"token":"` + marker + `"}}`},
		{"set_source_token", admin, `{"source":"discogs","values":{"token":"` + marker + `","` + marker + `":"x"}}`},
		{"set_source_token", stale, setDiscogsBody(marker)},
	} {
		seen = append(seen, a.call(rec.op, rec.session, rec.body).Body.String())
	}
	standInDiscogs(t, discogsTaking("another token entirely"))
	refused := a.call("set_source_token", admin, setDiscogsBody(marker))
	if refused.Code != http.StatusBadRequest {
		t.Fatalf("a refused save = %d %s, want 400", refused.Code, refused.Body)
	}
	seen = append(seen, refused.Body.String())

	seen = append(seen, a.logs.String())
	for _, row := range []string{"settings", "settings_audit"} {
		rows, err := a.h.Query(t.Context(), `SELECT * FROM `+row)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			line, _ := json.Marshal(values)
			seen = append(seen, string(line))
		}
		_ = rows.Close()
	}

	var doctorOut bytes.Buffer
	_ = rootFor(a.environ, productionRegistry(), &doctorOut, io.Discard, "doctor").Execute()
	if !strings.Contains(doctorOut.String(), "discogs token set") {
		t.Fatalf("doctor's output names no saved Discogs token, so it never read the leaf:\n%s", doctorOut.String())
	}
	seen = append(seen, doctorOut.String())
	resetOut, err := runSettings(t, a.environ, "reset", "DUBPLATE_PICTURES_COVER_SOURCES")
	if err != nil {
		t.Fatalf("settings reset: %v", err)
	}
	seen = append(seen, resetOut)

	storeDir := filepath.Join(environValue(a.environ, "DUBPLATE_STATE_DIR"), "store")
	files := 0
	err = filepath.WalkDir(storeDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files++
		if bytes.Contains(b, []byte(marker)) {
			t.Errorf("the store file %s holds the token", p)
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("walk the store's files: %d read, %v", files, err)
	}

	for _, text := range seen {
		if strings.Contains(text, marker) {
			t.Errorf("the token shows in %.300q", text)
		}
	}
}
