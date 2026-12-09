package matcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// evalDate is a fixed evaluation date the tests in this package share,
// so a component whose only clock-shaped input is the year component's
// ratio branches gets a deterministic reference year rather than each
// test rolling its own.
var evalDate = time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)

// mustCandidates is NewCandidates over tun, failing t on a refusal.
func mustCandidates(t *testing.T, tun Tunables) *Candidates {
	t.Helper()
	c, err := NewCandidates(tun)
	if err != nil {
		t.Fatalf("NewCandidates: %v", err)
	}
	return c
}

func TestAddDropsAZeroTrackDuplicateAndLeavesTheAdmittedCandidateIntact(t *testing.T) {
	// Gate 1 runs before gate 2 in beets (match.py:345-352), but the
	// order is not observable through Add on a zero-track duplicate:
	// both gates return false with no side effect, so a port
	// that swapped them would report the same result here and the
	// admitted candidate would survive untouched either way. This test
	// pins the outcome for a zero-track duplicate, not the gate order.
	c := mustCandidates(t, testTunables())
	items := []ItemFields{{Title: "one", Track: 1, Length: 100}}
	good := &AlbumInfo{Album: "a", AlbumID: "id-1", DataSource: "MusicBrainz",
		Tracks: []TrackInfo{{Title: "one", Index: 1, Length: 100}}}
	empty := &AlbumInfo{Album: "a", AlbumID: "id-1", DataSource: "MusicBrainz"}
	if !c.Add(items, good, evalDate) {
		t.Fatal("Add(good) = false, want true")
	}
	if c.Add(items, empty, evalDate) {
		t.Fatal("Add(zero-track duplicate) = true, want false")
	}
	if n := len(c.All()); n != 1 {
		t.Fatalf("len(All()) = %d, want 1", n)
	}
	if got := c.All()[0].Info; got != good {
		t.Error("the zero-track duplicate replaced the admitted candidate; a dropped candidate must leave the stored one untouched")
	}
}

func TestAddDropsADuplicateIdentity(t *testing.T) {
	c := mustCandidates(t, testTunables())
	items := []ItemFields{{Title: "one", Track: 1, Length: 100}}
	tracks := []TrackInfo{{Title: "one", Index: 1, Length: 100}}
	first := &AlbumInfo{Album: "a", AlbumID: "id-1", DataSource: "MusicBrainz", Tracks: tracks}
	same := &AlbumInfo{Album: "b", AlbumID: "id-1", DataSource: "MusicBrainz", Tracks: tracks}
	other := &AlbumInfo{Album: "c", AlbumID: "id-2", DataSource: "MusicBrainz", Tracks: tracks}
	noID := &AlbumInfo{Album: "d", AlbumID: "", DataSource: "MusicBrainz", Tracks: tracks}
	// A second empty-album-id candidate is admitted too (gate 2 guards
	// on info.album_id), and it OVERWRITES the first at the same
	// identity while keeping its position, exactly as Python's dict
	// assignment does at match.py:378-380. An accumulator that appends
	// to its order slice on every Add holds 4 here.
	noID2 := &AlbumInfo{Album: "e", AlbumID: "", DataSource: "MusicBrainz", Tracks: tracks}
	for _, tt := range []struct {
		info *AlbumInfo
		want bool
	}{{first, true}, {same, false}, {other, true}, {noID, true}, {noID2, true}} {
		if ok := c.Add(items, tt.info, evalDate); ok != tt.want {
			t.Errorf("Add(%s) = %t, want %t", tt.info.Album, ok, tt.want)
		}
	}
	if n := len(c.All()); n != 3 {
		t.Errorf("len(All()) = %d, want 3: both empty-album-id candidates are admitted (match.py:350 guards on info.album_id) and the second overwrites the first at the same identity", n)
	}
	if got := c.All()[2].Info; got != noID2 {
		t.Errorf("the third slot holds %q, want the second empty-album-id candidate: a repeated identity overwrites in place", got.Album)
	}
}

func TestAddAppliesRequiredAgainstTheZeroValue(t *testing.T) {
	tun := testTunables()
	tun.Required = []string{"label"}
	items := []ItemFields{{Title: "one", Track: 1, Length: 100}}
	tracks := []TrackInfo{{Title: "one", Index: 1, Length: 100}}
	c := mustCandidates(t, tun)
	missing := &AlbumInfo{Album: "a", AlbumID: "id-1", DataSource: "MusicBrainz", Tracks: tracks}
	present := &AlbumInfo{Album: "b", AlbumID: "id-2", DataSource: "MusicBrainz", Label: "Harbour", Tracks: tracks}
	if c.Add(items, missing, evalDate) {
		t.Error("a candidate with no label was admitted under required = [label]")
	}
	if !c.Add(items, present, evalDate) {
		t.Error("Add(present) = false, want true")
	}
}

