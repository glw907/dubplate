package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/store"
)

// adminRosterMembers holds two admins and a non-admin, so a hand edit
// demoting the first admin still leaves the roster an admin.
var adminRosterMembers = []userRow{
	{id: adminID, address: "admin@example.com", displayName: "Group Admin", username: "groupadmin", admin: true},
	{address: "founder@example.com", displayName: "Founder", username: "founder", admin: true},
	{address: "member@example.com", displayName: "Member", username: "member"},
}

// fixtureAddresses is every address a fixture roster or session names;
// no refusal's log record may carry any of them.
var fixtureAddresses = []string{"admin@example.com", "founder@example.com", "member@example.com", "gone@example.com"}

// gateNow is ten days after seamBirth, when every session minted at
// seamBirth still verifies and a refresh visibly moves its expiry: from
// seamBirth plus the 30-day lifetime to gateNow plus the same.
var gateNow = verifierBirth.Add(10 * 24 * time.Hour)

// validPost is a form every field check accepts for a new member.
const validPost = "address=new%40example.com&display_name=New+Member&username=newmember"

const formType = "application/x-www-form-urlencoded"

type adminFixture struct {
	users  *store.Handle
	roster *member.Roster
	epoch  *EpochStore
	seam   *MagicLinkVerifier
	logs   *logCapture
	cfg    VerifyConfig
}

func newAdminFixture(t *testing.T) adminFixture {
	t.Helper()
	sf := newVerifierFixture(t, slices.Clone(adminRosterMembers)...)
	logs := newLogCapture()
	cfg := VerifyConfig{
		Verifier: sf.seam,
		ClientIP: func(r *http.Request) string { return serve.ClientIP(r, serve.TrustedProxyConfig{}) },
		Now:      func() time.Time { return gateNow },
		Logger:   slog.New(slog.NewJSONHandler(logs, nil)),
	}
	return adminFixture{
		users:  sf.users,
		roster: sf.roster,
		epoch:  sf.epoch,
		seam:   sf.seam,
		logs:   logs,
		cfg:    cfg,
	}
}

// mintAt returns a session value for address signed under secret,
// minted at issued.
func mintAt(t *testing.T, secret, address string, issued time.Time) string {
	t.Helper()
	value, _, err := MintSession([]byte(secret), address, issued, verifierLifetime, verifierCap)
	if err != nil {
		t.Fatalf("MintSession(%s): %v", address, err)
	}
	return value
}

// rosterRequest builds a request to the roster API carrying session as
// its cookie when non-empty and a urlencoded body when body is
// non-empty.
func rosterRequest(method, target, session, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", formType)
	}
	if session != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
	}
	return r
}

// notFoundFor is what http.NotFound answers r with, the terminator's
// own answer to an unregistered path under the prefix.
func notFoundFor(r *http.Request) response {
	w := httptest.NewRecorder()
	http.NotFound(w, r)
	return responseOf(w)
}

// fixtureAdmin is the verified identity the seam yields for the
// fixture's first admin.
var fixtureAdmin = VerifiedIdentity{
	Identity: identity.Identity{
		Address:  "admin@example.com",
		UserID:   identity.UserID{0xad, 0x01},
		Username: "groupadmin",
		Channel:  identity.ChannelCookie,
	},
	Admin: true,
}

// stubVerifier answers every request with v. It stands in for a verifier
// that emits an identity the magic-link seam never does.
type stubVerifier struct{ v VerifiedIdentity }

func (s stubVerifier) VerifyIdentity(*http.Request, time.Time, bool) (VerifiedIdentity, error) {
	return s.v, nil
}

func (s stubVerifier) Read(string) (time.Time, bool, error) {
	return time.Time{}, false, errors.New("stub seam: Read is not part of the gate")
}

// recordingHandler notes whether the gate admitted a request.
type recordingHandler struct{ reached bool }

func (h *recordingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.reached = true
	w.WriteHeader(http.StatusTeapot)
}

