package webapp

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNotFoundCopyMatchesDeck proves each not-found string is the line
// the web app's deck holds under its name, so the served 404 and the
// client router's not-found page cannot drift apart. The deck's source
// is read as text, the way the deck gate reads the Go sources.
func TestNotFoundCopyMatchesDeck(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "lib", "copy", "deck.ts"))
	if err != nil {
		t.Fatalf("read the deck: %v", err)
	}
	deck := string(src)
	for name, line := range map[string]string{
		"notFound: ":           notFoundTitle,
		"NOT_FOUND_BODY = ":    notFoundBody,
		"SIGN_IN_PAGE_LINK = ": notFoundSignIn,
	} {
		if want := name + "'" + line + "'"; !strings.Contains(deck, want) {
			t.Errorf("the deck holds no %s", want)
		}
	}
}

// notFoundFixture builds the not-found handler for prefix "/p" with two
// palettes, the site name carrying characters that must be escaped.
func notFoundFixture(t *testing.T) http.Handler {
	t.Helper()
	variants, err := notFoundDocument(notFoundConfig{
		prefix:    "/p",
		siteName:  `Group "A" <B> & C`,
		bundleCSS: []string{"./_app/immutable/assets/0.css"},
		variant: variantConfig{
			match:     "dubplate",
			palettes:  []string{"label", "label-night"},
			tierHrefs: tierHrefs("/p/", false),
		},
	})
	if err != nil {
		t.Fatalf("notFoundDocument: %v", err)
	}
	return notFoundHandler(variants, "label", slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// TestNotFoundHandler proves every method answers 404 with the one
// document, its title escaped, its links prefix-absolute, no script,
// and the theme cookie's variant when it names one.
func TestNotFoundHandler(t *testing.T) {
	h := notFoundFixture(t)
	var bodies []string
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/p/a/b/c", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", method, rec.Code)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'none'") {
			t.Errorf("%s: CSP = %q, want script-src 'none'", method, got)
		}
		bodies = append(bodies, rec.Body.String())
	}
	if bodies[0] != bodies[1] || bodies[0] != bodies[2] {
		t.Error("the methods answered different documents")
	}
	body := bodies[0]
	for _, want := range []string{
		"<!doctype html>",
		`<html lang="en" data-theme="dubplate-label">`,
		"<title>Page not found · Group &#34;A&#34; &lt;B&gt; &amp; C</title>",
		`<link href="/p/_app/immutable/assets/0.css" rel="stylesheet">`,
		`<link href="/p/branding.css" rel="stylesheet">`,
		`<h1 class="display page-title text-4xl">Page not found</h1>`,
		`<a href="/p/login" class="link link-primary">Go to the sign-in page</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<script") {
		t.Errorf("body carries a script:\n%s", body)
	}

	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/p/x", nil)
	r.AddCookie(&http.Cookie{Name: themeCookieName, Value: "label-night"})
	h.ServeHTTP(rec, r)
	if !strings.Contains(rec.Body.String(), `data-theme="dubplate-label-night"`) {
		t.Error("the theme cookie's variant was not served")
	}
}

// TestNotFoundDocument_RefusesUnusableCSS proves a build with no
// stylesheet to link, or one whose link is not relative to the build
// root, refuses rather than serving an unstyled 404.
func TestNotFoundDocument_RefusesUnusableCSS(t *testing.T) {
	for name, hrefs := range map[string][]string{
		"none":          nil,
		"absolute":      {"/_app/0.css"},
		"a level above": {"../_app/0.css"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := notFoundDocument(notFoundConfig{prefix: "/p", bundleCSS: hrefs, variant: variantConfig{match: "dubplate", palettes: []string{"label"}}})
			if err == nil {
				t.Fatal("notFoundDocument succeeded")
			}
		})
	}
}
