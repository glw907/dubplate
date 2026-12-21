package subsonic

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// queueAnswer is one JSON answer the play queue tests read.
type queueAnswer struct {
	Response struct {
		Status    string `json:"status"`
		PlayQueue *struct {
			Current   string `json:"current"`
			Position  int64  `json:"position"`
			Username  string `json:"username"`
			Changed   string `json:"changed"`
			ChangedBy string `json:"changedBy"`
			Entry     []struct {
				ID string `json:"id"`
			} `json:"entry"`
		} `json:"playQueue"`
	} `json:"subsonic-response"`
}

// savedQueue is the part of a getPlayQueue answer a test compares.
type savedQueue struct {
	entries            []string
	current            string
	position           int64
	changed, changedBy string
}

// readQueue reads username's saved queue through getPlayQueue.
func readQueue(t *testing.T, f *memberState, username string) savedQueue {
	t.Helper()
	body := f.as(username, "getPlayQueue?f=json")
	var a queueAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	q := a.Response.PlayQueue
	if a.Response.Status != "ok" || q == nil || q.Username != username {
		t.Fatalf("%s's getPlayQueue = %s, want their own playQueue", username, body)
	}
	out := savedQueue{entries: []string{}, current: q.Current, position: q.Position, changed: q.Changed, changedBy: q.ChangedBy}
	for _, e := range q.Entry {
		out.entries = append(out.entries, e.ID)
	}
	return out
}

func sameQueue(a, b savedQueue) bool {
	return slices.Equal(a.entries, b.entries) && a.current == b.current && a.position == b.position &&
		a.changed == b.changed && a.changedBy == b.changedBy
}

// emptyQueue is the literal getPlayQueue answer for username with
// nothing saved (ledger L-48).
func emptyQueue(username string) string {
	return `"playQueue":{"username":"` + username + `","changed":"0001-01-01T00:00:00Z","changedBy":""}`
}

// TestPlayQueue proves savePlayQueue and getPlayQueue against ledger
// rows L-45 to L-49. Fixture state: the member-state library with its
// clock fixed; Blue Train is in the group Library both members see, the
// Demo Tape is member's private shelf, and Secret Sessions other's.
// Subtests run in order and build on one store.
//
// Mutations: a refusal that writes; another member's queue read.
func TestPlayQueue(t *testing.T) {
	f := openMemberState(t)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	f.server.cfg.Now = func() time.Time { return now }
	blueOne, blueTwo, demoOne := f.blueOne.String(), f.blueTwo.String(), f.demoOne.String()

	t.Run("nothing saved answers the zero queue", func(t *testing.T) {
		if got := f.as("member", "getPlayQueue?f=json"); !strings.Contains(got, emptyQueue("member")) {
			t.Errorf("getPlayQueue with nothing saved =\n%s\nwant it to hold %s", got, emptyQueue("member"))
		}
	})

	saved := savedQueue{
		entries: []string{blueOne, demoOne, blueOne}, current: demoOne, position: 1500,
		changed: "2026-12-20T10:00:00Z", changedBy: "test",
	}
	t.Run("a saved queue reads back in order, a song twice included", func(t *testing.T) {
		wantOK(t, f.as("member", "savePlayQueue?f=json&id="+blueOne+"&id="+demoOne+"&id="+blueOne+
			"&current="+demoOne+"&position=1500"))
		if got := readQueue(t, f, "member"); !sameQueue(got, saved) {
			t.Errorf("member's queue = %+v, want %+v", got, saved)
		}
	})

	t.Run("another member reads their own empty queue", func(t *testing.T) {
		if got := f.as("other", "getPlayQueue?f=json"); !strings.Contains(got, emptyQueue("other")) {
			t.Errorf("other's getPlayQueue =\n%s\nwant it to hold %s", got, emptyQueue("other"))
		}
	})

	t.Run("each refusal leaves the saved queue as it was", func(t *testing.T) {
		later := now.Add(time.Hour)
		f.server.cfg.Now = func() time.Time { return later }
		defer func() { f.server.cfg.Now = func() time.Time { return now } }()
		for _, tt := range []struct {
			name, query string
			code        int
			message     string
		}{
			{"ids without current", "id=" + blueTwo, 10, "Required parameter is missing: current."},
			{"current outside the ids", "id=" + blueTwo + "&current=" + blueOne, 0, "Invalid value for parameter: current."},
			{"current malformed", "id=" + blueTwo + "&current=not-an-id", 0, "Invalid value for parameter: current."},
			{"an unknown id", "id=" + blueTwo + "&id=0f000000000000000000000000000009&current=" + blueTwo, 70, notFoundMessage},
			{"another member's private song", "id=" + blueTwo + "&id=" + f.secretOne.String() + "&current=" + blueTwo, 70, notFoundMessage},
			{"a malformed id", "id=" + blueTwo + "&id=not-an-id&current=" + blueTwo, 70, notFoundMessage},
			{"a negative position", "id=" + blueTwo + "&current=" + blueTwo + "&position=-5", 0, "Invalid value for parameter: position."},
			{"a position that is no number", "id=" + blueTwo + "&current=" + blueTwo + "&position=abc", 0, "Invalid value for parameter: position."},
			{"a negative position with no id", "position=-5", 0, "Invalid value for parameter: position."},
		} {
			wantError(t, f.as("member", "savePlayQueue?f=json&"+tt.query), tt.code, tt.message)
			if got := readQueue(t, f, "member"); !sameQueue(got, saved) {
				t.Errorf("after %s, member's queue = %+v, want %+v", tt.name, got, saved)
			}
		}
	})

	t.Run("an absent position saves zero", func(t *testing.T) {
		wantOK(t, f.as("member", "savePlayQueue?f=json&id="+blueTwo+"&current="+blueTwo))
		want := savedQueue{entries: []string{blueTwo}, current: blueTwo, changed: "2026-12-20T10:00:00Z", changedBy: "test"}
		if got := readQueue(t, f, "member"); !sameQueue(got, want) {
			t.Errorf("member's queue = %+v, want %+v", got, want)
		}
	})

	t.Run("no id clears the queue", func(t *testing.T) {
		wantOK(t, f.as("other", "savePlayQueue?f=json&id="+blueOne+"&current="+blueOne))
		wantOK(t, f.as("member", "savePlayQueue?f=json"))
		if got := f.as("member", "getPlayQueue?f=json"); !strings.Contains(got, emptyQueue("member")) {
			t.Errorf("getPlayQueue after a clear =\n%s\nwant it to hold %s", got, emptyQueue("member"))
		}
		want := savedQueue{entries: []string{blueOne}, current: blueOne, changed: "2026-12-20T10:00:00Z", changedBy: "test"}
		if got := readQueue(t, f, "other"); !sameQueue(got, want) {
			t.Errorf("other's queue after member's clear = %+v, want %+v", got, want)
		}
	})

	t.Run("a song later hidden leaves the queue, and current moves to the first left", func(t *testing.T) {
		wantOK(t, f.as("member", "savePlayQueue?f=json&id="+blueOne+"&id="+demoOne+"&current="+blueOne+"&position=900"))
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE collections SET visibility = 'private' WHERE name = 'Library'`)
			return err
		})
		if err != nil {
			t.Fatalf("hide the Library: %v", err)
		}
		want := savedQueue{entries: []string{demoOne}, current: demoOne, changed: "2026-12-20T10:00:00Z", changedBy: "test"}
		if got := readQueue(t, f, "member"); !sameQueue(got, want) {
			t.Errorf("member's queue with the Library hidden = %+v, want %+v", got, want)
		}
	})
}
