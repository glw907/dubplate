package queueops

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// testNow is 2026-12-01T00:00:00Z in Unix microseconds, and the wall
// clock is never read.
const testNow = 1_796_083_200_000_000

type fixture struct {
	h          *store.Handle
	s          *Service
	hold       time.Duration
	mara, june identity.UserID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	f := &fixture{h: h, hold: 168 * time.Hour}
	f.s = New(h, func(context.Context) (time.Duration, error) { return f.hold, nil },
		func() time.Time { return time.UnixMicro(testNow) })
	f.mara, f.june = f.person(t, "Mara", "mara.member", false), f.person(t, "June", "june.admin", true)
	f.write(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer, intake_route)
		VALUES (?, 'Library', ?, ?, 'group', 'server', 'default')`, id.New(), []byte("library"), f.june)
	return f
}

func (f *fixture) update(t *testing.T, fn func(ctx context.Context, tx *store.Tx) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, fn); err != nil {
		t.Fatalf("update: %v", err)
	}
}

func (f *fixture) write(t *testing.T, query string, args ...any) {
	t.Helper()
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
}

// person adds a roster row whose username is not its display name, so a
// reader that shows one for the other fails.
func (f *fixture) person(t *testing.T, name, username string, admin bool) identity.UserID {
	t.Helper()
	uid := id.New()
	f.write(t, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 1, 1)`, uid, username+"@example.invalid", name, username, admin)
	return identity.UserID(uid)
}

// upload gives Mara an upload in state st named artist and album.
func (f *fixture) upload(t *testing.T, st, artist, album string) id.ID {
	t.Helper()
	sub := id.New()
	f.write(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		entered_artist, entered_album, declared_bytes, reserved_bytes, created_at, updated_at)
		SELECT ?, ?, id, 'album', 'files', ?, 'vinyl', ?, ?, 1, 1, 1, 1 FROM collections
		WHERE intake_route = 'default'`, sub, f.mara, st, artist, album)
	return sub
}

// ask gives Mara an asked upload named artist and album with two kept
// tracks, a refused one, and a picture.
func (f *fixture) ask(t *testing.T, artist, album, note string, at int64) id.ID {
	t.Helper()
	sub := f.upload(t, "asked", artist, album)
	for _, file := range []struct {
		path, role string
		verdict    any
	}{{"01.flac", "audio", nil}, {"02.flac", "audio", nil}, {"03.flac", "audio", "unreadable"}, {"cover.jpg", "extra", nil}} {
		f.write(t, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, verdict) VALUES (?, ?, ?, 1, ?, ?)`,
			id.New(), sub, []byte(file.path), file.role, file.verdict)
	}
	f.update(t, func(ctx context.Context, tx *store.Tx) error { return queue.OpenAsk(ctx, tx, f.mara, sub, note, at) })
	return sub
}

func (f *fixture) state(t *testing.T, sub id.ID, st string) {
	t.Helper()
	f.write(t, `UPDATE submissions SET state = ? WHERE id = ?`, st, sub)
}

func (f *fixture) back(t *testing.T, sub id.ID) {
	t.Helper()
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		return queue.DecideAsk(ctx, tx, sub, f.june, queue.AskBack, "Try again.", testNow)
	})
	f.state(t, sub, "pushed_back")
}

func (f *fixture) name(t *testing.T, sub id.ID) {
	t.Helper()
	f.update(t, func(ctx context.Context, tx *store.Tx) error { return queue.NameRelease(ctx, tx, sub, f.june, testNow) })
	f.state(t, sub, "matching")
}

func (f *fixture) list(t *testing.T, p ops.Privilege, sub *id.ID) ops.ListWaitingResponse {
	t.Helper()
	by := f.june
	if p != ops.PrivilegeAdmin {
		by = f.mara
	}
	got, err := f.s.ListWaiting(t.Context(), actor(by), p, ops.ListWaitingRequest{SubmissionID: sub})
	if err != nil {
		t.Fatalf("ListWaiting: %v", err)
	}
	return got
}

