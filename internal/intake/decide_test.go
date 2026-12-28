package intake

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue/queueops"
	"github.com/glw907/dubplate/internal/store"
)

// person adds a roster row whose username is not its display name, so a
// reader that shows one for the other fails.
func person(t *testing.T, h *store.Handle, name, username string, admin bool) identity.UserID {
	t.Helper()
	uid := id.New()
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 10, 10)`, uid, username+"@example.invalid", name, username, admin)
		return err
	}); err != nil {
		t.Fatalf("insert %s: %v", name, err)
	}
	return identity.UserID(uid)
}

// deciding is an intake with Mara's asks for June to decide, and
// MusicBrainz serving [dubplatesReleases].
type deciding struct {
	*intakeFixture
	mara, june identity.UserID
	// stale is set when June last signed in outside the window.
	stale bool
}

func newDeciding(t *testing.T) *deciding {
	t.Helper()
	f, _ := probeFixture(t, silentMB(t))
	d := &deciding{intakeFixture: f, mara: person(t, f.h, "Mara", "mara.member", false),
		june: person(t, f.h, "June", "june.admin", true)}
	f.in.cfg.RequireFresh = func(_ context.Context, actor identity.Actor) error {
		if actor.UserID() != d.june {
			t.Errorf("the sign-in checked is %v's, want June's", actor.UserID())
		}
		if d.stale {
			return ops.NewError(ops.CodeReauthenticationRequired, "sign in again")
		}
		return nil
	}
	return d
}

// asked is Mara's 11-track album, handed to the admins with note.
func (d *deciding) asked(t *testing.T, note string) id.ID {
	t.Helper()
	sub := d.pushedBackAlbum(t, d.mara, dubplatesTracks(t))
	mustAsk(t, d.intakeFixture, d.mara, sub, note)
	d.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))
	return sub
}

func (d *deciding) decide(t *testing.T, req ops.DecideAskRequest) error {
	t.Helper()
	_, err := d.in.Service().DecideAsk(deadline(t), actorOf(d.june), req)
	return err
}

func (d *deciding) mustDecide(t *testing.T, req ops.DecideAskRequest) {
	t.Helper()
	if err := d.decide(t, req); err != nil {
		t.Fatalf("DecideAsk %s: %v", req.Move, err)
	}
}

// refused checks that req answers a refusal and writes nothing.
func (d *deciding) refused(t *testing.T, req ops.DecideAskRequest) *ops.Error {
	t.Helper()
	tables := []string{"submissions", "submission_events", "queue_items"}
	var before [][]string
	for _, table := range tables {
		before = append(before, rowsOf(t, d.h, table))
	}
	err := d.decide(t, req)
	if err == nil {
		t.Fatalf("DecideAsk %s was taken, want a refusal", req.Move)
	}
	for i, table := range tables {
		if after := rowsOf(t, d.h, table); !slices.Equal(after, before[i]) {
			t.Errorf("a refused %s changed %s:\n%q\nfrom\n%q", req.Move, table, after, before[i])
		}
	}
	return opsError(t, err)
}

// storedAsk is a submission's one ask as its row holds it.
type storedAsk struct {
	outcome          string
	decidedBy        identity.UserID
	open, named, was bool
}

func (d *deciding) storedAsk(t *testing.T, sub id.ID) storedAsk {
	t.Helper()
	var a storedAsk
	if err := d.h.QueryRow(deadline(t), `SELECT coalesce(outcome, ''), coalesce(decided_by, zeroblob(16)), closed_at IS NULL,
		named_by IS NOT NULL, named_dropped_at IS NOT NULL FROM queue_items WHERE submission_id = ?`, sub).
		Scan(&a.outcome, &a.decidedBy, &a.open, &a.named, &a.was); err != nil {
		t.Fatalf("read the ask: %v", err)
	}
	return a
}

// Mutations: ask-closed-at-decide closes the ask when June names the
// release, before the probe takes it. reject-ungated skips the recent
// sign-in.
func TestDecideAsk(t *testing.T) {
	t.Run("release", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: "https://musicbrainz.org/release/" + dubplatesRelease})

		if got := stateOf(t, d.h, sub); got != "matching" {
			t.Errorf("state = %q, want matching", got)
		}
		if named, _ := requestColumns(t, d.h, sub); named.String != dubplatesRelease {
			t.Errorf("requested_release_id = %q, want %q", named.String, dubplatesRelease)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{open: true, named: true}); got != want {
			t.Errorf("the ask while the probe checks = %+v, want %+v", got, want)
		}

		d.in.probe(deadline(t), sub)
		if got := stateOf(t, d.h, sub); got != "accepted" {
			t.Errorf("state after the probe = %q, want accepted", got)
		}
		if got := matchOf(t, d.intakeFixture, sub).releaseID.String; got != dubplatesRelease {
			t.Errorf("mb_release_id = %q, want %q", got, dubplatesRelease)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "release", decidedBy: d.june, named: true}); got != want {
			t.Errorf("the ask after the probe = %+v, want %+v", got, want)
		}
	})

	t.Run("a release that scores weak", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: weakRelease})
		d.in.probe(deadline(t), sub)
		if got := stateOf(t, d.h, sub); got != "accepted" {
			t.Errorf("state after the probe = %q, want accepted", got)
		}
	})

	t.Run("a release accept finds a twin of", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
		holdInLibrary(t, d.h, d.june, dubplatesRelease)
		d.in.probe(deadline(t), sub)
		if kind, reason := lastEvent(t, d.h, sub); kind != "rejected" || reason != "already_in_library" {
			t.Errorf("last event = %q %q, want rejected already_in_library", kind, reason)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "release", decidedBy: d.june, named: true}); got != want {
			t.Errorf("the ask = %+v, want %+v", got, want)
		}
	})

	t.Run("unlisted", func(t *testing.T) {
		d := newDeciding(t)
		sub, year := d.asked(t, ""), 1975
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "unlisted", Artist: " Lee Perry ", Album: "Black Ark Acetates", Year: &year})
		var route, artist, album string
		var entered int
		if err := d.h.QueryRow(deadline(t), `SELECT c.intake_route, s.entered_artist, s.entered_album, s.entered_year
			FROM submissions s JOIN collections c ON c.id = s.collection_id WHERE s.id = ?`, sub).
			Scan(&route, &artist, &album, &entered); err != nil {
			t.Fatal(err)
		}
		if got := stateOf(t, d.h, sub); got != "accepted" || route != "unlisted" || artist != "Lee Perry" || album != "Black Ark Acetates" || entered != 1975 {
			t.Errorf("%q in %q as %q, %q, %d, want accepted in unlisted as Lee Perry, Black Ark Acetates, 1975", got, route, artist, album, entered)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "unlisted", decidedBy: d.june}); got != want {
			t.Errorf("the ask = %+v, want %+v", got, want)
		}
	})

	t.Run("back", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		d.clock.advance(200 * time.Hour)
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: "Try the catalogue number."})
		wantAnswer(t, d.intakeFixture, d.mara, sub, heldAnswer{state: "pushed_back", expiresAt: testNow + 368*hourMicros, asked: true,
			ask: askAnswer{askedAt: testNow, decidedAt: testNow + 200*hourMicros, outcome: "back", by: "June", answer: "Try the catalogue number."}})
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "back", decidedBy: d.june}); got != want {
			t.Errorf("the ask = %+v, want %+v", got, want)
		}
	})

	t.Run("reject", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		files, err := store.QueryAll(deadline(t), d.h, scanID, `SELECT id FROM submission_files WHERE submission_id = ?`, sub)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 11 || !d.exists(t, tusOf(files[0])) {
			t.Fatalf("%d files before the reject, want 11 staged", len(files))
		}
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "reject", Note: "This is a radio rip."})
		if got := stateOf(t, d.h, sub); got != "rejected" {
			t.Errorf("state = %q, want rejected", got)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "reject", decidedBy: d.june}); got != want {
			t.Errorf("the ask = %+v, want %+v", got, want)
		}
		if _, err := d.in.clean(deadline(t), time.Hour); err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if d.exists(t, tusOf(file)) {
				t.Errorf("staged file %s is still there after cleanup", file)
			}
		}
	})

	refusals := []struct {
		name   string
		req    ops.DecideAskRequest
		stale  bool
		code   ops.Code
		detail ops.Detail
		tracks *ops.TrackCounts
	}{
		{name: "a 12-track release", req: ops.DecideAskRequest{Move: "release", Release: twelveRelease},
			code: ops.CodeInvalidRequest, tracks: &ops.TrackCounts{Release: 12, Upload: 11}},
		{name: "a held release", req: ops.DecideAskRequest{Move: "release", Release: heldRelease},
			code: ops.CodeConflict, detail: ops.DetailReleaseHeld},
		{name: "an unknown release", req: ops.DecideAskRequest{Move: "release", Release: unknownRelease},
			code: ops.CodeInvalidRequest, detail: ops.DetailNoSuchRelease},
		{name: "no release link", req: ops.DecideAskRequest{Move: "release", Release: "https://example.invalid/" + dubplatesRelease},
			code: ops.CodeInvalidRequest, detail: ops.DetailNotAReleaseLink},
		{name: "unlisted with no artist", req: ops.DecideAskRequest{Move: "unlisted", Artist: " ", Album: "Acetates"},
			code: ops.CodeInvalidRequest, detail: ops.DetailBlankEnteredArtist},
		{name: "back with a blank note", req: ops.DecideAskRequest{Move: "back", Note: " \n"}, code: ops.CodeInvalidRequest},
		{name: "back with an invisible note", req: ops.DecideAskRequest{Move: "back", Note: "\u200b\u2060"}, code: ops.CodeInvalidRequest},
		{name: "back with a note too long", req: ops.DecideAskRequest{Move: "back", Note: strings.Repeat("a", 1001)}, code: ops.CodeInvalidRequest},
		{name: "reject with a blank note", req: ops.DecideAskRequest{Move: "reject"}, code: ops.CodeInvalidRequest},
		{name: "reject past the window", req: ops.DecideAskRequest{Move: "reject", Note: "No."}, stale: true,
			code: ops.CodeReauthenticationRequired},
		{name: "a move there is none of", req: ops.DecideAskRequest{Move: "keep"}, code: ops.CodeInvalidRequest},
	}
	d := newDeciding(t)
	sub := d.asked(t, "")
	holdInLibrary(t, d.h, d.june, heldRelease)
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			d.stale = tt.stale
			tt.req.SubmissionID = sub
			e := d.refused(t, tt.req)
			if e.Code != tt.code || e.Detail != tt.detail {
				t.Errorf("answers %s %q, want %s %q", e.Code, e.Detail, tt.code, tt.detail)
			}
			if tt.tracks == nil && e.Tracks != nil || tt.tracks != nil && (e.Tracks == nil || *e.Tracks != *tt.tracks) {
				t.Errorf("tracks = %+v, want %+v", e.Tracks, tt.tracks)
			}
		})
	}
	t.Run("back past the window", func(t *testing.T) {
		d.stale = true
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: "Yours again."})
	})
}

// Mutation: taken-before-closed answers an ask nobody decided as decided.
func TestDecideAskOrder(t *testing.T) {
	stale := func(sub id.ID) ops.DecideAskRequest { return ops.DecideAskRequest{SubmissionID: sub, Move: "reject"} }
	tests := []struct {
		name string
		// ended leaves the submission as the step finds it.
		ended   func(t *testing.T, d *deciding) id.ID
		code    ops.Code
		detail  ops.Detail
		decided *ops.Decided
		closed  *ops.Closed
	}{
		{name: "an unknown submission", ended: func(*testing.T, *deciding) id.ID { return id.New() }, code: ops.CodeNotFound},
		{name: "cancelled by its uploader", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			if _, err := d.in.Service().CancelSubmission(deadline(t), actorOf(d.mara), ops.CancelSubmissionRequest{SubmissionID: sub}); err != nil {
				t.Fatal(err)
			}
			return sub
		}, code: ops.CodeConflict, detail: ops.DetailNotWaiting, closed: &ops.Closed{Outcome: "cancelled", Who: "Mara"}},
		{name: "gone", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			if err := d.s.expire(deadline(t), sub, "staging_lost", stateAsked); err != nil {
				t.Fatal(err)
			}
			return sub
		}, code: ops.CodeConflict, detail: ops.DetailNotWaiting, closed: &ops.Closed{Outcome: "gone"}},
		{name: "closed by June", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "unlisted", Artist: "Lee Perry", Album: "Acetates"})
			return sub
		}, code: ops.CodeConflict, decided: &ops.Decided{By: "June", Outcome: "unlisted"}},
		{name: "its release checking", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
			return sub
		}, code: ops.CodeConflict, decided: &ops.Decided{By: "June", Outcome: "release"}},
		{name: "gone while its release was checked", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
			if err := d.s.expire(deadline(t), sub, "staging_lost", stateMatching); err != nil {
				t.Fatal(err)
			}
			return sub
		}, code: ops.CodeConflict, detail: ops.DetailNotWaiting, closed: &ops.Closed{Outcome: "gone"}},
		{name: "cancelled after June handed it back", ended: func(t *testing.T, d *deciding) id.ID {
			sub := d.asked(t, "")
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: "Which pressing?"})
			d.clock.advance(time.Hour)
			mustAsk(t, d.intakeFixture, d.mara, sub, "The 2019 one.")
			if err := d.s.cancel(deadline(t), d.mara, sub); err != nil {
				t.Fatal(err)
			}
			return sub
		}, code: ops.CodeConflict, detail: ops.DetailNotWaiting, closed: &ops.Closed{Outcome: "cancelled", Who: "Mara"}},
		{name: "never asked", ended: func(t *testing.T, d *deciding) id.ID {
			return d.pushedBackAlbum(t, d.mara, dubplatesTracks(t))
		}, code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "a sign-in before a note", ended: func(t *testing.T, d *deciding) id.ID { return d.asked(t, "") },
			code: ops.CodeReauthenticationRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDeciding(t)
			sub := tt.ended(t, d)
			d.stale = true
			e := d.refused(t, stale(sub))
			if e.Code != tt.code || e.Detail != tt.detail {
				t.Errorf("answers %s %q, want %s %q", e.Code, e.Detail, tt.code, tt.detail)
			}
			if tt.decided == nil && e.Decided != nil || tt.decided != nil && (e.Decided == nil || *e.Decided != *tt.decided) {
				t.Errorf("decided = %+v, want %+v", e.Decided, tt.decided)
			}
			if tt.closed == nil && e.Closed != nil || tt.closed != nil && (e.Closed == nil || *e.Closed != *tt.closed) {
				t.Errorf("closed = %+v, want %+v", e.Closed, tt.closed)
			}
		})
	}

	t.Run("cancelled between the check and the write", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		var before []string
		d.in.cfg.RequireFresh = func(ctx context.Context, _ identity.Actor) error {
			err := d.s.cancel(ctx, d.mara, sub)
			before = rowsOf(t, d.h, "submissions")
			return err
		}
		e := opsError(t, d.decide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "reject", Note: "No."}))
		if e.Closed == nil || *e.Closed != (ops.Closed{Outcome: "cancelled", Who: "Mara"}) {
			t.Errorf("closed = %+v, want cancelled by Mara", e.Closed)
		}
		if after := rowsOf(t, d.h, "submissions"); !slices.Equal(after, before) {
			t.Errorf("the decision that lost wrote the submission:\n%q\nfrom\n%q", after, before)
		}
	})

	t.Run("settled while its release was read", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		good := d.in.cfg.Settings.limits
		d.in.cfg.Settings.limits = func(ctx context.Context) (limits, error) {
			d.in.cfg.Settings.limits = good
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: "Which pressing?"})
			return good(ctx)
		}
		e := opsError(t, d.decide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease}))
		if e.Decided == nil || *e.Decided != (ops.Decided{By: "June", Outcome: "back"}) {
			t.Errorf("decided = %+v, want handed back by June", e.Decided)
		}
	})

	t.Run("June demoted between the check and the write", func(t *testing.T) {
		d := newDeciding(t)
		sub := d.asked(t, "")
		d.in.cfg.RequireFresh = func(ctx context.Context, _ identity.Actor) error {
			return d.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE users SET admin = 0 WHERE id = ?`, d.june)
				return err
			})
		}
		if e := d.refused(t, ops.DecideAskRequest{SubmissionID: sub, Move: "reject", Note: "No."}); e.Code != ops.CodeForbidden {
			t.Errorf("answers %s, want forbidden", e.Code)
		}
	})
}

