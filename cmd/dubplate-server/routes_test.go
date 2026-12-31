package main

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/share"
	"github.com/glw907/dubplate/internal/subsonic"
	"github.com/glw907/dubplate/internal/webapp"
)

// A routeClass says who may reach a route: anyone, any signed-in
// member, any signed-in member behind a 404 for everyone else, any
// signed-in member behind a redirect to the sign-in page, an admin, or a
// music app presenting a credential in its own parameters.
type routeClass int

const (
	routePublic routeClass = iota + 1
	routeSession
	routeMember
	routeMemberPage
	routeAdmin
	routeSubsonic
)

// routeRow is one route the serve build registers: its class, and for
// a session or admin route the request that must be refused when nobody
// is signed in.
type routeRow struct {
	class routeClass

	// method and path are the request an unauthenticated visitor
	// sends, path relative to the owned prefix.
	method, path string

	// optional marks a route the build registers only when its
	// configuration asks for it.
	optional bool
}

// routeInventory names every route the serve build registers and its
// class (PS A2). A route the table does not name fails the test, so a
// new route cannot ship without a ruling on who may reach it.
var routeInventory = map[string]routeRow{
	requestLinkRouteName:        {class: routePublic},
	consumeLinkRouteName:        {class: routePublic},
	signOutRouteName:            {class: routePublic},
	serve.ProbeRouteName:        {class: routePublic},
	webapp.LoginRouteName:       {class: routePublic},
	webapp.ListenRouteName:      {class: routePublic},
	webapp.AssetsRouteName:      {class: routePublic},
	webapp.FontsRouteName:       {class: routePublic},
	webapp.FaviconSVGRouteName:  {class: routePublic},
	webapp.FaviconPNGRouteName:  {class: routePublic},
	webapp.MarkRouteName:        {class: routePublic},
	webapp.BrandingRouteName:    {class: routePublic},
	webapp.OperatorCSSRouteName: {class: routePublic, optional: true},

	apiRouteName:            {class: routeSession, method: http.MethodPost, path: "/api/v1/list_submissions"},
	tusRouteName:            {class: routeSession, method: http.MethodPost, path: "/" + tusRouteName + "/"},
	picturesRouteName:       {class: routeMember, method: http.MethodGet, path: "/" + picturesRouteName + "/" + strings.Repeat("0", 64) + ".jpg"},
	webapp.MembersRouteName: {class: routeAdmin, method: http.MethodGet, path: "/" + webapp.MembersRouteName},
	webapp.UploadRouteName:  {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.UploadRouteName},
	webapp.SetUpRouteName:   {class: routeAdmin, method: http.MethodGet, path: "/" + webapp.SetUpRouteName + "?service=discogs"},

	webapp.AppPasswordsRouteName: {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.AppPasswordsRouteName},
	webapp.AlbumsRouteName:       {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.AlbumsRouteName},
	webapp.PlaylistsRouteName:    {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.PlaylistsRouteName},
	webapp.WaitingRouteName:      {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.WaitingRouteName},
	webapp.ReportRouteName:       {class: routeMemberPage, method: http.MethodGet, path: "/" + webapp.ReportRouteName},

	// A share's link is the credential, so the subtree is public; a
	// token that names no standing share answers 404 (TestShareRoute).
	share.RouteName: {class: routePublic},

	subsonic.RouteName: {class: routeSubsonic, method: http.MethodGet, path: "/" + subsonic.RouteName + "/ping.view?f=json"},

	webapp.ServerSettingsRouteName:  {class: routeAdmin, method: http.MethodGet, path: "/" + webapp.ServerSettingsRouteName},
	webapp.CoversAndPhotosRouteName: {class: routeAdmin, method: http.MethodGet, path: "/" + webapp.CoversAndPhotosRouteName},
	webapp.ListeningVolumeRouteName: {class: routeAdmin, method: http.MethodGet, path: "/" + webapp.ListeningVolumeRouteName},
}

// A recordingRegistrar forwards every registration to its shell and
// notes the name.
type recordingRegistrar struct {
	*serve.Shell
	names *[]string
}

