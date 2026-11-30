package web

// The tests in this file gate the content of the frontend build the
// binary embeds. Their scanners (link tags, stylesheet hrefs,
// @font-face srcs, the FONTS.md manifest) are written here on purpose
// rather than imported from internal/serve, cmd/dubplate-server, or the
// web/scripts/gates parsers, so a bug in one reader cannot hide the
// same bug in the other.

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// colorSchemeMeta is the literal meta tag web/src/app.html carries
// (CSS Color Adjustment 1, "the color-scheme <meta>"): its exact
// rendered bytes, since kit emits app.html's own markup outside
// %sveltekit.head% unchanged.
const colorSchemeMeta = `<meta name="color-scheme" content="light dark" />`

// rootBackgroundRule is DaisyUI's root-color rule: the document
// background reads --root-bg, which defaults to the theme's base-100.
// The theme's first paint depends on both declarations.
var rootBackgroundRule = []string{
	"background-color:var(--root-bg)",
	"--root-bg:var(--color-base-100)",
}

// prerendered lists the prerendered documents a first paint can flash
// on.
var prerendered = []string{"login.html", "login/link.html"}

// TestNoFlashStaticHalf proves the static half of the no-flash
// guarantee: every prerendered document carries exactly one
// color-scheme meta before its first stylesheet link, and no stylesheet
// link carries a media or disabled attribute that could defer it past
// first paint. The rendered rows sample the first paint itself.
func TestNoFlashStaticHalf(t *testing.T) {
	for _, name := range prerendered {
		t.Run(name, func(t *testing.T) {
			data, err := fs.ReadFile(Build, name)
			if err != nil {
				t.Fatalf("fs.ReadFile: %v", err)
			}
			body := string(data)

			if n := strings.Count(body, colorSchemeMeta); n != 1 {
				t.Fatalf("%s carries %d color-scheme meta(s), want exactly 1", name, n)
			}
			metaIdx := strings.Index(body, colorSchemeMeta)

			linkIdx := strings.Index(body, `rel="stylesheet"`)
			if linkIdx == -1 {
				t.Fatalf("%s carries no stylesheet link", name)
			}
			if linkIdx < metaIdx {
				t.Errorf("%s's first stylesheet link precedes the color-scheme meta", name)
			}

			for _, tag := range stylesheetTags(body) {
				if strings.Contains(tag, " media=") || strings.Contains(tag, " disabled") {
					t.Errorf("%s's stylesheet tag %q carries media or disabled", name, tag)
				}
			}
		})
	}
}

// linkTags returns every <link ...> opening tag in body.
func linkTags(body string) []string {
	var tags []string
	for {
		start := strings.Index(body, "<link ")
		if start == -1 {
			return tags
		}
		end := strings.Index(body[start:], ">")
		if end == -1 {
			return tags
		}
		tags = append(tags, body[start:start+end+1])
		body = body[start+end+1:]
	}
}