// TestNewCandidatesReportsABadPatternAsValidateDoes proves a bad
// preferred pattern is refused where the accumulator is built, with the
// error Validate gives, rather than scored with the pattern dropped.
func TestNewCandidatesReportsABadPatternAsValidateDoes(t *testing.T) {
	tests := []struct {
		name string
		mut  func(*Tunables)
	}{
		{"preferred media", func(t *Tunables) { t.Preferred.Media = []string{"("} }},
		{"preferred countries", func(t *Tunables) { t.Preferred.Countries = []string{"("} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tun := testTunables()
			tt.mut(&tun)
			c, err := NewCandidates(tun)
			if c != nil || !errors.Is(err, errInvalidTunable) {
				t.Fatalf("NewCandidates = %v, %v; want nil and an error wrapping errInvalidTunable", c, err)
			}
			if want := tun.Validate().Error(); err.Error() != want {
				t.Errorf("NewCandidates error = %q, want Validate's %q", err, want)
			}
		})
	}
}

func TestAddAppliesIgnoredAgainstTheNonzeroView(t *testing.T) {
	// The m5 hazard's second site. The fixture is built so the candidate
	// carries "media" in the ADDED-key view at exactly 0.0 and carries
	// "album" nonzero. ignored = ["media"] must NOT drop it, because
	// beets iterates Distance.items(), which omits zero-weighted
	// penalties (distance.py:190-205, 240-241). The mutation that proves
	// this test fires: read AddedKeys() instead of nonzeroKeys().
	tun := testTunables()
	tun.Ignored = []string{"media"}
	items, info := ignoredFixture(t) // testdata/candidate/ignored-zero-media.json
	c := mustCandidates(t, tun)
	if !c.Add(items, info, evalDate) {
		t.Fatal("candidate dropped on a media penalty of exactly 0.0; ignored reads the nonzero view")
	}
	if !slices.Contains(c.All()[0].Dist.AddedKeys(), "media") {
		t.Fatal("the fixture no longer adds media at 0.0, so this test can no longer discriminate the two views")
	}
	if slices.Contains(c.All()[0].Dist.nonzeroKeys(), "media") {
		t.Fatal("the fixture's media penalty is nonzero, so this test can no longer discriminate the two views")
	}
}

func TestSortedIsStableOnAnExactDistanceTie(t *testing.T) {
	// Three candidates at identical distances, admitted in a known
	// order. This much is corpus-faithful (should-ask and
	// should-reject each carry exactly this shape), but it cannot prove
	// stability: Go's pdqsort performs zero swaps on an all-equal-key
	// slice at any length, so slices.SortFunc in place of
	// slices.SortStableFunc would still pass here.
	c := candidatesWithEqualDistances(t, "first", "second", "third")
	got := make([]string, 0, 3)
	for _, cand := range c.Sorted() {
		got = append(got, cand.Info.AlbumID)
	}
	if !slices.Equal(got, []string{"first", "second", "third"}) {
		t.Errorf("Sorted = %v, want insertion order preserved across an exact tie (match.py:326-328)", got)
	}
}

// TestSortedIsStableAcrossAlternatingDistances is the fixture that can
// actually discriminate slices.SortFunc from slices.SortStableFunc.
// Thirteen candidates alternate between two distance values by
// insertion index; at twelve or fewer elements pdqsort sorts the slice
// with insertion sort, which preserves the order of equal keys, and at
// thirteen or more it takes the partitioning path, which reorders them
// (verified: identical output at n=12, divergent at n=13). Sorted must
// return the low-distance group first, each group in insertion order,
// proving both that Sorted orders ascending and that the tie within
// each group is broken by insertion order.
func TestSortedIsStableAcrossAlternatingDistances(t *testing.T) {
	const n = 13
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", i)
	}
	c := candidatesWithAlternatingDistances(t, ids...)

	var want []string
	for i, id := range ids {
		if i%2 == 0 { // low-distance group, in insertion order
			want = append(want, id)
		}
	}
	for i, id := range ids {
		if i%2 != 0 { // high-distance group, in insertion order
			want = append(want, id)
		}
	}

	got := make([]string, 0, n)
	for _, cand := range c.Sorted() {
		got = append(got, cand.Info.AlbumID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("Sorted = %v, want %v (ascending distance, stable within each group)", got, want)
	}
}

