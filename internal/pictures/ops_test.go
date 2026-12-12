package pictures

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/ops"
)

// subPending is memberA's album that is still uploading, and subOther
// memberB's, neither accepted.
const (
	subPending = "80000000000000000000000000000008"
	subOther   = "90000000000000000000000000000009"
)

// fakeSubmissions answers GetSubmission as intake's service does for a
// submission not yet accepted: the member who holds it gets it, and any
// other caller not_found.
type fakeSubmissions struct {
	ops.Submissions
	owners map[id.ID]identity.UserID
}

func (f fakeSubmissions) GetSubmission(_ context.Context, actor identity.Actor, req ops.GetSubmissionRequest) (ops.GetSubmissionResponse, error) {
	if owner, ok := f.owners[req.SubmissionID]; ok && owner == actor.UserID() {
		return ops.GetSubmissionResponse{SubmissionID: req.SubmissionID, State: "uploading"}, nil
	}
	return ops.GetSubmissionResponse{}, ops.NewError(ops.CodeNotFound, "no such submission")
}

// opsFixture is the artist fixture with every kind of row a submission's
// pictures read: two matched uploads of one release, a compilation of
// it, two unlisted albums whose members entered one name, and two
// uploads not yet accepted.
type opsFixture struct {
	*artistFixture
	v *Service
}

func newOpsFixture(t *testing.T) *opsFixture {
	t.Helper()
	f := &opsFixture{artistFixture: newArtistFixture(t)}
	for _, s := range []submission{
		{id: subA, member: memberA, unit: "album", st: "accepted", at: 10, credits: [][2]string{{portishead, "Portishead"}}},
		{id: subB, member: memberB, unit: "album", st: "accepted", at: 20, credits: [][2]string{{portishead, "Portishead"}, {beth, "Beth Gibbons"}}},
		{id: subComp, member: memberB, unit: "album", st: "accepted", at: 30,
			credits: [][2]string{{musicbrainz.VariousArtistsID, "Various Artists"}, {trackArtist(1), "Track One"}, {trackArtist(2), "Track Two"}}},
		{id: subUnlistA, member: memberA, unit: "album", st: "accepted", at: 40, entered: "Linton Kwesi Johnson"},
		{id: subUnlistB, member: memberB, unit: "album", st: "accepted", at: 50, entered: "Linton Kwesi Johnson"},
		{id: subPending, member: memberA, unit: "album", st: "uploading", at: 60},
		{id: subOther, member: memberB, unit: "album", st: "uploading", at: 70},
	} {
		f.seed(t, s)
	}
	accepted, err := intake.AcceptedSubmissions(t.Context(), f.h, func(id.ID) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range accepted {
		if err := f.s.writeArtists(t.Context(), sub); err != nil {
			t.Fatal(err)
		}
	}
	// The release's cover is red, brought in by subA; subUnlistA's is
	// blue; subUnlistB has none yet.
	for _, c := range []struct {
		sub, member, release string
		image                []byte
	}{
		{subA, memberA, "76df3287-6cda-33eb-8e9a-044b5e15ffdd", solid(t, 800, 800, red)},
		{subUnlistA, memberA, "", solid(t, 800, 800, blue)},
	} {
		n, err := normalize(t.Context(), c.image)
		if err != nil {
			t.Fatal(err)
		}
		a := intake.AcceptedAlbum{Submission: mustID(t, c.sub), Uploader: identity.UserID(mustID(t, c.member)), ReleaseID: c.release}
		if err := f.s.writeCover(t.Context(), a, &kept{pic: n, source: "files"}); err != nil {
			t.Fatal(err)
		}
	}
	// Portishead has a green photo of its own; Track One is still
	// waiting for a walk; every other artist's walk found nothing.
	green, err := normalize(t.Context(), solid(t, 600, 600, green))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.writeFile(green); err != nil {
		t.Fatal(err)
	}
	exec(t, f.h, `INSERT INTO pictures (id, hash, width, height, bytes, created_at) VALUES (?, ?, 600, 600, ?, 1)`,
		id.New(), green.hash[:], len(green.jpeg))
	exec(t, f.h, `UPDATE artist_photos SET state = 'none' WHERE mb_artist_id IS NOT ? OR mb_artist_id IS NULL`, trackArtist(1))
	exec(t, f.h, `UPDATE artist_photos SET state = 'found', source = 'wikimedia_commons', credit = 'A. Photographer',
		license = 'CC BY-SA 4.0', source_url = 'https://commons.wikimedia.org/wiki/File:P.jpg',
		picture_id = (SELECT id FROM pictures WHERE hash = ?) WHERE mb_artist_id = ?`, green.hash[:], portishead)
	f.v = f.s.Service(fakeSubmissions{owners: map[id.ID]identity.UserID{
		mustID(t, subPending): identity.UserID(mustID(t, memberA)),
		mustID(t, subOther):   identity.UserID(mustID(t, memberB)),
	}}, t.TempDir(), slog.New(slog.DiscardHandler))
	return f
}

// actor is the network actor of the member whose id is m.
func actor(t *testing.T, m string) identity.Actor {
	t.Helper()
	return identity.NetworkActor(identity.Identity{Address: m + "@example.invalid", UserID: identity.UserID(mustID(t, m)),
		Username: m, Channel: identity.ChannelCookie}, time.Unix(1, 0), "192.0.2.1")
}

// hashOf is the SHA-256, in hex, of the stored file img became, read
// from disk rather than from any row the operations read.
func (f *opsFixture) hashOf(t *testing.T, img []byte) *string {
	t.Helper()
	n, err := normalize(t.Context(), img)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(f.s.dir, hex.EncodeToString(n.hash[:])[:2], hex.EncodeToString(n.hash[:])+".jpg"))
	if err != nil {
		t.Fatalf("the picture is not stored: %v", err)
	}
	sum := sha256.Sum256(stored)
	return new(hex.EncodeToString(sum[:]))
}

