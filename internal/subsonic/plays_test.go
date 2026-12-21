package subsonic

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// playsFixture is the member-state fixture with its clock fixed at now,
// which a test moves.
type playsFixture struct {
	*memberState
	now time.Time
}

func openPlays(t *testing.T) *playsFixture {
	t.Helper()
	f := &playsFixture{memberState: openMemberState(t), now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	f.server.cfg.Now = func() time.Time { return f.now }
	return f
}

// storedPlay is one plays row as the tests read it.
type storedPlay struct {
	user        identity.UserID
	track       id.ID
	appPassword id.ID
	played      int64
	reported    int64
}

// plays reads every stored play, by its time and then its song.
func (f *playsFixture) plays(t *testing.T) []storedPlay {
	t.Helper()
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (storedPlay, error) {
		var p storedPlay
		return p, rows.Scan(&p.user, &p.track, &p.appPassword, &p.played, &p.reported)
	}, `SELECT user_id, track_id, credential_id, played_at, reported_at FROM plays ORDER BY played_at, track_id`)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// wantNoPlays checks the store holds no play: a refused or a now-playing
// scrobble writes none.
func (f *playsFixture) wantNoPlays(t *testing.T) {
	t.Helper()
	if got := f.plays(t); len(got) != 0 {
		t.Errorf("plays = %v, want none", got)
	}
}

// wantOK checks body is an ok answer.
func wantOK(t *testing.T, body string) {
	t.Helper()
	if a := readPlaylistAnswer(t, body); a.Response.Status != "ok" {
		t.Errorf("answer = %s, want ok", body)
	}
}

// TestScrobble proves scrobble to ledger rows L-41 to L-44. Fixture
// state: the member-state library with the clock fixed and no plays;
// member scrobbles Blue Train's two songs and their own Demo Tape's song
// through their own app password.
//
// Mutations: submission=false counted; a partial batch written.
func TestScrobble(t *testing.T) {
	t.Run("submission=false writes no play (L-41)", func(t *testing.T) {
		f := openPlays(t)
		wantOK(t, f.as("member", "scrobble?f=json&submission=false&id="+f.blueOne.String()))
		f.wantNoPlays(t)
	})

	t.Run("three ids write three plays (L-42)", func(t *testing.T) {
		f := openPlays(t)
		wantOK(t, f.as("member", "scrobble?f=json&id="+f.blueOne.String()+"&id="+f.blueTwo.String()+
			"&id="+f.demoOne.String()))
		// 2026-12-20 10:00:00 UTC in Unix microseconds.
		const at = 1797760800000000
		want := []storedPlay{
			{f.member, f.blueOne, f.memberAppPassword, at, at},
			{f.member, f.blueTwo, f.memberAppPassword, at, at},
			{f.member, f.demoOne, f.memberAppPassword, at, at},
		}
		if got := f.plays(t); !slices.Equal(got, want) {
			t.Errorf("plays = %v, want %v", got, want)
		}
	})

	t.Run("each id takes its own time", func(t *testing.T) {
		f := openPlays(t)
		wantOK(t, f.as("member", "scrobble?f=json&submission=true&id="+f.blueOne.String()+"&id="+f.blueTwo.String()+
			"&time=1797757200000&time=1797757500000"))
		// 09:00 and 09:05 that day, reported at 10:00.
		const reported = 1797760800000000
		want := []storedPlay{
			{f.member, f.blueOne, f.memberAppPassword, 1797757200000000, reported},
			{f.member, f.blueTwo, f.memberAppPassword, 1797757500000000, reported},
		}
		if got := f.plays(t); !slices.Equal(got, want) {
			t.Errorf("plays = %v, want %v", got, want)
		}
	})

	refusals := []struct {
		name, query   string
		code          int
		message       string
		ids, username string
	}{
		{"two times for three ids", "&time=1797757200000&time=1797757500000", 0,
			"Invalid value for parameter: time.", "three", "member"},
		{"a time that is no number", "&time=soon", 0, "Invalid value for parameter: time.", "one", "member"},
		{"a negative time", "&time=-1", 0, "Invalid value for parameter: time.", "one", "member"},
		{"a time past the store's clock", "&time=9223372036854776", 0, "Invalid value for parameter: time.", "one", "member"},
		{"an unknown id in the batch (L-43)", "&id=" + id.New().String(), 70, notFoundMessage, "three", "member"},
		{"a malformed id in the batch", "&id=bogus", 70, notFoundMessage, "three", "member"},
		{"another member's private song in the batch", "", 70, notFoundMessage, "three", "other"},
		{"submission=maybe (L-44)", "&submission=maybe", 0, "Invalid value for parameter: submission.", "one", "member"},
		{"no id", "", 10, "Required parameter is missing: id.", "none", "member"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			f := openPlays(t)
			ids := map[string]string{
				"none":  "",
				"one":   "&id=" + f.blueOne.String(),
				"three": "&id=" + f.blueOne.String() + "&id=" + f.blueTwo.String() + "&id=" + f.demoOne.String(),
			}[tt.ids]
			// other cannot see member's Demo Tape, so the batch of three
			// holds one song hidden from them.
			wantError(t, f.as(tt.username, "scrobble?f=json"+ids+tt.query), tt.code, tt.message)
			f.wantNoPlays(t)
			// A refusal reports nothing playing either. The submission
			// row names its own value, which a second one would hide.
			if strings.Contains(tt.query, "submission") {
				return
			}
			wantError(t, f.as(tt.username, "scrobble?f=json&submission=false"+ids+tt.query), tt.code, tt.message)
			if got := f.nowPlaying(t, tt.username); len(got) != 0 {
				t.Errorf("after a refused now-playing report, %s sees %v", tt.username, got)
			}
		})
	}
}

