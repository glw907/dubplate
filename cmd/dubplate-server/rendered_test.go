//go:build rendered

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/auth"
	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/settings"
)

// renderedPrefix is the owned prefix the fixture server mounts under.
// It differs from the default so every rendered row also proves the
// bundle resolves its URLs from the runtime prefix.
const renderedPrefix = "/rendered"

// renderedScriptTimeout bounds one run of the browser script. TestRendered
// and TestRenderedCaptures each get their own, and each is meant to stay
// under three quarters of it on CI, so a slow runner or a new page's rows
// don't reach it. It is under renderedMagicLinkExpiry, so a late row never
// meets an expired link. The Makefile's RENDERED_TIMEOUT sits above it plus
// the missing-browser run, and below the expiry too.
const renderedScriptTimeout = 19 * time.Minute

// renderedInstallHint is the command the script names when
// Playwright's Chromium is not installed.
const renderedInstallHint = "npx --prefix web playwright install chromium"

// renderedMagicLinkExpiry is the fixture's own DUBPLATE_MAGIC_LINK_EXPIRY,
// raised from the 15m default (DUBPLATE_MAGIC_LINK_EXPIRY)
// so the capture matrix's own minted links, spent well after the run
// starts, stay valid for renderedScriptTimeout's own length: it stays
// under the magic-link expiry ceiling (one hour).
const renderedMagicLinkExpiry = 25 * time.Minute

// The fixture's four rate limits, set through their configuration keys.
// Each half runs on its own server, so its spend alone (checkRateBudget)
// must stay below each, and no row meets a rate_limited answer it did not
// ask for.
const (
	renderedLinkRequestsPerAddress       = 50
	renderedLinkRequestsPerClient        = 100
	renderedConsumptionAttemptsPerClient = 300
	renderedLinkMailCeiling              = 100
)

// renderedBrandingPrimary and renderedOperatorPrimary are the
// --color-primary values G7's computed half (R-5ciii8) checks. Neither
// matches any shipped theme's own declared value (web/src/lib/themes/
// label.css, label-night.css, and system.css all declare #c1352b), so
// a passing row proves a real override rather than a coincidence.
const (
	renderedBrandingPrimary = "#336699"
	renderedOperatorPrimary = "#1a2b3c"
)

// renderedManifest is every row TestRendered's run of the browser script
// must report: renderedBaseManifest, then each page's own rows from its
// own file. The capture matrix's rows are renderedCaptureManifest's.
var renderedManifest = slices.Concat(
	renderedBaseManifest,
	renderedHeaderRows,
	renderedAlbumsRows,
	renderedPlaylistsRows,
	renderedWaitingRows,
	renderedReportRows,
	renderedUploadRows,
	renderedCoversRows,
	renderedPicturesRows,
	renderedSetupRows,
)

// renderedCaptureManifest is every row TestRenderedCaptures's run of the
// browser script must report: the capture matrix's own rows, and the text
// field heights measured on the pages the matrix renders.
func renderedCaptureManifest() []renderedRow {
	return append(captureRowsFor(renderedCaptureStates), renderedRow{id: "component/input-height"})
}

