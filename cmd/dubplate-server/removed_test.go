package main

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// A playlistsAnswer is the part of a list_playlists answer the removal
// test reads.
type playlistsAnswer struct {
	Yours, Shared, Members []answerRow
}

// An answerRow is one playlist or one member of the answer.
type answerRow struct {
	PlaylistID string      `json:"playlist_id"`
	UserID     string      `json:"user_id"`
	Editors    []answerRow `json:"editors"`
}

// rowIDs returns the playlist id, or for a member the user id, of each
// of rows.
func rowIDs(rows []answerRow) []string {
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.PlaylistID+r.UserID)
	}
	return ids
}

// editors returns the ids of the members the caller's playlist list
// names.
func (a playlistsAnswer) editors(list string) []string {
	for _, l := range a.Yours {
		if l.PlaylistID == list {
			return rowIDs(l.Editors)
		}
	}
	return []string{"the caller owns no playlist " + list}
}

// addBack adds a removed member back as admin and signs them in. The
// revocation is stored to the second and refuses every credential made
// in its own second, so the sign-in waits for the next one.
func (p *playlistHarness) addBack(admin, username, address, name string) string {
	p.t.Helper()
	p.must("add_member", admin, `{"address":"`+address+`","display_name":"`+name+`","username":"`+username+`"}`)
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	return p.signIn(username, address)
}

// lists reads list_playlists as session.
func (p *playlistHarness) lists(session string) playlistsAnswer {
	p.t.Helper()
	body := p.must("list_playlists", session, `{}`)
	var got playlistsAnswer
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		p.t.Fatalf("list_playlists = %s: %v", body, err)
	}
	return got
}

// restPlaylists returns the ids of the playlists username's getPlaylists
// answers.
func (p *playlistHarness) restPlaylists(username string) []string {
	p.t.Helper()
	body := p.rest(username, "getPlaylists", "")
	var got struct {
		Response struct {
			Status    string `json:"status"`
			Playlists struct {
				Playlist []struct {
					ID string `json:"id"`
				} `json:"playlist"`
			} `json:"playlists"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Response.Status != "ok" {
		p.t.Fatalf("getPlaylists as %s = %s (%v), want ok", username, body, err)
	}
	ids := []string{}
	for _, l := range got.Response.Playlists.Playlist {
		ids = append(ids, l.ID)
	}
	return ids
}

// editorRows counts the store's editor rows naming user on list.
func (p *playlistHarness) editorRows(list, user string) int {
	p.t.Helper()
	var n int
	if err := p.h.QueryRow(p.t.Context(), `SELECT count(*) FROM playlist_collaborators
		WHERE lower(hex(playlist_id)) = ? AND lower(hex(user_id)) = ?`, list, user).Scan(&n); err != nil {
		p.t.Fatal(err)
	}
	return n
}

// TestRemovedMemberState proves record 0091 for playlists, through the
// roster's own removal and re-add. A removed owner's playlist leaves
// every answer to its editor, and the re-add brings it back with its
// editor. A removed editor leaves the owner's editor list, the members
// list, and the store, and the re-add brings back the playlist they
// own but not the grant. Fixture state: the real serve shell, whose
// member owns a private playlist naming the second admin, who owns one
// of their own naming no one; each removal and re-add is the first
// admin's, through the API.
func TestRemovedMemberState(t *testing.T) {
	p := newPlaylistHarness(t)
	admin := p.session("admin@example.com", time.Now())
	owner := p.signIn("member", "member@example.com")
	editor := p.signIn("secondadmin", "admin2@example.com")
	list := p.create("member", "Dub")
	own := p.create("secondadmin", "Mine")
	p.must("set_playlist_editors", owner, `{"playlist_id":"`+list+`","user_ids":["`+apiAdmin2ID+`"]}`)
	want := func(what string, got []string, ids ...string) {
		t.Helper()
		slices.Sort(got)
		slices.Sort(ids)
		if !slices.Equal(got, ids) {
			t.Errorf("%s = %v, want %v", what, got, ids)
		}
	}
	want("the editor's getPlaylists before any removal", p.restPlaylists("secondadmin"), list, own)
	want("the editor's shared before any removal", rowIDs(p.lists(editor).Shared), list)
	want("the owner's editors before any removal", p.lists(owner).editors(list), apiAdmin2ID)

	// The owner is removed, then added back.
	p.must("remove_member", admin, `{"user_id":"`+apiMemberID+`"}`)
	want("the editor's getPlaylists with the owner removed", p.restPlaylists("secondadmin"), own)
	want("the editor's shared with the owner removed", rowIDs(p.lists(editor).Shared))
	want("the editor's members with the owner removed", rowIDs(p.lists(editor).Members), apiAdminID)
	if rec := p.call("leave_playlist", editor, `{"playlist_id":"`+list+`"}`); errorCode(t, rec) != "not_found" {
		t.Errorf("leaving a removed owner's playlist = %d %s, want not_found", rec.Code, rec.Body)
	}
	owner = p.addBack(admin, "member", "member@example.com", "Member")
	want("the re-added owner's playlists", rowIDs(p.lists(owner).Yours), list)
	want("the re-added owner's getPlaylists", p.restPlaylists("member"), list)
	want("the editor's shared with the owner back", rowIDs(p.lists(editor).Shared), list)

	// The editor is removed, then added back.
	p.must("remove_member", admin, `{"user_id":"`+apiAdmin2ID+`"}`)
	want("the owner's editors with the editor removed", p.lists(owner).editors(list))
	want("the owner's members with the editor removed", rowIDs(p.lists(owner).Members), apiAdminID)
	if n := p.editorRows(list, apiAdmin2ID); n != 0 {
		t.Errorf("the store holds %d editor rows for the removed editor, want 0", n)
	}
	editor = p.addBack(admin, "secondadmin", "admin2@example.com", "Second Admin")
	back := p.lists(editor)
	want("the re-added editor's own playlists", rowIDs(back.Yours), own)
	want("the re-added editor's shared", rowIDs(back.Shared))
	want("the re-added editor's getPlaylists", p.restPlaylists("secondadmin"), own)
	want("the owner's editors with the editor back", p.lists(owner).editors(list))
	want("the owner's members with the editor back", rowIDs(p.lists(owner).Members), apiAdminID, apiAdmin2ID)
}