func (r recordingRegistrar) Register(name string, h http.Handler) {
	*r.names = append(*r.names, name)
	r.Shell.Register(name, h)
}

// TestRouteInventory proves the table names exactly the routes the real
// serve build registers, and that an unauthenticated request is refused
// on every session, member, and admin row: a session route answers 401,
// a member route answers the plain 404, a member page answers 303 to
// the sign-in page, the music API answers error 10 with or without a
// session, an admin route answers the styled 404 an unclaimed
// path answers, and a signed-in non-admin meets that same 404 on an
// admin route.
func TestRouteInventory(t *testing.T) {
	environ := rosterAPIEnviron(t)
	cfg, err := config.Load(environ, productionRegistry())
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	listen, err := serve.ParseConfig(environ)
	if err != nil {
		t.Fatalf("serve.ParseConfig: %v", err)
	}
	prefix := listen.Prefix
	var registered []string
	orig := mountRoutes
	mountRoutes = func(s *serve.Shell) registrar { return recordingRegistrar{Shell: s, names: &registered} }
	t.Cleanup(func() { mountRoutes = orig })
	srv, err := newServeShell(t.Context(), environ, productionRegistry(), prefix, listen.BindAddrs, cfg, discardTestLogger())
	if err != nil {
		t.Fatalf("newServeShell: %v", err)
	}
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("close the serve build: %v", err)
		}
	})

	for _, mismatch := range inventoryMismatches(routeInventory, registered) {
		t.Error(mismatch)
	}

	// A fixture inventory missing the tus row must fail the comparison
	// above, so the test cannot pass with the row gone.
	missing := maps.Clone(routeInventory)
	delete(missing, tusRouteName)
	if got := inventoryMismatches(missing, registered); !slices.ContainsFunc(got, func(m string) bool { return strings.Contains(m, `"tus"`) }) {
		t.Errorf("an inventory missing the tus row reports %q, want the tus route named", got)
	}

	handler := srv.shell.Handler()
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())
	unclaimed := httptest.NewRecorder()
	handler.ServeHTTP(unclaimed, httptest.NewRequest(http.MethodGet, prefix.String()+"/no-such-route", nil))
	for name, row := range routeInventory {
		if row.class == routePublic || !slices.Contains(registered, name) {
			continue
		}
		send := func(session string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(row.method, prefix.String()+row.path, strings.NewReader(`{}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			if session != "" {
				r.AddCookie(&http.Cookie{Name: "__Host-dubplate_session", Value: session})
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			return rec
		}
		switch row.class {
		case routeSession:
			if rec := send(""); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s: an unauthenticated request = %d, want 401", name, rec.Code)
			}
		case routeMember:
			if rec := send(""); rec.Code != http.StatusNotFound || rec.Body.String() != wantNotFoundBody {
				t.Errorf("%s: an unauthenticated request = %d %.60q, want the shell's 404", name, rec.Code, rec.Body)
			}
		case routeMemberPage:
			rec := send("")
			if want := prefix.String() + "/" + webapp.LoginRouteName; rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
				t.Errorf("%s: an unauthenticated request = %d to %q, want 303 to %q", name, rec.Code, rec.Header().Get("Location"), want)
			}
		case routeSubsonic:
			for who, session := range map[string]string{"an unauthenticated request": "", "a signed-in member": member} {
				rec := send(session)
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"failed"`) || !strings.Contains(rec.Body.String(), `"code":10`) {
					t.Errorf("%s: %s = %d %.200q, want error 10", name, who, rec.Code, rec.Body)
				}
			}
		case routeAdmin:
			for who, session := range map[string]string{"an unauthenticated request": "", "a signed-in non-admin": member} {
				rec := send(session)
				if rec.Code != http.StatusNotFound || rec.Body.String() != unclaimed.Body.String() {
					t.Errorf("%s: %s = %d %.60q, want the unclaimed path's 404", name, who, rec.Code, rec.Body)
				}
			}
		}
	}
}