// artistID reads the id of the artist row keyed by mbid, or by the
// entered name and the submission sub.
func (f *opsFixture) artistID(t *testing.T, mbid, sub string) id.ID {
	t.Helper()
	var row id.ID
	var err error
	if mbid != "" {
		err = f.h.QueryRow(t.Context(), `SELECT id FROM artist_photos WHERE mb_artist_id = ?`, mbid).Scan(&row)
	} else {
		err = f.h.QueryRow(t.Context(), `SELECT id FROM artist_photos WHERE submission_id = ?`, mustID(t, sub)).Scan(&row)
	}
	if err != nil {
		t.Fatalf("artist %s%s: %v", mbid, sub, err)
	}
	return row
}

// TestGetSubmissionPictures proves each kind of row reads as its
// member sees it: whose upload brought each picture in, the
// fallback to the carrier's cover, and the refusals.
func TestGetSubmissionPictures(t *testing.T) {
	f := newOpsFixture(t)
	red, blue := f.hashOf(t, solid(t, 800, 800, red)), f.hashOf(t, solid(t, 800, 800, blue))
	greenHash := f.hashOf(t, solid(t, 600, 600, green))
	cover := func(hash *string, canChange bool) ops.Picture {
		return ops.Picture{State: "found", Hash: hash, Source: new("files"), CanChange: canChange}
	}
	portisheadPhoto := func(isNew, canChange bool) ops.ArtistPicture {
		return ops.ArtistPicture{ArtistID: f.artistID(t, portishead, ""), Name: "Portishead", New: isNew, State: "found",
			Hash: greenHash, Source: new("wikimedia_commons"), Credit: new("A. Photographer"), License: new("CC BY-SA 4.0"),
			SourceURL: new("https://commons.wikimedia.org/wiki/File:P.jpg"), CanChange: canChange}
	}
	tests := []struct {
		name  string
		sub   string
		as    string
		admin bool
		want  ops.GetSubmissionPicturesResponse
	}{
		{name: "a matched album whose artist is new", sub: subA, as: memberA, want: ops.GetSubmissionPicturesResponse{
			Cover:   cover(red, true),
			Artists: []ops.ArtistPicture{portisheadPhoto(true, true)},
		}},
		{name: "a matched album whose artist another member brought", sub: subB, as: memberB, want: ops.GetSubmissionPicturesResponse{
			Cover: cover(red, false),
			Artists: []ops.ArtistPicture{
				portisheadPhoto(false, false),
				{ArtistID: f.artistID(t, beth, ""), Name: "Beth Gibbons", New: true, State: "fallback", Hash: red, CanChange: true},
			},
		}},
		{name: "a compilation", sub: subComp, as: memberB, want: ops.GetSubmissionPicturesResponse{
			Cover: cover(red, false),
			Artists: []ops.ArtistPicture{
				{ArtistID: f.artistID(t, trackArtist(1), ""), Name: "Track One", New: true, State: "looking", CanChange: true},
				{ArtistID: f.artistID(t, trackArtist(2), ""), Name: "Track Two", New: true, State: "fallback", Hash: red, CanChange: true},
			},
		}},
		{name: "an unlisted album", sub: subUnlistA, as: memberA, want: ops.GetSubmissionPicturesResponse{
			Cover: cover(blue, true),
			Artists: []ops.ArtistPicture{
				{ArtistID: f.artistID(t, "", subUnlistA), Name: "Linton Kwesi Johnson", New: true, State: "fallback", Hash: blue, CanChange: true},
			},
		}},
		{name: "an unlisted album with no cover yet", sub: subUnlistB, as: memberB, want: ops.GetSubmissionPicturesResponse{
			Cover: ops.Picture{State: "looking"},
			Artists: []ops.ArtistPicture{
				{ArtistID: f.artistID(t, "", subUnlistB), Name: "Linton Kwesi Johnson", New: true, State: "none", CanChange: true},
			},
		}},
		{name: "an admin reads another member's album", sub: subB, as: memberA, admin: true, want: ops.GetSubmissionPicturesResponse{
			Cover: cover(red, true),
			Artists: []ops.ArtistPicture{
				portisheadPhoto(false, true),
				{ArtistID: f.artistID(t, beth, ""), Name: "Beth Gibbons", New: true, State: "fallback", Hash: red, CanChange: true},
			},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			granted := ops.PrivilegeMember
			if tt.admin {
				granted = ops.PrivilegeAdmin
			}
			got, err := f.v.GetSubmissionPictures(t.Context(), actor(t, tt.as), granted, ops.GetSubmissionPicturesRequest{SubmissionID: mustID(t, tt.sub)})
			if err != nil {
				t.Fatalf("GetSubmissionPictures() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetSubmissionPictures() =\n%s\nwant\n%s", describe(got), describe(tt.want))
			}
		})
	}

	for _, tt := range []struct {
		name string
		sub  string
		as   string
		want ops.Code
	}{
		{"another member's accepted album", subB, memberA, ops.CodeNotFound},
		{"another member's album not yet accepted", subOther, memberA, ops.CodeNotFound},
		{"an unknown id", "ffffffffffffffffffffffffffffffff", memberA, ops.CodeNotFound},
		{"the member's own album not yet accepted", subPending, memberA, ops.CodeConflict},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.v.GetSubmissionPictures(t.Context(), actor(t, tt.as), ops.PrivilegeMember, ops.GetSubmissionPicturesRequest{SubmissionID: mustID(t, tt.sub)})
			if got := ops.CodeOf(err); got != tt.want {
				t.Errorf("GetSubmissionPictures() code = %s (%v), want %s", got, err, tt.want)
			}
		})
	}
}