// heardEntry is the part of a NowPlayingEntry the tests read.
type heardEntry struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Username   string `json:"username"`
	MinutesAgo *int   `json:"minutesAgo"`
	PlayerID   *int   `json:"playerId"`
	PlayerName string `json:"playerName"`
}

func (e heardEntry) String() string {
	return fmt.Sprintf("{%s %s %s %v %v %s}", e.ID, e.Title, e.Username, deref(e.MinutesAgo), deref(e.PlayerID), e.PlayerName)
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// nowPlaying answers getNowPlaying for username and returns its entries.
func (f *playsFixture) nowPlaying(t *testing.T, username string) []heardEntry {
	t.Helper()
	body := f.as(username, "getNowPlaying?f=json")
	var a struct {
		Response struct {
			Status     string `json:"status"`
			NowPlaying *struct {
				Entry []heardEntry `json:"entry"`
			} `json:"nowPlaying"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if a.Response.Status != "ok" || a.Response.NowPlaying == nil || a.Response.NowPlaying.Entry == nil {
		t.Fatalf("getNowPlaying as %s = %s, want an ok answer with an entry list", username, body)
	}
	return a.Response.NowPlaying.Entry
}

// TestNowPlaying proves getNowPlaying answers a member only their own
// report, and only until the song has run out. Fixture state: the
// member-state library with the clock fixed; member reports Blue Train,
// 300 seconds long, as playing from the client "test".
//
// Mutations: another member's entry shown.
func TestNowPlaying(t *testing.T) {
	f := openPlays(t)
	if body := f.as("member", "getNowPlaying?f=json"); !strings.Contains(body, `"nowPlaying":{"entry":[]}`) {
		t.Errorf("idle getNowPlaying = %s, want an empty entry list (L-03)", body)
	}
	wantOK(t, f.as("member", "scrobble?f=json&submission=false&id="+f.blueOne.String()))
	reported := f.now

	zero, one := 0, 1
	playing := heardEntry{ID: f.blueOne.String(), Title: "Blue Train", Username: "member",
		MinutesAgo: &zero, PlayerID: &one, PlayerName: "test"}
	tests := []struct {
		name     string
		after    time.Duration
		username string
		want     []heardEntry
	}{
		{"the member sees their report", 0, "member", []heardEntry{playing}},
		{"another member sees none", 0, "other", []heardEntry{}},
		{"four minutes on, still playing", 299 * time.Second, "member", []heardEntry{func() heardEntry {
			e, four := playing, 4
			e.MinutesAgo = &four
			return e
		}()}},
		{"past the song's duration, none", 301 * time.Second, "member", []heardEntry{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f.now = reported.Add(tt.after)
			got := f.nowPlaying(t, tt.username)
			if !slices.EqualFunc(got, tt.want, func(a, b heardEntry) bool { return a.String() == b.String() }) {
				t.Errorf("entries = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("a later report replaces the app password's row", func(t *testing.T) {
		f.now = reported
		wantOK(t, f.as("member", "scrobble?f=json&submission=false&id="+f.blueTwo.String()))
		got := f.nowPlaying(t, "member")
		if len(got) != 1 || got[0].ID != f.blueTwo.String() || got[0].Title != "Moment's Notice" {
			t.Errorf("entries = %v, want Moment's Notice alone", got)
		}
	})

	// member's second app password reported Hoot, 61 seconds long, a
	// minute before; the fixture signs member in through the first, so
	// the row is planted.
	second := mustID("7a000000000000000000000000000003")
	f.exec(t, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
		VALUES (?, ?, 'Feishin', zeroblob(52), randomblob(32), zeroblob(8), 1)`, second, f.member)
	f.exec(t, `INSERT INTO now_playing (credential_id, user_id, track_id, player, reported_at) VALUES (?, ?, ?, 'Feishin', ?)`,
		second, f.member, f.demoOne, reported.Add(-time.Minute).UnixMicro())
	momentsNotice := nowPlayingWant(f.blueTwo, "Moment's Notice", 0, 1, "test")
	tests = []struct {
		name     string
		after    time.Duration
		username string
		want     []heardEntry
	}{
		{"two app passwords answer two entries, newest first", 0, "member",
			[]heardEntry{momentsNotice, nowPlayingWant(f.demoOne, "Hoot", 1, 2, "Feishin")}},
		{"another member sees neither", 0, "other", []heardEntry{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := f.nowPlaying(t, tt.username)
			if !slices.EqualFunc(got, tt.want, func(a, b heardEntry) bool { return a.String() == b.String() }) {
				t.Errorf("entries = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("a song hidden after its report drops out", func(t *testing.T) {
		// other makes the Library private, so member can no longer see
		// Moment's Notice; their own Demo Tape stays.
		f.exec(t, `UPDATE collections SET visibility = 'private' WHERE id = ?`, mustID("c0000000000000000000000000000001"))
		want := []heardEntry{nowPlayingWant(f.demoOne, "Hoot", 1, 1, "Feishin")}
		if got := f.nowPlaying(t, "member"); !slices.EqualFunc(got, want, func(a, b heardEntry) bool { return a.String() == b.String() }) {
			t.Errorf("entries = %v, want %v", got, want)
		}
	})
}

// nowPlayingWant is the entry member sees for song, reported minutesAgo
// minutes before, as the playerId-th entry, on player.
func nowPlayingWant(song id.ID, title string, minutesAgo, playerID int, player string) heardEntry {
	return heardEntry{ID: song.String(), Title: title, Username: "member",
		MinutesAgo: &minutesAgo, PlayerID: &playerID, PlayerName: player}
}

func (f *playsFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	}); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}
