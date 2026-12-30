package intake

import (
	"bytes"
	"context"
	"reflect"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// TestChangedReleases: only an upload whose album has a finished change
// of release is listed, once, in accepted order, with the artists its
// last finished one credits. Fixture state: eight accepted albums. One
// has two finished changes and a later refused one, one that a
// folder-admit run brought in has a finished change, and the rest have
// none, a waiting, a building, an open, and a refused change, and a
// finished move.
//
// Mutation: a change in any state is read.
// Mutation: the older finished change wins.
// Mutation: every accepted upload is listed.
func TestChangedReleases(t *testing.T) {
	h := openTestStore(t)
	m := identity.UserID(insertUser(t, h, userSpec{createdAt: 1}))
	c := seedAcceptedCollection(t, h, m)
	exec := func(query string, args ...any) {
		t.Helper()
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, query, args...)
			return err
		})
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	candidate := func(release, artist string) string {
		return `{"release_id":"` + release + `","credits":{"barcode":"","artists":[{"id":"` + artist + `","name":"Name of ` + artist + `"}]}}`
	}
	type change struct {
		kind, state, candidate string
		at                     int
	}
	// folder has the lower id and reached accepted last.
	folder, twice := id.ID{0x01}, id.ID{0x02}
	for i, s := range []struct {
		sub        id.ID
		acceptedAt int64
		changes    []change
	}{
		{folder, 900, []change{{"release", "done", candidate("release-f", "artist-f"), 1}}},
		{twice, 100, []change{
			{"release", "done", candidate("release-late", "artist-late"), 20},
			{"release", "done", candidate("release-early", "artist-early"), 10},
			{"release", "refused", candidate("release-no", "artist-no"), 30},
		}},
		{id.ID{0x03}, 200, nil},
		{id.ID{0x04}, 300, []change{{"release", "waiting", candidate("release-w", "artist-w"), 1}}},
		{id.ID{0x05}, 400, []change{{"release", "building", candidate("release-b", "artist-b"), 1}}},
		{id.ID{0x06}, 500, []change{{"release", "open", candidate("release-o", "artist-o"), 1}}},
		{id.ID{0x07}, 600, []change{{"release", "refused", candidate("release-r", "artist-r"), 1}}},
		{id.ID{0x08}, 700, []change{{"move", "done", candidate("release-m", "artist-m"), 1}}},
	} {
		seedAccepted(t, h, m, c, s.sub, "album", "files", stateAccepted, "matched", s.acceptedAt)
		exec(`UPDATE submissions SET match_candidate = ? WHERE id = ?`, candidate("matched", "artist-matched"), s.sub)
		album := id.New()
		exec(`INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
			title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'own_recording', ?, ?, 'Album', 'Artist', 'album', 'artist', 1, 1)`,
			album, c, s.sub, m, bytes.Repeat([]byte{byte(i)}, 32), []byte{'a' + byte(i)})
		for _, r := range s.changes {
			exec(`INSERT INTO album_repairs (id, album_id, kind, release_candidate, to_collection_id, state, requested_at, at,
				from_dir, build_dir, final_dir, built) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '[]')`,
				id.New(), album, r.kind, r.candidate, c, r.state, r.at, r.at, []byte("from"), []byte("build"), []byte("final"))
		}
	}
	exec(`UPDATE submissions SET job_id = ?, source = 'folder_admit' WHERE id = ?`, id.New(), folder)

	got, err := ChangedReleases(deadline(t), h)
	if err != nil {
		t.Fatal(err)
	}
	want := []AcceptedSubmission{
		{Submission: twice, Uploader: m, ReleaseID: "release-late",
			Credited: []CreditedArtist{{ID: "artist-late", Name: "Name of artist-late"}}},
		{Submission: folder, ReleaseID: "release-f",
			Credited: []CreditedArtist{{ID: "artist-f", Name: "Name of artist-f"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ChangedReleases() =\n%+v\nwant\n%+v", got, want)
	}
}