// describe renders a response with its pointers followed, for a
// readable failure.
func describe(r ops.GetSubmissionPicturesResponse) string {
	s := func(p *string) string {
		if p == nil {
			return "nil"
		}
		return *p
	}
	out := "cover " + r.Cover.State + " " + s(r.Cover.Hash) + " " + s(r.Cover.Source)
	if r.Cover.CanChange {
		out += " changeable"
	}
	for _, a := range r.Artists {
		out += "\n  " + a.ArtistID.String() + " " + a.Name + " " + a.State + " " + s(a.Hash) + " " + s(a.Source) + " " + s(a.Credit)
		if a.New {
			out += " new"
		}
		if a.CanChange {
			out += " changeable"
		}
	}
	return out
}

// photoOf reads the state, source, and picture hash of the artist row
// row.
func (f *opsFixture) photoOf(t *testing.T, row id.ID) (state string, source sql.NullString, hash []byte) {
	t.Helper()
	err := f.h.QueryRow(t.Context(), `SELECT a.state, a.source, p.hash FROM artist_photos a
		LEFT JOIN pictures p ON p.id = a.picture_id WHERE a.id = ?`, row).Scan(&state, &source, &hash)
	if err != nil {
		t.Fatal(err)
	}
	return state, source, hash
}

// TestUploadPictureSetsIt proves an upload stores the image re-encoded
// and makes it the picture, with the uploader as its source and the
// walk's credit cleared, for a photo and for a cover.
func TestUploadPictureSetsIt(t *testing.T) {
	f := newOpsFixture(t)
	upload := encodePNG(t, gradient(640, 520))
	row := f.artistID(t, portishead, "")
	got, err := f.v.UploadPicture(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: upload})
	if err != nil {
		t.Fatalf("UploadPicture() error = %v", err)
	}
	stored := f.hashOf(t, upload)
	if want := (ops.Picture{State: "found", Hash: stored, Source: new("upload"), CanChange: true}); !reflect.DeepEqual(got.Picture, want) {
		t.Errorf("UploadPicture() = %+v, want %+v", got.Picture, want)
	}
	state, source, hash := f.photoOf(t, row)
	if state != "found" || source.String != "upload" || hex.EncodeToString(hash) != *stored {
		t.Errorf("row = %s %v %x, want found upload %s", state, source, hash, *stored)
	}
	var credit sql.NullString
	if err := f.h.QueryRow(t.Context(), `SELECT credit FROM artist_photos WHERE id = ?`, row).Scan(&credit); err != nil || credit.Valid {
		t.Errorf("credit = %v (%v), want NULL: the walk's credit belongs to the walk's picture", credit, err)
	}

	cover := encodeJPEG(t, gradient(900, 700))
	sub := mustID(t, subUnlistA)
	if _, err := f.v.UploadPicture(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.UploadPictureRequest{Kind: "cover", SubmissionID: &sub, Image: cover}); err != nil {
		t.Fatalf("UploadPicture(cover) error = %v", err)
	}
	read, err := f.v.GetSubmissionPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember, ops.GetSubmissionPicturesRequest{SubmissionID: sub})
	if err != nil {
		t.Fatal(err)
	}
	if want := f.hashOf(t, cover); read.Cover.Hash == nil || *read.Cover.Hash != *want || *read.Cover.Source != "upload" {
		t.Errorf("cover after the upload = %s, want the uploaded %s", describe(read), *want)
	}
	// The artist on the fallback now shows the uploaded cover.
	if a := read.Artists[0]; a.State != "fallback" || *a.Hash != *f.hashOf(t, cover) {
		t.Errorf("artist after the upload = %+v, want the fallback to the new cover", a)
	}
}