// renderedBaseManifest is every row that belongs to no one page's file.
var renderedBaseManifest = []renderedRow{
	{id: "first-paint/cookie-none/light"},
	{id: "first-paint/cookie-none/dark"},
	{id: "first-paint/cookie-label/light"},
	{id: "first-paint/cookie-label/dark"},
	{id: "first-paint/cookie-label-night/light"},
	{id: "first-paint/cookie-label-night/dark"},
	{id: "csp-clean/login"},
	{id: "csp-clean/login-link"},
	{id: "csp-violation-listener/img-src"},
	{id: "g7/computed/with-branding/label"},
	{id: "g7/computed/with-branding/label-night"},
	{id: "g7/computed/with-branding/system-light"},
	{id: "g7/computed/with-branding/system-dark"},
	{id: "g7/computed/without-branding/label"},
	{id: "g7/computed/without-branding/label-night"},
	{id: "g7/computed/without-branding/system-light"},
	{id: "g7/computed/without-branding/system-dark"},
	{id: "g7/computed/operator/label"},
	{id: "g10/structural/dubplate-label"},
	{id: "g10/structural/dubplate-label-night"},
	{id: "g10/light-control"},
	{id: "head/theme-color/system/light"},
	{id: "head/theme-color/system/dark"},
	{id: "head/theme-color/cookie-label"},
	{id: "head/theme-color/cookie-label-night"},
	{id: "head/theme-color/device-after-dark"},
	{id: "head/icon/login"},
	{id: "head/icon/login-link"},
	{id: "head/icon/client-navigation"},
	{id: "head/no-favicon-ico"},
	{id: "component/focus/login/label"},
	{id: "component/focus/login/label-night"},
	{id: "component/focus/login-link/label"},
	{id: "component/focus/login-link/label-night"},
	{id: "component/focus/login/system-light"},
	{id: "component/focus/login/system-dark"},
	{id: "component/focus/login-link/system-light"},
	{id: "component/focus/login-link/system-dark"},
	{id: "component/pressed"},
	{id: "component/reduced-motion"},
	{id: "component/pressed/flat"},
	{id: "component/reduced-motion/kill-switch"},
	{id: "component/reduced-motion/resize"},
	{id: "component/interaction/raised/label"},
	{id: "component/interaction/raised/label-night"},
	{id: "component/interaction/flat/label"},
	{id: "component/interaction/flat/label-night"},
	{id: "component/interaction/link/label"},
	{id: "component/interaction/link/label-night"},
	{id: "component/interaction/choice/label"},
	{id: "component/interaction/choice/label-night"},
	{id: "component/interaction/tab/label"},
	{id: "component/interaction/tab/label-night"},
	{id: "component/interaction/select/label"},
	{id: "component/interaction/select/label-night"},
	{id: "component/interaction/field/label"},
	{id: "component/interaction/field/label-night"},
	{id: "component/surface/shadow/button/label"},
	{id: "component/surface/shadow/button/label-night"},
	{id: "component/surface/shadow/card/label"},
	{id: "component/surface/shadow/card/label-night"},
	{id: "component/surface/shadow/alert/label"},
	{id: "component/surface/shadow/alert/label-night"},
	{id: "component/surface/keyline-base/label"},
	{id: "component/surface/keyline-base/label-night"},
	{id: "component/surface/keyline-fill/label"},
	{id: "component/surface/keyline-fill/label-night"},
	{id: "component/surface/keyline-outline/label"},
	{id: "component/surface/keyline-outline/label-night"},
	{id: "component/surface/border-width/label"},
	{id: "component/surface/border-width/label-night"},
	{id: "component/surface/ghost/label"},
	{id: "component/surface/ghost/label-night"},
	{id: "component/surface/keyline-controls/label"},
	{id: "component/surface/keyline-controls/label-night"},
	{id: "component/surface/flat/label"},
	{id: "component/surface/flat/label-night"},
	{id: "component/badge/label"},
	{id: "component/badge/label-night"},
	{id: "component/badge/system-light"},
	{id: "component/badge/system-dark"},
	{id: "component/input-states/label"},
	{id: "component/input-states/label-night"},
	{id: "component/link/label"},
	{id: "component/link/label-night"},
	{id: "component/choice-group/chosen"},
	{id: "component/choice-group/keys"},
	{id: "component/field-fill/light"},
	{id: "component/field-fill/dark"},
	{id: "component/placeholder-contrast/light"},
	{id: "component/placeholder-contrast/dark"},
	{id: "component/alert-tint"},
	{id: "component/btn-dash-contrast"},
	{id: "component/utility-wins"},
	{id: "component/display-face"},
	{id: "component/page-title"},
	{id: "fonts/alfa-slab-one"},
	{id: "fonts/work-sans"},
	{id: "fonts/ibm-plex-mono"},
	{id: "auth/static/login"},
	{id: "auth/static/login-link"},
	{id: "auth/login/site-name-heading"},
	{id: "auth/login/sent"},
	{id: "auth/login/requested"},
	{id: "auth/login/unknown-with-admin", linkRequests: 1},
	{id: "auth/login/unknown-no-admin"},
	{id: "auth/login/rate-limited"},
	{id: "auth/login/invalid-address", linkRequests: 1},
	{id: "auth/login/too-large"},
	{id: "auth/login/malformed"},
	{id: "auth/login/failed", linkRequests: 1},
	{id: "auth/login/cross-origin"},
	{id: "auth/login/network-failure"},
	{id: "auth/login/single-outcome"},
	{id: "auth/login/inherited-outcome"},
	{id: "auth/login/non-json-5xx"},
	{id: "auth/login/repeat-outcome"},
	{id: "auth/login/busy-focus"},
	{id: "auth/login/different-address-focus"},
	{id: "auth/interstitial/token-order", consumptions: 1},
	{id: "auth/interstitial/query-token-ignored"},
	{id: "auth/interstitial/empty-fragment-token"},
	{id: "auth/interstitial/both-tokens"},
	{id: "auth/interstitial/second-link"},
	{id: "auth/interstitial/late-answer"},
	{id: "auth/interstitial/signed-in", consumptions: 1},
	{id: "auth/interstitial/refused-reload"},
	{id: "auth/interstitial/refused-reload/fragment"},
	{id: "auth/interstitial/refused"},
	{id: "auth/interstitial/rate-limited"},
	{id: "auth/interstitial/too-large"},
	{id: "auth/interstitial/malformed"},
	{id: "auth/interstitial/failed"},
	{id: "members/add-member", consumptions: 1},
	{id: "members/non-admin", consumptions: 1},
	// Every row from here to the end of this list shares one signed-in
	// admin session, established once by `establishSession` and reused
	// by cookie across every context; the one consumption it spends is
	// declared on the first of these rows. Sign-out clears the cookie in
	// its own context only and revokes nothing, so the rows after it
	// still hold a live session.
	{id: "component/focus/members/label", consumptions: 1},
	{id: "component/focus/members/label-night"},
	{id: "component/focus/members/system-light"},
	{id: "component/focus/members/system-dark"},
	{id: "header/contrast/label"},
	{id: "header/contrast/label-night"},
	{id: "header/ruling-4"},
	{id: "layout/content-measure"},
	{id: "header/wordmark-clearance"},
	{id: "header/wordmark-phone"},
	{id: "members/list-rows"},
	{id: "members/unreachable"},
	{id: "members/malformed-roster/empty-object"},
	{id: "members/malformed-roster/null-members"},
	{id: "component/typography-ladder"},
	{id: "header/theme/light"},
	{id: "header/theme/dark"},
	{id: "header/theme/device"},
	{id: "header/structure"},
	{id: "header/places/label"},
	{id: "header/places/label-night"},
	{id: "header/focus/label"},
	{id: "header/focus/label-night"},
	{id: "header/sign-out-contrast/label"},
	{id: "header/sign-out-contrast/label-night"},
	{id: "members/inherited-outcome"},
	{id: "members/refusal/forbidden"},
	{id: "members/refusal/busy"},
	{id: "members/refusal/last-admin-remove"},
	{id: "members/refusal/last-admin-demote"},
	{id: "members/refusal/reauthentication-required"},
	{id: "members/signed-out-write"},
	{id: "members/add-refusal-focus/duplicate_address"},
	{id: "members/add-refusal-focus/invalid_address"},
	{id: "members/add-refusal-focus/blank_display_name"},
	{id: "members/add-refusal-focus/invalid_display_name"},
	{id: "members/add-refusal-focus/missing_username"},
	{id: "members/add-refusal-focus/invalid_username"},
	{id: "members/add-refusal-focus/duplicate_username"},
	{id: "members/confirm-step"},
	{id: "members/dialog-frame"},
	{id: "members/remove"},
	{id: "members/reauthenticate-retry"},
	{id: "members/last-admin"},
	{id: "settings/keys"},
	{id: "settings/restart-value"},
	{id: "settings/from-members"},
	{id: "settings/environment-set"},
	{id: "settings/invalid-value"},
	{id: "settings/reauthenticate-write"},
	{id: "settings/switch"},
	{id: "header/sign-out/in-flight"},
	{id: "header/sign-out/signed-out"},
	{id: "header/sign-out/network-failure"},
	{id: "header/sign-out/cross-origin"},
	{id: "header/sign-out/not-ok"},
	{id: "header/sign-out/not-found"},
	{id: "harness/settle-guard"},
	{id: "auth/interstitial/continue", consumptions: 1},
	{id: "auth/open/new-tab", linkRequests: 1, consumptions: 1},
	{id: "header/wordmark-target"},
}