// TestRequireAdmin_RefusalsMatchNotFound proves every refusal answers
// http.NotFound's own bytes, carries no cookie, and never reaches the
// wrapped handler. Comparing refusals only with each other would pass a
// gate answering its own JSON 404.
//
// The non-admin rows are same-origin and old enough that the seam
// refreshes them, and they carry an admin form value and an X-Admin
// header, so a gate that set the cookie before the admin check, or
// read the flag from the request, fails them.
func TestRequireAdmin_RefusalsMatchNotFound(t *testing.T) {
	commandLineAdmin := fixtureAdmin
	commandLineAdmin.Identity.Channel = identity.ChannelCommandLine
	commandLineAdmin.RefreshedValue = "refreshed-by-stub"

	tests := []struct {
		name        string
		seam        Verifier
		storeClosed bool // the store is closed, so no table is left to compare
		request     func(t *testing.T, fx adminFixture) *http.Request
	}{
		{
			name: "no cookie",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", "", "")
			},
		},
		{
			name: "forged cookie",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, foreignFixture, "admin@example.com", verifierBirth), "")
			},
		},
		{
			name: "expired session",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", gateNow.Add(-verifierLifetime-time.Hour)), "")
			},
		},
		{
			name: "session older than its epoch",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				if err := fx.epoch.bump("admin@example.com", verifierBirth.Add(time.Hour)); err != nil {
					t.Fatalf("Bump: %v", err)
				}
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", verifierBirth), "")
			},
		},
		{
			name: "member removed from the roster",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "gone@example.com", verifierBirth), "")
			},
		},
		{
			name:        "roster store fails on the lookup",
			storeClosed: true,
			request: func(t *testing.T, fx adminFixture) *http.Request {
				if err := fx.users.Close(); err != nil {
					t.Fatalf("close store: %v", err)
				}
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", verifierBirth), "")
			},
		},
		{
			name: "verified non-admin GET with an admin claim",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				r := rosterRequest(http.MethodGet, "/dubplate/roster?admin=on", nonAdminRefreshing(t, fx), "")
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Header.Set("X-Admin", "1")
				return r
			},
		},
		{
			name: "verified non-admin POST with an admin claim",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				r := rosterRequest(http.MethodPost, "/dubplate/roster", nonAdminRefreshing(t, fx), validPost+"&admin=on")
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Header.Set("X-Admin", "1")
				return r
			},
		},
		{
			name: "verified non-admin PUT",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				r := rosterRequest(http.MethodPut, "/dubplate/roster", nonAdminRefreshing(t, fx), "")
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				return r
			},
		},
		{
			name: "command-line identity holding the admin flag",
			seam: stubVerifier{v: commandLineAdmin},
			request: func(t *testing.T, fx adminFixture) *http.Request {
				r := rosterRequest(http.MethodGet, "/dubplate/roster", "", "")
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				return r
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newAdminFixture(t)
			cfg := fx.cfg
			if tt.seam != nil {
				cfg.Verifier = tt.seam
			}
			before := dumpUsers(t, fx.users)
			r := tt.request(t, fx)
			var cookieValue string
			if c, err := r.Cookie(sessionCookieName); err == nil {
				cookieValue = c.Value
			}
			want := notFoundFor(r.Clone(t.Context()))

			next := &recordingHandler{}
			got := responseOf(serveOne(RequireAdmin(cfg, next), r.Clone(t.Context())))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the gate answered %+v, want http.NotFound's %+v", got, want)
			}
			if c := got.header.Values("Set-Cookie"); len(c) > 0 {
				t.Errorf("the gate's refusal set a cookie: %q", c)
			}
			if next.reached {
				t.Error("the gate admitted a refused request to the wrapped handler")
			}

			if !tt.storeClosed {
				assertUnchanged(t, fx.users, before)
			}
			assertRefusalLogs(t, fx.logs, 1)
			if cookieValue != "" && strings.Contains(fx.logs.text(), cookieValue) {
				t.Errorf("a refusal log carries the cookie value:\n%s", fx.logs.text())
			}
		})
	}
}

