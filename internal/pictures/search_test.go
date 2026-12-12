package pictures

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
)

// A searchCall is what a source saw of one search.
type searchCall struct {
	kind    kind
	mode    mode
	release string
	name    string
}

// A searchSource answers its candidates or its failure and records each
// call it sees.
type searchSource struct {
	cands []candidate
	err   error
	calls *[]searchCall
}

func (s searchSource) find(_ context.Context, t target, m mode) ([]candidate, error) {
	*s.calls = append(*s.calls, searchCall{kind: t.kind, mode: m, release: t.releaseID, name: t.name})
	return s.cands, s.err
}

// useSearchSource puts src in place of the adapter named name until t
// ends, keeping the others. No test in this package runs in parallel,
// which makes the swap safe.
func useSearchSource(t *testing.T, name string, src searchSource) {
	t.Helper()
	orig := adapters
	adapters = maps.Clone(orig)
	adapters[name] = func(sourceDeps) source { return src }
	t.Cleanup(func() { adapters = orig })
}

// useFreshCandidates gives the test a candidate cache of its own, so no
// other test's candidates count against its bound.
func useFreshCandidates(t *testing.T, f *opsFixture) {
	t.Helper()
	orig := candidatesOf
	c := newCandidateCache(f.s.now)
	candidatesOf = func(*Store) *candidateCache { return c }
	t.Cleanup(func() { candidatesOf = orig })
}

// pictureState is what a search must leave alone: the picture rows and
// the files under the pictures leaf.
func pictureState(t *testing.T, f *opsFixture) (int, []string) {
	t.Helper()
	var rows int
	if err := f.h.QueryRow(t.Context(), `SELECT count(*) FROM pictures`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	var files []string
	err := filepath.WalkDir(f.s.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows, files
}

// rowSnapshot reads every picture column of covers and artist_photos.
func rowSnapshot(t *testing.T, f *opsFixture) []string {
	t.Helper()
	var snap []string
	for _, q := range []string{
		`SELECT id || state || coalesce(source, '') || coalesce(credit, '') || coalesce(hex(picture_id), '') FROM covers ORDER BY id`,
		`SELECT id || state || coalesce(source, '') || coalesce(credit, '') || coalesce(hex(picture_id), '') FROM artist_photos ORDER BY id`,
	} {
		rows, err := f.h.Query(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			snap = append(snap, s)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return snap
}

// coverOf is the submission id sub names, as a request carries it.
func coverOf(t *testing.T, sub string) *id.ID {
	t.Helper()
	return new(mustID(t, sub))
}

// TestSearchPicturesStoresNothing proves a search answers each
// candidate a source found, re-encoded and held for the searcher, and
// changes no row and no file. Fixture: the ops fixture, populated with
// covers and photos, and fake sources in place of files and Wikimedia
// Commons, the two turned on by default.
func TestSearchPicturesStoresNothing(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "files", searchSource{calls: &calls, cands: []candidate{
		{data: solid(t, 900, 700, yellow), credit: "Yellow, from the files", license: "CC0", sourceURL: "https://example.org/y"},
		{data: solid(t, 200, 200, green)},
		{data: []byte("no image at all")},
	}})
	useSearchSource(t, "wikimedia_commons", searchSource{calls: &calls, cands: []candidate{
		{data: solid(t, 600, 600, green), credit: "A. Photographer"},
	}})
	rowsBefore, filesBefore := pictureState(t, f)
	snapBefore := rowSnapshot(t, f)

	got, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: "files"})
	if err != nil {
		t.Fatalf("SearchPictures(cover) error = %v", err)
	}
	if len(got.Candidates) != 1 {
		t.Fatalf("cover candidates = %+v, want the one image over the floor", got.Candidates)
	}
	c := got.Candidates[0]
	if c.CandidateID == "" || c.Width != 900 || c.Height != 700 || c.Credit == nil || *c.Credit != "Yellow, from the files" ||
		c.License == nil || *c.License != "CC0" || c.InUse || c.Fallback {
		t.Errorf("cover candidate = %+v, want 900 x 700, credited, licensed, not in use", c)
	}
	if want := []searchCall{{kind: kindCover, mode: modePicker}}; !reflect.DeepEqual(calls, want) {
		t.Errorf("source calls = %+v, want %+v", calls, want)
	}

	calls = nil
	portisheadRow := f.artistID(t, portishead, "")
	photo, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &portisheadRow, Source: "wikimedia_commons"})
	if err != nil {
		t.Fatalf("SearchPictures(photo) error = %v", err)
	}
	if want := []searchCall{{kind: kindPhoto, mode: modePicker, name: "Portishead"}}; !reflect.DeepEqual(calls, want) {
		t.Errorf("source calls = %+v, want %+v", calls, want)
	}
	if len(photo.Candidates) != 2 {
		t.Fatalf("photo candidates = %+v, want the source's one and the fallback cover", photo.Candidates)
	}
	if p := photo.Candidates[0]; !p.InUse || p.Fallback || p.Width != 600 || *p.Credit != "A. Photographer" {
		t.Errorf("the source's photo = %+v, want the green photo in use now", p)
	}
	fallback := photo.Candidates[1]
	if !fallback.Fallback || fallback.InUse || fallback.Width != 800 || fallback.Height != 800 {
		t.Errorf("the fallback = %+v, want subA's 800 x 800 red cover, not in use", fallback)
	}
	again, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &portisheadRow, Source: "wikimedia_commons"})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Candidates) != 2 || again.Candidates[1].CandidateID != fallback.CandidateID ||
		again.Candidates[0].CandidateID != photo.Candidates[0].CandidateID {
		t.Errorf("a second search = %+v, want the same candidate ids as %+v", again.Candidates, photo.Candidates)
	}

	rowsAfter, filesAfter := pictureState(t, f)
	if rowsAfter != rowsBefore || !reflect.DeepEqual(filesAfter, filesBefore) {
		t.Errorf("after the searches: %d picture rows and files %v, want %d and %v", rowsAfter, filesAfter, rowsBefore, filesBefore)
	}
	if snap := rowSnapshot(t, f); !reflect.DeepEqual(snap, snapBefore) {
		t.Errorf("cover and photo rows = %v after the searches, want %v", snap, snapBefore)
	}
}

