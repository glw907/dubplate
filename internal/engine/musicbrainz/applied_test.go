package musicbrainz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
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