// nonAdminRefreshing returns a session for the fixture's non-admin,
// first proving the seam refreshes it on a same-origin request and
// reads it as no admin, so a row using it cannot pass because nothing
// was refreshed.
func nonAdminRefreshing(t *testing.T, fx adminFixture) string {
	t.Helper()
	value := mintAt(t, currentFixture, "member@example.com", verifierBirth)
	v, err := fx.seam.VerifyIdentity(requestWithSession(t, value), gateNow, true)
	if err != nil {
		t.Fatalf("VerifyIdentity(non-admin): %v", err)
	}
	if v.RefreshedValue == "" || v.Admin {
		t.Fatalf("non-admin session: refreshed %q, admin %v; want a refresh and no admin flag", v.RefreshedValue, v.Admin)
	}
	return value
}

// assertRefusalLogs fails when fewer than minRecords records were
// logged, or when any record carries a fixture address, so "carries
// none" is read over real lines.
func assertRefusalLogs(t *testing.T, logs *logCapture, minRecords int) {
	t.Helper()
	if n := len(logs.records(t)); n < minRecords {
		t.Errorf("log holds %d records, want at least %d:\n%s", n, minRecords, logs.text())
	}
	for _, addr := range fixtureAddresses {
		if strings.Contains(logs.text(), addr) {
			t.Errorf("a refusal log carries the address %s:\n%s", addr, logs.text())
		}
	}
}

// TestRequireAdmin_RefreshOnlySameOrigin proves the gate refreshes an
// admin's session only for Sec-Fetch-Site: same-origin, moving the
// expiry and holding the anchor. The session is ten days old, so a
// refresh moves its expiry by ten days.
func TestRequireAdmin_RefreshOnlySameOrigin(t *testing.T) {
	tests := []struct {
		site        string
		wantRefresh bool
	}{
		{site: "same-origin", wantRefresh: true},
		{site: "same-site"},
		{site: "cross-site"},
		{site: "none"},
		{site: ""},
	}
	for _, tt := range tests {
		t.Run("Sec-Fetch-Site "+tt.site, func(t *testing.T) {
			fx := newAdminFixture(t)
			r := rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", verifierBirth), "")
			if tt.site != "" {
				r.Header.Set("Sec-Fetch-Site", tt.site)
			}
			next := &recordingHandler{}
			w := serveOne(RequireAdmin(fx.cfg, next), r)
			if !next.reached || w.Code != http.StatusTeapot {
				t.Fatalf("status = %d, reached %v, want the admitted handler's 418", w.Code, next.reached)
			}
			cookies := w.Header().Values("Set-Cookie")
			if !tt.wantRefresh {
				if len(cookies) > 0 {
					t.Errorf("a %q request refreshed the session: %q", tt.site, cookies)
				}
				return
			}
			if len(cookies) != 1 {
				t.Fatalf("Set-Cookie = %q, want one refreshed session", cookies)
			}
			c, err := http.ParseSetCookie(cookies[0])
			if err != nil {
				t.Fatalf("ParseSetCookie: %v", err)
			}
			sess, err := VerifySession([]byte(currentFixture), nil, c.Value, gateNow, verifierCap)
			if err != nil {
				t.Fatalf("VerifySession(refreshed): %v", err)
			}
			if want := verifierBirth.Add(40 * 24 * time.Hour); !sess.ExpiresAt.Equal(want) {
				t.Errorf("refreshed expiry = %v, want %v", sess.ExpiresAt, want)
			}
			if !sess.AnchoredAt.Equal(verifierBirth) {
				t.Errorf("refreshed anchor = %v, want %v", sess.AnchoredAt, verifierBirth)
			}
		})
	}
}

// assertUnchanged fails the test when h's users table no longer reads
// as before, a dumpUsers rendering taken earlier.
func assertUnchanged(t *testing.T, h *store.Handle, before string) {
	t.Helper()
	if after := dumpUsers(t, h); after != before {
		t.Errorf("the users table changed:\nbefore %s\nafter  %s", before, after)
	}
}

