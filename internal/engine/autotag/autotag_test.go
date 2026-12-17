package autotag

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// evalDate is the fixed evaluation date every test in this package
// shares, never a clock read.
var evalDate = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// testTransliterate is the pinned Unidecode table's lookup, which
// TestMain loads before any test runs.
var testTransliterate func(rune) (string, bool)

// testTunables returns matcher.DefaultTunables with testTransliterate
// and matcher.CorrectedCompat installed.
func testTunables() matcher.Tunables {
	tun := matcher.DefaultTunables()
	tun.Transliterate = testTransliterate
	tun.Compat = matcher.CorrectedCompat()
	return tun
}

// taggingServer serves the release and search bodies committed under
// testdata/name, and records every request path (including its query
// string) in the order the flow issues them.
func taggingServer(t *testing.T, name string) (*httptest.Server, *[]string) {
	t.Helper()
	dir := filepath.Join("testdata", name)
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())

		var file string
		if r.URL.Path == "/ws/2/release" {
			file = "search.json"
		} else {
			id := strings.TrimPrefix(r.URL.Path, "/ws/2/release/")
			file = "release-" + id + ".json"
		}

		body, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body) //nolint:errcheck // best-effort write to a test stub; the client sees a truncated body either way
	}))
	t.Cleanup(srv.Close)
	return srv, &paths
}

// statusServer answers every release lookup with status, alongside
// Retry-After: 0 so a retryable status collapses its backoff schedule
// to no real wall time: without it maxAttempts (7) with
// backoff waits 0+1+2+4+8+16 spends 31 real seconds per gate run.
// ClientConfig exposes no sleep hook, so the header is the only lever a
// caller outside musicbrainz has. A search finds no releases, so a
// dropped lookup ends in an empty Proposal rather than in a failed
// search.
func statusServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/release" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"count": 0, "offset": 0, "releases": []}`)) //nolint:errcheck // best-effort write to a test stub
			return
		}
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// clientFor builds a *musicbrainz.Client against srv, on a clock that
// moves an hour at every read, so its one-second pace never waits.
func clientFor(t *testing.T, srv *httptest.Server) *musicbrainz.Client {
	t.Helper()
	var mu sync.Mutex
	at := evalDate
	c, err := musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL:   srv.URL,
		UserAgent: "dubplate-test/0 ( test )",
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			at = at.Add(time.Hour)
			return at
		},
		Interval: time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

// earlyReturnItems is the 167-case shape: a unanimous mb_albumid whose
// lookup scores strong (every field matches testdata/early-return's
// candidate exactly, so DistanceForAlbum's raw distance is 0.0).
func earlyReturnItems() []matcher.ItemFields {
	return []matcher.ItemFields{{
		Artist:    "Early Return Artist",
		Album:     "Early Return Album",
		Title:     "Track One",
		MBAlbumID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
	}}
}

// mediumIDItems is earlyReturnItems' fixture with one deliberate,
// deterministic mismatch: DiscTotal 2 against the candidate's single
// medium. AddNumber's mediums component then adds one 1.0 penalty at
// weight 1.0, and with album_id (weight 5), artist (3), album (3) and
// tracks (2) all matching exactly, the resulting distance is
// 1/14 = 0.0714286: above StrongRecThresh (0.04) and at or below
// MediumRecThresh (0.25), so this ID candidate scores medium rather
// than strong.
func mediumIDItems() []matcher.ItemFields {
	items := earlyReturnItems()
	items[0].DiscTotal = 2
	return items
}

// searchFallbackItems carries the same deliberate mediums mismatch as
// mediumIDItems, against testdata/search-fallback's ID candidate, so
// its lookup scores medium and the flow falls through to a search.
func searchFallbackItems() []matcher.ItemFields {
	return []matcher.ItemFields{{
		Artist:    "Fallback Artist",
		Album:     "Fallback Album",
		Title:     "Track One",
		MBAlbumID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		DiscTotal: 2,
	}}
}

// itemsWithoutAlbumID carries no mb_albumid at all, so match_by_id's
// first early branch fires (match.py:252-266) and no lookup is issued.
func itemsWithoutAlbumID() []matcher.ItemFields {
	return []matcher.ItemFields{{
		Artist: "No ID Artist",
		Album:  "No ID Album",
		Title:  "Track One",
	}}
}