// candidateFixture is the decoded shape of a testdata/candidate/*.json
// fixture: a hand-authored items and info pair, never a corpus case
// (the assertion-discipline rule for the ignored-nonzero-view gap,
// which no committed case exercises).
type candidateFixture struct {
	Items []ItemFields
	Info  AlbumInfo
}

// ignoredFixture reads testdata/candidate/ignored-zero-media.json: one
// item and one candidate built so the candidate's media penalty is
// exactly 0.0 while its album penalty is nonzero, discriminating
// nonzeroKeys from AddedKeys.
func ignoredFixture(t *testing.T) ([]ItemFields, *AlbumInfo) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "candidate", "ignored-zero-media.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx candidateFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(fx.Items) == 0 || len(fx.Info.Tracks) == 0 {
		t.Fatal("fixture is empty; want at least one item and one track")
	}
	return fx.Items, &fx.Info
}

// candidatesWithEqualDistances returns an accumulator carrying one
// candidate per id, in the given order, each scored at the same
// distance under DefaultTunables' weights: a single "album" penalty of
// 0.5 on every candidate, so Sorted's stability is the only thing that
// can distinguish their order.
func candidatesWithEqualDistances(t *testing.T, ids ...string) *Candidates {
	t.Helper()
	tun := testTunables()
	c := mustCandidates(t, tun)
	for _, id := range ids {
		dist := NewDistance(tun)
		dist.Add("album", 0.5)
		info := &AlbumInfo{Album: id, AlbumID: id, DataSource: "MusicBrainz"}
		key := identity{Source: info.DataSource, AlbumID: info.AlbumID}
		c.order = append(c.order, key)
		c.byID[key] = Candidate{Info: info, Dist: dist}
	}
	return c
}

// candidatesWithAlternatingDistances returns an accumulator carrying
// one candidate per id, in the given order, whose distance alternates
// by insertion index between a low value (even index) and a high value
// (odd index), so Sorted's output must reorder the two groups while
// preserving each group's insertion order.
func candidatesWithAlternatingDistances(t *testing.T, ids ...string) *Candidates {
	t.Helper()
	tun := testTunables()
	c := mustCandidates(t, tun)
	for i, id := range ids {
		dist := NewDistance(tun)
		if i%2 == 0 {
			dist.Add("album", 0.3)
		} else {
			dist.Add("album", 0.7)
		}
		info := &AlbumInfo{Album: id, AlbumID: id, DataSource: "MusicBrainz"}
		key := identity{Source: info.DataSource, AlbumID: info.AlbumID}
		c.order = append(c.order, key)
		c.byID[key] = Candidate{Info: info, Dist: dist}
	}
	return c
}

// TestRequiredFieldsFollowBeets holds Geoff's ruling on #193: beets tests
// a required field against None, and va is a bool that is never None,
// while year, original_year, and mediums hold 0 where Go cannot tell 0
// from absent. Requiring any of the four filters nothing, so a non-VA
// release, and one with the field at 0, is kept.
//
// Mutation: requiredFields["va"] tests !i.VA again.
func TestRequiredFieldsFollowBeets(t *testing.T) {
	items := []ItemFields{{Title: "one", Track: 1, Length: 100}}
	tracks := []TrackInfo{{Title: "one", Index: 1, Length: 100}}
	tests := []struct {
		field string
		info  *AlbumInfo
	}{
		{"va", &AlbumInfo{Album: "a", AlbumID: "id-va", DataSource: "MusicBrainz", VA: false,
			Year: 1999, OriginalYear: 1999, Mediums: 1, Tracks: tracks}},
		{"year", &AlbumInfo{Album: "a", AlbumID: "id-year", DataSource: "MusicBrainz", Year: 0,
			OriginalYear: 1999, Mediums: 1, Tracks: tracks}},
		{"original_year", &AlbumInfo{Album: "a", AlbumID: "id-original-year", DataSource: "MusicBrainz", Year: 1999,
			OriginalYear: 0, Mediums: 1, Tracks: tracks}},
		{"mediums", &AlbumInfo{Album: "a", AlbumID: "id-mediums", DataSource: "MusicBrainz", Year: 1999,
			OriginalYear: 1999, Mediums: 0, Tracks: tracks}},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			tun := testTunables()
			tun.Required = []string{tt.field}
			c := mustCandidates(t, tun)
			if !c.Add(items, tt.info, evalDate) {
				t.Errorf("required = [%s] dropped a release beets keeps", tt.field)
			}
		})
	}
}