// Mutations: ReleaseChecking, TakeRelease, or DropRelease reaches the
// ask of another submission.
func TestAdminReleaseIsOneAsks(t *testing.T) {
	d := newDeciding(t)
	taken, dropped, waiting := d.asked(t, ""), d.asked(t, ""), d.asked(t, "")
	d.mustDecide(t, ops.DecideAskRequest{SubmissionID: taken, Move: "release", Release: dubplatesRelease})
	d.mustDecide(t, ops.DecideAskRequest{SubmissionID: dropped, Move: "release", Release: dubplatesRelease})
	d.mustDecide(t, ops.DecideAskRequest{SubmissionID: waiting, Move: "release", Release: weakRelease})
	checking := storedAsk{open: true, named: true}

	// The search answers a release an admin may name and a member may not,
	// so this upload is pushed back only when it is not held to June's bar.
	d.pushedBackAlbum(t, d.mara, dubplatesTracks(t))
	d.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))

	if err := d.s.commitProbe(deadline(t), dropped, probeOutcome{to: stateMatchUnavailable}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []id.ID{taken, waiting} {
		if got := d.storedAsk(t, sub); got != checking {
			t.Errorf("an ask after another's release was dropped = %+v, want %+v", got, checking)
		}
	}

	d.in.probe(deadline(t), taken)
	if got := d.storedAsk(t, taken); got.outcome != "release" {
		t.Fatalf("the taken ask = %+v, want it closed as release", got)
	}
	if got := d.storedAsk(t, waiting); got != checking {
		t.Errorf("an ask after another's release was taken = %+v, want %+v", got, checking)
	}
}

