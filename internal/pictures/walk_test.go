package pictures

import (
	"context"
	"image/color"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/tokens"
)

// A fakeSource answers its candidates or its failure and records each
// call by its name.
type fakeSource struct {
	name  string
	cands []candidate
	err   error
	calls *[]string
}

func (f fakeSource) find(context.Context, target, mode) ([]candidate, error) {
	*f.calls = append(*f.calls, f.name)
	return f.cands, f.err
}

// pic is a candidate: a w x h JPEG of one color, from source.
func pic(t *testing.T, w, h int, c color.Color, credit string) candidate {
	t.Helper()
	return candidate{data: solid(t, w, h, c), credit: credit, sourceURL: "https://example.org/" + credit}
}

// setList writes a picture list setting as an admin would.
func setList(t *testing.T, h *store.Handle, key, value string) {
	t.Helper()
	reg := config.NewRegistry()
	Register(reg)
	now := testNow
	admin := identity.NetworkActor(identity.Identity{
		Address: "admin@example.org", UserID: identity.UserID(id.New()), Username: "admin", Channel: identity.ChannelCookie,
	}, now, "192.0.2.1")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := settings.Set(ctx, h, reg, nil, admin, nil, key, value, now); err != nil {
		t.Fatalf("set %s to %q: %v", key, value, err)
	}
}

// useAdapters replaces the adapters with fakes until t ends. No test in
// this package runs in parallel, which makes the swap safe.
func useAdapters(t *testing.T, fakes map[string]fakeSource) {
	t.Helper()
	orig := adapters
	adapters = map[string]func(sourceDeps) source{}
	for name, f := range fakes {
		adapters[name] = func(sourceDeps) source { return f }
	}
	t.Cleanup(func() { adapters = orig })
}

