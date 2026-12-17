package pictures

import (
	"log/slog"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/ops"
)

// subFolder is the folder-admit run's submission of the fixture below.
const subFolder = "80000000000000000000000000000008"

// TestFolderAdmitRowsCarryNoMember proves the cover and artist rows a
// folder-admit run's submission first carries hold a NULL user_id, though
// its row names the member the run was given, and that the named member
// is refused a change to either while an admin may make one (record
// 0074). Fixture state: one accepted album, matched and credited to
// Portishead, added by memberA through job 9090..., its cover and its
// artist written by the fill.
//
// Mutation: AcceptedAlbums and AcceptedSubmissions read s.user_id for a
// run's row (the rows carry memberA, and memberA's change is taken).
func TestFolderAdmitRowsCarryNoMember(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subFolder, member: memberA, unit: "album", st: "accepted", at: 10,
		credits: [][2]string{{portishead, "Portishead"}}})
	exec(t, f.h, `UPDATE submissions SET job_id = ?, source = 'folder_admit' WHERE id = ?`,
		mustID(t, "90909090909090909090909090909090"), mustID(t, subFolder))

	subs, err := intake.AcceptedSubmissions(t.Context(), f.h, func(id.ID) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range subs {
		if err := f.s.writeArtists(t.Context(), sub); err != nil {
			t.Fatal(err)
		}
	}
	albums, err := intake.AcceptedAlbums(t.Context(), f.h, "", func(id.ID, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) != 1 {
		t.Fatalf("accepted albums = %d, want 1", len(albums))
	}
	n, err := normalize(t.Context(), solid(t, 800, 800, red))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.writeCover(t.Context(), albums[0], &kept{pic: n, source: "files"}); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{
		`SELECT count(*) FROM artist_photos WHERE submission_id = ? AND user_id IS NULL`,
		`SELECT count(*) FROM covers WHERE submission_id = ? AND user_id IS NULL`,
	} {
		var count int
		if err := f.h.QueryRow(t.Context(), q, mustID(t, subFolder)).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("%s: %d rows, want 1", q, count)
		}
	}

	v := f.s.Service(fakeSubmissions{}, t.TempDir(), slog.New(slog.DiscardHandler))
	sub, row := mustID(t, subFolder), (&opsFixture{artistFixture: f}).artistID(t, portishead, "")
	image := encodePNG(t, gradient(600, 600))
	for _, tt := range []struct {
		name string
		req  ops.UploadPictureRequest
		want ops.Code
	}{
		{"the run's cover", ops.UploadPictureRequest{Kind: "cover", SubmissionID: &sub, Image: image}, ops.CodeNotFound},
		{"the run's artist", ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: image}, ops.CodeForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.UploadPicture(t.Context(), actor(t, memberA), ops.PrivilegeMember, tt.req)
			if got := ops.CodeOf(err); got != tt.want {
				t.Errorf("the named member's upload: code = %s (%v), want %s", got, err, tt.want)
			}
			if _, err := v.UploadPicture(t.Context(), actor(t, memberB), ops.PrivilegeAdmin, tt.req); err != nil {
				t.Errorf("an admin's upload = %v, want it set", err)
			}
		})
	}
}
