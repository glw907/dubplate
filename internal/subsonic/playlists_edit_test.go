package subsonic

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/playlist"
	"github.com/glw907/dubplate/internal/store"
)

// stored lists the songs of the playlist named by its wire id in stored
// order, every song included, read from its rows.
func (f *playlistFixture) stored(t *testing.T, playlist string) []string {
	t.Helper()
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (string, error) {
		var v id.ID
		err := rows.Scan(&v)
		return v.String(), err
	}, `SELECT track_id FROM playlist_entries WHERE playlist_id = ? ORDER BY position`, mustID(playlist))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// header reads the playlist named by its wire id as username sees it.
func (f *playlistFixture) header(t *testing.T, username, playlist string) wirePlaylistBody {
	t.Helper()
	body := f.as(username, "getPlaylist?f=json&id="+playlist)
	p := readPlaylistAnswer(t, body).Response.Playlist
	if p == nil {
		t.Fatalf("getPlaylist as %s = %s", username, body)
	}
	return *p
}

// name names the playlist named by its wire id as an editor of it.
func (f *playlistFixture) name(t *testing.T, playlist string, user any) {
	t.Helper()
	f.exec(t, `INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at) VALUES (?, ?, ?, 1)`,
		id.New(), mustID(playlist), user)
}

// wantOK checks body is an ok answer.
func wantOK(t *testing.T, body string) {
	t.Helper()
	if a := readPlaylistAnswer(t, body); a.Response.Status != "ok" {
		t.Errorf("answer = %s, want ok", body)
	}
}