// TestRequireAdmin_RefusalLogLevel proves a refusal a visitor can
// cause logs at Info under the cause's own name, while a lookup the
// store failed logs at Error under a fixed reason that carries none of
// the error's text. Every row still answers http.NotFound's bytes.
func TestRequireAdmin_RefusalLogLevel(t *testing.T) {
	tests := []struct {
		name       string
		request    func(t *testing.T, fx adminFixture) *http.Request
		wantLevel  string
		wantReason string
	}{
		{
			name: "forged cookie",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, foreignFixture, "admin@example.com", verifierBirth), "")
			},
			wantLevel:  "INFO",
			wantReason: errSessionMAC.Error(),
		},
		{
			name: "member removed from the roster",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "gone@example.com", verifierBirth), "")
			},
			wantLevel:  "INFO",
			wantReason: member.ErrMemberNotFound.Error(),
		},
		{
			name: "store closed under the lookup",
			request: func(t *testing.T, fx adminFixture) *http.Request {
				if err := fx.users.Close(); err != nil {
					t.Fatalf("close store: %v", err)
				}
				return rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", verifierBirth), "")
			},
			wantLevel:  "ERROR",
			wantReason: "roster lookup failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newAdminFixture(t)
			r := tt.request(t, fx)
			w := serveOne(RequireAdmin(fx.cfg, &recordingHandler{}), r)
			if want := notFoundFor(r.Clone(t.Context())); w.Code != want.status {
				t.Errorf("status = %d, want %d", w.Code, want.status)
			}
			var gate []map[string]any
			for _, rec := range fx.logs.records(t) {
				if rec["msg"] == "admin gate refused" {
					gate = append(gate, rec)
				}
			}
			if len(gate) != 1 {
				t.Fatalf("gate refusal records = %d, want 1:\n%s", len(gate), fx.logs.text())
			}
			if gate[0]["level"] != tt.wantLevel || gate[0]["reason"] != tt.wantReason {
				t.Errorf("record level %v reason %v, want %s %q", gate[0]["level"], gate[0]["reason"], tt.wantLevel, tt.wantReason)
			}
		})
	}
}

// TestRequireAdmin_SettingReadFailure proves a failed setting read in
// the seam reaches the gate's server-error path: the gate answers
// http.NotFound's bytes, as for every refusal, sets no cookie, never
// calls next, and logs at Error with the reader's text, which names the
// key.
func TestRequireAdmin_SettingReadFailure(t *testing.T) {
	tests := []struct {
		name    string
		failCap bool
		sfs     string
	}{
		{"the cap reader fails", true, "cross-site"},
		{"the lifetime reader fails on a same-origin refresh", false, "same-origin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lifetime, absoluteCap := newSettingFake(verifierLifetime), newSettingFake(verifierCap)
			sf := newVerifierFixtureReading(t, lifetime.setting(), absoluteCap.setting(), slices.Clone(adminRosterMembers)...)
			logs := newLogCapture()
			cfg := VerifyConfig{
				Verifier: sf.seam,
				ClientIP: func(r *http.Request) string { return serve.ClientIP(r, serve.TrustedProxyConfig{}) },
				Now:      func() time.Time { return gateNow },
				Logger:   slog.New(slog.NewJSONHandler(logs, nil)),
			}
			if tt.failCap {
				absoluteCap.set(0, errFixtureRead)
			} else {
				lifetime.set(0, errFixtureRead)
			}
			next := &recordingHandler{}
			r := rosterRequest(http.MethodGet, "/dubplate/roster", mintAt(t, currentFixture, "admin@example.com", verifierBirth), "")
			r.Header.Set("Sec-Fetch-Site", tt.sfs)
			w := serveOne(RequireAdmin(cfg, next), r)

			if got, want := responseOf(w), notFoundFor(r.Clone(t.Context())); got.status != want.status || got.body != want.body {
				t.Errorf("response = %d %q, want %d %q", got.status, got.body, want.status, want.body)
			}
			if len(w.Result().Cookies()) != 0 {
				t.Errorf("a failed read set a cookie")
			}
			if next.reached {
				t.Errorf("the gate called next after a failed read")
			}
			wantSettingRecord(t, logs.waitFor(t, "admin gate refused"))
		})
	}
}