// stylesheetTags returns the <link> tags in body that carry
// rel="stylesheet", in document order.
func stylesheetTags(body string) []string {
	var tags []string
	for _, tag := range linkTags(body) {
		if strings.Contains(tag, `rel="stylesheet"`) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// hrefAttrRE captures a tag's href attribute value.
var hrefAttrRE = regexp.MustCompile(`href="([^"]*)"`)

// stylesheetHrefs returns the href of every stylesheet link in body, in
// document order.
func stylesheetHrefs(body string) []string {
	var hrefs []string
	for _, tag := range stylesheetTags(body) {
		if m := hrefAttrRE.FindStringSubmatch(tag); m != nil {
			hrefs = append(hrefs, m[1])
		}
	}
	return hrefs
}

// resolveStylesheetPath resolves href, a document-relative reference,
// against docPath, the referring file's path inside the embedded tree.
func resolveStylesheetPath(docPath, href string) string {
	return path.Clean(path.Join(path.Dir(docPath), href))
}

// TestDaisyUIRootBackgroundRule proves the installed DaisyUI still
// carries [rootBackgroundRule], so a version bump that rewrote the rule
// fails here, beside the bump, rather than only in the built bundle.
func TestDaisyUIRootBackgroundRule(t *testing.T) {
	data, err := os.ReadFile("node_modules/daisyui/base/rootcolor.css")
	if err != nil {
		t.Fatalf("os.ReadFile: %v", err)
	}
	css := string(data)
	for _, decl := range rootBackgroundRule {
		if !strings.Contains(css, decl) {
			t.Errorf("rootcolor.css lacks %s", decl)
		}
	}
}

// TestBuiltCSSCarriesDaisyUIRootBackgroundRule proves
// [rootBackgroundRule] survives into the bundle the server serves: it
// resolves every stylesheet each prerendered document links, relative
// to that document's path, and reads the combined CSS.
func TestBuiltCSSCarriesDaisyUIRootBackgroundRule(t *testing.T) {
	var built strings.Builder
	for _, docName := range prerendered {
		docData, err := fs.ReadFile(Build, docName)
		if err != nil {
			t.Fatalf("fs.ReadFile(%q): %v", docName, err)
		}
		hrefs := stylesheetHrefs(string(docData))
		if len(hrefs) == 0 {
			t.Fatalf("%s carries no stylesheet link; the fixture proves nothing", docName)
		}
		for _, href := range hrefs {
			cssPath := resolveStylesheetPath(docName, href)
			css, err := fs.ReadFile(Build, cssPath)
			if err != nil {
				t.Fatalf("fs.ReadFile(%q) (resolved from %s's href %q): %v", cssPath, docName, href, err)
			}
			built.Write(css)
		}
	}

	got := built.String()
	for _, decl := range rootBackgroundRule {
		if !strings.Contains(got, decl) {
			t.Errorf("built CSS lacks %s", decl)
		}
	}
}

// fontFaceRE finds every `@font-face { ... }` block in a stylesheet,
// and srcURLRE every `url(...)` inside one block.
var (
	fontFaceRE = regexp.MustCompile(`@font-face\s*\{[^}]*\}`)
	srcURLRE   = regexp.MustCompile(`url\(\s*['"]?([^'")]*)['"]?\s*\)`)
)

// fontFaceSrcs returns every `url(...)` value inside every
// `@font-face` rule in css, quotes stripped.
func fontFaceSrcs(css string) []string {
	var out []string
	for _, block := range fontFaceRE.FindAllString(css, -1) {
		for _, m := range srcURLRE.FindAllStringSubmatch(block, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// manifestFileRE matches a FONTS.md "- File:" line and captures the
// backtick-quoted name that follows.
var manifestFileRE = regexp.MustCompile("(?m)^- File: `([^`]+)`")

// manifestFontFiles returns every file name web/static/fonts/FONTS.md
// names.
func manifestFontFiles(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile("static/fonts/FONTS.md")
	if err != nil {
		t.Fatalf("os.ReadFile(static/fonts/FONTS.md): %v", err)
	}
	names := make(map[string]bool)
	for _, m := range manifestFileRE.FindAllStringSubmatch(string(data), -1) {
		names[m[1]] = true
	}
	if len(names) == 0 {
		t.Fatal("static/fonts/FONTS.md names no file")
	}
	return names
}

// TestFontFaceSrcsResolveUnderFonts proves every `@font-face src` in
// the built bundle resolves, relative to its stylesheet's path inside
// the embedded tree, to a file the tree holds under "fonts/" and
// web/static/fonts/FONTS.md names. It asserts a nonzero face count
// first, so an empty iteration (a placeholder-only build, or every
// `@font-face` rule silently dropped) fails by name rather than passing
// on nothing.
func TestFontFaceSrcsResolveUnderFonts(t *testing.T) {
	manifest := manifestFontFiles(t)

	type found struct {
		cssPath  string
		src      string
		resolved string
	}
	var faces []found
	err := fs.WalkDir(Build, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".css") {
			return nil
		}
		data, err := fs.ReadFile(Build, p)
		if err != nil {
			return err
		}
		for _, src := range fontFaceSrcs(string(data)) {
			faces = append(faces, found{cssPath: p, src: src, resolved: resolveStylesheetPath(p, src)})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("fs.WalkDir: %v", err)
	}
	if len(faces) == 0 {
		t.Fatal(`the built bundle carries no @font-face src; run "npm run build" in web/`)
	}

	// A face silently dropped from the build leaves the remaining
	// faces' srcs all resolving cleanly, so the per-src subtests below
	// cannot catch it: this set comparison asserts every FONTS.md file
	// is referenced by at least one built @font-face src, and that no
	// src resolves to a file outside the manifest.
	resolvedNames := make(map[string]bool, len(faces))
	for _, f := range faces {
		if rel, ok := strings.CutPrefix(f.resolved, "fonts/"); ok {
			resolvedNames[rel] = true
		}
	}
	for name := range manifest {
		if !resolvedNames[name] {
			t.Errorf("static/fonts/FONTS.md names %q but no built @font-face src resolves to it", name)
		}
	}
	for name := range resolvedNames {
		if !manifest[name] {
			t.Errorf("a built @font-face src resolves to %q but static/fonts/FONTS.md names no such file", name)
		}
	}

	for _, f := range faces {
		t.Run(f.resolved, func(t *testing.T) {
			if _, err := fs.Stat(Build, f.resolved); err != nil {
				t.Fatalf("%s (from %s's src %q): %v", f.resolved, f.cssPath, f.src, err)
			}
			rel, ok := strings.CutPrefix(f.resolved, "fonts/")
			if !ok {
				t.Fatalf("%s (from %s's src %q) does not land under fonts/", f.resolved, f.cssPath, f.src)
			}
			if !manifest[rel] {
				t.Fatalf("%s: no FONTS.md row names %q", f.resolved, rel)
			}
		})
	}
}