// TestWalkKeepsTheFirst proves the walk asks the turned-on sources in
// the admin's order and keeps the first picture that passes the size
// rule, through the plan the settings give. Fixture: a store whose cover
// and photo orders and switches an admin set, and fake sources in place
// of the adapters.
func TestWalkKeepsTheFirst(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	cover := target{kind: kindCover, releaseID: caaRelease}
	photo := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{{Type: "wikidata", URL: "https://www.wikidata.org/wiki/Q191352"}}}

	tests := []struct {
		name       string
		kind       kind
		order, on  string
		fakes      map[string]fakeSource
		wantCalls  []string
		wantSource string
		wantColor  color.RGBA
		wantFailed []string
	}{
		{
			name: "a source that is off is never called", kind: kindCover,
			order: "deezer,cover_art_archive,files", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"deezer":            {cands: []candidate{pic(t, 1500, 1500, red, "deezer")}},
				"cover_art_archive": {cands: []candidate{pic(t, 1200, 1200, blue, "caa")}},
			},
			wantCalls: []string{"cover_art_archive"}, wantSource: "cover_art_archive", wantColor: blue,
		},
		{
			name: "a 1,200 px cover is kept and a later 1,500 px source is never called", kind: kindCover,
			order: "files,cover_art_archive", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"files":             {cands: []candidate{pic(t, 1200, 1600, green, "files")}},
				"cover_art_archive": {cands: []candidate{pic(t, 1500, 1500, red, "caa")}},
			},
			wantCalls: []string{"files"}, wantSource: "files", wantColor: green,
		},
		{
			name: "a 600 px cover is passed over for a later 1,200 px one", kind: kindCover,
			order: "files,cover_art_archive", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"files":             {cands: []candidate{pic(t, 600, 600, green, "files")}},
				"cover_art_archive": {cands: []candidate{pic(t, 1200, 1200, red, "caa")}},
			},
			wantCalls: []string{"files", "cover_art_archive"}, wantSource: "cover_art_archive", wantColor: red,
		},
		{
			name: "a 600 px cover is kept when nothing larger exists", kind: kindCover,
			order: "files,cover_art_archive", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"files":             {cands: []candidate{pic(t, 400, 400, blue, "small"), pic(t, 600, 800, green, "files")}},
				"cover_art_archive": {cands: []candidate{pic(t, 550, 550, red, "caa")}},
			},
			wantCalls: []string{"files", "cover_art_archive"}, wantSource: "files", wantColor: green,
		},
		{
			name: "nothing of 500 px or more keeps no cover", kind: kindCover,
			order: "files,cover_art_archive", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"files":             {cands: []candidate{pic(t, 499, 900, green, "files")}},
				"cover_art_archive": {},
			},
			wantCalls: []string{"files", "cover_art_archive"},
		},
		{
			name: "a 299 px photo is passed over and a 300 px one kept", kind: kindPhoto,
			order: "deezer,wikimedia_commons", on: "wikimedia_commons,deezer",
			fakes: map[string]fakeSource{
				"deezer":            {cands: []candidate{pic(t, 299, 600, red, "deezer")}},
				"wikimedia_commons": {cands: []candidate{pic(t, 400, 300, yellow, "commons")}},
			},
			wantCalls: []string{"deezer", "wikimedia_commons"}, wantSource: "wikimedia_commons", wantColor: yellow,
		},
		{
			name: "a source's fifth candidate is not taken", kind: kindCover,
			order: "files", on: "files",
			fakes: map[string]fakeSource{
				"files": {cands: []candidate{
					pic(t, 100, 100, red, "a"), pic(t, 100, 100, red, "b"), pic(t, 100, 100, red, "c"),
					pic(t, 100, 100, red, "d"), pic(t, 1200, 1200, blue, "e"),
				}},
			},
			wantCalls: []string{"files"},
		},
		{
			name: "a failing source is skipped and named", kind: kindCover,
			order: "cover_art_archive,files", on: "cover_art_archive,files",
			fakes: map[string]fakeSource{
				"cover_art_archive": {err: errSourceFailed},
				"files":             {cands: []candidate{pic(t, 1000, 1000, blue, "files")}},
			},
			wantCalls: []string{"cover_art_archive", "files"}, wantSource: "files", wantColor: blue,
			wantFailed: []string{"cover_art_archive"},
		},
		{
			name: "a failure with nothing kept is reported", kind: kindPhoto,
			order: "wikimedia_commons", on: "wikimedia_commons",
			fakes: map[string]fakeSource{
				"wikimedia_commons": {err: errSourceFailed},
			},
			wantCalls: []string{"wikimedia_commons"}, wantFailed: []string{"wikimedia_commons"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, h, stateDir := openTestPictures(t)
			orderKey, onKey := coverOrderSetting.Key, coverSourcesSetting.Key
			tgt := cover
			if tt.kind == kindPhoto {
				orderKey, onKey, tgt = photoOrderSetting.Key, photoSourcesSetting.Key, photo
			}
			setList(t, h, orderKey, tt.order)
			setList(t, h, onKey, tt.on)
			var calls []string
			fakes := map[string]fakeSource{}
			for name, f := range tt.fakes {
				f.name, f.calls = name, &calls
				fakes[name] = f
			}
			useAdapters(t, fakes)
			w := walker{plan: newPlanner(h, tokens.Leaf(stateDir)), fetch: newFetcher(s.now), log: discard}
			steps, err := w.steps(t.Context(), tt.kind)
			if err != nil {
				t.Fatalf("steps: %v", err)
			}
			res, err := walk(t.Context(), tgt, steps, discard)
			if err != nil {
				t.Fatalf("walk: %v", err)
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("sources called = %q, want %q", calls, tt.wantCalls)
			}
			if !slices.Equal(res.failed, tt.wantFailed) {
				t.Errorf("failed = %q, want %q", res.failed, tt.wantFailed)
			}
			if tt.wantSource == "" {
				if res.kept != nil {
					t.Errorf("kept a picture from %s, want none", res.kept.source)
				}
				return
			}
			if res.kept == nil {
				t.Fatalf("kept nothing, want a picture from %s", tt.wantSource)
			}
			if res.kept.source != tt.wantSource {
				t.Errorf("kept from %s, want %s", res.kept.source, tt.wantSource)
			}
			if err := s.writeFile(res.kept.pic); err != nil {
				t.Fatal(err)
			}
			f := &fillFixture{s: s, h: h, stateDir: stateDir}
			if got := f.storedColor(t, res.kept.pic.hash[:]); !near(got, tt.wantColor) {
				t.Errorf("kept picture's color = %v, want near %v", got, tt.wantColor)
			}
		})
	}
}