// TestSearchPicturesRefusesWithoutTheRight proves a member with no
// right to change a picture, and a source not turned on, start no
// fetch: the fake source sees no call. Fixture: the ops fixture,
// populated, whose Portishead photo and subUnlistA cover are memberA's
// and whose Beth Gibbons photo is memberB's.
func TestSearchPicturesRefusesWithoutTheRight(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	answer := searchSource{calls: &calls, cands: []candidate{{data: solid(t, 900, 900, yellow)}}}
	for _, name := range []string{"files", "wikimedia_commons", "discogs", "deezer"} {
		useSearchSource(t, name, answer)
	}
	portisheadRow, bethRow := f.artistID(t, portishead, ""), f.artistID(t, beth, "")
	for _, tt := range []struct {
		name string
		req  ops.SearchPicturesRequest
		code ops.Code
	}{
		{"another member's album", ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: "files"}, ops.CodeNotFound},
		{"an artist another member brought", ops.SearchPicturesRequest{Kind: "photo", ArtistID: &portisheadRow, Source: "wikimedia_commons"}, ops.CodeForbidden},
		{"a source turned off", ops.SearchPicturesRequest{Kind: "photo", ArtistID: &bethRow, Source: "deezer"}, ops.CodeInvalidRequest},
		{"a source that takes a token none saved", ops.SearchPicturesRequest{Kind: "photo", ArtistID: &bethRow, Source: "discogs"}, ops.CodeInvalidRequest},
		{"a source of the other kind", ops.SearchPicturesRequest{Kind: "photo", ArtistID: &bethRow, Source: "files"}, ops.CodeInvalidRequest},
		{"no such source", ops.SearchPicturesRequest{Kind: "photo", ArtistID: &bethRow, Source: "amazon"}, ops.CodeInvalidRequest},
		{"a target named twice", ops.SearchPicturesRequest{Kind: "photo", SubmissionID: coverOf(t, subB), ArtistID: &bethRow, Source: "wikimedia_commons"}, ops.CodeInvalidRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.v.SearchPictures(t.Context(), actor(t, memberB), ops.PrivilegeMember, tt.req)
			if !errors.Is(err, tt.code) {
				t.Errorf("SearchPictures() error = %v, want %s", err, tt.code)
			}
		})
	}
	if len(calls) != 0 {
		t.Fatalf("the sources saw %+v, want no call", calls)
	}
	if _, err := f.v.SearchPictures(t.Context(), actor(t, memberB), ops.PrivilegeAdmin,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &portisheadRow, Source: "wikimedia_commons"}); err != nil {
		t.Fatalf("an admin's SearchPictures() error = %v", err)
	}
	if len(calls) != 1 {
		t.Errorf("after an admin's search the sources saw %+v, want one call", calls)
	}
}

