package subsonic

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// wirePlaylistBody is the part of a playlist answer the tests read.
type wirePlaylistBody struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Comment   string `json:"comment"`
	Owner     string `json:"owner"`
	Public    *bool  `json:"public"`
	SongCount int    `json:"songCount"`
	Duration  int    `json:"duration"`
	Created   string `json:"created"`
	Changed   string `json:"changed"`
	CoverArt  string `json:"coverArt"`
	Readonly  *bool  `json:"readonly"`
	Entry     []struct {
		ID string `json:"id"`
	} `json:"entry"`
}

// playlistAnswer is one JSON answer of a playlist method.
type playlistAnswer struct {
	Response struct {
		Status    string            `json:"status"`
		Playlist  *wirePlaylistBody `json:"playlist"`
		Playlists *struct {
			Playlist []wirePlaylistBody `json:"playlist"`
		} `json:"playlists"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"subsonic-response"`
}

func readPlaylistAnswer(t *testing.T, body string) playlistAnswer {
	t.Helper()
	var a playlistAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return a
}

// entryIDs lists p's entries' ids.
func (p wirePlaylistBody) entryIDs() []string {
	out := []string{}
	for _, e := range p.Entry {
		out = append(out, e.ID)
	}
	return out
}

// playlistFixture is the member-state fixture with its clock fixed at
// now, which a test moves, and other's display name set apart from
// their username, so an answer shows which of the two it carries.
type playlistFixture struct {
	*memberState
	now time.Time
}

func openPlaylists(t *testing.T) *playlistFixture {
	t.Helper()
	f := &playlistFixture{memberState: openMemberState(t), now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	f.server.cfg.Now = func() time.Time { return f.now }
	f.exec(t, `UPDATE users SET display_name = 'Ana Rivera' WHERE username = 'other'`)
	return f
}

func (f *playlistFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// create makes username's playlist name of songs, through
// createPlaylist, and returns its answer.
func (f *playlistFixture) create(t *testing.T, username, name string, songs ...id.ID) wirePlaylistBody {
	t.Helper()
	q := "createPlaylist?f=json&name=" + name
	for _, s := range songs {
		q += "&songId=" + s.String()
	}
	a := readPlaylistAnswer(t, f.as(username, q))
	if a.Response.Playlist == nil {
		t.Fatalf("createPlaylist as %s: no playlist in the answer", username)
	}
	return *a.Response.Playlist
}

// publish makes the playlist named by its wire id public. updatePlaylist
// is not this test's method, so the row is set directly.
func (f *playlistFixture) publish(t *testing.T, playlist string) {
	t.Helper()
	f.exec(t, `UPDATE playlists SET public = 1 WHERE id = ?`, mustID(playlist))
}

// wantError checks body is the failed answer code with message.
func wantError(t *testing.T, body string, code int, message string) {
	t.Helper()
	a := readPlaylistAnswer(t, body)
	if a.Response.Status != "failed" || a.Response.Error == nil ||
		a.Response.Error.Code != code || a.Response.Error.Message != message {
		t.Errorf("answer = %s, want error %d %q", body, code, message)
	}
}

var wirePlaylistID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// wantHiddenWrites checks member's delete and replace of other's
// playlist, which member cannot see, each answer error 70 as an unknown
// id does, never error 50, and leave its songs as want lists them. The
// row is read directly, since other may not be able to sign in.
func (f *playlistFixture) wantHiddenWrites(t *testing.T, playlist string, want []string) {
	t.Helper()
	wantError(t, f.as("member", "deletePlaylist?f=json&id="+playlist), 70, "The requested data was not found.")
	wantError(t, f.as("member", "createPlaylist?f=json&playlistId="+playlist+"&songId="+f.blueTwo.String()),
		70, "The requested data was not found.")
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (string, error) {
		var v id.ID
		err := rows.Scan(&v)
		return v.String(), err
	}, `SELECT track_id FROM playlist_entries WHERE playlist_id = ? ORDER BY position`, mustID(playlist))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("after refused writes, playlist %s holds %v, want %v", playlist, got, want)
	}
}

// TestPlaylists proves createPlaylist, getPlaylists, getPlaylist, and
// deletePlaylist on literal bodies. Fixture state: the member-state
// library, with the clock fixed; member creates a playlist of Blue
// Train's two songs, and other, whose display name is Ana Rivera, a
// public one of one song.
//
// Mutations: a delete by anyone; a counter id.
func TestPlaylists(t *testing.T) {
	f := openPlaylists(t)
	made := f.create(t, "member", "Sunday+dub", f.blueOne, f.blueTwo)

	t.Run("a create answers the playlist", func(t *testing.T) {
		if !wirePlaylistID.MatchString(made.ID) {
			t.Errorf("id = %q, want 32 hex characters", made.ID)
		}
		if made.Name != "Sunday dub" || made.Owner != "member" || made.SongCount != 2 || made.Duration != 500 ||
			made.Public == nil || *made.Public || made.Created != "2026-12-20T10:00:00Z" ||
			made.Changed != "2026-12-20T10:00:00Z" || made.CoverArt != f.blueTrain.String() ||
			made.Readonly == nil || *made.Readonly {
			t.Errorf("created %+v", made)
		}
		if want := []string{f.blueOne.String(), f.blueTwo.String()}; !slices.Equal(made.entryIDs(), want) {
			t.Errorf("entries = %v, want %v", made.entryIDs(), want)
		}
	})

	t.Run("the owner's list is literal", func(t *testing.T) {
		got := strings.ReplaceAll(f.as("member", "getPlaylists?f=json"), made.ID, "ID")
		want := `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"test",` +
			`"openSubsonic":true,"playlists":{"playlist":[{"id":"ID","name":"Sunday dub","owner":"member",` +
			`"public":false,"songCount":2,"duration":500,"created":"2026-12-20T10:00:00Z",` +
			`"changed":"2026-12-20T10:00:00Z","coverArt":"` + f.blueTrain.String() + `","readonly":false}]}}}`
		if got != want {
			t.Errorf("getPlaylists =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("each create mints a random id", func(t *testing.T) {
		second := f.create(t, "member", "Second", f.blueOne)
		a, b := mustID(made.ID), mustID(second.ID)
		if a == b || [8]byte(a[:8]) == [8]byte(b[:8]) {
			t.Errorf("ids %s and %s share their first half, as a counter's do", made.ID, second.ID)
		}
		f.as("member", "deletePlaylist?f=json&id="+second.ID)
	})

	theirs := f.create(t, "other", "Rockers", f.blueTwo)
	f.publish(t, theirs.ID)

	t.Run("another member's public playlist names its owner by display name", func(t *testing.T) {
		body := f.as("member", "getPlaylist?f=json&id="+theirs.ID)
		got := readPlaylistAnswer(t, body).Response.Playlist
		if got == nil || got.Owner != "Ana Rivera" || got.Readonly == nil || !*got.Readonly || got.SongCount != 1 {
			t.Fatalf("getPlaylist = %s", body)
		}
		list := f.as("member", "getPlaylists?f=json")
		if !strings.Contains(list, `"owner":"Ana Rivera"`) || strings.Contains(list, `"owner":"other"`) {
			t.Errorf("getPlaylists = %s, want other named Ana Rivera and never other", list)
		}
		if own := readPlaylistAnswer(t, f.as("other", "getPlaylist?f=json&id="+theirs.ID)).Response.Playlist; own == nil || own.Owner != "other" {
			t.Errorf("other's own getPlaylist = %+v, want owner other", own)
		}
	})

	t.Run("a replace keeps the id", func(t *testing.T) {
		f.now = f.now.Add(time.Hour)
		body := f.as("member", "createPlaylist?f=json&playlistId="+made.ID+"&songId="+f.demoOne.String())
		got := readPlaylistAnswer(t, body).Response.Playlist
		if got == nil || got.ID != made.ID || got.SongCount != 1 || got.Duration != 61 ||
			got.Created != "2026-12-20T10:00:00Z" || got.Changed != "2026-12-20T11:00:00Z" ||
			!slices.Equal(got.entryIDs(), []string{f.demoOne.String()}) {
			t.Errorf("replace = %s", body)
		}
	})

	t.Run("a replace by another member is refused", func(t *testing.T) {
		wantError(t, f.as("member", "createPlaylist?f=json&playlistId="+theirs.ID+"&songId="+f.blueOne.String()),
			50, "Only the playlist’s owner and the members they name can change it.")
		if got := readPlaylistAnswer(t, f.as("other", "getPlaylist?f=json&id="+theirs.ID)).Response.Playlist; got == nil ||
			!slices.Equal(got.entryIDs(), []string{f.blueTwo.String()}) {
			t.Errorf("after a refused replace, other's playlist = %+v", got)
		}
	})

	t.Run("a create refuses a song the member cannot see", func(t *testing.T) {
		before := f.as("member", "getPlaylists?f=json")
		wantError(t, f.as("member", "createPlaylist?f=json&name=Leak&songId="+f.blueOne.String()+"&songId="+f.secretOne.String()),
			70, "The requested data was not found.")
		wantError(t, f.as("member", "createPlaylist?f=json&name=Odd&songId=nope"), 70, "The requested data was not found.")
		if after := f.as("member", "getPlaylists?f=json"); after != before {
			t.Errorf("a refused create changed the list:\n%s\n%s", before, after)
		}
	})

	t.Run("a create needs a name", func(t *testing.T) {
		wantError(t, f.as("member", "createPlaylist?f=json&songId="+f.blueOne.String()), 10, "Required parameter is missing: name.")
	})

	t.Run("a non-owner's delete is refused", func(t *testing.T) {
		wantError(t, f.as("member", "deletePlaylist?f=json&id="+theirs.ID), 50, "Only the playlist’s owner can rename or delete it.")
		if got := readPlaylistAnswer(t, f.as("other", "getPlaylist?f=json&id="+theirs.ID)).Response.Playlist; got == nil {
			t.Error("other's playlist is gone after member's refused delete")
		}
	})

	t.Run("the owner's delete removes it", func(t *testing.T) {
		if a := readPlaylistAnswer(t, f.as("member", "deletePlaylist?f=json&id="+made.ID)); a.Response.Status != "ok" {
			t.Fatalf("deletePlaylist: %+v", a.Response.Error)
		}
		wantError(t, f.as("member", "getPlaylist?f=json&id="+made.ID), 70, "The requested data was not found.")
		wantError(t, f.as("member", "deletePlaylist?f=json&id="+made.ID), 70, "The requested data was not found.")
	})

	t.Run("an id is required", func(t *testing.T) {
		wantError(t, f.as("member", "getPlaylist?f=json"), 10, "Required parameter is missing: id.")
		wantError(t, f.as("member", "deletePlaylist?f=json"), 10, "Required parameter is missing: id.")
	})
}

// TestPlaylistVisibility proves a playlist answers its owner, the
// members it names, and every member when public, with only the songs
// each can see. Fixture state: the member-state library; other owns a
// private playlist, then a public one holding a song from other's
// private Secret shelf ahead of one from the group Library.
//
// Mutations: visibility dropped from an entry; visibility dropped from
// a write's ownership check.
func TestPlaylistVisibility(t *testing.T) {
	f := openPlaylists(t)
	private := f.create(t, "other", "Private", f.blueOne)
	mixed := f.create(t, "other", "Mixed", f.secretOne, f.blueOne)
	f.publish(t, mixed.ID)

	t.Run("another member's private playlist is not found", func(t *testing.T) {
		wantError(t, f.as("member", "getPlaylist?f=json&id="+private.ID), 70, "The requested data was not found.")
		wantError(t, f.as("member", "getPlaylist?f=json&id="+id.New().String()), 70, "The requested data was not found.")
		wantError(t, f.as("member", "getPlaylist?f=json&id=1"), 70, "The requested data was not found.")
		if list := f.as("member", "getPlaylists?f=json"); strings.Contains(list, private.ID) {
			t.Errorf("getPlaylists lists another member's private playlist: %s", list)
		}
		f.wantHiddenWrites(t, private.ID, []string{f.blueOne.String()})
	})

	t.Run("a public playlist shows each member the songs they can see", func(t *testing.T) {
		body := f.as("member", "getPlaylist?f=json&id="+mixed.ID)
		got := readPlaylistAnswer(t, body).Response.Playlist
		if got == nil || got.SongCount != 1 || got.Duration != 300 || got.CoverArt != f.blueTrain.String() ||
			!slices.Equal(got.entryIDs(), []string{f.blueOne.String()}) {
			t.Errorf("member's getPlaylist = %s", body)
		}
		if strings.Contains(body, f.secretOne.String()) || strings.Contains(body, f.secret.String()) {
			t.Errorf("member's answer names the private song or its album: %s", body)
		}
		list := readPlaylistAnswer(t, f.as("member", "getPlaylists?f=json")).Response.Playlists
		if list == nil || len(list.Playlist) != 1 || list.Playlist[0].ID != mixed.ID || list.Playlist[0].SongCount != 1 {
			t.Errorf("member's getPlaylists = %+v, want the public playlist with 1 song", list)
		}
		own := readPlaylistAnswer(t, f.as("other", "getPlaylist?f=json&id="+mixed.ID)).Response.Playlist
		if own == nil || own.SongCount != 2 || own.Duration != 301 || own.CoverArt != f.secret.String() ||
			!slices.Equal(own.entryIDs(), []string{f.secretOne.String(), f.blueOne.String()}) {
			t.Errorf("other's getPlaylist = %+v, want both songs", own)
		}
	})

	t.Run("a named member sees a private playlist", func(t *testing.T) {
		f.exec(t, `INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at) VALUES (?, ?, ?, 1)`,
			id.New(), mustID(private.ID), f.member)
		list := f.as("member", "getPlaylists?f=json")
		if !strings.Contains(list, private.ID) {
			t.Errorf("getPlaylists = %s, want the playlist member is named on", list)
		}
		if got := readPlaylistAnswer(t, f.as("member", "getPlaylist?f=json&id="+private.ID)).Response.Playlist; got == nil || got.Owner != "Ana Rivera" {
			t.Errorf("getPlaylist = %+v, want other's playlist under their display name", got)
		}
	})

	t.Run("a tombstoned owner's playlists are absent", func(t *testing.T) {
		f.exec(t, `UPDATE users SET tombstoned_at = 1 WHERE username = 'other'`)
		defer f.exec(t, `UPDATE users SET tombstoned_at = NULL WHERE username = 'other'`)
		list := f.as("member", "getPlaylists?f=json")
		if strings.Contains(list, private.ID) || strings.Contains(list, mixed.ID) {
			t.Errorf("getPlaylists = %s, want no playlist of a removed member", list)
		}
		wantError(t, f.as("member", "getPlaylist?f=json&id="+mixed.ID), 70, "The requested data was not found.")
		wantError(t, f.as("member", "getPlaylist?f=json&id="+private.ID), 70, "The requested data was not found.")
		f.wantHiddenWrites(t, mixed.ID, []string{f.secretOne.String(), f.blueOne.String()})
	})

	t.Run("a member lists only their own playlists", func(t *testing.T) {
		wantError(t, f.as("member", "getPlaylists?f=json&username=other"), 50, "A member can list only their own playlists.")
		if a := readPlaylistAnswer(t, f.as("member", "getPlaylists?f=json&username=member")); a.Response.Status != "ok" {
			t.Errorf("getPlaylists with the member's own username: %+v", a.Response.Error)
		}
	})
}