// itemsWithSplitAlbumID carries two disagreeing mb_albumid values, so
// consensus on the field is false and match_by_id's second early
// branch fires (match.py:252-266) even though a likely value exists.
func itemsWithSplitAlbumID() []matcher.ItemFields {
	return []matcher.ItemFields{
		{Artist: "Split Artist", Album: "Split Album", Title: "Track One", MBAlbumID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"},
		{Artist: "Split Artist", Album: "Split Album", Title: "Track Two", MBAlbumID: "dddddddd-dddd-dddd-dddd-dddddddddddd"},
	}
}

func TestAlbumTakesTheIDMatchEarlyReturnAndIssuesNoSearch(t *testing.T) {
	// The 167-case shape: a unanimous mb_albumid whose lookup scores
	// strong. The assertion that matters is the REQUEST SET, because
	// that is what conform's tier 1 grades: exactly one lookup, no
	// search. The mutation that proves it fires: relax the rec ==
	// strong guard, which turns this into two requests.
	srv, paths := taggingServer(t, "early-return")
	p, err := Album(context.Background(), clientFor(t, srv), earlyReturnItems(), testTunables(), evalDate)
	if err != nil {
		t.Fatalf("Album: %v", err)
	}
	if p.Recommendation != matcher.RecStrong {
		t.Fatalf("Recommendation = %v, want strong", p.Recommendation)
	}
	if got := *paths; len(got) != 1 || !strings.HasPrefix(got[0], "/ws/2/release/") {
		t.Errorf("issued %v, want exactly one release lookup and no search", got)
	}
}

func TestAlbumSearchesWhenAPseudoReleaseTargetIsMissing(t *testing.T) {
	// testdata/pseudo-actual-404 serves the pseudo-release and 404s the
	// actual release it points at. beets' second get_release sits
	// outside album_for_id's try (beetsplug/musicbrainz.py:792), so the
	// 404 escapes the plugin, where maybe_handle_plugin_error logs it
	// and yields nothing (beets/metadata_plugins.py:62-76). The ID
	// lookup adds no candidate and tag_album goes on to search
	// (match.py:442); the fixture's search finds nothing.
	srv, paths := taggingServer(t, "pseudo-actual-404")
	items := []matcher.ItemFields{{
		Artist:    "Artist P",
		Album:     "Pseudo Title",
		Title:     "Track One",
		MBAlbumID: "44444444-4444-4444-4444-444444444444",
	}}
	p, err := Album(context.Background(), clientFor(t, srv), items, testTunables(), evalDate)
	if err != nil {
		t.Fatalf("Album error %v, want no error (issued %v)", err, *paths)
	}
	if len(p.Candidates) != 0 {
		t.Errorf("Album = %d candidates, want 0", len(p.Candidates))
	}
	if n := countSearches(*paths); n != 1 {
		t.Errorf("issued %v (%d searches), want one search after the dropped lookup", *paths, n)
	}
}

func TestAlbumSearchesWhenTheIDMatchIsNotStrong(t *testing.T) {
	// The medium-id row detects "relax rec == strong to rec >= medium",
	// which the early-return test above cannot see: its fixture scores
	// strong, and a strong match stays on the same branch under either
	// guard. That row's single candidate scores medium, so relaxing the
	// guard turns one lookup and one search into one lookup and no
	// search (match.py:436).
	tests := []struct {
		name          string
		fixture       string
		items         []matcher.ItemFields
		minCandidates int
	}{
		{"exactly medium", "medium-id", mediumIDItems(), 1},
		{"medium with two search hits", "search-fallback", searchFallbackItems(), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, paths := taggingServer(t, tt.fixture)
			p, err := Album(context.Background(), clientFor(t, srv), tt.items, testTunables(), evalDate)
			if err != nil {
				t.Fatalf("Album: %v", err)
			}
			if p.Recommendation == matcher.RecStrong {
				t.Fatal("the fixture scores strong, so it can no longer discriminate the guard")
			}
			if len(p.Candidates) < tt.minCandidates {
				t.Fatalf("Candidates = %d, want at least %d", len(p.Candidates), tt.minCandidates)
			}
			if got := countSearches(*paths); got != 1 {
				t.Errorf("issued %v (%d searches), want one lookup and one search", *paths, got)
			}
		})
	}
}