// sessionRequest builds a request carrying session as its cookie and site
// as its Sec-Fetch-Site header when non-empty.
func sessionRequest(session, site string) *http.Request {
	r := rosterRequest(http.MethodPost, "/dubplate/api/v1/catalog", session, "")
	if site != "" {
		r.Header.Set("Sec-Fetch-Site", site)
	}
	return r
}

// TestVerifyRequest_AdmitsAnyVerifiedMember proves the check admits a
// verified non-admin as well as an admin, reports the flag the roster
// holds, and never reads it from the request (a claim in the query, a
// header, or the body changes nothing).
func TestVerifyRequest_AdmitsAnyVerifiedMember(t *testing.T) {
	for _, tt := range []struct {
		address string
		admin   bool
	}{
		{"admin@example.com", true},
		{"member@example.com", false},
	} {
		t.Run(tt.address, func(t *testing.T) {
			fx := newAdminFixture(t)
			r := rosterRequest(http.MethodPost, "/dubplate/api/v1/catalog?admin=on", mintAt(t, currentFixture, tt.address, verifierBirth), "admin=on")
			r.Header.Set("X-Admin", "1")
			w := httptest.NewRecorder()
			v, err := VerifyRequest(fx.cfg, w, r)
			if err != nil {
				t.Fatalf("VerifyRequest: %v", err)
			}
			if v.Admin != tt.admin || v.Identity.Address != tt.address || !v.Identity.Valid() {
				t.Errorf("verified = admin %v for %q (valid %v), want admin %v for %q", v.Admin, v.Identity.Address, v.Identity.Valid(), tt.admin, tt.address)
			}
		})
	}
}

// TestVerifyRequest_RefreshesOnlySameOrigin proves the session is
// refreshed and its cookie set on w only for a same-origin request,
// that the refreshed session keeps its anchor while its issue time
// moves, and that the identity the check returns carries that anchor.
func TestVerifyRequest_RefreshesOnlySameOrigin(t *testing.T) {
	for _, tt := range []struct {
		site        string
		wantRefresh bool
	}{
		{"same-origin", true},
		{"same-site", false},
		{"cross-site", false},
		{"none", false},
		{"", false},
	} {
		t.Run("Sec-Fetch-Site "+tt.site, func(t *testing.T) {
			fx := newAdminFixture(t)
			w := httptest.NewRecorder()
			v, err := VerifyRequest(fx.cfg, w, sessionRequest(mintAt(t, currentFixture, "admin@example.com", verifierBirth), tt.site))
			if err != nil {
				t.Fatalf("VerifyRequest: %v", err)
			}
			cookies := w.Header().Values("Set-Cookie")
			if !tt.wantRefresh {
				if len(cookies) != 0 {
					t.Errorf("a %q request set %q, want no cookie", tt.site, cookies)
				}
				return
			}
			if len(cookies) != 1 {
				t.Fatalf("Set-Cookie = %q, want one refreshed session", cookies)
			}
			c, err := http.ParseSetCookie(cookies[0])
			if err != nil {
				t.Fatalf("ParseSetCookie: %v", err)
			}
			sess, err := VerifySession([]byte(currentFixture), nil, c.Value, gateNow, verifierCap)
			if err != nil {
				t.Fatalf("VerifySession(refreshed): %v", err)
			}
			if !sess.AnchoredAt.Equal(verifierBirth) || !v.Session.AnchoredAt.Equal(verifierBirth) {
				t.Errorf("anchor after a refresh = cookie %v, identity %v, want %v for both", sess.AnchoredAt, v.Session.AnchoredAt, verifierBirth)
			}
			if !sess.IssuedAt.Equal(gateNow) {
				t.Errorf("refreshed issue time = %v, want %v, so the refresh visibly moved it", sess.IssuedAt, gateNow)
			}
		})
	}
}

