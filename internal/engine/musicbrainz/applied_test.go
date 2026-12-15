package musicbrainz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// boundedRelease is a one-track release whose album credit carries a
// join phrase of n bytes.
func boundedRelease(n int) *Release {
	credit := []creditPart{newCreditPart(strings.Repeat("&", n), "11111111-1111-4111-8111-111111111111", "A")}
	return &Release{
		ID:           "22222222-2222-4222-8222-222222222222",
		Title:        "Bounded",
		ArtistCredit: credit,
		Media: []medium{{Position: 1, Tracks: []track{{Position: 1, Title: "One",
			Recording: recording{ID: "33333333-3333-4333-8333-333333333333", ArtistCredit: credit}}}}},
	}
}

// A lookup of a release too large to store an applied form for keeps its
// candidate: the matcher's answers must not depend on the bound, so only
// the applied release is missing.
//
// Mutation: AlbumForID returns ApplyRelease's error (the lookup fails).
func TestAlbumForIDKeepsAnOversizedCandidate(t *testing.T) {
	rel := boundedRelease(600_000)
	body, err := json.Marshal(rel)
	if err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	}))

	info, lookup, err := c.AlbumForID(context.Background(), rel.ID, matcher.DefaultTunables())
	if err != nil {
		t.Fatalf("AlbumForID: %v", err)
	}
	if info == nil || info.AlbumID != rel.ID || len(info.Tracks) != 1 {
		t.Errorf("info = %+v, want release %s with one track", info, rel.ID)
	}
	if lookup.Applied != nil {
		t.Errorf("applied = %+v, want none", lookup.Applied)
	}
}

// A release whose credits carry more than a megabyte of text is refused
// before its applied form is built: the release's credit and the track's
// each count, so a 600,000-byte join phrase on both is over.
//
// Mutation: ApplyRelease skips the bound (the over case passes).
func TestApplyReleaseBoundsCreditText(t *testing.T) {
	tests := []struct {
		name    string
		joinLen int
		refused bool
	}{
		{name: "a box set's credits", joinLen: 200_000, refused: false},
		{name: "over a megabyte", joinLen: 600_000, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ApplyRelease(boundedRelease(tt.joinLen), nil, matcher.DefaultTunables(), libraryApply)
			if refused := errors.Is(err, errMalformed); refused != tt.refused {
				t.Fatalf("ApplyRelease error = %v, want refused %v", err, tt.refused)
			}
			if !tt.refused && (got == nil || len(got.Tracks) != 1) {
				t.Errorf("ApplyRelease = %+v, want one track", got)
			}
		})
	}
}

// A release's URL relations are kept as links when each is an https
// address with no userinfo, and only the first 100 of those are kept.
// The release carries a purchase link, an http link, a link with
// userinfo, and then 100 more https links, the last of them the 101st
// that passes the rules.
//
// Mutations: linkOf ignores httpsOnly (the http link is kept), and the
// bound is dropped (the 101st is kept).
func TestAppliedReleaseLinks(t *testing.T) {
	const purchase = "https://shop.example.com/album/bounded"
	rel := boundedRelease(1)
	urlRel := func(typ, addr string) relation {
		return relation{TargetType: "url", Type: typ, Direction: "forward", URL: &relationURL{Resource: addr}}
	}
	rel.Relations = []relation{
		urlRel("purchase for download", purchase),
		urlRel("free streaming", "http://stream.example.com/bounded"),
		urlRel("discogs", "https://user:secret@www.discogs.com/release/1"),
	}
	for i := range 100 {
		rel.Relations = append(rel.Relations, urlRel("streaming", "https://stream.example.com/"+strconv.Itoa(i)))
	}

	got, err := ApplyRelease(rel, nil, matcher.DefaultTunables(), libraryApply)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Links) != 100 {
		t.Fatalf("kept %d links, want 100", len(got.Links))
	}
	if got.Links[0] != (ArtistLink{Type: "purchase for download", URL: purchase}) {
		t.Errorf("first link = %+v, want the purchase link", got.Links[0])
	}
	if last := got.Links[99]; last.URL != "https://stream.example.com/98" {
		t.Errorf("last kept link = %q, want https://stream.example.com/98", last.URL)
	}
	for _, l := range got.Links {
		switch l.URL {
		case "http://stream.example.com/bounded", "https://user:secret@www.discogs.com/release/1", "https://stream.example.com/99":
			t.Errorf("kept %q, want it dropped", l.URL)
		}
	}
}

// A pseudo-release takes its links from the release it translates, the
// one that is sold, and none of its own.
//
// Mutation: ApplyRelease reads the links from rel (the pseudo's link is
// kept).
func TestAppliedReleaseLinksOfAPseudoRelease(t *testing.T) {
	const sold = "https://shop.example.com/album/actual"
	urlRel := func(addr string) []relation {
		return []relation{{TargetType: "url", Type: "purchase for download", Direction: "forward", URL: &relationURL{Resource: addr}}}
	}
	pseudo := boundedRelease(1)
	pseudo.Relations = urlRel("https://shop.example.com/album/pseudo")
	actual := boundedRelease(1)
	actual.ID = "44444444-4444-4444-8444-444444444444"
	actual.Relations = urlRel(sold)

	got, err := ApplyRelease(pseudo, actual, matcher.DefaultTunables(), libraryApply)
	if err != nil {
		t.Fatal(err)
	}
	want := []ArtistLink{{Type: "purchase for download", URL: sold}}
	if !slices.Equal(got.Links, want) {
		t.Errorf("links = %+v, want %+v", got.Links, want)
	}
}