// countSearches counts the release searches in paths, as distinct from
// the release lookups.
func countSearches(paths []string) int {
	var n int
	for _, path := range paths {
		if strings.HasPrefix(path, "/ws/2/release?") {
			n++
		}
	}
	return n
}

func TestAlbumTimidNeverTakesTheEarlyReturn(t *testing.T) {
	// import.timid is false in all three committed profiles, so this
	// branch is corpus-unreachable (declared gap 4). The hand fixture is
	// the early-return case with Timid set: the same strong ID match
	// must now also search.
	tun := testTunables()
	tun.Timid = true
	srv, paths := taggingServer(t, "early-return")
	if _, err := Album(context.Background(), clientFor(t, srv), earlyReturnItems(), tun, evalDate); err != nil {
		t.Fatalf("Album: %v", err)
	}
	if countSearches(*paths) != 1 {
		t.Errorf("issued %v, want a search as well: timid forbids the early return (match.py:432)", *paths)
	}
}

func TestAlbumMatchByIDEarlyBranches(t *testing.T) {
	// Both branches are corpus-unreachable: all 216 committed cases
	// carry a full mb_albumid consensus (declared gaps 2 and 3). Each
	// must skip the lookup and go straight to the search.
	tests := []struct {
		name  string
		items []matcher.ItemFields
	}{
		{"no album id at all", itemsWithoutAlbumID()},
		{"no consensus on the album id", itemsWithSplitAlbumID()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, paths := taggingServer(t, "search-fallback")
			if _, err := Album(context.Background(), clientFor(t, srv), tt.items, testTunables(), evalDate); err != nil {
				t.Fatalf("Album: %v", err)
			}
			if len(*paths) == 0 {
				t.Fatal("issued no requests, want a search")
			}
			if strings.HasPrefix((*paths)[0], "/ws/2/release/") {
				t.Errorf("first request was a lookup (%s); match_by_id returns () here (match.py:252-266)", (*paths)[0])
			}
		})
	}
}

func TestAlbumDropsA404LookupAndPropagatesEverythingElse(t *testing.T) {
	// A dropped lookup leaves no candidate, so Album answers an empty
	// Proposal recommending none; a propagated one answers the client's
	// own error, which must not be mistaken for an empty candidate set.
	tests := []struct {
		name    string
		status  int
		wantErr string
	}{
		{"404 drops the candidate", http.StatusNotFound, ""},
		{"503 propagates", http.StatusServiceUnavailable, "musicbrainz: unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The one-second budget is proved with a time.After race
			// rather than time.Now/time.Since: internal/engine must
			// never read the clock (TestEngineNeverReadsTheClock walks
			// this file too), and time.After makes no such call.
			srv := statusServer(t, tt.status)
			type result struct {
				p   *Proposal
				err error
			}
			done := make(chan result, 1)
			go func() {
				p, err := Album(context.Background(), clientFor(t, srv), earlyReturnItems(), testTunables(), evalDate)
				done <- result{p, err}
			}()
			select {
			case r := <-done:
				if tt.wantErr != "" {
					if r.err == nil || !strings.Contains(r.err.Error(), tt.wantErr) {
						t.Errorf("Album = %v, want an error containing %q", r.err, tt.wantErr)
					}
					return
				}
				if r.err != nil {
					t.Fatalf("Album: %v", r.err)
				}
				if len(r.p.Candidates) != 0 || r.p.Recommendation != matcher.RecNone {
					t.Errorf("Album = %d candidates at %v, want none at RecNone", len(r.p.Candidates), r.p.Recommendation)
				}
			case <-time.After(time.Second):
				t.Fatal("took over a second; statusServer must send Retry-After: 0 so the retry schedule collapses")
			}
		})
	}
}

