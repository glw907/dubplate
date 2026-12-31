// Package webapp builds the HTTP surface of the embedded web app: its
// documents with their Content-Security-Policy, its stylesheets with
// the theme and branding stamped in, its static files, fonts, and
// icons, and the exact-path router they sit behind.
//
// internal/serve is how a request reaches the process; this package is
// what the web app answers once it has. [New] takes resolved values and
// reads no configuration of its own, and no handler here gates a
// request: the caller wraps the upload, albums, playlists, report,
// waiting, and app passwords documents in the member gate, and the
// members, server settings, covers and photos, setup, listening volume,
// and admin app passwords documents in the admin gate.
package webapp

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
)

// The subtree names, under the owned prefix, that the routes [New]
// builds answer at. The build fixes them: AssetsRouteName,
// FontsRouteName, and MarkRouteName also name build directories, and
// FaviconSVGRouteName and FaviconPNGRouteName build files, so the
// build's relative links resolve under these names alone. The server
// settings document is not "settings", a name kept for the member
// preferences page.
const (
	LoginRouteName           = "login"
	MembersRouteName         = "members"
	ServerSettingsRouteName  = "server-settings"
	UploadRouteName          = "upload"
	CoversAndPhotosRouteName = "covers-and-photos"
	SetUpRouteName           = "set-up"
	AlbumsRouteName          = "albums"
	PlaylistsRouteName       = "playlists"
	WaitingRouteName         = "waiting"
	ReportRouteName          = "report"
	AppPasswordsRouteName    = "app-passwords"
	ListeningVolumeRouteName = "listening-volume"
	ListenRouteName          = "listen"
	AssetsRouteName          = "_app"
	FontsRouteName           = "fonts"
	FaviconSVGRouteName      = "favicon.svg"
	FaviconPNGRouteName      = "favicon.png"
	MarkRouteName            = "mark"
	BrandingRouteName        = "branding.css"
	OperatorCSSRouteName     = "operator.css"
)

// AdminAppPasswordsPath is where the admin's list of every member's app
// passwords answers, relative to the owned prefix. It sits inside the
// AppPasswordsRouteName subtree, beside the member's own page, under
// the admin gate where that page is under the member gate.
const AdminAppPasswordsPath = "/" + AppPasswordsRouteName + "/admin"

// Config is what [New] builds the routes from. Only [FromEnviron]
// sets its unexported settings, so every Config New reads carries
// checked values; the caller sets Prefix, SiteName, and Logger. New
// checks only what it reads against the build.
type Config struct {
	// Prefix is the owned prefix every route answers under, as the
	// shell's prefix spells it.
	Prefix string

	// SiteName enters every document as the dubplate-site-name meta.
	SiteName string

	// Logger takes the documents' request records and the one record
	// written when the branding neutral leaves the documents without a
	// theme-color meta.
	Logger *slog.Logger

	// match names the theme group, and palette the theme a visitor
	// without a theme cookie sees. match+"-"+palette must name a theme
	// the bundle declares.
	match   string
	palette string

	// branding is the branding stylesheet rendered from
	// DUBPLATE_BRANDING, and brandingNeutral the value it declares for
	// --color-neutral, "" when it declares none.
	branding        []byte
	brandingNeutral string

	// operatorCSS is the stylesheet DUBPLATE_OPERATOR_CSS_FILE names, as
	// FromEnviron reads it, or nil when none is configured.
	operatorCSS []byte
}