// TestWalkFollowsLinkedIdsOnly proves a photo walk asks no source for an
// artist with no stored link, as an unlisted artist has, and asks them
// once a link is stored.
func TestWalkFollowsLinkedIdsOnly(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	var calls []string
	src := fakeSource{name: "wikimedia_commons", calls: &calls, cands: []candidate{pic(t, 600, 600, red, "commons")}}
	steps := []step{{name: "wikimedia_commons", src: src}}

	res, err := walk(t.Context(), target{kind: kindPhoto, name: "Portishead"}, steps, discard)
	if err != nil || res.kept != nil || res.failed != nil || len(calls) != 0 {
		t.Fatalf("walk with no link = kept %v, failed %q, %v, calls %q; want no source asked", res.kept, res.failed, err, calls)
	}
	linked := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{{Type: "wikidata", URL: "https://www.wikidata.org/wiki/Q191352"}}}
	res, err = walk(t.Context(), linked, steps, discard)
	if err != nil || res.kept == nil || !slices.Equal(calls, []string{"wikimedia_commons"}) {
		t.Errorf("walk with a link = kept %v, %v, calls %q; want the source asked and its photo kept", res.kept, err, calls)
	}
}

// TestWalkCleansTheText proves a kept picture's credit, license, and
// page are stored only when they pass: plain text within its length,
// and an https page. A source's text is outside input.
func TestWalkCleansTheText(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	long := strings.Repeat("a", 301)
	tests := []struct {
		name                    string
		credit, license, page   string
		wantCredit, wantLicense string
		wantPage                string
	}{
		{name: "plain text kept", credit: "Photo: Black Kite, CC BY-SA 3.0", license: "CC BY-SA 3.0",
			page:       "https://commons.wikimedia.org/wiki/File:A.jpg",
			wantCredit: "Photo: Black Kite, CC BY-SA 3.0", wantLicense: "CC BY-SA 3.0", wantPage: "https://commons.wikimedia.org/wiki/File:A.jpg"},
		{name: "a line break", credit: "Photo:\nsomeone", license: "CC\tBY", page: "https://example.org/a\nb"},
		{name: "a bidi control", credit: "Photo: \u202esomeone", license: "\u2066CC", page: "https://example.org/\u200f"},
		{name: "too long", credit: long, license: long, page: "https://example.org/" + strings.Repeat("a", 2048)},
		{name: "not https", credit: "ok", license: "ok", page: "http://example.org/a", wantCredit: "ok", wantLicense: "ok"},
		{name: "userinfo", page: "https://user:pass@example.org/a"},
		{name: "no host", page: "https:///a"},
		{name: "invalid UTF-8", credit: "\xff", license: "\xfe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := candidate{data: solid(t, 600, 600, red), credit: tt.credit, license: tt.license, sourceURL: tt.page}
			k, err := keepCandidate(t.Context(), "files", c, discard)
			if err != nil || k == nil {
				t.Fatalf("keepCandidate = %v, %v; want the picture kept", k, err)
			}
			if k.cand.credit != tt.wantCredit || k.cand.license != tt.wantLicense || k.cand.sourceURL != tt.wantPage {
				t.Errorf("kept credit %q, license %q, page %q; want %q, %q, %q",
					k.cand.credit, k.cand.license, k.cand.sourceURL, tt.wantCredit, tt.wantLicense, tt.wantPage)
			}
			if k.cand.data != nil {
				t.Error("the kept picture still holds the source's bytes")
			}
		})
	}
}
