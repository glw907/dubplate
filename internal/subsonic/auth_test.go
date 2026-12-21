package subsonic

import (
	"context"
	"crypto/md5" //nolint:gosec // The test computes the Subsonic token, MD5 by protocol.
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// signInNow is the clock the sign-in fixture's stores read.
var signInNow = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// fakeEpochs is a settable revocation epoch for one address.
type fakeEpochs struct {
	mu      sync.Mutex
	address string
	epoch   time.Time
}

func (f *fakeEpochs) Read(address string) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.address == "" || address != f.address {
		return time.Time{}, false, nil
	}
	return f.epoch, true, nil
}

func (f *fakeEpochs) set(address string, epoch time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.address, f.epoch = address, epoch
}

// A signInFixture is a store holding the members amy and bo, amy holding
// one app password, and the music API signing in against it.
type signInFixture struct {
	h        *store.Handle
	stateDir string
	epochs   *fakeEpochs
	password string
	server   http.Handler
}

func newSignInFixture(t *testing.T) *signInFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	h, err := store.OpenServe(ctx, t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	roster := member.NewRoster(h, nil, time.Now, slog.New(slog.DiscardHandler))
	amy, err := roster.AddMember(ctx, member.Member{Address: "amy@example.com", DisplayName: "Amy", Username: "amy", Admin: true},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember amy: %v", err)
	}
	if _, err := roster.AddMember(ctx, member.Member{Address: "bo@example.com", DisplayName: "Bo", Username: "bo"},
		identity.LocalActor("operator")); err != nil {
		t.Fatalf("AddMember bo: %v", err)
	}
	stateDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateDir, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	passwords := apppass.New(apppass.Config{
		Store: h, Key: key, Now: func() time.Time { return signInNow }, Logger: slog.New(slog.DiscardHandler),
		Cap: func(context.Context) (int, error) { return 10, nil },
	})
	actor := identity.NetworkActor(identity.Identity{Address: "amy@example.com", UserID: amy.ID, Username: "amy",
		Channel: identity.ChannelCookie}, signInNow, "192.0.2.1")
	made, err := passwords.Create(ctx, actor, "Amperfy")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	f := &signInFixture{h: h, stateDir: stateDir, epochs: &fakeEpochs{}, password: made.Password}
	f.server = f.serverUnder(t, key, true)
	return f
}

// serverUnder is the music API over f's store signing in under key,
// wrapped to carry the client address when wrapped is true.
func (f *signInFixture) serverUnder(t *testing.T, key *apppass.Key, wrapped bool) http.Handler {
	t.Helper()
	verifier := apppass.NewVerifier(apppass.VerifierConfig{
		Store: f.h, Key: key, Epochs: f.epochs, Limits: apppass.NewLimits(),
		Now: func() time.Time { return signInNow.Add(time.Hour) }, Logger: slog.New(slog.DiscardHandler),
	})
	clientIP := func(*http.Request) string { return "192.0.2.7" }
	auth := NewAppPasswords(verifier, clientIP)
	srv := New(Config{
		Prefix: "/dubplate", Version: "test", Authenticator: auth,
		Logger: slog.New(slog.DiscardHandler), ClientIP: clientIP,
	})
	if !wrapped {
		return srv
	}
	return auth.Wrap(srv)
}

// tokenFor is the Subsonic token of password under salt: the hex MD5 of
// the two joined, computed here from the protocol's definition.
func tokenFor(password, salt string) string {
	sum := md5.Sum([]byte(password + salt)) //nolint:gosec // The Subsonic token is MD5 by protocol.
	return hex.EncodeToString(sum[:])
}

func get(h http.Handler, target string) string {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec.Body.String()
}