// TestVerifyRequest_RefusalsAreNotSignedIn proves every verification
// refusal wraps ops.CodeUnauthenticated, sets no cookie, and logs at Info a
// fixed reason carrying no address and no cookie value.
func TestVerifyRequest_RefusalsAreNotSignedIn(t *testing.T) {
	tests := []struct {
		name    string
		seam    Verifier
		request func(t *testing.T, fx adminFixture) *http.Request
	}{
		{"no cookie", nil, func(t *testing.T, fx adminFixture) *http.Request { return sessionRequest("", "same-origin") }},
		{"forged cookie", nil, func(t *testing.T, fx adminFixture) *http.Request {
			return sessionRequest(mintAt(t, foreignFixture, "admin@example.com", verifierBirth), "same-origin")
		}},
		{"expired session", nil, func(t *testing.T, fx adminFixture) *http.Request {
			return sessionRequest(mintAt(t, currentFixture, "admin@example.com", gateNow.Add(-verifierLifetime-time.Hour)), "same-origin")
		}},
		{"session older than its epoch", nil, func(t *testing.T, fx adminFixture) *http.Request {
			if err := fx.epoch.bump("admin@example.com", verifierBirth.Add(time.Hour)); err != nil {
				t.Fatalf("Bump: %v", err)
			}
			return sessionRequest(mintAt(t, currentFixture, "admin@example.com", verifierBirth), "same-origin")
		}},
		{"member removed from the roster", nil, func(t *testing.T, fx adminFixture) *http.Request {
			return sessionRequest(mintAt(t, currentFixture, "gone@example.com", verifierBirth), "same-origin")
		}},
		{"verified identity that is not a login", stubVerifier{v: VerifiedIdentity{Identity: identity.Identity{Channel: identity.ChannelCommandLine}, Admin: true, RefreshedValue: "refreshed-by-stub"}}, func(t *testing.T, fx adminFixture) *http.Request {
			return sessionRequest("", "same-origin")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newAdminFixture(t)
			cfg := fx.cfg
			if tt.seam != nil {
				cfg.Verifier = tt.seam
			}
			r := tt.request(t, fx)
			w := httptest.NewRecorder()
			_, err := VerifyRequest(cfg, w, r)
			if !errors.Is(err, ops.CodeUnauthenticated) {
				t.Fatalf("VerifyRequest = %v, want an error wrapping ops.CodeUnauthenticated", err)
			}
			if c := w.Header().Values("Set-Cookie"); len(c) != 0 {
				t.Errorf("a refusal set a cookie: %q", c)
			}
			assertRefusalLogs(t, fx.logs, 1)
			for _, rec := range fx.logs.records(t) {
				if rec["level"] != "INFO" {
					t.Errorf("refusal logged at %v, want INFO: %v", rec["level"], rec)
				}
			}
			if c, cerr := r.Cookie(sessionCookieName); cerr == nil && strings.Contains(fx.logs.text(), c.Value) {
				t.Errorf("a refusal log carries the cookie value:\n%s", fx.logs.text())
			}
		})
	}
}

