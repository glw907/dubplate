package webapp

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
)

// The not-found document's copy. Each is the string the web app's own
// deck holds under the name beside it (web/src/lib/copy/deck.ts), so the
// served 404 reads as the client router's not-found page does; a test
// fails when the two drift.
const (
	notFoundTitle  = "Page not found"           // TITLES.notFound
	notFoundBody   = "That page doesn’t exist." // NOT_FOUND_BODY
	notFoundSignIn = "Go to the sign-in page"   // SIGN_IN_PAGE_LINK
)

// notFoundCSP is the not-found document's policy: the documents'
// directives with no script at all, since the document runs none.
var notFoundCSP = strings.Join([]string{cspDefaultSrc, "script-src 'none'", cspStyleSrc, cspImgSrc, cspHardening}, "; ")

// notFoundConfig is what [notFoundDocument] builds the document from.
type notFoundConfig struct {
	prefix   string
	siteName string

	// bundleCSS are the build's own stylesheet links, as a prerendered
	// document at the build root writes them, relative to the prefix.
	bundleCSS []string

	// variant is every other value a document variant carries. Its
	// tierHrefs must be prefix-absolute.
	variant variantConfig
}

// notFoundDocument returns one rewritten not-found document per
// stampable palette, keyed as [buildDocumentVariants] keys them.
//
// The document is written here rather than taken from the build, which
// prerenders with ssr off and so holds no rendered markup: a build
// document served at an unmatched path would boot the client router
// there, and a path the router knows, such as an admin page a member
// was refused, would render that page. This document runs no script,
// and every link in it is prefix-absolute, so it renders the same at
// any depth under the prefix.
func notFoundDocument(cfg notFoundConfig) (map[string][]byte, error) {
	if len(cfg.bundleCSS) == 0 {
		return nil, errors.New("the not-found document has no bundle stylesheet to link")
	}
	title := notFoundTitle
	if cfg.siteName != "" {
		title += " · " + cfg.siteName
	}
	var raw bytes.Buffer
	raw.WriteString(`<!doctype html>` + "\n")
	fmt.Fprintf(&raw, `<html lang="en" data-theme="%s"><head>`, themePlaceholder)
	raw.WriteString(`<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`)
	raw.WriteString(`<meta name="color-scheme" content="light dark"><meta name="referrer" content="no-referrer">`)
	fmt.Fprintf(&raw, `<title>%s</title>`, html.EscapeString(title))
	for _, href := range cfg.bundleCSS {
		fmt.Fprintf(&raw, `<link href="%s" rel="stylesheet">`, html.EscapeString(cfg.prefix+"/"+strings.TrimPrefix(href, "./")))
	}
	raw.WriteString(`</head><body><main id="main" class="content-measure flow py-8">`)
	fmt.Fprintf(&raw, `<h1 class="display page-title text-4xl">%s</h1>`, html.EscapeString(notFoundTitle))
	fmt.Fprintf(&raw, `<p>%s</p>`, html.EscapeString(notFoundBody))
	fmt.Fprintf(&raw, `<p><a href="%s" class="link link-primary">%s</a></p>`,
		html.EscapeString(cfg.prefix+"/"+LoginRouteName), html.EscapeString(notFoundSignIn))
	raw.WriteString(`</main></body></html>` + "\n")
	return buildDocumentVariants("not-found", raw.Bytes(), cfg.variant)
}

// notFoundHandler returns the http.Handler that answers 404 with the
// not-found document for every method, in the variant the theme cookie
// names as [documentHandler] picks one. Every method gets the same
// answer, so a path a gate refuses tells a visitor nothing by its
// method that an unclaimed path would not. defaultPalette must be a key
// of variants.
func notFoundHandler(variants map[string][]byte, defaultPalette string, logger *slog.Logger) http.Handler {
	if _, ok := variants[defaultPalette]; !ok {
		panic(fmt.Sprintf("webapp: notFoundHandler: default palette %q has no variant", defaultPalette))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := variants[defaultPalette]
		if cookie, err := r.Cookie(themeCookieName); err == nil {
			if v, ok := variants[cookie.Value]; ok {
				body = v
			}
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", notFoundCSP)
		h.Set("Vary", "Cookie")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(body)
		logDocumentRequest(logger, r, http.StatusNotFound)
	})
}
