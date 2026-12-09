package intake

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// TestServiceRouteUnlistedRefusesAnotherMembersAlbum: route_unlisted on
// another member's pushed-back album answers exactly as an unknown id
// does, and leaves that album's collection, names, and state as they
// were.
//
// Mutation: ownedState reads the submission without its uploader.
func TestServiceRouteUnlistedRefusesAnotherMembersAlbum(t *testing.T) {
	h, seam := newTestService(t)
	ann, bo := member(t, h), member(t, h)
	bos := inState(t, seam.subs, bo, statePushedBack, 10)
	unknown := mustParseID(t, "ffffffffffffffffffffffffffffffff")
	route := func(sub id.ID) *ops.Error {
		_, err := seam.RouteUnlisted(deadline(t), actorOf(ann), ops.RouteUnlistedRequest{
			SubmissionID: sub, EnteredArtist: "Artist", EnteredAlbum: "Album"})
		return opsError(t, err)
	}

	other, missing := route(bos.id), route(unknown)

	if other.Code != ops.CodeNotFound {
		t.Fatalf("another member's album answered %q, want not_found", other.Code)
	}
	if !reflect.DeepEqual(other, missing) {
		t.Errorf("another member's album answered %+v, an unknown id %+v: they must be identical", other, missing)
	}
	if got := stateOf(t, h, bos.id); got != "pushed_back" {
		t.Errorf("state = %q, want pushed_back", got)
	}
	if got := collectionNameOf(t, h, bos.id); got != "Library" {
		t.Errorf("collection = %q, want Library", got)
	}
	var artist sql.NullString
	if err := h.QueryRow(deadline(t), `SELECT entered_artist FROM submissions WHERE id = ?`, bos.id).Scan(&artist); err != nil {
		t.Fatal(err)
	}
	if artist.Valid {
		t.Errorf("entered_artist = %q, want NULL", artist.String)
	}
}

// TestServiceRouteUnlistedLandsInUnlistedMusic is AC 26's landing: a
// pushed-back album routed with the form is accepted in "Unlisted music"
// with no second upload, its entered fields written as the member typed
// them less surrounding space, and its match cleared.
//
// Mutation: route_unlisted keeps the album's collection.
func TestServiceRouteUnlistedLandsInUnlistedMusic(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	c := inState(t, seam.subs, uploader, statePushedBack, 10, 20)
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET mb_release_id = 'stale', match_candidate = '{}' WHERE id = ?`, c.id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	year := 1977

	resp, err := seam.RouteUnlisted(deadline(t), actorOf(uploader), ops.RouteUnlistedRequest{
		SubmissionID: c.id, EnteredArtist: "  The Artist ", EnteredAlbum: "The Album\t", EnteredYear: &year,
	})
	if err != nil {
		t.Fatalf("RouteUnlisted: %v", err)
	}

	if resp.State != "accepted" {
		t.Errorf("answer state = %q, want accepted", resp.State)
	}
	if got := collectionNameOf(t, h, c.id); got != "Unlisted music" {
		t.Errorf("collection = %q, want Unlisted music", got)
	}
	var artist, album string
	var gotYear int
	var release, candidate sql.NullString
	if err := h.QueryRow(deadline(t), `SELECT entered_artist, entered_album, entered_year, mb_release_id, match_candidate
		FROM submissions WHERE id = ?`, c.id).Scan(&artist, &album, &gotYear, &release, &candidate); err != nil {
		t.Fatal(err)
	}
	if artist != "The Artist" || album != "The Album" || gotYear != 1977 {
		t.Errorf("entered = %q, %q, %d; want The Artist, The Album, 1977", artist, album, gotYear)
	}
	if release.Valid || candidate.Valid {
		t.Errorf("match = %v, %v; want both cleared", release, candidate)
	}
	if len(resp.Files) != 2 || !resp.Files[0].Received || !resp.Files[1].Received {
		t.Errorf("files = %+v, want the two received files, uploaded once", resp.Files)
	}
	assertStatesMatchEvents(t, h)
}

// TestServiceRouteUnlistedRefusesABadForm: each bad field answers
// invalid_request with its own detail and moves nothing, and an absent
// year is no fault.
//
// Mutation: the form takes a name of 513 bytes.
// Mutation: a too-long name answers the blank key.
func TestServiceRouteUnlistedRefusesABadForm(t *testing.T) {
	long := strings.Repeat("a", 513)
	tests := []struct {
		name   string
		req    ops.RouteUnlistedRequest
		detail ops.Detail
	}{
		{"an empty artist", ops.RouteUnlistedRequest{EnteredAlbum: "Album"}, ops.DetailBlankEnteredArtist},
		{"a blank artist", ops.RouteUnlistedRequest{EnteredArtist: " \t ", EnteredAlbum: "Album"}, ops.DetailBlankEnteredArtist},
		{"a 513-byte artist", ops.RouteUnlistedRequest{EnteredArtist: long, EnteredAlbum: "Album"}, ops.DetailLongEnteredArtist},
		{"an empty album", ops.RouteUnlistedRequest{EnteredArtist: "Artist"}, ops.DetailBlankEnteredAlbum},
		{"a blank album", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: "  "}, ops.DetailBlankEnteredAlbum},
		{"a 513-byte album", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: long}, ops.DetailLongEnteredAlbum},
		{"year 999", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: "Album", EnteredYear: new(999)}, ops.DetailEnteredYear},
		{"year 10000", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: "Album", EnteredYear: new(10000)}, ops.DetailEnteredYear},
		{"no fault, at the low bounds", ops.RouteUnlistedRequest{EnteredArtist: strings.Repeat("a", 512), EnteredAlbum: "Album", EnteredYear: new(1000)}, ""},
		{"no fault, with no year", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: strings.Repeat("a", 512)}, ""},
		{"no fault, at the top year", ops.RouteUnlistedRequest{EnteredArtist: "Artist", EnteredAlbum: "Album", EnteredYear: new(9999)}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			c := inState(t, seam.subs, uploader, statePushedBack, 10)
			tt.req.SubmissionID = c.id

			_, err := seam.RouteUnlisted(deadline(t), actorOf(uploader), tt.req)

			if tt.detail == "" {
				if err != nil {
					t.Fatalf("RouteUnlisted: %v", err)
				}
				return
			}
			if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != tt.detail {
				t.Errorf("code %q detail %q, want invalid_request and %q", e.Code, e.Detail, tt.detail)
			}
			if got := stateOf(t, h, c.id); got != "pushed_back" {
				t.Errorf("state = %q after a refused form, want pushed_back", got)
			}
		})
	}
}
