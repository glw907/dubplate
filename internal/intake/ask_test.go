package intake

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// probedTo is uploader's upload of n, checked over data and left in st
// by its probe.
func (f *intakeFixture) probedTo(t *testing.T, uploader identity.UserID, st state, n submissionRequest, data ...[]byte) createdSubmission {
	t.Helper()
	c := f.checkingWith(t, uploader, n, data...)
	f.in.check(deadline(t), c.id)
	if err := f.s.commitProbe(deadline(t), c.id, probeOutcome{to: st}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if got := stateOf(t, f.h, c.id); got != string(st) {
		t.Fatalf("fixture state %q, want %q", got, st)
	}
	return c
}

func (f *intakeFixture) pushedBackFiles(t *testing.T, uploader identity.UserID) createdSubmission {
	t.Helper()
	data := twoTrackAlbum(t)
	return f.probedTo(t, uploader, statePushedBack, albumOf(data...), data...)
}

func askAdmin(t *testing.T, f *intakeFixture, uploader identity.UserID, sub id.ID, note string) error {
	t.Helper()
	_, err := f.in.Service().AskAdmin(deadline(t), actorOf(uploader), ops.AskAdminRequest{SubmissionID: sub, Note: note})
	return err
}

func mustAsk(t *testing.T, f *intakeFixture, uploader identity.UserID, sub id.ID, note string) {
	t.Helper()
	if err := askAdmin(t, f, uploader, sub, note); err != nil {
		t.Fatalf("AskAdmin: %v", err)
	}
	if got := stateOf(t, f.h, sub); got != "asked" {
		t.Fatalf("state after an ask = %q, want asked", got)
	}
}

// heldAnswer is what a member reads of an upload that may wait. A time
// is in microseconds, and 0 is an absent one.
type heldAnswer struct {
	state     string
	expiresAt int64
	asked     bool
	ask       askAnswer
}

type askAnswer struct {
	askedAt, decidedAt        int64
	note, outcome, by, answer string
}

func heldAnswerOf(state string, expiresAt *time.Time, ask *ops.SubmissionAsk) heldAnswer {
	micros := func(at *time.Time) int64 {
		if at == nil {
			return 0
		}
		return at.UnixMicro()
	}
	a := heldAnswer{state: state, expiresAt: micros(expiresAt), asked: ask != nil}
	if ask != nil {
		a.ask = askAnswer{askedAt: ask.AskedAt.UnixMicro(), decidedAt: micros(ask.DecidedAt),
			note: ask.Note, outcome: ask.Outcome, by: ask.By, answer: ask.Answer}
	}
	return a
}

// wantAnswer checks that get_submission and list_submissions each answer
// want of uploader's sub.
func wantAnswer(t *testing.T, f *intakeFixture, uploader identity.UserID, sub id.ID, want heldAnswer) {
	t.Helper()
	svc, actor := f.in.Service(), actorOf(uploader)
	got, err := svc.GetSubmission(deadline(t), actor, ops.GetSubmissionRequest{SubmissionID: sub})
	if err != nil {
		t.Fatalf("GetSubmission: %v", err)
	}
	if a := heldAnswerOf(got.State, got.ExpiresAt, got.Ask); a != want {
		t.Errorf("get_submission answers %+v, want %+v", a, want)
	}
	list, err := svc.ListSubmissions(deadline(t), actor, ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatalf("ListSubmissions: %v", err)
	}
	i := slices.IndexFunc(list.Submissions, func(s ops.SubmissionSummary) bool { return s.SubmissionID == sub })
	if i < 0 {
		t.Fatalf("list_submissions leaves out %s", sub)
	}
	sum := list.Submissions[i]
	if a := heldAnswerOf(sum.State, sum.ExpiresAt, sum.Ask); a != want {
		t.Errorf("list_submissions answers %+v, want %+v", a, want)
	}
}

const hourMicros = 3_600_000_000

// Mutation: asked is a held state, so the sweep expires the asked upload
// with the other.
func TestAskStopsTheHold(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	asked, left := f.pushedBackFiles(t, m), f.pushedBackFiles(t, m)
	mustAsk(t, f, m, asked.id, "")

	f.clock.advance(169 * time.Hour)
	f.in.sweep(deadline(t))
	if got := stateOf(t, f.h, left.id); got != "expired" {
		t.Errorf("an upload not asked about = %q at 169 hours, want expired", got)
	}
	f.clock.advance(31 * time.Hour)
	f.in.sweep(deadline(t))
	if got := stateOf(t, f.h, asked.id); got != "asked" {
		t.Errorf("an asked upload = %q at 200 hours, want asked", got)
	}

	_, err := f.in.Service().RetrySubmission(deadline(t), actorOf(m), ops.RetrySubmissionRequest{SubmissionID: asked.id})
	if e := opsError(t, err); e.Code != ops.CodeConflict {
		t.Errorf("retry of an asked upload answered %q, want conflict", e.Code)
	}
	if got := stateOf(t, f.h, asked.id); got != "asked" {
		t.Errorf("state = %q after a refused retry, want asked", got)
	}

	resp, err := f.in.Service().CancelSubmission(deadline(t), actorOf(m), ops.CancelSubmissionRequest{SubmissionID: asked.id})
	if err != nil {
		t.Fatalf("CancelSubmission: %v", err)
	}
	if resp.State != "cancelled" {
		t.Errorf("cancel answered state %q, want cancelled", resp.State)
	}
	wantAnswer(t, f, m, asked.id, heldAnswer{state: "cancelled", asked: true,
		ask: askAnswer{askedAt: testNow, decidedAt: testNow + 200*hourMicros, outcome: "cancelled"}})
	assertStatesMatchEvents(t, f.h)
}

// Mutation: the ask's write takes any member's upload.
func TestAskAdmin(t *testing.T) {
	t.Run("opens with its note", func(t *testing.T) {
		f := newIntakeFixture(t)
		m := member(t, f.h)
		sub := f.pushedBackFiles(t, m).id
		wantAnswer(t, f, m, sub, heldAnswer{state: "pushed_back", expiresAt: testNow + 168*hourMicros})

		f.clock.advance(time.Hour)
		mustAsk(t, f, m, sub, "  A white label.\nThe matrix reads UPS-7. ")

		wantAnswer(t, f, m, sub, heldAnswer{state: "asked", asked: true,
			ask: askAnswer{askedAt: testNow + hourMicros, note: "A white label.\nThe matrix reads UPS-7."}})
		if n := len(rowsOf(t, f.h, "queue_items")); n != 1 {
			t.Errorf("queue_items holds %d rows, want 1", n)
		}
		assertStatesMatchEvents(t, f.h)
	})

	notes := []struct{ name, note, want string }{
		{"empty", "", ""},
		{"blank", " \n\t ", ""},
		{"1,000 characters of two bytes", strings.Repeat("é", 1000), strings.Repeat("é", 1000)},
		{"control and bidi characters", "a\x00b\u202ec\r\nd\te\xff", "abc\nd e"},
	}
	for _, tc := range notes {
		t.Run("note "+tc.name, func(t *testing.T) {
			f := newIntakeFixture(t)
			m := member(t, f.h)
			sub := f.pushedBackFiles(t, m).id
			mustAsk(t, f, m, sub, tc.note)
			wantAnswer(t, f, m, sub, heldAnswer{state: "asked", asked: true, ask: askAnswer{askedAt: testNow, note: tc.want}})
		})
	}

	ask := func(note string) func(*testing.T, *intakeFixture, identity.UserID, id.ID) error {
		return func(t *testing.T, f *intakeFixture, m identity.UserID, sub id.ID) error {
			return askAdmin(t, f, m, sub, note)
		}
	}
	refusals := []struct {
		name string
		// from is the state of the uploader's upload the act meets.
		from string
		// run marks the upload a folder-admit run's.
		run bool
		// other has another member act.
		other  bool
		act    func(t *testing.T, f *intakeFixture, m identity.UserID, sub id.ID) error
		code   ops.Code
		detail ops.Detail
	}{
		{name: "a second ask", from: "asked", act: ask("again"), code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "name_release from asked", from: "asked",
			act: func(t *testing.T, f *intakeFixture, m identity.UserID, sub id.ID) error {
				return nameRelease(t, f, m, sub, dubplatesRelease)
			}, code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "from check_unfinished", from: "check_unfinished", act: ask(""), code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "from match_unavailable", from: "match_unavailable", act: ask(""), code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "another member's upload", from: "pushed_back", other: true, act: ask("mine"), code: ops.CodeNotFound},
		{name: "a folder-admit run's upload", from: "pushed_back", run: true, act: ask("mine"), code: ops.CodeNotFound},
		{name: "a note of 1,001 characters", from: "pushed_back", act: ask(strings.Repeat("x", 1001)), code: ops.CodeInvalidRequest},
		{name: "no submission id", from: "pushed_back",
			act: func(t *testing.T, f *intakeFixture, m identity.UserID, _ id.ID) error {
				return askAdmin(t, f, m, id.ID{}, "")
			}, code: ops.CodeInvalidRequest},
	}
	for _, tc := range refusals {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			f := newIntakeFixture(t)
			m := member(t, f.h)
			sub := inState(t, f.s, m, state(tc.from), 10).id
			if tc.run {
				asRunRow(t, f.h, sub, "")
			}
			actor := m
			if tc.other {
				actor = member(t, f.h)
			}
			before := append(submissionRows(t, f.h), rowsOf(t, f.h, "queue_items")...)

			if e := opsError(t, tc.act(t, f, actor, sub)); e.Code != tc.code || e.Detail != tc.detail {
				t.Errorf("answered %q, detail %q, want %q, detail %q", e.Code, e.Detail, tc.code, tc.detail)
			}

			if after := append(submissionRows(t, f.h), rowsOf(t, f.h, "queue_items")...); !slices.Equal(before, after) {
				t.Errorf("a refusal wrote:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

// decide closes sub's open ask as an admin who hands the upload back
// does: the display name June, the username june.admin.
func decide(t *testing.T, f *intakeFixture, sub id.ID, answer string) {
	t.Helper()
	june, at := id.New(), f.clock.Now().UnixMicro()
	if err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, 'june@example.invalid', 'June', 'june.admin', 1, 2, 2)`, june); err != nil {
			return err
		}
		res, err := tx.Exec(ctx, `UPDATE queue_items SET closed_at = ?, outcome = 'back', decided_by = ?, answer = ?
			WHERE submission_id = ? AND closed_at IS NULL`, at, june, answer, sub)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("closed %d asks, want 1: %v", n, err)
		}
		return move(ctx, tx, sub, at, statePushedBack, "", "asked")
	}); err != nil {
		t.Fatal(err)
	}
}

// A member reads the deciding admin's display name, and a second ask
// takes the place of the one that was decided, open or closed. Cancel
// closes that one alone.
//
// Mutations: the read takes the username, or the oldest ask; CloseAsk
// takes every submission's asks, or a closed one.
func TestAskAnswersTheLatest(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	sub := f.pushedBackFiles(t, m).id
	mustAsk(t, f, m, sub, "first")
	f.clock.advance(time.Hour)
	decide(t, f, sub, "Try the catalogue number.")

	wantAnswer(t, f, m, sub, heldAnswer{state: "pushed_back", expiresAt: testNow + 169*hourMicros, asked: true,
		ask: askAnswer{askedAt: testNow, decidedAt: testNow + hourMicros, note: "first", outcome: "back",
			by: "June", answer: "Try the catalogue number."}})

	f.clock.advance(time.Hour)
	mustAsk(t, f, m, sub, "second")
	wantAnswer(t, f, m, sub, heldAnswer{state: "asked", asked: true,
		ask: askAnswer{askedAt: testNow + 2*hourMicros, note: "second"}})

	other := member(t, f.h)
	theirs := f.pushedBackFiles(t, other).id
	mustAsk(t, f, other, theirs, "theirs")
	f.clock.advance(time.Hour)
	if _, err := f.in.Service().CancelSubmission(deadline(t), actorOf(m), ops.CancelSubmissionRequest{SubmissionID: sub}); err != nil {
		t.Fatalf("CancelSubmission: %v", err)
	}
	wantAnswer(t, f, m, sub, heldAnswer{state: "cancelled", asked: true,
		ask: askAnswer{askedAt: testNow + 2*hourMicros, decidedAt: testNow + 3*hourMicros, note: "second", outcome: "cancelled"}})
	wantAnswer(t, f, other, theirs, heldAnswer{state: "asked", asked: true,
		ask: askAnswer{askedAt: testNow + 2*hourMicros, note: "theirs"}})
	if n := len(rowsOf(t, f.h, "queue_items")); n != 3 {
		t.Errorf("queue_items holds %d rows, want 3", n)
	}
}

// Mutations: kept drops an asked upload's files; unpackedStates leaves
// asked out, so a spent archive is kept and a ZIP with a lost member
// stays asked.
func TestAskedKeepsStagedBytes(t *testing.T) {
	for _, container := range []string{"files", "zip"} {
		t.Run(container, func(t *testing.T) {
			f := newIntakeFixture(t)
			m := member(t, f.h)
			// staged are the upload's two tracks where staging holds them.
			askedUpload := func() (sub createdSubmission, staged []string) {
				if container == "files" {
					sub = f.pushedBackFiles(t, m)
					staged = []string{tusOf(sub.files[0].id), tusOf(sub.files[1].id)}
				} else {
					archive := twoTrackZIP(t)
					sub = f.probedTo(t, m, statePushedBack, zipped(gate.UnitAlbum, archive), archive)
					members := membersOf(t, f.h, sub.id)
					staged = []string{xOf(sub.id, members["01.flac"]), xOf(sub.id, members["02.flac"])}
				}
				mustAsk(t, f, m, sub.id, "")
				return sub, staged
			}
			whole, wholeFiles := askedUpload()
			short, shortFiles := askedUpload()
			if container == "zip" {
				f.stageUpload(t, whole.files[0].id, twoTrackZIP(t))
			}
			wantWhole := func(after string) {
				t.Helper()
				for _, name := range wholeFiles {
					if !f.exists(t, name) {
						t.Errorf("%s took an asked upload's %s", after, name)
					}
				}
				if container == "zip" && f.exists(t, tusOf(whole.files[0].id)) {
					t.Errorf("%s left an asked ZIP's spent archive", after)
				}
				if got := stateOf(t, f.h, whole.id); got != "asked" {
					t.Errorf("a whole upload = %q after %s, want asked", got, after)
				}
			}

			if _, err := f.in.clean(deadline(t), time.Hour); err != nil {
				t.Fatalf("clean: %v", err)
			}
			wantWhole("cleanup")

			if err := f.in.root.Remove(shortFiles[1]); err != nil {
				t.Fatal(err)
			}
			if err := f.in.startup(deadline(t)); err != nil {
				t.Fatalf("startup: %v", err)
			}
			wantWhole("the startup pass")
			wantAnswer(t, f, m, short.id, heldAnswer{state: "expired", asked: true,
				ask: askAnswer{askedAt: testNow, decidedAt: testNow, outcome: "gone"}})
			assertStatesMatchEvents(t, f.h)
		})
	}
}