// Mutation: stale-facts lets a probe go on with what it read before the
// submission was matching.
func TestProbeReadsTheAdminsRelease(t *testing.T) {
	d := newDeciding(t)
	sub := d.asked(t, "")
	d.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases(), search: []string{weakRelease}}))
	good := d.in.cfg.Settings.limits
	d.in.cfg.Settings.limits = func(ctx context.Context) (limits, error) {
		d.in.cfg.Settings.limits = good
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
		return good(ctx)
	}
	d.in.probe(deadline(t), sub)
	if got := stateOf(t, d.h, sub); got != "matching" {
		t.Fatalf("a probe begun before June decided leaves the upload %q, want matching", got)
	}
	d.in.probe(deadline(t), sub)
	if got := matchOf(t, d.intakeFixture, sub).releaseID.String; got != dubplatesRelease {
		t.Errorf("mb_release_id = %q, want June's %q", got, dubplatesRelease)
	}
}

// Mutation: request-kept leaves the release the probe could not take on
// the submission.
//
// Each cause ends with the ask open and the upload in asked, which no
// hold expires, so no upload with an open ask ever waits on its member.
func TestAdminReleaseDropped(t *testing.T) {
	tests := []struct {
		name string
		// spoil runs between the check that passes and the probe.
		spoil func(t *testing.T, d *deciding, sub id.ID)
		probe func(t *testing.T, d *deciding, sub id.ID)
	}{
		{name: "MusicBrainz goes down", spoil: func(t *testing.T, d *deciding, _ id.ID) {
			d.serveFrom(t, newMBFake(t, &mbFake{status: http.StatusServiceUnavailable}))
		}},
		{name: "the release gains a track", spoil: func(t *testing.T, d *deciding, _ id.ID) {
			changed := strings.Replace(dubplatesReleases()[twelveRelease], twelveRelease, dubplatesRelease, 1)
			d.serveFrom(t, newMBFake(t, &mbFake{releases: map[string]string{dubplatesRelease: changed}}))
		}},
		{name: "the probe never ends well", probe: func(t *testing.T, d *deciding, sub id.ID) {
			if err := d.s.commitProbe(deadline(t), sub, probeOutcome{to: stateMatchUnavailable}); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDeciding(t)
			sub := d.asked(t, "Which pressing is this?")
			earlier := matchOf(t, d.intakeFixture, sub)
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
			if tt.spoil != nil {
				tt.spoil(t, d, sub)
			}
			if tt.probe != nil {
				tt.probe(t, d, sub)
			} else {
				d.in.probe(deadline(t), sub)
			}

			if got := stateOf(t, d.h, sub); got != "asked" {
				t.Errorf("state = %q, want asked", got)
			}
			if releaseID, release := requestColumns(t, d.h, sub); releaseID.Valid || release.Valid {
				t.Errorf("request columns = %q, %q, want both NULL", releaseID.String, release.String)
			}
			if got := matchOf(t, d.intakeFixture, sub); got != earlier {
				t.Errorf("the stored match = %+v, want the earlier %+v", got, earlier)
			}
			if got, want := d.storedAsk(t, sub), (storedAsk{open: true, named: true, was: true}); got != want {
				t.Errorf("the ask = %+v, want %+v", got, want)
			}
			wantAnswer(t, d.intakeFixture, d.mara, sub, heldAnswer{state: "asked", asked: true,
				ask: askAnswer{askedAt: testNow, note: "Which pressing is this?"}})
			if release, dropped := namedAnswers(t, d.intakeFixture, d.mara, sub); release != nil || dropped {
				t.Errorf("the uploader reads named_release %+v, named_dropped %v, want none and false", release, dropped)
			}
			if got := droppedBy(t, d, sub); got != "June" {
				t.Errorf("dropped_by = %q, want June", got)
			}

			d.clock.advance(1000 * time.Hour)
			d.in.sweep(deadline(t))
			if got := stateOf(t, d.h, sub); got != "asked" {
				t.Errorf("state = %q after the sweep, want asked", got)
			}

			d.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "release", Release: dubplatesRelease})
			d.in.probe(deadline(t), sub)
			if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "release", decidedBy: d.june, named: true}); got != want {
				t.Errorf("the ask after a second release = %+v, want %+v", got, want)
			}
		})
	}
}

