package intake

import (
	"context"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// enteredKindOf is a submission's stored entered kind, NULL when it has
// none.
func enteredKindOf(t *testing.T, h *store.Handle, sub id.ID) string {
	t.Helper()
	var kind string
	if err := h.QueryRow(deadline(t), `SELECT coalesce(entered_kind, 'NULL') FROM submissions WHERE id = ?`, sub).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	return kind
}

// kindRefused checks that err refuses a kind with no detail.
func kindRefused(t *testing.T, err error) {
	t.Helper()
	if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != "" {
		t.Errorf("code %q detail %q, want invalid_request and none", e.Code, e.Detail)
	}
}

// TestEnteredKind: the kind a member gives for unlisted music is stored
// by create_submission, route_unlisted, and the admin's unlisted move,
// and by nothing else, and admission gives it to an album with no
// release. Each case names the submission it needs.
//
// Mutations: entered-wins, a matched album takes the entered kind over
// its release's. song-allowed, the three channels take song.
// tracks-take-kind, an album of one separate track takes the entered
// kind.
func TestEnteredKind(t *testing.T) {
	// named is an unlisted album's request with kind.
	named := func(kind string) ops.CreateSubmissionRequest {
		req := unlistedAlbum("Probe Artist", "Probe Album")
		req.EnteredKind = kind
		return req
	}

	t.Run("create_submission", func(t *testing.T) {
		for _, tc := range []struct{ kind, want string }{
			{"album", "album"}, {"ep", "ep"}, {"single", "single"}, {"live", "live"}, {"compilation", "compilation"},
			{"mixtape", "mixtape"}, {"dj_mix", "dj_mix"}, {"soundtrack", "soundtrack"}, {"remixes", "remixes"},
			{"demo", "demo"}, {"spoken_word", "spoken_word"}, {"", "NULL"},
		} {
			h, seam := newTestService(t)
			resp := mustCreateVia(t, seam, member(t, h), requestOf(named(tc.kind), []byte("one")))
			if got := enteredKindOf(t, h, resp.SubmissionID); got != tc.want {
				t.Errorf("create with kind %q stores %s, want %s", tc.kind, got, tc.want)
			}
		}
		for _, kind := range []string{"song", "polka", "Live", " live"} {
			h, seam := newTestService(t)
			_, err := seam.CreateSubmission(deadline(t), actorOf(member(t, h)), requestOf(named(kind), []byte("one")))
			if err == nil {
				t.Errorf("create took kind %q, want a refusal", kind)
				continue
			}
			kindRefused(t, err)
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("%d submissions after create refused %q, want 0", n, kind)
			}
		}
	})

	// The album already has the kind demo, so a kind left out is seen to
	// clear it, as a year left out does.
	t.Run("route_unlisted", func(t *testing.T) {
		for _, tc := range []struct{ kind, want string }{{"live", "live"}, {"", "NULL"}, {"song", ""}, {"polka", ""}} {
			h, seam := newTestService(t)
			uploader := member(t, h)
			c := inState(t, seam.subs, uploader, statePushedBack, 10)
			if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE submissions SET entered_kind = 'demo' WHERE id = ?`, c.id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			before := rowsOf(t, h, "submissions")
			_, err := seam.RouteUnlisted(deadline(t), actorOf(uploader), ops.RouteUnlistedRequest{
				SubmissionID: c.id, EnteredArtist: "Artist", EnteredAlbum: "Album", EnteredKind: tc.kind,
			})
			if tc.want == "" {
				if err == nil {
					t.Errorf("route_unlisted took kind %q, want a refusal", tc.kind)
					continue
				}
				kindRefused(t, err)
				if after := rowsOf(t, h, "submissions"); !slices.Equal(after, before) {
					t.Errorf("a refused %q changed the submission:\n%q\nfrom\n%q", tc.kind, after, before)
				}
				continue
			}
			if err != nil {
				t.Fatalf("RouteUnlisted with kind %q: %v", tc.kind, err)
			}
			if got := enteredKindOf(t, h, c.id); got != tc.want {
				t.Errorf("route_unlisted with kind %q stores %s, want %s", tc.kind, got, tc.want)
			}
		}
	})

	t.Run("decide_ask", func(t *testing.T) {
		for _, tc := range []struct{ kind, want string }{{"live", "live"}, {"", "NULL"}} {
			d := newDeciding(t)
			sub := d.asked(t, "")
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "unlisted", Artist: "Lee Perry", Album: "Acetates", EnteredKind: tc.kind})
			if got := enteredKindOf(t, d.h, sub); got != tc.want {
				t.Errorf("the unlisted move with kind %q stores %s, want %s", tc.kind, got, tc.want)
			}
		}
		for _, kind := range []string{"song", "polka"} {
			d := newDeciding(t)
			sub := d.asked(t, "")
			kindRefused(t, d.refused(t, ops.DecideAskRequest{SubmissionID: sub, Move: "unlisted", Artist: "Lee Perry", Album: "Acetates", EnteredKind: kind}))
		}
	})

	// An unlisted album goes through create, the check, and admission.
	t.Run("an album with no release", func(t *testing.T) {
		for _, tc := range []struct{ kind, want string }{{"live", "live|[]|0|[]"}, {"compilation", "compilation|[]|0|[]"}, {"", "album|[]|0|[]"}} {
			f := newAdmitFixture(t)
			data := strongAlbum(t)
			sub := f.checkedVia(t, f.in.Service(), member(t, f.h), requestOf(named(tc.kind), data...), data...)
			if n := f.admitAll(t); n != 1 {
				t.Fatalf("admitter took %d submissions, want 1", n)
			}
			if got := kindsOf(t, f, sub); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("an album entered as %q has kinds %q, want %q", tc.kind, got, tc.want)
			}
		}
	})

	// The Low Country Suite's release is an album.
	t.Run("a matched album", func(t *testing.T) {
		c := loadMatchedCase(t, "media-baseline")
		f := newMatchedFixture(t, c.recordedCase)
		sub := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 300, nil), false)
		f.exec(t, `UPDATE submissions SET entered_kind = 'live' WHERE id = ?`, sub)
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		if got := kindsOf(t, f.admitFixture, sub); !slices.Equal(got, []string{"album|[]|0|[]"}) {
			t.Errorf("a matched album entered as live has kinds %q, want its release's, album", got)
		}
	})

	t.Run("separate tracks", func(t *testing.T) {
		f := newAdmitFixture(t)
		tracks := f.acceptedTracks(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, cdTrack(31, 1).encode(t), cdTrack(32, 2).encode(t))
		f.exec(t, `UPDATE submissions SET entered_kind = 'live' WHERE id = ?`, tracks.id)
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		if got, want := kindsOf(t, f, tracks.id), []string{"song|[]|0|[]", "song|[]|0|[]"}; !slices.Equal(got, want) {
			t.Errorf("separate tracks entered as live have kinds %q, want %q", got, want)
		}
	})

	// The probe matches the album and renames it from its release.
	t.Run("a probe", func(t *testing.T) {
		f, _ := probeFixture(t, newMBFake(t, &mbFake{releases: probeReleases(), search: []string{strongRelease}}))
		data := strongAlbum(t)
		req := named("live")
		req.Route = ""
		sub := f.checkedVia(t, f.in.Service(), member(t, f.h), requestOf(req, data...), data...)
		f.in.probe(deadline(t), sub)
		if got := stateOf(t, f.h, sub); got != "accepted" {
			t.Fatalf("state = %q (%s), want accepted", got, eventKinds(t, f.h, sub))
		}
		if got := enteredKindOf(t, f.h, sub); got != "live" {
			t.Errorf("entered_kind = %s after a probe, want live", got)
		}
	})

	t.Run("move_album", func(t *testing.T) {
		m := newMoving(t)
		sub, album := m.album(t, 1, otherRelease)
		m.exec(t, `UPDATE submissions SET entered_kind = 'live' WHERE id = ?`, sub)
		m.exec(t, `UPDATE albums SET kind = 'live' WHERE id = ?`, album)
		m.mustMove(t, album, m.main)
		m.pass(t)
		var in id.ID
		if err := m.h.QueryRow(deadline(t), `SELECT collection_id FROM albums WHERE id = ?`, album).Scan(&in); err != nil {
			t.Fatal(err)
		}
		if in != m.main {
			t.Fatalf("the album is in collection %s, want the Library, %s", in, m.main)
		}
		if got := enteredKindOf(t, m.h, sub); got != "live" {
			t.Errorf("entered_kind = %s after a move, want live", got)
		}
		if got := kindsOf(t, m.admitFixture, sub); !slices.Equal(got, []string{"live|[]|0|[]"}) {
			t.Errorf("the moved album has kinds %q, want live", got)
		}
	})

	t.Run("the answers", func(t *testing.T) {
		h, seam := newTestService(t)
		m := member(t, h)
		for _, kind := range []string{"live", ""} {
			resp := mustCreateVia(t, seam, m, requestOf(named(kind), []byte("one")))
			got, err := seam.GetSubmission(deadline(t), actorOf(m), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
			if err != nil {
				t.Fatal(err)
			}
			if got.EnteredKind != kind {
				t.Errorf("get_submission answers kind %q, want %q", got.EnteredKind, kind)
			}
			list, err := seam.ListSubmissions(deadline(t), actorOf(m), ops.ListSubmissionsRequest{})
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list.Submissions, func(s ops.SubmissionSummary) bool { return s.SubmissionID == resp.SubmissionID })
			if i < 0 || list.Submissions[i].EnteredKind != kind {
				t.Errorf("list_submissions answers %+v, want kind %q", list.Submissions, kind)
			}
		}
	})
}