// Routes are the http.Handlers [New] builds, each answering under its
// own subtree name. OperatorCSS is nil when no operator stylesheet is
// configured, which leaves its path to the shell's 404. Upload, Albums,
// Playlists, Waiting, Report, AppPasswords, AppPasswordsAdmin, Members,
// ServerSettings, CoversAndPhotos, SetUp, and ListeningVolume are documents with no gate
// of their own, so none is ever mounted except behind its gate.
// AppPasswordsAdmin answers at AdminAppPasswordsPath, inside the
// AppPasswords subtree, so the caller routes that one path to it. NotFound answers 404 with the not-found document; it is the
// answer for an unclaimed path, a gate's refusal, and a document
// router's miss alike, so the three are one document byte for byte.
type Routes struct {
	Login           http.Handler
	Upload          http.Handler
	Members         http.Handler
	ServerSettings  http.Handler
	CoversAndPhotos http.Handler
	SetUp           http.Handler
	// Albums is the page that lists the albums a member added.
	Albums http.Handler
	// Playlists is the page that lists the playlists a member may edit.
	Playlists http.Handler
	// Waiting is the page that lists what waits for an admin to decide. A
	// member who decides nothing opens it too, and it lists nothing.
	Waiting http.Handler
	// Report is the page where a member reports a problem with an album and
	// reads what came of their earlier reports.
	Report       http.Handler
	AppPasswords http.Handler
	// AppPasswordsAdmin is the admin's list of every member's app
	// passwords.
	AppPasswordsAdmin http.Handler
	ListeningVolume   http.Handler
	// Listen is the share page, the one document a visitor with no
	// sign-in opens to play what a member shared. Its link carries the
	// share's token in the fragment, so the document's own request never
	// holds it, and the document is public like Login.
	Listen      http.Handler
	NotFound    http.Handler
	Assets      http.Handler
	Fonts       http.Handler
	Icons       http.Handler
	Branding    http.Handler
	OperatorCSS http.Handler
}