// TestVerifyRequest_ServerFailuresAreNotRefusals proves a failed roster
// lookup or setting read is the server failing: the error is not a
// not-signed-in refusal, the log holds an Error record, and nothing is
// set. A refusal answered here would sign a member out on a store
// outage.
func TestVerifyRequest_ServerFailuresAreNotRefusals(t *testing.T) {
	t.Run("the roster lookup fails", func(t *testing.T) {
		fx := newAdminFixture(t)
		if err := fx.users.Close(); err != nil {
			t.Fatalf("close store: %v", err)
		}
		w := httptest.NewRecorder()
		_, err := VerifyRequest(fx.cfg, w, sessionRequest(mintAt(t, currentFixture, "admin@example.com", verifierBirth), "same-origin"))
		if err == nil || errors.Is(err, ops.CodeUnauthenticated) {
			t.Fatalf("VerifyRequest = %v, want a server failure that is no ops.CodeUnauthenticated", err)
		}
		if c := w.Header().Values("Set-Cookie"); len(c) != 0 {
			t.Errorf("a failed lookup set a cookie: %q", c)
		}
		assertRefusalLogs(t, fx.logs, 1)
		if rec := fx.logs.records(t)[0]; rec["level"] != "ERROR" {
			t.Errorf("failure logged at %v, want ERROR: %v", rec["level"], rec)
		}
	})
	for _, tt := range []struct {
		name    string
		failCap bool
		site    string
	}{
		{"the cap reader fails", true, "cross-site"},
		{"the lifetime reader fails on a same-origin refresh", false, "same-origin"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lifetime, absoluteCap := newSettingFake(verifierLifetime), newSettingFake(verifierCap)
			sf := newVerifierFixtureReading(t, lifetime.setting(), absoluteCap.setting(), slices.Clone(adminRosterMembers)...)
			logs := newLogCapture()
			cfg := VerifyConfig{
				Verifier: sf.seam,
				ClientIP: func(r *http.Request) string { return serve.ClientIP(r, serve.TrustedProxyConfig{}) },
				Now:      func() time.Time { return gateNow },
				Logger:   slog.New(slog.NewJSONHandler(logs, nil)),
			}
			if tt.failCap {
				absoluteCap.set(0, errFixtureRead)
			} else {
				lifetime.set(0, errFixtureRead)
			}
			w := httptest.NewRecorder()
			_, err := VerifyRequest(cfg, w, sessionRequest(mintAt(t, currentFixture, "admin@example.com", verifierBirth), tt.site))
			if err == nil || errors.Is(err, ops.CodeUnauthenticated) {
				t.Fatalf("VerifyRequest = %v, want a server failure that is no ops.CodeUnauthenticated", err)
			}
			if c := w.Header().Values("Set-Cookie"); len(c) != 0 {
				t.Errorf("a failed read set a cookie: %q", c)
			}
			wantSettingRecord(t, logs.waitFor(t, "session check failed"))
		})
	}
}

// memberSignIn is the sign-in page RequireMember sends a refused
// request to in these tests.
const memberSignIn = "/dubplate/login"

// TestRequireMember proves the member gate sends a request with no
// valid session to the sign-in page with 303 and no cookie, admits any
// verified member to next, and refreshes the session cookie only on a
// same-origin request. The member rows are old enough that the seam
// refreshes them, so a gate that set the cookie regardless of origin,
// or before its check, fails them.
func TestRequireMember(t *testing.T) {
	tests := []struct {
		name        string
		session     func(t *testing.T) string
		site        string
		wantAdmit   bool
		wantRefresh bool
	}{
		{name: "no session", session: func(*testing.T) string { return "" }, site: "same-origin"},
		{
			name:    "a removed member's session",
			session: func(t *testing.T) string { return mintAt(t, currentFixture, "gone@example.com", verifierBirth) },
			site:    "same-origin",
		},
		{
			name:    "a forged session",
			session: func(t *testing.T) string { return mintAt(t, foreignFixture, "member@example.com", verifierBirth) },
			site:    "same-origin",
		},
		{
			name:        "a member, same-origin",
			session:     func(t *testing.T) string { return mintAt(t, currentFixture, "member@example.com", verifierBirth) },
			site:        "same-origin",
			wantAdmit:   true,
			wantRefresh: true,
		},
		{
			name:      "a member, cross-site",
			session:   func(t *testing.T) string { return mintAt(t, currentFixture, "member@example.com", verifierBirth) },
			site:      "cross-site",
			wantAdmit: true,
		},
		{
			name:      "a member, no fetch metadata",
			session:   func(t *testing.T) string { return mintAt(t, currentFixture, "member@example.com", verifierBirth) },
			wantAdmit: true,
		},
		{
			name:        "an admin, same-origin",
			session:     func(t *testing.T) string { return mintAt(t, currentFixture, "admin@example.com", verifierBirth) },
			site:        "same-origin",
			wantAdmit:   true,
			wantRefresh: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newAdminFixture(t)
			r := rosterRequest(http.MethodGet, "/dubplate/upload", tt.session(t), "")
			if tt.site != "" {
				r.Header.Set("Sec-Fetch-Site", tt.site)
			}
			next := &recordingHandler{}
			w := serveOne(RequireMember(fx.cfg, memberSignIn, next), r)
			cookies := w.Header().Values("Set-Cookie")

			if !tt.wantAdmit {
				if w.Code != http.StatusSeeOther {
					t.Errorf("status = %d, want 303", w.Code)
				}
				if got := w.Header().Get("Location"); got != memberSignIn {
					t.Errorf("Location = %q, want %q", got, memberSignIn)
				}
				if got := w.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("Cache-Control = %q, want no-store", got)
				}
				if len(cookies) > 0 {
					t.Errorf("a refused request set a cookie: %q", cookies)
				}
				if next.reached {
					t.Error("the gate admitted a refused request to the wrapped handler")
				}
				if len(fx.logs.records(t)) == 0 {
					t.Error("the refusal logged nothing")
				}
				for _, addr := range fixtureAddresses {
					if strings.Contains(fx.logs.text(), addr) {
						t.Errorf("a refusal log carries the address %s", addr)
					}
				}
				return
			}

			if !next.reached || w.Code != http.StatusTeapot {
				t.Fatalf("status = %d, reached %v, want the admitted handler's 418", w.Code, next.reached)
			}
			if !tt.wantRefresh {
				if len(cookies) > 0 {
					t.Errorf("a %q request refreshed the session: %q", tt.site, cookies)
				}
				return
			}
			if len(cookies) != 1 {
				t.Fatalf("Set-Cookie = %q, want one refreshed session", cookies)
			}
			c, err := http.ParseSetCookie(cookies[0])
			if err != nil {
				t.Fatalf("ParseSetCookie: %v", err)
			}
			sess, err := VerifySession([]byte(currentFixture), nil, c.Value, gateNow, verifierCap)
			if err != nil {
				t.Fatalf("VerifySession(refreshed): %v", err)
			}
			if want := verifierBirth.Add(40 * 24 * time.Hour); !sess.ExpiresAt.Equal(want) {
				t.Errorf("refreshed expiry = %v, want %v", sess.ExpiresAt, want)
			}
		})
	}
}