// TestSearchPicturesReportsAFailedSource proves a source that does not
// answer cleanly answers unavailable, never an empty list a member would
// read as nothing found. Fixture: the ops fixture and a failing fake
// files source.
func TestSearchPicturesReportsAFailedSource(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "files", searchSource{calls: &calls, err: errSourceFailed})
	_, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: "files"})
	if !errors.Is(err, ops.CodeUnavailable) {
		t.Errorf("SearchPictures() error = %v, want unavailable", err)
	}
}

// TestSetPictureKeepsThePick proves a member's pick from their own
// search becomes the picture with its source's credit, a fallback pick
// takes the cover's picture, and a candidate that is gone, another
// member's, or found for another target answers not_found. Fixture: the
// ops fixture, populated, with a fake files source.
func TestSetPictureKeepsThePick(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "files", searchSource{calls: &calls, cands: []candidate{
		{data: solid(t, 900, 900, yellow), credit: "Y. Credit", license: "CC BY 4.0", sourceURL: "https://example.org/y"},
	}})
	a := actor(t, memberA)
	search, err := f.v.SearchPictures(t.Context(), a, ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: "files"})
	if err != nil || len(search.Candidates) != 1 {
		t.Fatalf("SearchPictures() = %+v, %v", search, err)
	}
	pick := search.Candidates[0].CandidateID

	portisheadRow, bethRow := f.artistID(t, portishead, ""), f.artistID(t, beth, "")
	for _, tt := range []struct {
		name  string
		actor string
		req   ops.SetPictureRequest
		code  ops.Code
	}{
		{"a candidate that is gone", memberA, ops.SetPictureRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), CandidateID: "GONEGONEGONEGONEGONEGONEGO"}, ops.CodeNotFound},
		{"another member's candidate", memberB, ops.SetPictureRequest{Kind: "photo", ArtistID: &bethRow, CandidateID: pick}, ops.CodeNotFound},
		{"a candidate for another target", memberA, ops.SetPictureRequest{Kind: "photo", ArtistID: &portisheadRow, CandidateID: pick}, ops.CodeNotFound},
		{"a picture the member may not change", memberB, ops.SetPictureRequest{Kind: "photo", ArtistID: &portisheadRow, CandidateID: pick}, ops.CodeForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := f.v.SetPicture(t.Context(), actor(t, tt.actor), ops.PrivilegeMember, tt.req); !errors.Is(err, tt.code) {
				t.Errorf("SetPicture() error = %v, want %s", err, tt.code)
			}
		})
	}

	got, err := f.v.SetPicture(t.Context(), a, ops.PrivilegeMember,
		ops.SetPictureRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), CandidateID: pick})
	if err != nil {
		t.Fatalf("SetPicture() error = %v", err)
	}
	yellowHash := f.hashOf(t, solid(t, 900, 900, yellow))
	want := ops.Picture{State: "found", Hash: yellowHash, Source: new("files"), Credit: new("Y. Credit"),
		License: new("CC BY 4.0"), SourceURL: new("https://example.org/y"), CanChange: true}
	if !reflect.DeepEqual(got.Picture, want) {
		t.Errorf("SetPicture() = %+v, want %+v", got.Picture, want)
	}
	read, err := f.v.GetSubmissionPictures(t.Context(), a, ops.PrivilegeMember, ops.GetSubmissionPicturesRequest{SubmissionID: mustID(t, subUnlistA)})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read.Cover, want) {
		t.Errorf("the cover as read = %+v, want %+v", read.Cover, want)
	}

	// The fallback offered with Portishead's photo is subA's red cover,
	// whose row came from the files source with no credit.
	photo, err := f.v.SearchPictures(t.Context(), a, ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &portisheadRow, Source: "wikimedia_commons"})
	if err != nil {
		t.Fatal(err)
	}
	var fallback string
	for _, c := range photo.Candidates {
		if c.Fallback {
			fallback = c.CandidateID
		}
	}
	if fallback == "" {
		t.Fatalf("photo candidates = %+v, want a fallback", photo.Candidates)
	}
	if _, err := f.v.SetPicture(t.Context(), a, ops.PrivilegeMember,
		ops.SetPictureRequest{Kind: "photo", ArtistID: &portisheadRow, CandidateID: fallback}); err != nil {
		t.Fatalf("SetPicture(fallback) error = %v", err)
	}
	state, source, hash := f.photoOf(t, portisheadRow)
	if red := f.hashOf(t, solid(t, 800, 800, red)); state != "found" || source.String != "files" || hex.EncodeToString(hash) != *red {
		t.Errorf("Portishead's photo = %s %v %x, want found from files with the red cover %s", state, source, hash, *red)
	}
}