// TestSignIn proves both schemes sign a music app in with an app
// password, tokenInfo and getUser answer the caller, and each refusal
// answers its code, every answer a literal body. Fixture state: a store
// holding amy, with one app password, and bo, with none.
//
// Mutations: the token compare made to accept any token (legacy wrong
// token answers ok); the epoch check removed (revoked answers ok); u
// allowed with apiKey (error 43 for apiKey and u answers ok).
func TestSignIn(t *testing.T) {
	f := newSignInFixture(t)
	const salt = "c0ffee5a1t"
	legacy := "u=amy&t=" + tokenFor(f.password, salt) + "&s=" + salt + "&v=1.16.1&c=test"
	byKey := "apiKey=" + f.password + "&v=1.16.1&c=test"
	const wrongCredentials = "Wrong username or password."

	tests := []struct {
		name, target, want string
	}{
		{"legacy", "/dubplate/rest/ping?f=json&" + legacy, jsonOpen + "}}"},
		{"legacy, xml", "/dubplate/rest/ping?" + legacy, xmlOpen + xmlClose},
		{"legacy, username in another case", "/dubplate/rest/ping?f=json&u=AMY&t=" + tokenFor(f.password, salt) + "&s=" + salt, jsonOpen + "}}"},
		{"legacy, token in capitals", "/dubplate/rest/ping?f=json&u=amy&t=" + upperHex(tokenFor(f.password, salt)) + "&s=" + salt, jsonOpen + "}}"},
		{"apiKey", "/dubplate/rest/ping?f=json&" + byKey, jsonOpen + "}}"},
		{"tokenInfo", "/dubplate/rest/tokenInfo?f=json&" + byKey, jsonOpen + `,"tokenInfo":{"username":"amy"}}}`},
		{"tokenInfo, xml", "/dubplate/rest/tokenInfo?" + byKey, xmlOpen + `<tokenInfo username="amy"></tokenInfo>` + xmlClose},
		{"getUser", "/dubplate/rest/getUser?f=json&username=amy&" + legacy, jsonOpen +
			`,"user":{"username":"amy","scrobblingEnabled":false,"adminRole":false,"settingsRole":false,"downloadRole":true,` +
			`"uploadRole":false,"playlistRole":false,"coverArtRole":true,"commentRole":false,"podcastRole":false,` +
			`"streamRole":true,"jukeboxRole":false,"shareRole":true,"videoConversionRole":false}}}`},
		{"getUser, xml", "/dubplate/rest/getUser?username=Amy&" + byKey, xmlOpen +
			`<user username="amy" scrobblingEnabled="false" adminRole="false" settingsRole="false" downloadRole="true" ` +
			`uploadRole="false" playlistRole="false" coverArtRole="true" commentRole="false" podcastRole="false" ` +
			`streamRole="true" jukeboxRole="false" shareRole="true" videoConversionRole="false"></user>` + xmlClose},
		{"getUser, another member", "/dubplate/rest/getUser?f=json&username=bo&" + legacy, jsonFailed("50", "You can read only your own account.")},
		{"getUser, no such member", "/dubplate/rest/getUser?f=json&username=nobody&" + legacy, jsonFailed("50", "You can read only your own account.")},
		{"getUser, no username", "/dubplate/rest/getUser?f=json&" + legacy, jsonFailed("10", "Required parameter is missing: username.")},
		{"10", "/dubplate/rest/ping?f=json&t=" + tokenFor(f.password, salt) + "&s=" + salt, jsonFailed("10", "Required parameter is missing: u.")},
		{"40, wrong token", "/dubplate/rest/ping?f=json&u=amy&t=" + tokenFor("not the password", salt) + "&s=" + salt, jsonFailed("40", wrongCredentials)},
		{"40, token under another salt", "/dubplate/rest/ping?f=json&u=amy&t=" + tokenFor(f.password, "another") + "&s=" + salt, jsonFailed("40", wrongCredentials)},
		{"40, another member's username", "/dubplate/rest/ping?f=json&u=bo&t=" + tokenFor(f.password, salt) + "&s=" + salt, jsonFailed("40", wrongCredentials)},
		{"40, no such member", "/dubplate/rest/ping?f=json&u=nobody&t=" + tokenFor(f.password, salt) + "&s=" + salt, jsonFailed("40", wrongCredentials)},
		{"42", "/dubplate/rest/ping?f=json&u=amy&p=" + f.password, jsonFailed("42", "Passwords sent with p are not accepted. Sign in with a token and salt, or an API key.")},
		{"43, apiKey and u", "/dubplate/rest/ping?f=json&u=amy&" + byKey, jsonFailed("43", "Send an API key alone, without u, t, s, or p.")},
		{"44", "/dubplate/rest/ping?f=json&apiKey=" + f.password + "x", jsonFailed("44", "Invalid API key.")},
		{"44, xml", "/dubplate/rest/ping?apiKey=nokey", xmlFailed("44", "Invalid API key.")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := get(f.server, tt.target); got != tt.want {
				t.Errorf("GET %s\n got %s\nwant %s", tt.target, got, tt.want)
			}
		})
	}

	t.Run("40, revoked after the app password was made", func(t *testing.T) {
		// The fixture made the app password at signInNow; an epoch in
		// that same second revokes it, and one a second before does not.
		for _, scheme := range []string{legacy, byKey} {
			f.epochs.set("amy@example.com", signInNow.Add(-time.Second))
			if got := get(f.server, "/dubplate/rest/ping?f=json&"+scheme); got != jsonOpen+"}}" {
				t.Errorf("an epoch before the app password: %s, want ok", got)
			}
			f.epochs.set("amy@example.com", signInNow)
			if got, want := get(f.server, "/dubplate/rest/ping?f=json&"+scheme), jsonFailed("40", wrongCredentials); got != want {
				t.Errorf("an epoch in the app password's second: %s, want %s", got, want)
			}
		}
		f.epochs.set("", time.Time{})
	})

	t.Run("40, sealed under another key", func(t *testing.T) {
		other := t.TempDir()
		if err := os.Mkdir(filepath.Join(other, "auth"), 0o700); err != nil {
			t.Fatal(err)
		}
		key, err := apppass.LoadKey(other)
		if err != nil {
			t.Fatal(err)
		}
		restored := f.serverUnder(t, key, true)
		for _, scheme := range []string{legacy, byKey} {
			if got, want := get(restored, "/dubplate/rest/ping?f=json&"+scheme), jsonFailed("40", wrongCredentials); got != want {
				t.Errorf("under another key: %s, want %s", got, want)
			}
		}
	})

	t.Run("0, no client address", func(t *testing.T) {
		bare := f.serverUnder(t, mustLoad(t, f.stateDir), false)
		if got, want := get(bare, "/dubplate/rest/ping?f=json&"+legacy), jsonFailed("0", "The server could not check the credential."); got != want {
			t.Errorf("unwrapped: %s, want %s", got, want)
		}
	})
}