// droppedBy is the name list_waiting gives for the release dropped from
// sub's ask.
func droppedBy(t *testing.T, d *deciding, sub id.ID) string {
	t.Helper()
	list, err := queueops.New(d.h, d.in.Hold, d.clock.Now).
		ListWaiting(deadline(t), actorOf(d.june), ops.PrivilegeAdmin, ops.ListWaitingRequest{})
	if err != nil {
		t.Fatalf("ListWaiting: %v", err)
	}
	if len(list.Asks) != 1 || list.Asks[0].SubmissionID != sub {
		t.Fatalf("list_waiting answers %+v, want the one ask", list.Asks)
	}
	return list.Asks[0].DroppedBy
}

func TestDecidedSubmission(t *testing.T) {
	tests := []struct {
		req  ops.DecideAskRequest
		want heldAnswer
	}{
		{ops.DecideAskRequest{Move: "release", Release: dubplatesRelease},
			heldAnswer{state: "accepted", ask: askAnswer{outcome: "release"}}},
		{ops.DecideAskRequest{Move: "unlisted", Artist: "Lee Perry", Album: "Acetates"},
			heldAnswer{state: "accepted", ask: askAnswer{outcome: "unlisted"}}},
		{ops.DecideAskRequest{Move: "back", Note: "Try the catalogue number."},
			heldAnswer{state: "pushed_back", expiresAt: testNow + 170*hourMicros, ask: askAnswer{outcome: "back", answer: "Try the catalogue number."}}},
		{ops.DecideAskRequest{Move: "reject", Note: "This is a radio rip."},
			heldAnswer{state: "rejected", ask: askAnswer{outcome: "reject", answer: "This is a radio rip."}}},
	}
	for _, tt := range tests {
		t.Run(tt.req.Move, func(t *testing.T) {
			d := newDeciding(t)
			tt.req.SubmissionID = d.asked(t, "Which pressing is this?")
			d.clock.advance(2 * time.Hour)
			d.mustDecide(t, tt.req)
			if tt.req.Move == "release" {
				wantAnswer(t, d.intakeFixture, d.mara, tt.req.SubmissionID, heldAnswer{state: "matching", asked: true,
					ask: askAnswer{askedAt: testNow, note: "Which pressing is this?"}})
				d.in.probe(deadline(t), tt.req.SubmissionID)
			}
			tt.want.asked = true
			tt.want.ask.askedAt, tt.want.ask.decidedAt = testNow, testNow+2*hourMicros
			tt.want.ask.note, tt.want.ask.by = "Which pressing is this?", "June"
			wantAnswer(t, d.intakeFixture, d.mara, tt.req.SubmissionID, tt.want)
		})
	}
}