// TestSetPictureKeepsTheShownCredit proves one picture two sources
// answered is two candidates, so a pick stores the credit shown with it,
// never the other source's. Fixture: the ops fixture, populated, with
// fake files and Cover Art Archive sources answering the same image
// under different credits.
func TestSetPictureKeepsTheShownCredit(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	same := solid(t, 900, 900, yellow)
	useSearchSource(t, "files", searchSource{calls: &calls, cands: []candidate{{data: same}}})
	useSearchSource(t, "cover_art_archive", searchSource{calls: &calls, cands: []candidate{
		{data: same, credit: "Front, Cover Art Archive", sourceURL: "https://example.org/caa"},
	}})
	a := actor(t, memberA)
	search := func(source string) ops.Candidate {
		t.Helper()
		got, err := f.v.SearchPictures(t.Context(), a, ops.PrivilegeMember,
			ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: source})
		if err != nil || len(got.Candidates) != 1 {
			t.Fatalf("SearchPictures(%s) = %+v, %v", source, got, err)
		}
		return got.Candidates[0]
	}
	files, caa := search("files"), search("cover_art_archive")
	if files.CandidateID == caa.CandidateID {
		t.Fatalf("both sources answered candidate %s, want one each", files.CandidateID)
	}
	if caa.Credit == nil || *caa.Credit != "Front, Cover Art Archive" {
		t.Fatalf("the archive's candidate = %+v, want its credit shown", caa)
	}
	got, err := f.v.SetPicture(t.Context(), a, ops.PrivilegeMember,
		ops.SetPictureRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), CandidateID: caa.CandidateID})
	if err != nil {
		t.Fatalf("SetPicture() error = %v", err)
	}
	if got.Picture.Source == nil || *got.Picture.Source != "cover_art_archive" || got.Picture.Credit == nil ||
		*got.Picture.Credit != "Front, Cover Art Archive" {
		t.Errorf("SetPicture() = %+v, want the archive's source and credit, as shown", got.Picture)
	}
}

// TestSearchPicturesGoesOnWithoutAMissingFallback proves a fallback
// cover whose stored file is gone leaves the photo search without it,
// as the picture route answers such a file as absent. Fixture: the ops
// fixture, populated, with subA's red cover file removed from disk.
func TestSearchPicturesGoesOnWithoutAMissingFallback(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "wikimedia_commons", searchSource{calls: &calls, cands: []candidate{{data: solid(t, 600, 600, yellow)}}})
	redHash := *f.hashOf(t, solid(t, 800, 800, red))
	n, err := normalize(t.Context(), solid(t, 800, 800, red))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.s.path(hex.EncodeToString(n.hash[:]))); err != nil {
		t.Fatalf("remove the red cover %s: %v", redHash, err)
	}
	row := f.artistID(t, portishead, "")
	got, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &row, Source: "wikimedia_commons"})
	if err != nil {
		t.Fatalf("SearchPictures() error = %v, want the search to go on", err)
	}
	if len(got.Candidates) != 1 || got.Candidates[0].Fallback {
		t.Errorf("candidates = %+v, want the source's one and no fallback", got.Candidates)
	}
}