// TestPlaylistEdits proves updatePlaylist and createPlaylist with
// playlistId from the owner and from a named editor. Fixture state: the
// member-state library, with the clock fixed; member owns a playlist of
// Blue Train's two songs and their own Demo Tape's song; other owns a
// private playlist holding their Secret shelf's song between Blue
// Train's two, names member its editor, and owns a public playlist that
// names no editor.
//
// Mutations: indexes read against the stored order; a partial batch
// committed; an editor's rename allowed.
func TestPlaylistEdits(t *testing.T) {
	f := openPlaylists(t)
	a, b, c := f.blueOne.String(), f.blueTwo.String(), f.demoOne.String()
	mine := f.create(t, "member", "Sunday+dub", f.blueOne, f.blueTwo, f.demoOne)
	shared := f.create(t, "other", "Rockers", f.blueOne, f.secretOne, f.blueTwo)
	f.name(t, shared.ID, f.member)
	public := f.create(t, "other", "Roots", f.blueTwo)
	f.publish(t, public.ID)
	update := "updatePlaylist?f=json&playlistId="

	t.Run("two removals apply together against the order before either", func(t *testing.T) {
		f.now = f.now.Add(time.Hour)
		wantOK(t, f.as("member", update+mine.ID+"&songIndexToRemove=0&songIndexToRemove=1"))
		if got := f.stored(t, mine.ID); !slices.Equal(got, []string{c}) {
			t.Errorf("after removing 0 and 1 of [a b c], the playlist holds %v, want [%s]", got, c)
		}
		if got := f.header(t, "member", mine.ID); got.Changed != "2026-12-20T11:00:00Z" || got.Created != "2026-12-20T10:00:00Z" {
			t.Errorf("created %s, changed %s, want changed moved to 11:00", got.Created, got.Changed)
		}
	})

	t.Run("an add appends", func(t *testing.T) {
		wantOK(t, f.as("member", update+mine.ID+"&songIdToAdd="+a+"&songIdToAdd="+b))
		if got := f.stored(t, mine.ID); !slices.Equal(got, []string{c, a, b}) {
			t.Errorf("after an add, the playlist holds %v, want [%s %s %s]", got, c, a, b)
		}
	})

	t.Run("an unknown song changes nothing", func(t *testing.T) {
		wantError(t, f.as("member", update+mine.ID+"&songIndexToRemove=0&songIdToAdd="+id.New().String()),
			70, "The requested data was not found.")
		wantError(t, f.as("member", update+mine.ID+"&songIndexToRemove=0&songIdToAdd="+f.secretOne.String()),
			70, "The requested data was not found.")
		if got := f.stored(t, mine.ID); !slices.Equal(got, []string{c, a, b}) {
			t.Errorf("after refused adds, the playlist holds %v, want [%s %s %s]", got, c, a, b)
		}
	})

	t.Run("an index past the end changes nothing", func(t *testing.T) {
		for _, q := range []string{
			"&songIndexToRemove=0&songIndexToRemove=9",
			"&songIndexToRemove=0&songIndexToRemove=3&songIdToAdd=" + a,
			"&songIndexToRemove=-1",
			"&songIndexToRemove=first",
		} {
			wantError(t, f.as("member", update+mine.ID+q), 0, "Invalid value for parameter: songIndexToRemove.")
		}
		if got := f.stored(t, mine.ID); !slices.Equal(got, []string{c, a, b}) {
			t.Errorf("after refused removals, the playlist holds %v, want [%s %s %s]", got, c, a, b)
		}
	})

	t.Run("the owner renames it and sets its comment and public flag", func(t *testing.T) {
		f.now = f.now.Add(time.Hour)
		wantOK(t, f.as("member", update+mine.ID+"&name=Monday+dub&comment=For+the+drive&public=true"))
		got := f.header(t, "member", mine.ID)
		if got.Name != "Monday dub" || got.Comment != "For the drive" || got.Public == nil || !*got.Public ||
			got.Changed != "2026-12-20T12:00:00Z" {
			t.Errorf("after the owner's update, the playlist is %+v", got)
		}
		if seen := f.header(t, "other", mine.ID); seen.Name != "Monday dub" || seen.SongCount != 2 {
			t.Errorf("other's view of the now public playlist = %+v, want its name and the 2 songs other sees", seen)
		}
		wantError(t, f.as("member", update+mine.ID+"&public=maybe"), 0, "Invalid value for parameter: public.")
	})

	t.Run("an editor's add and reorder succeed and keep a hidden song's place", func(t *testing.T) {
		if got := f.header(t, "member", shared.ID); !slices.Equal(got.entryIDs(), []string{a, b}) {
			t.Fatalf("member sees %v of the shared playlist, want [%s %s]", got.entryIDs(), a, b)
		}
		wantOK(t, f.as("member", "createPlaylist?f=json&playlistId="+shared.ID+"&songId="+b+"&songId="+a))
		if got := f.stored(t, shared.ID); !slices.Equal(got, []string{b, f.secretOne.String(), a}) {
			t.Errorf("after the editor's reorder, the playlist holds %v, want the hidden song between", got)
		}
		wantOK(t, f.as("member", update+shared.ID+"&songIndexToRemove=1&songIdToAdd="+b))
		if got := f.stored(t, shared.ID); !slices.Equal(got, []string{b, f.secretOne.String(), b}) {
			t.Errorf("after the editor removed index 1 of [%s %s] and added one, the playlist holds %v", b, a, got)
		}
		if got := f.header(t, "other", shared.ID); got.SongCount != 3 || got.Name != "Rockers" {
			t.Errorf("the owner's view after the editor's changes = %+v", got)
		}
	})

	t.Run("an editor may not rename it, set its comment, or make it public", func(t *testing.T) {
		before := f.header(t, "other", shared.ID)
		for _, q := range []string{
			update + shared.ID + "&name=Mine+now&songIdToAdd=" + a,
			update + shared.ID + "&comment=Mine&songIndexToRemove=0",
			update + shared.ID + "&public=true",
			"createPlaylist?f=json&playlistId=" + shared.ID + "&name=Mine+now&songId=" + a,
		} {
			wantError(t, f.as("member", q), 50, "Only the playlist’s owner can rename or delete it.")
		}
		if after := f.header(t, "other", shared.ID); after.Name != before.Name || after.Comment != before.Comment ||
			*after.Public != *before.Public || after.Changed != before.Changed ||
			!slices.Equal(f.stored(t, shared.ID), []string{b, f.secretOne.String(), b}) {
			t.Errorf("after refused owner's changes, the playlist is %+v holding %v", after, f.stored(t, shared.ID))
		}
		wantOK(t, f.as("member", update+shared.ID+"&name=Rockers&public=false"))
	})

	t.Run("another member's edit is refused", func(t *testing.T) {
		wantError(t, f.as("member", update+public.ID+"&songIdToAdd="+a),
			50, "Only the playlist’s owner and the members they name can change it.")
		wantError(t, f.as("member", "createPlaylist?f=json&playlistId="+public.ID+"&songId="+a),
			50, "Only the playlist’s owner and the members they name can change it.")
		if got := f.stored(t, public.ID); !slices.Equal(got, []string{b}) {
			t.Errorf("after refused edits, other's public playlist holds %v, want [%s]", got, b)
		}
		private := f.create(t, "other", "Private", f.blueOne)
		wantError(t, f.as("member", update+private.ID+"&songIdToAdd="+a), 70, "The requested data was not found.")
		wantError(t, f.as("member", update+id.New().String()+"&songIdToAdd="+a), 70, "The requested data was not found.")
		wantError(t, f.as("member", update+"1&songIdToAdd="+a), 70, "The requested data was not found.")
	})

	t.Run("an edit that changes nothing leaves changed alone", func(t *testing.T) {
		before := f.header(t, "member", mine.ID)
		f.now = f.now.Add(time.Hour)
		wantOK(t, f.as("member", update+mine.ID))
		wantOK(t, f.as("member", update+mine.ID+"&name=Monday+dub&public=true"))
		if after := f.header(t, "member", mine.ID); after.Changed != before.Changed {
			t.Errorf("changed moved from %s to %s on edits that change nothing", before.Changed, after.Changed)
		}
	})

	t.Run("an editor cannot change a removed owner's playlist", func(t *testing.T) {
		f.exec(t, `UPDATE users SET tombstoned_at = 1 WHERE username = 'other'`)
		defer f.exec(t, `UPDATE users SET tombstoned_at = NULL WHERE username = 'other'`)
		wantError(t, f.as("member", update+shared.ID+"&songIdToAdd="+a), 70, "The requested data was not found.")
		wantError(t, f.as("member", "createPlaylist?f=json&playlistId="+shared.ID+"&songId="+a),
			70, "The requested data was not found.")
		if got := f.stored(t, shared.ID); !slices.Equal(got, []string{b, f.secretOne.String(), b}) {
			t.Errorf("after refused edits on a removed owner's playlist, it holds %v", got)
		}
	})

	t.Run("the write refuses a song to add hidden from the caller by then", func(t *testing.T) {
		// The handler checks each song before the write, so this calls the
		// service with a view that has since lost a song, as a revoked
		// grant between the two reads would leave it.
		svc := playlist.New(playlist.Config{Store: f.h, Now: func() time.Time { return f.now }})
		lost := func(_ context.Context, tracks []id.ID) (map[id.ID]bool, error) {
			out := map[id.ID]bool{}
			for _, t := range tracks {
				out[t] = t != f.blueOne
			}
			return out, nil
		}
		before, playlistID := f.header(t, "member", mine.ID), mustID(mine.ID)
		if err := svc.Update(t.Context(), f.member, playlistID, playlist.Edit{Add: []id.ID{f.blueOne}}, lost); !errors.Is(err, playlist.ErrNotFound) {
			t.Errorf("Update adding a song the view lost = %v, want ErrNotFound", err)
		}
		if err := svc.Replace(t.Context(), f.member, playlistID, "", []id.ID{f.blueOne}, lost); !errors.Is(err, playlist.ErrNotFound) {
			t.Errorf("Replace with a song the view lost = %v, want ErrNotFound", err)
		}
		f.now = f.now.Add(time.Hour)
		if after := f.header(t, "member", mine.ID); after.Changed != before.Changed ||
			!slices.Equal(after.entryIDs(), before.entryIDs()) {
			t.Errorf("after refused writes, the playlist is %+v, was %+v", after, before)
		}
	})

	t.Run("a playlist id is required", func(t *testing.T) {
		wantError(t, f.as("member", "updatePlaylist?f=json&songIdToAdd="+a), 10, "Required parameter is missing: playlistId.")
	})
}