// New reads the build tree build and returns the routes. It builds
// each document's CSP header from the document's own CSP meta. It
// checks cfg.palette against the [data-theme=<name>] selectors the
// bundle declares. It rewrites each document into one variant per
// stampable palette, with the tier links and the head metas in place.
//
// New refuses a placeholder-only tree, naming `npm run build`. It also
// refuses a missing build file, a palette the bundle does not declare,
// a bundle theme with no usable neutral, and an inline script a
// document's CSP does not hash, in the build or in any variant. A
// caller that builds the routes before any listener opens therefore
// refuses startup rather than the first request.
func New(build fs.FS, cfg Config) (Routes, error) {
	placeholderOnly, err := isPlaceholderOnly(build)
	if err != nil {
		return Routes{}, fmt.Errorf("webapp: %w", err)
	}
	if placeholderOnly {
		return Routes{}, errors.New("the embedded web build tree holds only the placeholder; run `npm run build` in web/")
	}

	docs := documents()
	for i := range docs {
		d := &docs[i]
		d.raw, err = fs.ReadFile(build, d.name)
		if err != nil {
			return Routes{}, fmt.Errorf("webapp: document %q: %w", d.name, err)
		}
		d.csp, err = documentCSP(d.name, d.raw)
		if err != nil {
			return Routes{}, err
		}
	}

	themes, err := extractThemes(build, docs)
	if err != nil {
		return Routes{}, err
	}
	composed := cfg.match + "-" + cfg.palette
	if _, ok := themes.selectors[composed]; !ok {
		return Routes{}, fmt.Errorf("%s: %q: no theme selector named %q in the built bundle", themePaletteThreshold.Key, cfg.palette, composed)
	}
	palettes := stampablePalettes(themes.selectors, cfg.match)
	colors, err := themeColors(themes.neutrals, cfg.match, palettes, cfg.brandingNeutral, cfg.Logger)
	if err != nil {
		return Routes{}, err
	}

	hasOperatorCSS := cfg.operatorCSS != nil
	var icons []icon
	for _, f := range favicons() {
		icons = append(icons, icon{href: cfg.Prefix + "/" + f.name, contentType: f.contentType, sizes: f.sizes})
	}
	var routes Routes
	groups := make(map[*http.Handler]map[string]http.Handler)
	for _, d := range docs {
		vc := variantConfig{
			match:       cfg.match,
			palettes:    palettes,
			tierHrefs:   tierHrefs(relativeRoot(d.name), hasOperatorCSS),
			siteName:    cfg.SiteName,
			themeColors: colors,
			icons:       icons,
		}
		if d.noIndex {
			vc.robots = authRobots
		}
		variants, err := buildDocumentVariants(d.name, d.raw, vc)
		if err != nil {
			return Routes{}, err
		}
		if err := checkVariantCSP(d.name, variants, d.csp); err != nil {
			return Routes{}, err
		}
		dst := d.dest(&routes)
		if groups[dst] == nil {
			groups[dst] = make(map[string]http.Handler)
		}
		groups[dst][cfg.Prefix+d.route] = documentHandler(documentConfig{
			variants:       variants,
			defaultPalette: cfg.palette,
			cacheControl:   d.cacheControl,
			csp:            d.csp,
			logger:         cfg.Logger,
		})
	}
	// The login document sits at the build root, so its stylesheet
	// links are relative to the root.
	login := slices.IndexFunc(docs, func(d document) bool { return d.name == "login.html" })
	if login < 0 {
		return Routes{}, errors.New("the build's documents list no login.html to take the not-found document's stylesheets from")
	}
	notFoundVariants, err := notFoundDocument(notFoundConfig{
		prefix:    cfg.Prefix,
		siteName:  cfg.SiteName,
		bundleCSS: stylesheetHrefs(docs[login].raw),
		variant: variantConfig{
			match:       cfg.match,
			palettes:    palettes,
			tierHrefs:   tierHrefs(cfg.Prefix+"/", hasOperatorCSS),
			siteName:    cfg.SiteName,
			robots:      authRobots,
			themeColors: colors,
			icons:       icons,
		},
	})
	if err != nil {
		return Routes{}, fmt.Errorf("webapp: %w", err)
	}
	notFound := notFoundHandler(notFoundVariants, cfg.palette, cfg.Logger)
	routes.NotFound = notFound
	for dst, group := range groups {
		*dst = exactPaths(group, notFound)
	}

	assetsFS, err := fs.Sub(build, AssetsRouteName)
	if err != nil {
		return Routes{}, fmt.Errorf("webapp: %w", err)
	}
	fontsFS, err := fs.Sub(build, FontsRouteName)
	if err != nil {
		return Routes{}, fmt.Errorf("webapp: %w", err)
	}
	routes.Fonts, err = fontsHandler(fontsFS, cfg.Prefix+"/"+FontsRouteName)
	if err != nil {
		return Routes{}, err
	}
	routes.Icons, err = iconsHandler(build, cfg.Prefix)
	if err != nil {
		return Routes{}, err
	}
	routes.Assets = assetsHandler(assetsFS, cfg.Prefix+"/"+AssetsRouteName)
	routes.Branding = stylesheetHandler(cfg.Prefix+"/"+BrandingRouteName, cfg.branding)
	if hasOperatorCSS {
		routes.OperatorCSS = stylesheetHandler(cfg.Prefix+"/"+OperatorCSSRouteName, cfg.operatorCSS)
	}
	return routes, nil
}

// isPlaceholderOnly reports whether build's root directory holds
// nothing but placeholder.txt, the shape a checkout that has never run
// `npm run build` leaves (web/embed.go).
func isPlaceholderOnly(build fs.FS) (bool, error) {
	entries, err := fs.ReadDir(build, ".")
	if err != nil {
		return false, err
	}
	return len(entries) == 1 && entries[0].Name() == "placeholder.txt", nil
}

// exactPaths returns an http.Handler dispatching by exact
// http.Request.URL.Path to routes, answering notFound to any other
// path, the trailing-slash form of a route included. The shell mounts
// a subtree's every deeper path to the same handler, so this check is
// what keeps a deeper or trailing-slash path from reaching a route.
func exactPaths(routes map[string]http.Handler, notFound http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, ok := routes[r.URL.Path]; ok {
			h.ServeHTTP(w, r)
			return
		}
		notFound.ServeHTTP(w, r)
	})
}
