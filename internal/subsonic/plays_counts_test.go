package subsonic

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// counted is an item's id and the member's own play fields on it, as
// an answer carries them. PlayCount is nil where the answer omits it.
type counted struct {
	ID        string `json:"id"`
	PlayCount *int   `json:"playCount"`
	Played    string `json:"played"`
}

func (c counted) String() string {
	return fmt.Sprintf("{%s %v %q}", c.ID, deref(c.PlayCount), c.Played)
}

// countedAnswer is the part of an answer TestPlayCounts reads.
type countedAnswer struct {
	Response struct {
		Status string   `json:"status"`
		Song   *counted `json:"song"`
		Album  *struct {
			counted
			Song []counted `json:"song"`
		} `json:"album"`
		AlbumList *struct {
			Album []counted `json:"album"`
		} `json:"albumList"`
		AlbumList2 *struct {
			Album []counted `json:"album"`
		} `json:"albumList2"`
	} `json:"subsonic-response"`
}

// countedAs answers method as username, decoded, failing on any answer
// but ok.
func (f *playsFixture) countedAs(t *testing.T, username, method string) countedAnswer {
	t.Helper()
	body := f.as(username, method)
	var a countedAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	if a.Response.Status != "ok" {
		t.Fatalf("%s as %s = %s, want ok", method, username, body)
	}
	return a
}

func wantCounted(t *testing.T, what string, got, want []counted) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(a, b counted) bool { return a.String() == b.String() }) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// TestPlayCounts proves playCount and played are sums over the member's
// own plays, an album's over its songs, and that getAlbumList's frequent
// and recent rank the albums the member can see by those plays. Fixture
// state: the member-state library with the clock fixed at 10:00; member
// scrobbles Blue Train three times at 09:00, 09:10, and 09:20, Moment's
// Notice once at 09:30, and Hoot, on their private Demo Tape, at 08:50
// and 09:40; other scrobbles Blue Train twice at 09:50, and holds one
// planted play of Hoot, which other cannot see.
//
// Mutations: counts across members; recent by first play; an album
// tally across members; the page read stopped after one read.
func TestPlayCounts(t *testing.T) {
	f := openPlays(t)
	const (
		at0850 = "1797756600000"
		at0900 = "1797757200000"
		at0910 = "1797757800000"
		at0920 = "1797758400000"
		at0930 = "1797759000000"
		at0940 = "1797759600000"
		at0950 = "1797760200000"
	)
	scrobble := func(username, song string, times ...string) {
		t.Helper()
		q := "scrobble?f=json"
		for _, at := range times {
			q += "&id=" + song + "&time=" + at
		}
		wantOK(t, f.as(username, q))
	}
	scrobble("member", f.blueOne.String(), at0900, at0910, at0920)
	scrobble("member", f.blueTwo.String(), at0930)
	scrobble("member", f.demoOne.String(), at0850, at0940)
	scrobble("other", f.blueOne.String(), at0950, at0950)
	// A play other kept of Hoot before member made the shelf private.
	f.exec(t, `INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at)
		VALUES (randomblob(16), ?, ?, ?, 1797756000000000, 1797756000000000)`, f.other, f.demoOne, f.otherAppPassword)

	one, two, three, four := 1, 2, 3, 4
	blueTrain := f.blueTrain.String()
	demoTape := f.demoTape.String()

	t.Run("a song counts the member's plays of it", func(t *testing.T) {
		a := f.countedAs(t, "member", "getAlbum?f=json&id="+blueTrain)
		wantCounted(t, "Blue Train's songs", a.Response.Album.Song, []counted{
			{f.blueOne.String(), &three, "2026-12-20T09:20:00Z"},
			{f.blueTwo.String(), &one, "2026-12-20T09:30:00Z"},
		})
		got := *a.Response.Album
		wantCounted(t, "Blue Train", []counted{got.counted},
			[]counted{{blueTrain, &four, "2026-12-20T09:30:00Z"}})
	})

	t.Run("one song answers its own count", func(t *testing.T) {
		a := f.countedAs(t, "member", "getSong?f=json&id="+f.demoOne.String())
		wantCounted(t, "Hoot", []counted{*a.Response.Song},
			[]counted{{f.demoOne.String(), &two, "2026-12-20T09:40:00Z"}})
	})

	t.Run("another member sees only their own count", func(t *testing.T) {
		a := f.countedAs(t, "other", "getAlbum?f=json&id="+blueTrain)
		wantCounted(t, "Blue Train's songs, as other", a.Response.Album.Song, []counted{
			{f.blueOne.String(), &two, "2026-12-20T09:50:00Z"},
			{f.blueTwo.String(), nil, ""},
		})
		wantCounted(t, "Blue Train, as other", []counted{a.Response.Album.counted},
			[]counted{{blueTrain, &two, "2026-12-20T09:50:00Z"}})
	})

	lists := []struct {
		name, username, query string
		want                  []counted
	}{
		{"frequent ranks by plays", "member", "type=frequent", []counted{
			{blueTrain, &four, "2026-12-20T09:30:00Z"}, {demoTape, &two, "2026-12-20T09:40:00Z"}}},
		{"recent ranks by the last play", "member", "type=recent", []counted{
			{demoTape, &two, "2026-12-20T09:40:00Z"}, {blueTrain, &four, "2026-12-20T09:30:00Z"}}},
		{"a page of frequent", "member", "type=frequent&size=1&offset=1", []counted{
			{demoTape, &two, "2026-12-20T09:40:00Z"}}},
		{"an offset past the list", "member", "type=recent&offset=2", []counted{}},
		{"a folder narrows the list", "member", "type=frequent&musicFolderId=2", []counted{
			{demoTape, &two, "2026-12-20T09:40:00Z"}}},
		{"another member's list leaves out what they cannot see", "other", "type=frequent", []counted{
			{blueTrain, &two, "2026-12-20T09:50:00Z"}}},
		{"another member's recent list too", "other", "type=recent", []counted{
			{blueTrain, &two, "2026-12-20T09:50:00Z"}}},
	}
	for _, tt := range lists {
		t.Run(tt.name, func(t *testing.T) {
			a := f.countedAs(t, tt.username, "getAlbumList2?f=json&"+tt.query)
			wantCounted(t, "getAlbumList2", a.Response.AlbumList2.Album, tt.want)
			a = f.countedAs(t, tt.username, "getAlbumList?f=json&"+tt.query)
			wantCounted(t, "getAlbumList", a.Response.AlbumList.Album, tt.want)
		})
	}

	t.Run("an album hidden after its plays drops out", func(t *testing.T) {
		// other makes the Library private, so member can no longer see
		// Blue Train, whose plays stay theirs.
		f.exec(t, `UPDATE collections SET visibility = 'private' WHERE id = ?`, mustID("c0000000000000000000000000000001"))
		// frequent ranks the hidden Blue Train first, so a page of one
		// reads past it.
		for _, query := range []string{"type=frequent", "type=recent", "type=frequent&size=1"} {
			a := f.countedAs(t, "member", "getAlbumList2?f=json&"+query)
			wantCounted(t, query, a.Response.AlbumList2.Album, []counted{{demoTape, &two, "2026-12-20T09:40:00Z"}})
		}
		if body := f.as("member", "getAlbumList2?f=json&type=frequent&musicFolderId=1"); !strings.Contains(body, `"code":70`) {
			t.Errorf("frequent in the hidden folder = %s, want error 70", body)
		}
	})
}