// TestRequireMember_ServerFailure proves a roster lookup the store
// fails answers 500, never the sign-in redirect: a member whose roster
// read failed is not signed out.
func TestRequireMember_ServerFailure(t *testing.T) {
	fx := newAdminFixture(t)
	if err := fx.users.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	r := rosterRequest(http.MethodGet, "/dubplate/upload", mintAt(t, currentFixture, "member@example.com", verifierBirth), "")
	next := &recordingHandler{}
	w := serveOne(RequireMember(fx.cfg, memberSignIn, next), r)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "" {
		t.Errorf("Location = %q, want none", loc)
	}
	if next.reached || len(w.Header().Values("Set-Cookie")) > 0 {
		t.Errorf("reached %v, Set-Cookie %q; want neither", next.reached, w.Header().Values("Set-Cookie"))
	}
}

// TestRequireAdmin_RefusedHandler proves a configured NotFound handler
// answers every refusal in place of http.NotFound, with no cookie, so
// the gate's 404 and an unclaimed path's can be one document.
func TestRequireAdmin_RefusedHandler(t *testing.T) {
	for name, session := range map[string]func(*testing.T, adminFixture) string{
		"no session":  func(*testing.T, adminFixture) string { return "" },
		"a non-admin": nonAdminRefreshing,
	} {
		t.Run(name, func(t *testing.T) {
			fx := newAdminFixture(t)
			cfg := fx.cfg
			cfg.NotFound = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("styled"))
			})
			r := rosterRequest(http.MethodGet, "/dubplate/members", session(t, fx), "")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			w := serveOne(RequireAdmin(cfg, &recordingHandler{}), r)
			if w.Code != http.StatusNotFound || w.Body.String() != "styled" {
				t.Errorf("answer = %d %q, want the configured 404", w.Code, w.Body)
			}
			if c := w.Header().Values("Set-Cookie"); len(c) > 0 {
				t.Errorf("the refusal set a cookie: %q", c)
			}
		})
	}
}
