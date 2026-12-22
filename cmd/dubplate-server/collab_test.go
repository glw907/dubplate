package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A playlistHarness is the real serve shell over apiMembers and a group
// library of one track, whose playlists the members reach through the
// API and the music API both.
type playlistHarness struct {
	*apiHarness
	track string
	// keys holds each member's live app password by username, as rest
	// signs in with it.
	keys map[string]string
}

func newPlaylistHarness(t *testing.T) *playlistHarness {
	t.Helper()
	p := &playlistHarness{apiHarness: newAPIHarness(t, apiMembers, nil), keys: map[string]string{}}
	owner, err := id.Parse(apiAdminID)
	if err != nil {
		t.Fatal(err)
	}
	track, coll, sub, album := id.New(), id.New(), id.New(), id.New()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err = p.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, []any{coll, owner}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes,
				reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
				[]any{sub, owner, coll}},
			{`INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
				title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32),
				CAST('Artist/Album' AS BLOB), 'Album', 'Artist', 'album', 'artist', 1, 1)`, []any{album, coll, sub, owner}},
			{`INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key, audio_key,
				file_hash, size, sample_rate, bits_per_sample, channels, samples) VALUES (?, ?, ?, CAST('Artist/Album/01 Song.flac' AS BLOB),
				1, 1, 'Song', 'Artist', 'song', zeroblob(16), zeroblob(32), 10, 44100, 16, 2, 441000)`, []any{track, album, coll}},
		} {
			if _, err := tx.Exec(ctx, stmt.sql, stmt.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the library: %v", err)
	}
	p.track = track.String()
	return p
}

// signIn makes username, whose address is given, an app password and
// returns a fresh session for them.
func (p *playlistHarness) signIn(username, address string) string {
	p.t.Helper()
	session := p.session(address, time.Now())
	rec := p.call("create_app_password", session, `{"name":"Amperfy"}`)
	var made struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Password == "" {
		p.t.Fatalf("create_app_password for %s = %d %s (%v), want a password", username, rec.Code, rec.Body, err)
	}
	p.keys[username] = made.Password
	return session
}

// rest answers a music API request signed in with username's app
// password.
func (p *playlistHarness) rest(username, method, query string) string {
	r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method+".view?f=json&v=1.16.1&c=test&apiKey="+p.keys[username]+"&"+query, nil)
	w := httptest.NewRecorder()
	p.handler.ServeHTTP(w, r)
	return w.Body.String()
}

// create makes username's playlist name, holding the library's track,
// through the music API and returns its id.
func (p *playlistHarness) create(username, name string) string {
	p.t.Helper()
	body := p.rest(username, "createPlaylist", "name="+name+"&songId="+p.track)
	var got struct {
		Response struct {
			Playlist struct {
				ID string `json:"id"`
			} `json:"playlist"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Response.Playlist.ID == "" {
		p.t.Fatalf("createPlaylist as %s = %s (%v), want a playlist", username, body, err)
	}
	return got.Response.Playlist.ID
}

// must posts op and fails the test on any answer but 200.
func (p *playlistHarness) must(op, session, body string) string {
	p.t.Helper()
	rec := p.call(op, session, body)
	if rec.Code != http.StatusOK {
		p.t.Fatalf("%s %s = %d %s, want 200", op, body, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

const (
	restOK = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"dev","openSubsonic":true}}`
	// restNotEditor is error 50 in the words a member neither owner nor
	// editor reads.
	restNotEditor = `"error":{"code":50,"message":"Only the playlist’s owner and the members they name can change it."}`
)

// TestCollaboratorEdits proves the editor list the API writes is the one
// the music API obeys: a member adds a song to another's public playlist
// only while its owner names them. Fixture state: the real serve shell
// over the member, who owns a public playlist of one song, and the
// second admin, who signs in with an app password.
func TestCollaboratorEdits(t *testing.T) {
	p := newPlaylistHarness(t)
	owner := p.signIn("member", "member@example.com")
	editor := p.signIn("secondadmin", "admin2@example.com")
	list := p.create("member", "Dub")
	if got := p.rest("member", "updatePlaylist", "public=true&playlistId="+list); got != restOK {
		t.Fatalf("make the playlist public = %s", got)
	}
	add := "playlistId=" + list + "&songIdToAdd=" + p.track
	if got := p.rest("secondadmin", "updatePlaylist", add); !strings.Contains(got, restNotEditor) {
		t.Fatalf("an edit before the set = %s, want error 50; the fixture proves nothing", got)
	}

	p.must("set_playlist_editors", owner, `{"playlist_id":"`+list+`","user_ids":["`+apiAdmin2ID+`"]}`)
	if got := p.rest("secondadmin", "updatePlaylist", add); got != restOK {
		t.Errorf("the editor's add = %s, want ok", got)
	}
	if got := p.rest("member", "getPlaylist", "id="+list); !strings.Contains(got, `"songCount":2`) {
		t.Errorf("the owner's getPlaylist after the add = %s, want songCount 2", got)
	}

	p.must("leave_playlist", editor, `{"playlist_id":"`+list+`"}`)
	if got := p.rest("secondadmin", "updatePlaylist", add); !strings.Contains(got, restNotEditor) {
		t.Errorf("an edit after leaving = %s, want error 50", got)
	}
	if got := p.rest("member", "getPlaylist", "id="+list); !strings.Contains(got, `"songCount":2`) {
		t.Errorf("the owner's getPlaylist after the refused edit = %s, want songCount still 2", got)
	}
}