// inventoryMismatches names each route registered that inventory lacks,
// and each route inventory requires that is not registered.
func inventoryMismatches(inventory map[string]routeRow, registered []string) []string {
	var out []string
	for _, name := range registered {
		if _, ok := inventory[name]; !ok {
			out = append(out, fmt.Sprintf("the build registers %q, which the inventory does not name", name))
		}
	}
	for name, row := range inventory {
		if !row.optional && !slices.Contains(registered, name) {
			out = append(out, fmt.Sprintf("the inventory names %q, which the build does not register", name))
		}
	}
	return out
}

// TestServerSettingsRoute_ServesAdminsOnly proves the settings document
// answers a verified admin with the page, never cached, and answers a
// signed-in non-admin, a visitor with no session, and a forged one the
// gate's 404, which is the unclaimed path's. The inventory pins the
// class on the same route.
func TestServerSettingsRoute_ServesAdminsOnly(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	get := func(session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(http.MethodGet, "/dubplate/server-settings", session, "", ""))
		return rec
	}

	admin := get(mintServeSession(t, environ, rosterAdminAddress, time.Now()))
	if admin.Code != http.StatusOK || !strings.Contains(admin.Body.String(), "<html") {
		t.Fatalf("admin GET = %d %.80q, want the page", admin.Code, admin.Body)
	}
	if got := admin.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	unclaimed := httptest.NewRecorder()
	handler.ServeHTTP(unclaimed, sessionRequest(http.MethodGet, "/dubplate/no-such-route", "", "", ""))
	for who, session := range map[string]string{
		"a non-admin":  mintServeSession(t, environ, rosterMemberAddress, time.Now()),
		"no session":   "",
		"a forged one": "not-a-session",
	} {
		rec := get(session)
		if rec.Code != http.StatusNotFound || rec.Body.String() != unclaimed.Body.String() {
			t.Errorf("%s: GET = %d %.60q, want the gate's 404", who, rec.Code, rec.Body)
		}
	}
}

// TestAdminPlaybackRoutes_ServeAdminsOnly proves the listening volume
// document and the admin's app passwords list answer a verified admin
// with a page, never cached, and answer a signed-in non-admin, a visitor
// with no session, and a forged session the gate's 404, the unclaimed
// path's. The member's own app passwords page beside the admin list
// still answers that member, so the admin gate covers the one path and
// not its parent.
func TestAdminPlaybackRoutes_ServeAdminsOnly(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	get := func(target, session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(http.MethodGet, target, session, "", ""))
		return rec
	}
	unclaimed := get("/dubplate/no-such-route", "")
	admin := mintServeSession(t, environ, rosterAdminAddress, time.Now())
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())

	for _, target := range []string{"/dubplate/listening-volume", "/dubplate/app-passwords/admin"} {
		t.Run(target, func(t *testing.T) {
			rec := get(target, admin)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
				t.Fatalf("admin GET = %d %.80q, want the page", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			for who, session := range map[string]string{"a non-admin": member, "no session": "", "a forged one": "not-a-session"} {
				rec := get(target, session)
				if rec.Code != http.StatusNotFound || rec.Body.String() != unclaimed.Body.String() {
					t.Errorf("%s: GET = %d %.60q, want the gate's 404", who, rec.Code, rec.Body)
				}
			}
		})
	}

	// A signed-in non-admin meets the unclaimed path's 404 on the split's
	// edges too: the admin path with a trailing slash, and every method.
	for _, tt := range []struct{ method, target string }{
		{http.MethodGet, "/dubplate/app-passwords/admin/"},
		{http.MethodHead, "/dubplate/app-passwords/admin"},
		{http.MethodPost, "/dubplate/app-passwords/admin"},
		{http.MethodPost, "/dubplate/listening-volume"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(tt.method, tt.target, member, "same-origin", ""))
		if rec.Code != http.StatusNotFound || (tt.method != http.MethodHead && rec.Body.String() != unclaimed.Body.String()) {
			t.Errorf("a non-admin's %s %s = %d %.60q, want the unclaimed path's 404", tt.method, tt.target, rec.Code, rec.Body)
		}
	}

	own := get("/dubplate/app-passwords", member)
	if own.Code != http.StatusOK || !strings.Contains(own.Body.String(), "<html") {
		t.Errorf("a member's GET of their own app passwords page = %d %.80q, want the page", own.Code, own.Body)
	}
	if signedOut := get("/dubplate/app-passwords", ""); signedOut.Code != http.StatusSeeOther {
		t.Errorf("a visitor's GET of the app passwords page = %d, want 303 to sign in", signedOut.Code)
	}
}