// renderedCaptureWidths are W4.1's five CSS-pixel widths the capture
// matrix renders every state at.
var renderedCaptureWidths = []int{320, 390, 768, 1440, 2560}

// renderedCaptureSchemes are the two emulated color-scheme preferences
// the capture matrix renders every state under.
var renderedCaptureSchemes = []string{"light", "dark"}

// renderedCaptureStates is every state the capture matrix renders: the
// shared states below, then each page's own from its own row file, in
// the order web/scripts/rendered/run.ts renders them.
var renderedCaptureStates = slices.Concat(
	renderedBaseCaptureStates,
	renderedUploadCaptures,
	renderedCoversCaptures,
	renderedPicturesCaptures,
	renderedSetupCaptures,
)

// renderedBaseCaptureStates are the capture matrix's twenty-two shared
// page states, as Go literals.
var renderedBaseCaptureStates = []renderedCaptureState{
	{id: "login/empty"},
	{id: "login/sent"},
	{id: "login/unknown-with-admin", linkRequests: 1},
	{id: "login/failed", linkRequests: 1},
	{id: "login/rate-limited"},
	{id: "login/malformed"},
	{id: "login/network-failure"},
	{id: "interstitial/ready"},
	{id: "interstitial/refused"},
	{id: "interstitial/signed-in", consumptions: 1},
	{id: "members/populated", consumptions: 1},
	{id: "members/empty", consumptions: 1},
	{id: "members/network-failure", consumptions: 1},
	{id: "members/added", consumptions: 1},
	{id: "members/duplicate-address", consumptions: 1},
	{id: "members/non-admin", consumptions: 1},
	{id: "members/confirm", consumptions: 1},
	{id: "settings/loaded", consumptions: 1},
	{id: "settings/invalid-value", consumptions: 1},
	{id: "settings/reauthenticate", consumptions: 1},
	{id: "settings/switch", consumptions: 1},
	{id: "error/not-found"},
}

