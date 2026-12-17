package intake

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// heldMB answers every search with no release, so each probe sends one
// request and ends pushed_back. It holds the first request until release
// closes, and closes held once that request has arrived.
type heldMB struct {
	srv     *httptest.Server
	held    chan struct{}
	release chan struct{}
	once    sync.Once
}

func newHeldMB(t *testing.T) *heldMB {
	t.Helper()
	m := &heldMB{held: make(chan struct{}), release: make(chan struct{})}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := false
		m.once.Do(func() { first = true })
		if first {
			close(m.held)
			select {
			case <-m.release:
			case <-r.Context().Done():
			}
		}
		_, _ = w.Write([]byte(`{"releases": []}`))
	}))
	t.Cleanup(func() {
		select {
		case <-m.release:
		default:
			close(m.release)
		}
		m.srv.Close()
	})
	return m
}

// markRun makes sub a folder-admit run's submission, as the run writes
// it: a job id and the folder it came from.
func markRun(t *testing.T, h *store.Handle, sub id.ID) {
	t.Helper()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET job_id = x'90909090909090909090909090909090', origin_dir = ?
			WHERE id = ?`, []byte("/srv/rips/"+sub.String()), sub)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// eventOrder is each submission of subs that has an event of kind, in the
// order those events were written.
func eventOrder(t *testing.T, h *store.Handle, kind string, subs ...id.ID) []id.ID {
	t.Helper()
	rows, err := h.Query(deadline(t), `SELECT submission_id FROM submission_events WHERE kind = ? ORDER BY rowid`, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []id.ID
	for rows.Next() {
		s, err := scanID(rows)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(subs, s) {
			out = append(out, s)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// assertFirst fails unless first leads order, which must name every one
// of others too.
func assertFirst(t *testing.T, stage string, order []id.ID, first id.ID, others ...id.ID) {
	t.Helper()
	if len(order) != 1+len(others) {
		t.Fatalf("%s: %d of the %d submissions reached it", stage, len(order), 1+len(others))
	}
	if order[0] != first {
		t.Errorf("%s: the member's upload is at place %d of %d, want first: a run's album went ahead of it",
			stage, slices.Index(order, first)+1, len(order))
	}
}

// waitSettled waits until no submission is checking or matching.
func waitSettled(t *testing.T, h *store.Handle) {
	t.Helper()
	until := time.Now().Add(20 * time.Second)
	for {
		var n int
		if err := h.QueryRow(deadline(t), `SELECT count(*) FROM submissions WHERE state IN ('checking', 'matching')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("%d submissions still checking or matching after 20s", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestMembersGoFirst holds record 0079's order: a member's upload that
// arrives while a folder-admit run's albums wait is checked, probed, and
// admitted before any of them.
//
// Mutations: the worker's queue orders by state and age alone (a run's
// checks go first); the worker hands out its whole read of the queue
// before it reads again (a run's waiting probe goes ahead of the member's
// check); the admitter's queue orders by age alone; the admitter admits
// its whole read of the queue before it reads again.
func TestMembersGoFirst(t *testing.T) {
	// Fixture state: one check worker probing the first of three run
	// albums at matching, held at the stand-in, while two run albums and
	// then the member's upload arrive at checking. The run's other two
	// at matching and its two at checking are waiting when the member's
	// upload arrives.
	t.Run("at the check and the probe", func(t *testing.T) {
		f := newIntakeFixture(t)
		mb := newHeldMB(t)
		f.in.cfg.Probe = Probe{Client: (&mbFake{srv: mb.srv}).client(t), Tunables: probeTunables(), Deadline: time.Minute}
		m := member(t, f.h)
		album := func(seed uint64) createdSubmission {
			t.Helper()
			data := [][]byte{cdTrack(seed, 1).encode(t), cdTrack(seed+1, 2).encode(t)}
			c := f.checkingWith(t, m, albumOf(data...), data...)
			f.clock.advance(time.Second)
			return c
		}
		var matching []id.ID
		for seed := range uint64(3) {
			c := album(10 + 2*seed)
			markRun(t, f.h, c.id)
			f.in.check(deadline(t), c.id)
			if got := stateOf(t, f.h, c.id); got != "matching" {
				t.Fatalf("fixture state %q (%s), want matching", got, eventKinds(t, f.h, c.id))
			}
			matching = append(matching, c.id)
		}

		if err := f.in.Start(t.Context()); err != nil {
			t.Fatalf("start: %v", err)
		}
		select {
		case <-mb.held:
		case <-time.After(10 * time.Second):
			t.Fatal("the worker never probed the run's first album")
		}
		var checking []id.ID
		for seed := range uint64(2) {
			c := album(30 + 2*seed)
			markRun(t, f.h, c.id)
			checking = append(checking, c.id)
		}
		mine := album(50).id
		// The member's upload pokes the worker as it arrives. Once the
		// worker has taken the poke, its next read of the queue holds the
		// member's upload, so the order no longer depends on when the
		// held probe ends. A worker that never takes it is caught by the
		// order below.
		for until := time.Now().Add(5 * time.Second); len(f.s.wake) > 0 && time.Now().Before(until); {
			time.Sleep(time.Millisecond)
		}
		close(mb.release)
		waitSettled(t, f.h)

		assertFirst(t, "the check", eventOrder(t, f.h, "matching", append([]id.ID{mine}, checking...)...), mine, checking...)
		waiting := append(slices.Clone(matching[1:]), checking...)
		assertFirst(t, "the probe", eventOrder(t, f.h, "pushed_back", append([]id.ID{mine}, waiting...)...), mine, waiting...)
	})

	// Fixture state: three of a run's unlisted albums accepted, and the
	// member's unlisted album accepted while the admitter reads the
	// first one's cover, so two of the run's wait when it arrives.
	t.Run("at admission", func(t *testing.T) {
		f := newAdmitFixture(t)
		m := member(t, f.h)
		var run []id.ID
		for seed := range uint64(3) {
			c := f.acceptedUnlisted(t, m, []string{"One", "Two"},
				cdTrack(70+2*seed, 1).encode(t), cdTrack(71+2*seed, 2).encode(t))
			markRun(t, f.h, c.id)
			run = append(run, c.id)
		}
		var mine id.ID
		f.in.cfg.Cover = func(ctx context.Context, sub id.ID, _ string) (Cover, error) {
			if mine.IsZero() {
				mine = f.acceptedUnlisted(t, m, []string{"Three", "Four"},
					cdTrack(90, 1).encode(t), cdTrack(91, 2).encode(t)).id
			}
			return Cover{Walked: true}, nil
		}
		if n := f.admitAll(t); n != 4 {
			t.Fatalf("the admitter took %d albums, want 4", n)
		}
		order := eventOrder(t, f.h, "admitted", append([]id.ID{mine}, run...)...)
		if len(order) != 4 || order[0] != run[0] {
			t.Fatalf("admission order %v, want the run's first album, already taken when the member's arrived, first", order)
		}
		assertFirst(t, "admission", order[1:], mine, run[1:]...)
	})
}