func mustLoad(t *testing.T, stateDir string) *apppass.Key {
	t.Helper()
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// upperHex is s with its hex letters in capitals.
func upperHex(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'f' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

// TestAppPasswordUser proves the Authenticator over the app passwords
// hands each method the member's users.id, for both schemes. Fixture
// state: a store holding amy, with one app password, and bo, with none;
// amy's id is read straight from the users table.
//
// Mutation: the member's id dropped from Authenticate's answer (amy
// signs in as no member).
func TestAppPasswordUser(t *testing.T) {
	f := newSignInFixture(t)
	var want identity.UserID
	if err := f.h.QueryRow(t.Context(), `SELECT id FROM users WHERE username = 'amy'`).Scan(&want); err != nil {
		t.Fatalf("read amy's id: %v", err)
	}
	verifier := apppass.NewVerifier(apppass.VerifierConfig{
		Store: f.h, Key: mustLoad(t, f.stateDir), Epochs: f.epochs, Limits: apppass.NewLimits(),
		Now: func() time.Time { return signInNow.Add(time.Hour) }, Logger: slog.New(slog.DiscardHandler),
	})
	auth := NewAppPasswords(verifier, func(*http.Request) string { return "192.0.2.7" })
	ctx := context.WithValue(t.Context(), clientAddressKey{}, "192.0.2.7")
	const salt = "c0ffee5a1t"
	for _, c := range []struct {
		scheme string
		cred   Credential
	}{
		{"legacy", Credential{Username: "amy", Token: tokenFor(f.password, salt), Salt: salt}},
		{"apiKey", Credential{APIKey: f.password}},
	} {
		m, err := auth.Authenticate(ctx, c.cred)
		if err != nil {
			t.Fatalf("%s: %v", c.scheme, err)
		}
		if m.User != want || m.Username != "amy" {
			t.Errorf("%s signs in as %s (%s), want %s (amy)", c.scheme, m.User, m.Username, want)
		}
	}
}