// captureRowsFor expands states over every capture width and scheme
// into their manifest rows, "capture/<state>/<width>/<scheme>", each
// state's spend on its first-width rows, where the script stands the
// state up for each scheme.
func captureRowsFor(states []renderedCaptureState) []renderedRow {
	rows := make([]renderedRow, 0, len(states)*len(renderedCaptureWidths)*len(renderedCaptureSchemes))
	for _, s := range states {
		for i, w := range renderedCaptureWidths {
			for _, scheme := range renderedCaptureSchemes {
				row := renderedRow{id: fmt.Sprintf("capture/%s/%d/%s", s.id, w, scheme)}
				if i == 0 {
					row.linkRequests = s.linkRequests
					row.consumptions = s.consumptions
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// reportedRow is one JSON line the script writes to stdout. The two
// results are pointers so a line that omits one is told apart from a
// line reporting false.
type reportedRow struct {
	ID       string `json:"id"`
	Fixture  *bool  `json:"fixture"`
	Property *bool  `json:"property"`
	Detail   string `json:"detail"`
}

// A loggedRequest is one request the fixture server received, as the
// script reads it back from the request log.
type loggedRequest struct {
	Method  string      `json:"method"`
	Path    string      `json:"path"`
	Query   string      `json:"query"`
	Headers http.Header `json:"headers"`
}

// requestLog records every request reaching the fixture server's
// listener, including any outside the owned prefix, and serves the
// record as JSON. A browser fetches some resources (a favicon, for
// one) without Playwright's request events ever seeing them, so the
// server's own record is the only complete one. The shell itself
// gains no route for it: the log is served from a second listener.
type requestLog struct {
	mu      sync.Mutex
	records []loggedRequest
}

func (l *requestLog) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.records = append(l.records, loggedRequest{
			Method:  r.Method,
			Path:    r.URL.Path,
			Query:   r.URL.RawQuery,
			Headers: r.Header.Clone(),
		})
		l.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func (l *requestLog) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	l.mu.Lock()
	body, err := json.Marshal(l.records)
	l.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// snapshot returns a copy of every record l holds so far.
func (l *requestLog) snapshot() []loggedRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.records)
}

// The fixture roster's own addresses and display names, and the site
// name the login heading and title rows read back. The site name and
// the admin's display name each carry `"`, `<`, or `&` (universal at
// `example.test` scope), so a page that rendered either with
// `{@html}` would leave a stray element behind rather than the
// literal text a rendered row asserts.
const renderedSiteName = `Fixture "Site" <Name> & Co`

// renderedFreeSpaceFloor is DUBPLATE_INTAKE_FREE_SPACE_FLOOR's lowest
// allowed value, 1 GiB. The test server stages uploads under TMPDIR,
// often a tmpfs with a few GB free, where the 5 GiB default refuses
// every upload as no_space and fails each row that sends one.
const renderedFreeSpaceFloor = "1073741824"

// renderedEnviron is the fixture environment: a temporary state
// directory holding a store with the two fixture members at
// example.test, the albums the admin added, and the admin's one
// playlist, the fixed test secrets, publicURL as the server's own
// origin, an SMTP port nothing listens on, the kind unknown-address
// answer, the non-default prefix, and the fixture's four rate limits.
// The store exists, with all of that seeded, before any server opens it.
func renderedEnviron(t *testing.T, publicURL string) []string {
	t.Helper()
	environ := serveAuthEnviron(t)
	stateDir := environValue(environ, "DUBPLATE_STATE_DIR")
	seedBackupStore(t, stateDir)
	seedRenderedMembers(t, stateDir)
	seedRenderedAlbums(t, stateDir)
	seedRenderedPlaylist(t, stateDir)
	for name, value := range map[string]string{
		"DUBPLATE_PUBLIC_URL":                                    publicURL,
		"DUBPLATE_SMTP_HOST":                                     "127.0.0.1",
		"DUBPLATE_SMTP_PORT":                                     strconv.Itoa(closedPort(t)),
		"DUBPLATE_UNKNOWN_ADDRESS_ANSWER":                        "kind",
		"DUBPLATE_SERVE_PREFIX":                                  renderedPrefix,
		"DUBPLATE_SITE_NAME":                                     renderedSiteName,
		"DUBPLATE_INTAKE_FREE_SPACE_FLOOR":                       renderedFreeSpaceFloor,
		"DUBPLATE_LINK_REQUESTS_PER_ADDRESS_PER_HOUR":            strconv.Itoa(renderedLinkRequestsPerAddress),
		"DUBPLATE_LINK_REQUESTS_PER_CLIENT_PER_HOUR":             strconv.Itoa(renderedLinkRequestsPerClient),
		"DUBPLATE_LINK_CONSUMPTION_ATTEMPTS_PER_CLIENT_PER_HOUR": strconv.Itoa(renderedConsumptionAttemptsPerClient),
		"DUBPLATE_LINK_MAIL_CEILING_PER_HOUR":                    strconv.Itoa(renderedLinkMailCeiling),
		"DUBPLATE_MAGIC_LINK_EXPIRY":                             renderedMagicLinkExpiry.String(),
	} {
		environ = replaceKey(environ, name, value)
	}
	return environ
}

// A renderedSettingKey is one key the production registry holds, as the
// settings page's rows read it back: its key, its description, and its
// sensitivity's wire name.
type renderedSettingKey struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Sensitivity string `json:"sensitivity"`
}

// renderedSettingKeys lists every key the production registry holds,
// read from the registry's own families rather than from the admin API
// the page reads, so a key the API dropped fails the settings row. Each
// key appears once, ordered by name.
func renderedSettingKeys(t *testing.T) string {
	t.Helper()
	sensitivity := func(s config.Sensitivity) string {
		if s == config.Sensitive {
			return "sensitive"
		}
		return "not_sensitive"
	}
	byKey := map[string]renderedSettingKey{}
	add := func(key, description string, s config.Sensitivity) {
		byKey[key] = renderedSettingKey{Key: key, Description: description, Sensitivity: sensitivity(s)}
	}
	reg := productionRegistry()
	for _, s := range reg.Settings() {
		add(s.Key, s.Description, s.Sensitivity)
	}
	for _, w := range reg.WallRows() {
		add(w.Key, w.Description, w.Sensitivity)
	}
	for _, src := range reg.IdentitySources() {
		for _, k := range slices.Concat(src.Required, src.Optional) {
			add(k.Key, k.Description, k.Sensitivity)
		}
	}
	for _, class := range reg.IntegrationClasses() {
		for _, k := range slices.Concat([]config.KeyDecl{class.Flag}, class.Required) {
			add(k.Key, k.Description, k.Sensitivity)
		}
	}
	for _, th := range reg.Thresholds() {
		add(th.Key, th.Description, th.Sensitivity)
	}
	keys := make([]renderedSettingKey, 0, len(byKey))
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		keys = append(keys, byKey[key])
	}
	out, err := json.Marshal(keys)
	if err != nil {
		t.Fatalf("encode the setting keys: %v", err)
	}
	return string(out)
}

// closedPort returns a loopback TCP port that refuses every connection
// until t ends. The port stays bound to a socket that never listens: a
// released port could go to another process whose listener says nothing,
// and the mailer would wait on it past the time a row allows. The socket
// leaves SO_REUSEADDR unset, since a second bind succeeds only when both
// sockets set it.
func closedPort(t *testing.T) int {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open the closed port's socket: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatalf("bind the closed port: %v", err)
	}
	addr, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatalf("read the closed port: %v", err)
	}
	bound, ok := addr.(*syscall.SockaddrInet4)
	if !ok {
		t.Fatalf("an IPv4 socket's address is a %T", addr)
	}
	return bound.Port
}