// TestMemberStateRoutes_ServeMembers proves "Your albums", "Playlists",
// "Waiting on you", and "Report a problem" each answer any signed-in member with the page,
// send a visitor with no session or a forged one to the sign-in page,
// and answer a deeper path the not-found document. Neither the page nor
// the redirect is ever cached.
func TestMemberStateRoutes_ServeMembers(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	get := func(target, session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(http.MethodGet, target, session, "", ""))
		return rec
	}
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())
	admin := mintServeSession(t, environ, rosterAdminAddress, time.Now())
	unclaimed := get("/dubplate/no-such-route", "")
	for _, page := range []string{"/dubplate/albums", "/dubplate/playlists", "/dubplate/waiting", "/dubplate/report"} {
		for who, session := range map[string]string{"a member": member, "an admin": admin} {
			rec := get(page, session)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
				t.Errorf("%s: GET %s = %d %.80q, want the page", who, page, rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s: GET %s Cache-Control = %q, want no-store", who, page, got)
			}
		}
		for who, session := range map[string]string{"no session": "", "a forged one": "not-a-session"} {
			rec := get(page, session)
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/dubplate/login" {
				t.Errorf("%s: GET %s = %d to %q, want 303 to the sign-in page", who, page, rec.Code, rec.Header().Get("Location"))
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s: GET %s Cache-Control = %q, want no-store", who, page, got)
			}
		}
		if rec := get(page+"/1", member); rec.Code != http.StatusNotFound || rec.Body.String() != unclaimed.Body.String() {
			t.Errorf("GET %s/1 = %d %.60q, want the unclaimed path's 404", page, rec.Code, rec.Body)
		}
	}
}

// TestWaitingRouteCarriesOpen proves the signed-out waiting page's
// redirect names an item only when the query holds exactly one good id,
// and that nothing else in the query reaches the Location. A signed-in
// member gets the page whatever the query holds.
func TestWaitingRouteCarriesOpen(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())
	const good = "0190a0000000700080000000000000a1"
	for _, tt := range []struct{ name, query, want string }{
		{"a good id", "?open=" + good, "/dubplate/login?open=0190a0000000700080000000000000a1"},
		{"no id", "", "/dubplate/login"},
		{"a bad id", "?open=../upload", "/dubplate/login"},
		{"an uppercase id", "?open=0190A0000000700080000000000000A1", "/dubplate/login"},
		{"the all-zero id", "?open=00000000000000000000000000000000", "/dubplate/login"},
		{"two ids", "?open=" + good + "&open=" + good, "/dubplate/login"},
		{"a good id and an address", "?open=" + good + "&next=https://evil.example", "/dubplate/login?open=0190a0000000700080000000000000a1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			get := func(session string) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, sessionRequest(http.MethodGet, "/dubplate/waiting"+tt.query, session, "", ""))
				return rec
			}
			for who, session := range map[string]string{"no session": "", "a forged one": "not-a-session"} {
				rec := get(session)
				if got := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || got != tt.want {
					t.Errorf("%s: %d to %q, want 303 to %q", who, rec.Code, got, tt.want)
				}
				if got := rec.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("%s: Cache-Control = %q, want no-store", who, got)
				}
			}
			if rec := get(member); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
				t.Errorf("a member: %d %.80q, want the page", rec.Code, rec.Body)
			}
		})
	}
}