// TestUploadPictureRefusesABadImage proves each image the server can't
// take answers invalid_request with its detail, and changes nothing.
func TestUploadPictureRefusesABadImage(t *testing.T) {
	f := newOpsFixture(t)
	row := f.artistID(t, beth, "")
	oversize := make([]byte, 10_000_001)
	copy(oversize, encodeJPEG(t, gradient(600, 600)))
	whole := encodePNG(t, gradient(800, 800))
	for _, tt := range []struct {
		name  string
		image []byte
		want  ops.Detail
	}{
		{"an HTML file", []byte("<!DOCTYPE html><html><body>no</body></html>"), ops.DetailPictureFormat},
		{"no image at all", nil, ops.DetailPictureFormat},
		{"a truncated PNG", whole[:len(whole)/2], ops.DetailPictureFormat},
		{"one byte past 10 MB", oversize, ops.DetailPictureTooLarge},
		{"41 megapixels", pngDeclaring(t, 6403, 6403), ops.DetailPictureTooComplex},
		{"a 16-bit PNG past the decode budget", readTestdata(t, "deep.png"), ops.DetailPictureTooComplex},
		{"a progressive JPEG past the decode budget", readTestdata(t, "progressive.jpg"), ops.DetailPictureTooComplex},
		{"499 px tall", encodePNG(t, gradient(800, 499)), ops.DetailPictureTooSmall},
		{"499 px wide", encodeJPEG(t, gradient(499, 800)), ops.DetailPictureTooSmall},
		{"a sliver past the side limit", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 10001, 1))), ops.DetailPictureTooSmall},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.v.UploadPicture(t.Context(), actor(t, memberB), ops.PrivilegeMember,
				ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: tt.image})
			opsErr, ok := errors.AsType[*ops.Error](err)
			if !ok || opsErr.Code != ops.CodeInvalidRequest || opsErr.Detail != tt.want {
				t.Fatalf("UploadPicture() error = %v, want invalid_request with %s", err, tt.want)
			}
			if strings.Contains(opsErr.Reason, ": ") {
				t.Errorf("reason %q carries a wrapped error's text, want the fixed reason", opsErr.Reason)
			}
			if state, source, hash := f.photoOf(t, row); state != "none" || source.Valid || hash != nil {
				t.Errorf("row = %s %v %x after a refusal, want it unchanged", state, source, hash)
			}
		})
	}
	// 500 x 500 is the smallest an upload may be.
	if _, err := f.v.UploadPicture(t.Context(), actor(t, memberB), ops.PrivilegeMember,
		ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: encodePNG(t, gradient(500, 500))}); err != nil {
		t.Errorf("a 500 x 500 upload = %v, want it set", err)
	}
}