// startRenderedServer builds the real serve shell through
// [newServeShell] on the fixture environment and serves it on a
// loopback port, every request recorded in the returned log. It
// returns the environment too, so a caller reads the configuration
// the shell was actually built from. The scheme is http or https, and
// https serves httptest's certificate, which only srv.Client trusts.
func startRenderedServer(t *testing.T, scheme string) (*httptest.Server, *requestLog, []string) {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	environ := renderedEnviron(t, scheme+"://"+srv.Listener.Addr().String())
	shell, err := buildServeShellWithLogger(t, environ, discardTestLogger())
	if err != nil {
		t.Fatalf("newServeShell: %v", err)
	}
	log := &requestLog{}
	srv.Config.Handler = log.wrap(shell.Handler())
	if scheme == "https" {
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	return srv, log, environ
}

// startFixtureServer builds the real serve shell through
// [newServeShell] on renderedEnviron with overrides applied over it,
// and serves it on its own loopback port. It is the harness's own
// mechanism, reused for G7's branding and operator fixtures
// (R-5ciii8), which need a differently configured server than
// [startRenderedServer]'s.
func startFixtureServer(t *testing.T, overrides map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	environ := renderedEnviron(t, "http://"+srv.Listener.Addr().String())
	for name, value := range overrides {
		environ = replaceKey(environ, name, value)
	}
	shell, err := buildServeShellWithLogger(t, environ, discardTestLogger())
	if err != nil {
		t.Fatalf("newServeShell: %v", err)
	}
	srv.Config.Handler = shell.Handler()
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// startBrandingServer serves the fixture environment with
// DUBPLATE_BRANDING declaring renderedBrandingPrimary: G7's
// with-branding fixture.
func startBrandingServer(t *testing.T) *httptest.Server {
	t.Helper()
	return startFixtureServer(t, map[string]string{
		"DUBPLATE_BRANDING": "--color-primary: " + renderedBrandingPrimary,
	})
}

// startOperatorServer serves the fixture environment with the same
// branding as [startBrandingServer] plus an operator CSS file
// declaring renderedOperatorPrimary for the same name: G7's operator
// fixture, which proves tier 3 wins over tier 2 (R4.1).
func startOperatorServer(t *testing.T) *httptest.Server {
	t.Helper()
	path := writeOperatorCSS(t, fmt.Appendf(nil, ":root {\n\t--color-primary: %s;\n}\n", renderedOperatorPrimary))
	return startFixtureServer(t, map[string]string{
		"DUBPLATE_BRANDING":          "--color-primary: " + renderedBrandingPrimary,
		"DUBPLATE_OPERATOR_CSS_FILE": path,
	})
}

// checkRateBudget fails t unless manifest's total link requests and
// consumptions stay below the limits the shell's seed left in force.
// Every row's requests are counted against the per-address
// limit, the case where they all name one address.
func checkRateBudget(t *testing.T, environ []string, manifest []renderedRow) {
	t.Helper()
	var limits auth.Limits
	err := withStoreAccessor(t.Context(), environ, func(acc *settings.Accessor) error {
		var err error
		limits, err = auth.ReadLimits(t.Context(), acc)
		return err
	})
	if err != nil {
		t.Fatalf("read the rate limits: %v", err)
	}
	var requests, consumptions int
	for _, row := range manifest {
		requests += row.linkRequests
		consumptions += row.consumptions
	}
	t.Logf("rate budget: %d link requests (limits: %d per address, %d per client, %d mail), %d consumptions (limit %d per client)",
		requests, limits.LinkRequestsPerAddress, limits.LinkRequestsPerClient, limits.LinkMailCeiling,
		consumptions, limits.ConsumptionAttemptsPerClient)
	for _, limit := range []struct {
		name         string
		spend, limit int
	}{
		{"link requests per address", requests, limits.LinkRequestsPerAddress},
		{"link requests per client", requests, limits.LinkRequestsPerClient},
		{"link mail", requests, limits.LinkMailCeiling},
		{"consumption attempts per client", consumptions, limits.ConsumptionAttemptsPerClient},
	} {
		if limit.spend >= limit.limit {
			t.Fatalf("the manifest spends %d %s, at or over the fixture's limit of %d", limit.spend, limit.name, limit.limit)
		}
	}
}

// mintRenderedLink mints one magic link for address against environ's
// own link secret and expiry (`auth.MintLink`), so the
// rendered leg's ordering and `signed_in` rows spend real, single-use
// links rather than a value neither `auth.VerifyLink` nor the roster
// would accept.
func mintRenderedLink(t *testing.T, environ []string, address string) string {
	t.Helper()
	link, err := mintLinkFor(t.Context(), environ, address, id.ID{})
	if err != nil {
		t.Fatalf("mintLinkFor: %v", err)
	}
	return link
}

// mintLinkFor mints one magic link for address, carrying open, against environ's own
// link secret and the expiry the shell's seed left in force
// (`auth.MintLink`): the shared mechanism behind both
// [mintRenderedLink] and [mintServer].
func mintLinkFor(ctx context.Context, environ []string, address string, open id.ID) (string, error) {
	var expiry time.Duration
	err := withStoreAccessor(ctx, environ, func(acc *settings.Accessor) error {
		var err error
		expiry, err = acc.Duration(ctx, registeredSetting("DUBPLATE_MAGIC_LINK_EXPIRY"))
		return err
	})
	if err != nil {
		return "", fmt.Errorf("read the link expiry: %w", err)
	}
	secret := []byte(environValue(environ, "DUBPLATE_MAGIC_LINK_SECRET"))
	token, _, err := auth.MintLink(secret, address, open, time.Now(), expiry)
	if err != nil {
		return "", fmt.Errorf("auth.MintLink: %w", err)
	}
	link, err := url.JoinPath(environValue(environ, "DUBPLATE_PUBLIC_URL"), renderedPrefix, "login/link")
	if err != nil {
		return "", fmt.Errorf("join the link path: %w", err)
	}
	// The mailed form (record 0082): the token rides in the fragment.
	return link + "#t=" + url.QueryEscape(token), nil
}

// mintRequest is the capture matrix's own request shape to [mintServer]:
// which fixture address to mint a fresh, single-use link for, and the
// submission id it carries, if any.
type mintRequest struct {
	Kind string `json:"kind"`
	Open id.ID  `json:"open"`
}

// mintResponse is [mintServer]'s answer: one freshly minted link.
type mintResponse struct {
	URL string `json:"url"`
}

// mintServer answers a freshly minted magic link for the fixture admin
// or member address, one per POST, through [mintLinkFor]: the capture
// matrix's on-demand source for the twenty-two links its eleven signed-in
// states spend (one per state and scheme, since each scheme's context
// signs in once for its five widths), rather than twenty-two environment
// variables. It is its own
// loopback listener, mounting no path on the fixture server's own
// handler, so it adds no bypass to any production path.
type mintServer struct {
	environ []string
}

func (m *mintServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !requirePOST(w, r) {
		return
	}
	var req mintRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var address string
	switch req.Kind {
	case "admin":
		address = renderedAdminAddress
	case "member":
		address = renderedMemberAddress
	default:
		http.Error(w, "unknown address kind "+req.Kind, http.StatusBadRequest)
		return
	}
	link, err := mintLinkFor(r.Context(), m.environ, address, req.Open)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(mintResponse{URL: link})
}

// countLogged reports how many records in records are a POST to a
// path ending in suffix (the owned prefix's own subtree name).
func countLogged(records []loggedRequest, suffix string) int {
	n := 0
	for _, r := range records {
		if r.Method == http.MethodPost && strings.HasSuffix(r.Path, suffix) {
			n++
		}
	}
	return n
}

// checkSpendReconciliation fails t, naming both counts, unless the
// manifest's declared link-request and consumption totals equal what
// the fixture server's own request log recorded, and unless both
// totals are nonzero: each half has rows that always spend both,
// so a manifest whose counts were dropped cannot pass by also logging
// nothing.
func checkSpendReconciliation(t *testing.T, log *requestLog, manifest []renderedRow) {
	t.Helper()
	var declaredRequests, declaredConsumptions int
	for _, row := range manifest {
		declaredRequests += row.linkRequests
		declaredConsumptions += row.consumptions
	}
	records := log.snapshot()
	loggedRequests := countLogged(records, "/request-link")
	loggedConsumptions := countLogged(records, "/consume-link")
	if declaredRequests == 0 {
		t.Errorf("the manifest declares 0 link requests; the live rows always spend at least one")
	}
	if declaredConsumptions == 0 {
		t.Errorf("the manifest declares 0 consumptions; the live rows always spend at least one")
	}
	if declaredRequests != loggedRequests {
		t.Errorf("the manifest declares %d request-link POSTs, the log shows %d", declaredRequests, loggedRequests)
	}
	if declaredConsumptions != loggedConsumptions {
		t.Errorf("the manifest declares %d consume-link POSTs, the log shows %d", declaredConsumptions, loggedConsumptions)
	}
	t.Logf("spend reconciliation: the log shows %d request-link POSTs and %d consume-link POSTs", loggedRequests, loggedConsumptions)
}

// checkServedVersion fails t unless the server's _app/version.json is
// byte-identical to the one on disk under webDir's build, so a binary
// embedding a stale bundle cannot pass the leg.
func checkServedVersion(t *testing.T, client *http.Client, base, webDir string) {
	t.Helper()
	built, err := os.ReadFile(filepath.Join(webDir, "build", "_app", "version.json"))
	if err != nil {
		t.Fatalf("read the built version.json: %v", err)
	}
	resp, err := client.Get(base + "_app/version.json")
	if err != nil {
		t.Fatalf("the server does not answer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	served, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the served version.json: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the served version.json answered %d", resp.StatusCode)
	}
	if !bytes.Equal(served, built) {
		t.Fatalf("the served version.json %q differs from the build's %q; the binary embeds a stale bundle", served, built)
	}
}

// scriptEnvNames are the only parent variables the browser script
// inherits: what Node and Playwright need to find themselves, their
// browser cache, and a temporary directory. The test's own
// environment can hold workstation secrets, and nothing in the
// script needs them.
var scriptEnvNames = []string{
	"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "TZ",
	"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR",
	"PLAYWRIGHT_BROWSERS_PATH",
}

// scriptEnviron is the parent environment filtered to scriptEnvNames.
func scriptEnviron() []string {
	var env []string
	for _, name := range scriptEnvNames {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// runRenderedScript runs the browser script under webDir with env,
// returning its stdout and stderr and its exit error.
func runRenderedScript(ctx context.Context, webDir string, env []string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, renderedScriptTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "scripts/rendered/run.ts")
	cmd.Dir = webDir
	cmd.Env = env
	cmd.WaitDelay = 10 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// captureContextsPrefix opens the one stderr line on which the script
// reports how many browser contexts its capture matrix opened.
const captureContextsPrefix = "capture contexts:"

// parseCaptureContexts finds the script's capture-contexts line in
// stderr, which carries other output too, and returns its count. A
// missing line, a second one, and a count that is not a decimal
// integer are each an error.
func parseCaptureContexts(stderr []byte) (int, error) {
	var values []string
	for line := range strings.Lines(string(stderr)) {
		if value, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), captureContextsPrefix); ok {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return 0, fmt.Errorf("the script printed no %q line", captureContextsPrefix)
	}
	if len(values) > 1 {
		return 0, fmt.Errorf("the script printed its %q line %d times", captureContextsPrefix, len(values))
	}
	digits, ok := strings.CutPrefix(values[0], " ")
	n, err := strconv.Atoi(digits)
	if !ok || err != nil {
		return 0, fmt.Errorf("malformed line %q", captureContextsPrefix+values[0])
	}
	return n, nil
}

func TestParseCaptureContexts(t *testing.T) {
	tests := []struct {
		name    string
		stderr  string
		want    int
		wantErr string
	}{
		{"one line among others", "launch\ncapture contexts: 38\nrows: 95\n", 38, ""},
		{"absent", "launch\nrows: 95\n", 0, "no \"capture contexts:\" line"},
		{"twice", "capture contexts: 38\ncapture contexts: 38\n", 0, "2 times"},
		{"not a number", "capture contexts: many\n", 0, "malformed line"},
		{"no space after the colon", "capture contexts:38\n", 0, "malformed line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseCaptureContexts([]byte(tt.stderr))
			if tt.wantErr == "" {
				if err != nil || got != tt.want {
					t.Errorf("parseCaptureContexts = %d, %v; want %d, nil", got, err, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("parseCaptureContexts error = %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

// parseRows decodes the script's stdout, one row per line. A line that
// is not a row object, a row with no ID, and a second report of one ID
// are each a problem.
func parseRows(stdout []byte) (map[string]reportedRow, []string) {
	rows := make(map[string]reportedRow)
	var problems []string
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		var row reportedRow
		if err := dec.Decode(&row); err != nil {
			problems = append(problems, "the script wrote a line that is not a row: "+line)
			continue
		}
		if row.ID == "" {
			problems = append(problems, "the script reported a row with no ID: "+line)
			continue
		}
		if _, dup := rows[row.ID]; dup {
			problems = append(problems, "the script reported row "+row.ID+" twice")
			continue
		}
		rows[row.ID] = row
	}
	if err := sc.Err(); err != nil {
		problems = append(problems, "read the script's stdout: "+err.Error())
	}
	return rows, problems
}

// judgeRows holds the script's stdout to manifest, one subtest per row. It
// fails t on a row the script never reports, a row it reports that
// manifest does not hold, a row reported without its fixture-state result,
// and a failed row.
func judgeRows(t *testing.T, stdout []byte, manifest []renderedRow) {
	t.Helper()
	rows, problems := parseRows(stdout)
	for _, p := range problems {
		t.Error(p)
	}
	for id := range rows {
		if !slices.ContainsFunc(manifest, func(r renderedRow) bool { return r.id == id }) {
			t.Errorf("the script reported row %q, which the manifest does not hold", id)
		}
	}
	for _, want := range manifest {
		t.Run(want.id, func(t *testing.T) {
			row, ok := rows[want.id]
			switch {
			case !ok:
				t.Fatalf("the script never reported row %q", want.id)
			case row.Fixture == nil:
				t.Fatalf("row %q was reported without its fixture-state result: %s", want.id, row.Detail)
			case !*row.Fixture:
				t.Fatalf("row %q could not stand up its fixture state: %s", want.id, row.Detail)
			case row.Property == nil || !*row.Property:
				t.Fatalf("row %q failed: %s", want.id, row.Detail)
			}
			t.Log(row.Detail)
		})
	}
}

// A renderedRun is one run of the browser script against its own fixture
// server: the real serve shell on a loopback port, holding its own rate
// limits and request log, and the environment that points the script at it.
type renderedRun struct {
	webDir  string
	log     *requestLog
	environ []string
	env     []string
}

// startRenderedRun stands up the fixture server for the run that selector,
// a DUBPLATE_RENDERED_PART or DUBPLATE_RENDERED_ONLY entry, names, served
// over scheme.
func startRenderedRun(t *testing.T, scheme, selector string) *renderedRun {
	t.Helper()
	webDir, err := filepath.Abs(filepath.Join("..", "..", "web"))
	if err != nil {
		t.Fatalf("resolve web/: %v", err)
	}
	srv, log, environ := startRenderedServer(t, scheme)
	logSrv := httptest.NewServer(log)
	t.Cleanup(logSrv.Close)
	base := srv.URL + renderedPrefix + "/"
	checkServedVersion(t, srv.Client(), base, webDir)

	mintSrv := httptest.NewServer(&mintServer{environ: environ})
	t.Cleanup(mintSrv.Close)
	resetSrv := httptest.NewServer(&rosterResetServer{stateDir: environValue(environ, "DUBPLATE_STATE_DIR")})
	t.Cleanup(resetSrv.Close)

	return &renderedRun{
		webDir:  webDir,
		log:     log,
		environ: environ,
		env: append(scriptEnviron(),
			selector,
			"DUBPLATE_RENDERED_BASE_URL="+base,
			"DUBPLATE_RENDERED_REQUEST_LOG="+logSrv.URL,
			"DUBPLATE_RENDERED_SITE_NAME="+renderedSiteName,
			"DUBPLATE_RENDERED_ADMIN_DISPLAY_NAME="+renderedAdminDisplayName,
			"DUBPLATE_RENDERED_CAPTURE_MINT_URL="+mintSrv.URL,
			"DUBPLATE_RENDERED_CAPTURE_ROSTER_RESET_URL="+resetSrv.URL,
		),
	}
}

// script runs the browser script and returns both its streams, failing t
// if it exits nonzero.
func (r *renderedRun) script(t *testing.T) (stdout, stderr []byte) {
	t.Helper()
	stdout, stderr, err := runRenderedScript(t.Context(), r.webDir, r.env)
	if err != nil {
		t.Errorf("the browser script exited: %v\n%s", err, stderr)
	}
	return stdout, stderr
}

// checkCaptureContexts fails t unless the script's stderr says it opened
// one browser context per state and scheme.
func checkCaptureContexts(t *testing.T, stderr []byte, states []renderedCaptureState) {
	t.Helper()
	want := len(states) * len(renderedCaptureSchemes)
	if n, err := parseCaptureContexts(stderr); err != nil {
		t.Errorf("capture contexts: %v", err)
	} else if n != want {
		t.Errorf("the capture matrix opened %d browser contexts, want %d", n, want)
	}
}

// runRenderedAlone runs one page module's rows and its capture states, if
// it has any, on the fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=only. It fails t on a row the script never
// reports, a row it reports that neither rows nor captures holds, and a
// failed row.
func runRenderedAlone(t *testing.T, only string, rows []renderedRow, captures ...renderedCaptureState) {
	t.Helper()
	run := startRenderedRun(t, "http", "DUBPLATE_RENDERED_ONLY="+only)
	stdout, stderr := run.script(t)
	checkCaptureContexts(t, stderr, captures)
	judgeRows(t, stdout, slices.Concat(rows, captureRowsFor(captures)))
}

// startRenderedHalf stands up the server for the half of the rendered leg
// that DUBPLATE_RENDERED_PART calls part, and fails t if manifest's spend
// does not fit that server's rate limits.
func startRenderedHalf(t *testing.T, part string, manifest []renderedRow) *renderedRun {
	t.Helper()
	if renderedScriptTimeout >= renderedMagicLinkExpiry {
		t.Fatalf("renderedScriptTimeout %v is not below renderedMagicLinkExpiry %v; a late row would meet an expired link", renderedScriptTimeout, renderedMagicLinkExpiry)
	}
	half := startRenderedRun(t, "http", "DUBPLATE_RENDERED_PART="+part)
	checkRateBudget(t, half.environ, manifest)
	return half
}

// judgeHalf runs the browser script over half, holds the spend and every
// row to manifest, and returns the script's stderr.
func judgeHalf(t *testing.T, half *renderedRun, manifest []renderedRow) []byte {
	t.Helper()
	stdout, stderr := half.script(t)
	checkSpendReconciliation(t, half.log, manifest)
	t.Logf("manifest: %d rows", len(manifest))
	judgeRows(t, stdout, manifest)
	return stderr
}

// TestRendered is the half of the rendered leg that holds every row but
// the capture matrix's: the real serve shell, and Playwright's own
// Chromium driven against it by web/scripts/rendered/run.ts. Like
// [TestRenderedCaptures], it runs only under the rendered build tag, from
// the Makefile's web-rendered target, which also fails unless each test's
// own pass event appears in its go test -json stream.
func TestRendered(t *testing.T) {
	half := startRenderedHalf(t, "rows", renderedManifest)
	brandingSrv := startBrandingServer(t)
	operatorSrv := startOperatorServer(t)

	// The token-ordering row and the state-table's own `signed_in` row
	// each spend one real, single-use link, so each gets its own:
	// reusing one would leave a later row consuming an already-spent
	// link.
	loginLinkOrdering := mintRenderedLink(t, half.environ, renderedAdminAddress)
	loginLinkSignedIn := mintRenderedLink(t, half.environ, renderedAdminAddress)

	// The add-member row signs the fixture admin in once; the non-admin
	// row signs the fixture member in once. Each spends its own minted
	// link, single-use like every other consumption row's.
	membersAddLink := mintRenderedLink(t, half.environ, renderedAdminAddress)
	membersNonAdminLink := mintRenderedLink(t, half.environ, renderedMemberAddress)

	// The header's own rows sign in once and reuse the session cookie
	// across every context they open, so this is the only link they
	// spend.
	membersHeaderLink := mintRenderedLink(t, half.environ, renderedAdminAddress)

	half.env = append(half.env,
		"DUBPLATE_RENDERED_BRANDING_BASE_URL="+brandingSrv.URL+renderedPrefix+"/",
		"DUBPLATE_RENDERED_OPERATOR_BASE_URL="+operatorSrv.URL+renderedPrefix+"/",
		"DUBPLATE_RENDERED_BRANDING_PRIMARY="+renderedBrandingPrimary,
		"DUBPLATE_RENDERED_OPERATOR_PRIMARY="+renderedOperatorPrimary,
		"DUBPLATE_RENDERED_LOGIN_LINK_ORDERING="+loginLinkOrdering,
		"DUBPLATE_RENDERED_LOGIN_LINK_SIGNED_IN="+loginLinkSignedIn,
		"DUBPLATE_RENDERED_MEMBERS_ADD_LINK="+membersAddLink,
		"DUBPLATE_RENDERED_MEMBERS_NON_ADMIN_LINK="+membersNonAdminLink,
		"DUBPLATE_RENDERED_MEMBERS_HEADER_LINK="+membersHeaderLink,
		"DUBPLATE_RENDERED_SETTING_KEYS="+renderedSettingKeys(t),
	)
	judgeHalf(t, half, renderedManifest)

	// The add-member row's write reaches the users table, proving the
	// POST the script drove was the real roster API, not a fulfilled
	// route.
	t.Run("members/users-table", func(t *testing.T) {
		got := userAddresses(t, environValue(half.environ, "DUBPLATE_STATE_DIR"))
		if !slices.Contains(got, renderedNewMemberAddress) {
			t.Fatalf("the users table does not carry the added address %q: %v", renderedNewMemberAddress, got)
		}
	})

	t.Run("refusal/missing-browser", func(t *testing.T) {
		checkMissingBrowserRefused(t, half.webDir, half.env, renderedInstallHint)
	})
}

// checkMissingBrowserRefused fails unless the script, run with env and no
// browser in Playwright's cache, exits nonzero and names hint. A missing
// browser must fail the leg, never skip it. An empty browsers path takes
// the same registry lookup a cleared cache or a Playwright bump takes.
func checkMissingBrowserRefused(t *testing.T, webDir string, env []string, hint string) {
	t.Helper()
	missing := slices.Concat(env, []string{"PLAYWRIGHT_BROWSERS_PATH=" + t.TempDir()})
	_, stderr, err := runRenderedScript(t.Context(), webDir, missing)
	if exitErr, ok := errors.AsType[*exec.ExitError](err); !ok || exitErr.ExitCode() == 0 {
		t.Fatalf("with no browser installed the script exited %v, want a nonzero exit", err)
	}
	if !strings.Contains(string(stderr), hint) {
		t.Fatalf("with no browser installed the script's stderr does not name %q:\n%s", hint, stderr)
	}
}

// TestRenderedCaptures is the rendered leg's other half: the capture
// matrix, and the text field heights measured while it renders. It has its
// own server, so its sign-ins count against no limit TestRendered's do.
func TestRenderedCaptures(t *testing.T) {
	manifest := renderedCaptureManifest()
	half := startRenderedHalf(t, "captures", manifest)

	// The matrix's "ready" state is never consumed (its screenshot shows
	// the interstitial before the click), so its two contexts (light and
	// dark) share one minted link.
	half.env = append(half.env,
		"DUBPLATE_RENDERED_CAPTURE_INTERSTITIAL_READY_LINK="+mintRenderedLink(t, half.environ, renderedAdminAddress))
	stderr := judgeHalf(t, half, manifest)
	checkCaptureContexts(t, stderr, renderedCaptureStates)
}