// TestNotFoundIsOneDocument proves an unclaimed path, a path outside the
// prefix, a document router's miss, and the admin gate's refusal of a
// member answer one 404: status, headers, and body byte for byte. The
// body is the web error document, with its doctype and its title, and
// never the 19 bytes http.NotFound writes, so a gate that fell back to
// http.NotFound fails here even though its status matches.
func TestNotFoundIsOneDocument(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())
	get := func(target, session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(http.MethodGet, target, session, "same-origin", ""))
		return rec
	}

	want := get("/dubplate/no-such-page", "")
	if want.Code != http.StatusNotFound {
		t.Fatalf("an unclaimed path = %d, want 404", want.Code)
	}
	if got := want.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	body := want.Body.String()
	if body == "404 page not found\n" {
		t.Fatal("the 404 is http.NotFound's plain text, not the web error document")
	}
	if !strings.HasPrefix(body, "<!doctype html>") {
		t.Errorf("body opens %.40q, want <!doctype html>", body)
	}
	if !strings.Contains(body, "<title>Page not found") || !strings.Contains(body, "<h1") {
		t.Errorf("body carries no not-found title and heading: %.400q", body)
	}
	if c := want.Header().Values("Set-Cookie"); len(c) > 0 {
		t.Errorf("the 404 set a cookie: %q", c)
	}

	for _, tt := range []struct {
		name, target, session string
	}{
		{name: "a member asks for members", target: "/dubplate/members", session: member},
		{name: "a member asks for server settings", target: "/dubplate/server-settings", session: member},
		{name: "a member asks for covers and photos", target: "/dubplate/covers-and-photos", session: member},
		{name: "a member asks for a setup page", target: "/dubplate/set-up?service=discogs", session: member},
		{name: "a visitor asks for members", target: "/dubplate/members"},
		{name: "a deeper path under a document", target: "/dubplate/login/other"},
		{name: "a path outside the prefix", target: "/elsewhere"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := get(tt.target, tt.session)
			if got.Code != want.Code {
				t.Errorf("status = %d, want %d", got.Code, want.Code)
			}
			if got.Body.String() != body {
				t.Errorf("body differs from the unclaimed path's:\n%.300q\nwant\n%.300q", got.Body, body)
			}
			if !reflect.DeepEqual(got.Header(), want.Header()) {
				t.Errorf("headers = %v, want the unclaimed path's %v", got.Header(), want.Header())
			}
		})
	}
}

// TestRootRedirectsToUpload proves the prefix root, with or without its
// trailing separator, answers 303 to the upload page, and that the
// upload page itself answers a member with its document and a visitor
// with 303 to the sign-in page.
func TestRootRedirectsToUpload(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	send := func(method, target, session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, sessionRequest(method, target, session, "same-origin", ""))
		return rec
	}
	for _, target := range []string{"/dubplate", "/dubplate/"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := send(method, target, "")
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/dubplate/upload" {
				t.Errorf("%s %s = %d to %q, want 303 to /dubplate/upload", method, target, rec.Code, rec.Header().Get("Location"))
			}
		}
	}

	member := send(http.MethodGet, "/dubplate/upload", mintServeSession(t, environ, rosterMemberAddress, time.Now()))
	if member.Code != http.StatusOK || !strings.HasPrefix(member.Body.String(), "<!doctype html>") {
		t.Errorf("a member's GET of upload = %d %.60q, want the page", member.Code, member.Body)
	}
	if got := member.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("upload Cache-Control = %q, want no-store", got)
	}
	visitor := send(http.MethodGet, "/dubplate/upload", "")
	if visitor.Code != http.StatusSeeOther || visitor.Header().Get("Location") != "/dubplate/login" {
		t.Errorf("a visitor's GET of upload = %d to %q, want 303 to /dubplate/login", visitor.Code, visitor.Header().Get("Location"))
	}
	if c := visitor.Header().Values("Set-Cookie"); len(c) > 0 {
		t.Errorf("the redirect set a cookie: %q", c)
	}

	admin := mintServeSession(t, environ, rosterAdminAddress, time.Now())
	for _, target := range []string{"/dubplate/covers-and-photos", "/dubplate/set-up?service=discogs"} {
		rec := send(http.MethodGet, target, admin)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "<!doctype html>") {
			t.Errorf("an admin's GET of %s = %d %.60q, want the page", target, rec.Code, rec.Body)
		}
	}
}