// TestUploadPictureGivesUpOnAHeldGate proves an upload that can't get
// the decode slot within its wait answers unavailable with busy, and
// changes nothing.
func TestUploadPictureGivesUpOnAHeldGate(t *testing.T) {
	f := newOpsFixture(t)
	f.v.wait = 20 * time.Millisecond
	release, err := acquireDecode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	row := f.artistID(t, beth, "")
	start := time.Now()
	_, err = f.v.UploadPicture(t.Context(), actor(t, memberB), ops.PrivilegeMember,
		ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: encodePNG(t, gradient(600, 600))})
	opsErr, ok := errors.AsType[*ops.Error](err)
	if !ok || opsErr.Code != ops.CodeUnavailable || opsErr.Detail != ops.DetailBusy {
		t.Fatalf("UploadPicture() error = %v, want unavailable with busy", err)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("waited %v for the slot, want about the 20 ms the test set", waited)
	}
	if state, _, hash := f.photoOf(t, row); state != "none" || hash != nil {
		t.Errorf("row = %s %x after giving up, want it unchanged", state, hash)
	}
	if got := f.s.Service(nil, "", slog.New(slog.DiscardHandler)).wait; got != 10*time.Second {
		t.Errorf("an operation's wait = %v, want 10s", got)
	}
}

// TestUploadPictureRefusesASharedRow proves a member who carries a
// picture's album or artist, but did not bring it in, may not change
// it, and that a row no member brought in is an admin's alone.
func TestUploadPictureRefusesASharedRow(t *testing.T) {
	f := newOpsFixture(t)
	exec(t, f.h, `UPDATE artist_photos SET user_id = NULL WHERE mb_artist_id = ?`, trackArtist(1))
	orphan := f.artistID(t, trackArtist(1), "")
	subB, portisheadRow := mustID(t, subB), f.artistID(t, portishead, "")
	image := encodePNG(t, gradient(600, 600))
	for _, tt := range []struct {
		name string
		as   string
		req  ops.UploadPictureRequest
	}{
		{"the cover of a release another member brought in", memberB, ops.UploadPictureRequest{Kind: "cover", SubmissionID: &subB, Image: image}},
		{"the photo of an artist another member brought in", memberB, ops.UploadPictureRequest{Kind: "photo", ArtistID: &portisheadRow, Image: image}},
		{"a photo no member brought in", memberB, ops.UploadPictureRequest{Kind: "photo", ArtistID: &orphan, Image: image}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.v.UploadPicture(t.Context(), actor(t, tt.as), ops.PrivilegeMember, tt.req)
			if got := ops.CodeOf(err); got != ops.CodeForbidden {
				t.Errorf("UploadPicture() code = %s (%v), want forbidden", got, err)
			}
		})
	}
	if _, err := f.v.UploadPicture(t.Context(), actor(t, memberB), ops.PrivilegeAdmin,
		ops.UploadPictureRequest{Kind: "photo", ArtistID: &orphan, Image: image}); err != nil {
		t.Errorf("an admin's upload to a row no member brought in = %v, want it set", err)
	}
}
