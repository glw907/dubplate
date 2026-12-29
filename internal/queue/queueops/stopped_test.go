package queueops

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/notes/notesops"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// entry gives Mara an accepted upload named artist and album whose
// journal entry is open.
func (f *fixture) entry(t *testing.T, artist, album string) id.ID {
	t.Helper()
	sub := id.New()
	f.write(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		entered_artist, entered_album, declared_bytes, reserved_bytes, created_at, updated_at)
		SELECT ?, ?, id, 'album', 'files', 'accepted', 'vinyl', ?, ?, 1, 1, 1, 1 FROM collections
		WHERE intake_route = 'default'`, sub, f.mara, artist, album)
	f.event(t, sub, 1, testNow, "accepted", nil)
	f.write(t, `INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
		SELECT ?, id, collection_id, ?, ?, 'open', ? FROM submissions WHERE id = ?`,
		id.New(), []byte("admit/build"), []byte("Artist/Album"), testNow, sub)
	return sub
}

func (f *fixture) event(t *testing.T, sub id.ID, seq int, at int64, kind string, reason any) {
	t.Helper()
	f.write(t, `INSERT INTO submission_events (id, submission_id, seq, at, kind, reason) VALUES (?, ?, ?, ?, ?, ?)`,
		id.New(), sub, seq, at, kind, reason)
}

// waits is the count get_me answers June, an admin.
func (f *fixture) waits(t *testing.T) int {
	t.Helper()
	me, err := notesops.New(f.h, func() time.Time { return time.UnixMicro(testNow) }).
		GetMe(t.Context(), actor(f.june), ops.PrivilegeAdmin, ops.GetMeRequest{})
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if me.Waiting == nil {
		t.Fatal("get_me answers an admin no count")
	}
	return *me.Waiting
}

// TestListStopped: an admin's list_waiting holds the album whose
// admission stopped, and get_me counts it. Fixture state: one open
// journal entry of Mara's, first in flight, then stopped, then stopped
// again after a retry, then finished.
//
// Mutation: in-flight-listed lists every open entry.
func TestListStopped(t *testing.T) {
	f := newFixture(t)
	sub := f.entry(t, "The Upsetters", "Black Ark Dubplates")
	stopped := func(minutes int64, cause string) []ops.StoppedAlbum {
		return []ops.StoppedAlbum{{SubmissionID: sub, Who: "Mara", Artist: "The Upsetters", Album: "Black Ark Dubplates",
			StoppedAt: store.TimeFromMicros(testNow + minutes*minute), Cause: cause}}
	}
	check := func(t *testing.T, want []ops.StoppedAlbum) {
		t.Helper()
		got := f.list(t, ops.PrivilegeAdmin, nil)
		if !reflect.DeepEqual(got.Stopped, want) {
			t.Errorf("stopped = %+v, want %+v", got.Stopped, want)
		}
		if n := f.waits(t); n != len(want) {
			t.Errorf("get_me counts %d, want %d", n, len(want))
		}
		body, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "mara.member") || strings.Contains(string(body), "@") {
			t.Errorf("the answer holds a username or an address: %s", body)
		}
	}

	check(t, []ops.StoppedAlbum{})
	// A failure before the entry opened has a cause in words, and stops
	// nothing.
	f.event(t, sub, 2, testNow+minute, "admission_failed", "make the build: permission denied")
	check(t, []ops.StoppedAlbum{})

	f.event(t, sub, 3, testNow+2*minute, "admission_failed", "stopped_changed")
	check(t, stopped(2, "changed"))
	f.event(t, sub, 4, testNow+3*minute, "admission_retried", nil)
	check(t, stopped(2, "changed"))
	f.event(t, sub, 5, testNow+4*minute, "admission_failed", "stopped_changed")
	check(t, stopped(4, "changed"))
	f.event(t, sub, 6, testNow+5*minute, "admission_failed", "stopped_held")
	check(t, stopped(5, "held"))
	f.event(t, sub, 7, testNow+6*minute, "admission_failed", "stopped")
	check(t, stopped(6, "other"))

	member := f.list(t, ops.PrivilegeMember, nil)
	if member.Stopped == nil || len(member.Stopped) != 0 {
		t.Errorf("a member's stopped = %+v, want an empty list", member.Stopped)
	}

	f.write(t, `UPDATE admission_moves SET state = 'done' WHERE submission_id = ?`, sub)
	check(t, []ops.StoppedAlbum{})
}