// TestAlbumForReleaseScoresTheNamedReleaseAlone: items that carry another
// release's id, given the id an operator named, are scored against the
// named release alone, from one lookup and no search, as beets' import
// does with search_ids. A named release MusicBrainz does not hold leaves
// a proposal with no candidates.
//
// Mutation: AlbumForRelease falls through to Album (the request set grows
// a lookup of the tags' id and a search).
func TestAlbumForReleaseScoresTheNamedReleaseAlone(t *testing.T) {
	srv, paths := taggingServer(t, "search-fallback")
	p, err := AlbumForRelease(context.Background(), clientFor(t, srv), searchFallbackItems(), testTunables(), evalDate,
		"cccccccc-cccc-cccc-cccc-cccccccccccc")
	if err != nil {
		t.Fatalf("AlbumForRelease: %v", err)
	}
	if got := *paths; len(got) != 1 || !strings.HasPrefix(got[0], "/ws/2/release/cccccccc-cccc-cccc-cccc-cccccccccccc") {
		t.Errorf("issued %v, want one lookup of the named release and no search", got)
	}
	if len(p.Candidates) != 1 || p.Candidates[0].Info.AlbumID != "cccccccc-cccc-cccc-cccc-cccccccccccc" {
		t.Fatalf("candidates = %+v, want the named release alone", p.Candidates)
	}
	if _, ok := p.Lookups["cccccccc-cccc-cccc-cccc-cccccccccccc"]; !ok {
		t.Errorf("lookups = %v, want the named release's", p.Lookups)
	}

	srv, paths = taggingServer(t, "search-fallback")
	p, err = AlbumForRelease(context.Background(), clientFor(t, srv), searchFallbackItems(), testTunables(), evalDate,
		"eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee")
	if err != nil {
		t.Fatalf("AlbumForRelease of an absent release: %v", err)
	}
	if len(p.Candidates) != 0 || p.Recommendation != matcher.RecNone || len(*paths) != 1 {
		t.Errorf("absent release: %d candidates, %v, requests %v; want none, none, one lookup",
			len(p.Candidates), p.Recommendation, *paths)
	}
}

// TestBothEntriesLookUpUnderThePreferredCountries proves Album and
// AlbumForRelease hand Tunables.Preferred.Countries to the lookup. The
// fixture's top-level country is XW, dated 1980, beside a US event and a
// GB event, so preferring GB moves the candidate's country and year and
// the applied release's country.
//
// Mutation: either entry passes nil countries to AlbumForID, and the
// candidate reads XW from 1980.
func TestBothEntriesLookUpUnderThePreferredCountries(t *testing.T) {
	const id = "ffffffff-ffff-ffff-ffff-ffffffffffff"
	items := []matcher.ItemFields{{
		Artist: "Preferred Country Artist", Album: "Preferred Country Album", Title: "Track One", MBAlbumID: id,
	}}
	tun := testTunables()
	tun.Preferred.Countries = []string{"GB"}
	entries := []struct {
		name    string
		propose func(*musicbrainz.Client) (*Proposal, error)
	}{
		{"Album", func(c *musicbrainz.Client) (*Proposal, error) {
			return Album(context.Background(), c, items, tun, evalDate)
		}},
		{"AlbumForRelease", func(c *musicbrainz.Client) (*Proposal, error) {
			return AlbumForRelease(context.Background(), c, items, tun, evalDate, id)
		}},
	}
	for _, e := range entries {
		t.Run(e.name, func(t *testing.T) {
			srv, _ := taggingServer(t, "preferred-country")
			p, err := e.propose(clientFor(t, srv))
			if err != nil {
				t.Fatalf("%s: %v", e.name, err)
			}
			if len(p.Candidates) != 1 {
				t.Fatalf("candidates = %d, want the one release", len(p.Candidates))
			}
			if info := p.Candidates[0].Info; info.Country != "GB" || info.Year != 1999 {
				t.Errorf("candidate country %q, year %d; want \"GB\", 1999 from the preferred event", info.Country, info.Year)
			}
			applied := p.Lookups[id].Applied
			if applied == nil || applied.Country != "GB" {
				t.Errorf("applied release = %+v, want country \"GB\"", applied)
			}
		})
	}
}