// Mutation: newest-first orders the asks by the latest.
func TestListWaitingAsks(t *testing.T) {
	f := newFixture(t)
	// Opened out of order, so neither insertion nor id order passes.
	second := f.ask(t, "Augustus Pablo", "Unknown Dubplate", "", testNow+2*minute)
	first := f.ask(t, "The Upsetters", "Black Ark Dubplates", "Which pressing is this?", testNow+minute)
	third := f.ask(t, "", "", "", testNow+3*minute)
	f.write(t, `UPDATE submissions SET entered_year = 1975, entered_kind = 'live', match_candidate = ? WHERE id = ?`,
		`{"release_id":"r-1","artist":"The Upsetters","album":"Vol. 2","closest":[
			{"release_id":"r-1","artist":"The Upsetters","album":"Vol. 2","distance":0.2},
			{"release_id":"r-2","artist":"Lee Perry","album":"Vol. 1","distance":0.4}]}`, first)
	f.write(t, `UPDATE submissions SET match_candidate = 'not json' WHERE id = ?`, second)
	f.name(t, third)
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		_, err := queue.DropRelease(ctx, tx, third, testNow)
		return err
	})
	f.state(t, third, "asked")
	f.back(t, f.ask(t, "Decided", "Decided", "", testNow))
	f.name(t, f.ask(t, "Checking", "Checking", "", testNow))
	// A removed member's upload still waits for an admin.
	f.write(t, `UPDATE users SET tombstoned_at = 2 WHERE id = ?`, f.mara)

	year := 1975
	at := func(minutes int64) time.Time { return store.TimeFromMicros(testNow + minutes*minute) }
	want := ops.ListWaitingResponse{HoldDays: 7, Reports: []ops.WaitingReport{}, Stopped: []ops.StoppedAlbum{}, Asks: []ops.WaitingAsk{
		{SubmissionID: first, Who: "Mara", AskedAt: at(1), Note: "Which pressing is this?", Artist: "The Upsetters",
			Album: "Black Ark Dubplates", TrackCount: 2, EnteredArtist: "The Upsetters", EnteredAlbum: "Black Ark Dubplates", EnteredYear: &year, EnteredKind: "live",
			Closest: []ops.ClosestRelease{{ReleaseID: "r-1", Artist: "The Upsetters", Album: "Vol. 2"}, {ReleaseID: "r-2", Artist: "Lee Perry", Album: "Vol. 1"}}},
		{SubmissionID: second, Who: "Mara", AskedAt: at(2), Artist: "Augustus Pablo", Album: "Unknown Dubplate", TrackCount: 2,
			EnteredArtist: "Augustus Pablo", EnteredAlbum: "Unknown Dubplate", Closest: []ops.ClosestRelease{}},
		{SubmissionID: third, Who: "Mara", AskedAt: at(3), TrackCount: 2, Closest: []ops.ClosestRelease{}, DroppedBy: "June"},
	}}
	got := f.list(t, ops.PrivilegeAdmin, nil)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("list_waiting answers\n%+v, want\n%+v", got, want)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"@", "mara.member", "june.admin"} {
		if strings.Contains(string(body), private) {
			t.Errorf("the answer holds %q: %s", private, body)
		}
	}

	f.hold = 25 * time.Hour
	if got := f.list(t, ops.PrivilegeAdmin, nil).HoldDays; got != 2 {
		t.Errorf("hold_days at 25 hours = %d, want 2", got)
	}

	member := f.list(t, ops.PrivilegeMember, nil)
	if member.Asks == nil || len(member.Asks) != 0 || member.Reports == nil || len(member.Reports) != 0 {
		t.Errorf("a member's asks and reports = %+v, %+v, want two empty lists", member.Asks, member.Reports)
	}
}

// Mutations: settled-to-member answers a member who names the ask, and
// settled-skips-checking leaves out one whose release is checking.
func TestSettledAsk(t *testing.T) {
	f := newFixture(t)
	ended := func(outcome queue.AskOutcome) id.ID {
		sub := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
		f.update(t, func(ctx context.Context, tx *store.Tx) error { return queue.CloseAsk(ctx, tx, sub, outcome, testNow) })
		f.state(t, sub, "cancelled")
		return sub
	}
	back := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	f.back(t, back)
	checking := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	f.name(t, checking)
	taken := f.ask(t, "Typed", "Typed", "", testNow)
	f.name(t, taken)
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		_, err := queue.TakeRelease(ctx, tx, taken, testNow)
		return err
	})
	f.write(t, `UPDATE submissions SET state = 'accepted', mb_release_id = 'r-1',
		match_candidate = '{"artist":"Lee Perry","album":"Vol. 1"}' WHERE id = ?`, taken)
	again := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	f.back(t, again)
	f.state(t, again, "asked")
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		return queue.OpenAsk(ctx, tx, f.mara, again, "", testNow)
	})
	lost := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	f.name(t, lost)
	withdrawn := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	f.back(t, withdrawn)
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		if err := queue.CloseAsk(ctx, tx, lost, queue.AskGone, testNow); err != nil {
			return err
		}
		if err := queue.OpenAsk(ctx, tx, f.mara, withdrawn, "", testNow+1); err != nil {
			return err
		}
		return queue.CloseAsk(ctx, tx, withdrawn, queue.AskCancelled, testNow+2)
	})
	f.state(t, lost, "expired")
	f.state(t, withdrawn, "cancelled")

	tests := []struct {
		name string
		sub  id.ID
		p    ops.Privilege
		want *ops.SettledAsk
	}{
		{"handed back", back, ops.PrivilegeAdmin, &ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "back", By: "June"}},
		{"cancelled", ended(queue.AskCancelled), ops.PrivilegeAdmin,
			&ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "cancelled", Who: "Mara"}},
		{"gone", ended(queue.AskGone), ops.PrivilegeAdmin, &ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "gone"}},
		{"gone while its release was checked", lost, ops.PrivilegeAdmin,
			&ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "gone"}},
		{"cancelled after it was handed back", withdrawn, ops.PrivilegeAdmin,
			&ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "cancelled", Who: "Mara"}},
		{"its release checking", checking, ops.PrivilegeAdmin,
			&ops.SettledAsk{Artist: "The Upsetters", Album: "Dubplates", Outcome: "release", By: "June"}},
		{"its release taken", taken, ops.PrivilegeAdmin, &ops.SettledAsk{Artist: "Lee Perry", Album: "Vol. 1", Outcome: "release", By: "June"}},
		{"still in the list", f.ask(t, "The Upsetters", "Dubplates", "", testNow), ops.PrivilegeAdmin, nil},
		{"asked again after back", again, ops.PrivilegeAdmin, nil},
		{"an unknown id", id.New(), ops.PrivilegeAdmin, nil},
		{"a member's call", back, ops.PrivilegeMember, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := f.list(t, tt.p, &tt.sub).Settled; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("settled = %+v, want %+v", got, tt.want)
			}
		})
	}
}
