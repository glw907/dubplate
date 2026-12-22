package opshttp

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/playlist"
	"github.com/glw907/dubplate/internal/playlist/playlistops"
	"github.com/glw907/dubplate/internal/store"
)

// The playlist fixture's ids, spelled out so each answer is a literal.
const (
	playAna   = "e1000000000000000000000000000000"
	playBen   = "e2000000000000000000000000000000"
	playCarol = "e3000000000000000000000000000000"
	playDan   = "e4000000000000000000000000000000"

	listRepeat  = "11000000000000000000000000000000"
	listFive    = "12000000000000000000000000000000"
	listEmpty   = "13000000000000000000000000000000"
	listBens    = "14000000000000000000000000000000"
	listDans    = "15000000000000000000000000000000"
	listPublic  = "16000000000000000000000000000000"
	listUnknown = "1f000000000000000000000000000000"
)

// playlistFixture is a store and a mount over it for each live member:
// ana, ben, and carol. dan is removed. The group library holds albums 1
// to 6, one ten-second track each: album n's cover is 32 bytes of n,
// but album 6 repeats album 1's cover, and album 7, on ana's private
// shelf, has cover 7.
//
// ana owns Repeats (tracks 1, 6, and 7), which names ben, Five (tracks
// 1 to 5), which names no one, and Empty. ben owns Bens, which names
// ana and holds tracks 1 and 7. dan owns Dans, which names ana. carol
// owns Public, public and naming no one.
type playlistFixture struct {
	h      *store.Handle
	mounts map[string]http.Handler
}

func newPlaylistFixture(t *testing.T) *playlistFixture {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	f := &playlistFixture{h: h, mounts: map[string]http.Handler{}}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := h.Update(ctx, seedPlaylists); err != nil {
		t.Fatalf("seed the fixture: %v", err)
	}
	service := playlistops.New(h, playlist.New(playlist.Config{Store: h, Now: time.Now}))
	for name, user := range map[string]string{"ana": playAna, "ben": playBen, "carol": playCarol} {
		who := identity.Identity{Address: name + "@example.com", UserID: identity.UserID(parseID(user)), Username: name + "_login", Channel: identity.ChannelCookie}
		mounted, err := NewMount(&fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, &fakeAppPasswords{}, &fakeAppPasswords{}, &fakeVolume{},
			service, &fakeNotes{}, &fakeNotes{}, testPrefix(t), grant(who, ops.PrivilegeMember), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("NewMount: %v", err)
		}
		f.mounts[name] = mounted
	}
	return f
}

func parseID(s string) id.ID {
	v, err := id.Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// numbered is the fixture id whose first byte is kind and whose last is
// n.
func numbered(kind, n byte) id.ID { return id.ID{0: kind, 15: n} }

func seedPlaylists(ctx context.Context, tx *store.Tx) error {
	for _, u := range []struct {
		id, name, display string
		removed           any
	}{
		{playAna, "ana", "Ana", nil}, {playBen, "ben", "Ben", nil}, {playCarol, "carol", "Carol", nil}, {playDan, "dan", "Dan", 5},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, 0, ?, 1, 1)`, parseID(u.id), u.name+"@example.com", u.display, u.name+"_login", u.removed); err != nil {
			return err
		}
	}
	library, shelf := numbered(0xc0, 1), numbered(0xc0, 2)
	for _, c := range []struct {
		id               id.ID
		root, visibility string
	}{{library, "library", "group"}, {shelf, "shelf", "private"}} {
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES (?, ?, ?, ?, ?, 'server')`,
			c.id, c.root, []byte(c.root), parseID(playAna), c.visibility); err != nil {
			return err
		}
	}
	for n := byte(1); n <= 7; n++ {
		coll, cover := library, n
		switch n {
		case 6:
			cover = 1
		case 7:
			coll = shelf
		}
		sub, name := numbered(0xb0, n), "Album "+string('0'+n)
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
			declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`,
			sub, parseID(playAna), coll); err != nil {
			return err
		}
		album := catalog.Album{ID: numbered(0xa0, n), Collection: coll, Submission: sub, User: identity.UserID(parseID(playAna)), Source: "bought",
			AlbumKey: bytes.Repeat([]byte{n}, 32), RelDir: name, Title: name, Artist: "Artist", TitleSortKey: name, ArtistSortKey: "artist",
			DiscTotal: 1, CoverHash: bytes.Repeat([]byte{cover}, 32)}
		if err := catalog.AddAlbum(ctx, tx, album, int64(n)); err != nil {
			return err
		}
		if err := catalog.AddTrack(ctx, tx, album, catalog.Track{ID: numbered(0x70, n), RelPath: name + "/01.flac", Disc: 1, Track: 1, Title: "Song",
			Artist: "Artist", TitleSortKey: "song", AudioKey: bytes.Repeat([]byte{n}, 16), FileHash: bytes.Repeat([]byte{n}, 32), Size: 1,
			SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 441000}); err != nil {
			return err
		}
	}
	for _, l := range []struct {
		id, owner, name string
		public          int
		tracks          []byte
		editors         []string
	}{
		{listRepeat, playAna, "Repeats", 0, []byte{1, 6, 7}, []string{playBen}},
		{listFive, playAna, "Five", 0, []byte{1, 2, 3, 4, 5}, nil},
		{listEmpty, playAna, "Empty", 0, nil, nil},
		{listBens, playBen, "Bens", 0, []byte{1, 7}, []string{playAna}},
		{listDans, playDan, "Dans", 0, []byte{1}, []string{playAna}},
		{listPublic, playCarol, "Public", 1, []byte{1}, nil},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at) VALUES (?, ?, ?, '', ?, 1, 1)`,
			parseID(l.id), parseID(l.owner), l.name, l.public); err != nil {
			return err
		}
		for i, n := range l.tracks {
			if _, err := tx.Exec(ctx, `INSERT INTO playlist_entries (id, playlist_id, position, track_id) VALUES (?, ?, ?, ?)`,
				id.New(), parseID(l.id), i, numbered(0x70, n)); err != nil {
				return err
			}
		}
		for _, e := range l.editors {
			if _, err := tx.Exec(ctx, `INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at) VALUES (?, ?, ?, 1)`,
				id.New(), parseID(l.id), parseID(e)); err != nil {
				return err
			}
		}
	}
	return nil
}

// post sends op as who and returns the status and the body.
func (f *playlistFixture) post(who string, op ops.Op, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, mountPrefix+"/api/v1/"+string(op), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mounts[who].ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

// cover is the hash of 32 bytes n in lowercase hex.
func cover(n string) string { return `"` + strings.Repeat("0"+n, 32) + `"` }

// The members list each caller reads, and each playlist as the member
// it is named for reads it.
var (
	wireAna   = `{"user_id":"` + playAna + `","display_name":"Ana"}`
	wireBen   = `{"user_id":"` + playBen + `","display_name":"Ben"}`
	wireCarol = `{"user_id":"` + playCarol + `","display_name":"Carol"}`

	emptyToAna = `{"playlist_id":"` + listEmpty + `","name":"Empty","song_count":0,"duration":0,"cover_hashes":[],"owned":true,"editors":[]}`
	fiveToAna  = `{"playlist_id":"` + listFive + `","name":"Five","song_count":5,"duration":50,"cover_hashes":[` +
		cover("1") + `,` + cover("2") + `,` + cover("3") + `,` + cover("4") + `],"owned":true,"editors":[]}`
	bensToAna = `{"playlist_id":"` + listBens + `","name":"Bens","song_count":2,"duration":20,"cover_hashes":[` +
		cover("1") + `,` + cover("7") + `],"owned":false,"owner_display_name":"Ben"}`
	bensToBen = `{"playlist_id":"` + listBens + `","name":"Bens","song_count":1,"duration":10,"cover_hashes":[` +
		cover("1") + `],"owned":true,"editors":[` + wireAna + `]}`
	// Repeats holds album 1's cover twice, and ben does not see track 7.
	repeatsToBen = `{"playlist_id":"` + listRepeat + `","name":"Repeats","song_count":2,"duration":20,"cover_hashes":[` +
		cover("1") + `],"owned":false,"owner_display_name":"Ana"}`
)

// repeatsToAna is Repeats as its owner reads it with editors named.
func repeatsToAna(editors ...string) string {
	return `{"playlist_id":"` + listRepeat + `","name":"Repeats","song_count":3,"duration":30,"cover_hashes":[` +
		cover("1") + `,` + cover("7") + `],"owned":true,"editors":[` + strings.Join(editors, ",") + `]}`
}

// anaLists is ana's whole answer while Repeats names editors.
func anaLists(editors ...string) string {
	return `{"yours":[` + emptyToAna + `,` + fiveToAna + `,` + repeatsToAna(editors...) + `],"shared":[` + bensToAna +
		`],"members":[` + wireBen + `,` + wireCarol + `]}`
}

// TestPlaylistOps proves the Playlists page's three operations over a
// real store: each member's list, literal, with the songs, covers,
// editors, and members they may read and nothing of a removed member;
// the owner's replace of the editor list, whole or not at all; and a
// named member's leaving.
func TestPlaylistOps(t *testing.T) {
	want := func(t *testing.T, f *playlistFixture, who, body string) {
		t.Helper()
		code, got := f.post(who, ops.OpListPlaylists, `{}`)
		if code != http.StatusOK || got != body {
			t.Errorf("%s's list_playlists = %d\n%s\nwant\n%s", who, code, got, body)
		}
		if strings.Contains(got, "@") || strings.Contains(got, "_login") {
			t.Errorf("%s's list_playlists holds an address or a username: %s", who, got)
		}
	}
	bensLists := `{"yours":[` + bensToBen + `],"shared":[` + repeatsToBen + `],"members":[` + wireAna + `,` + wireCarol + `]}`

	t.Run("each member's list", func(t *testing.T) {
		f := newPlaylistFixture(t)
		want(t, f, "ana", anaLists(wireBen))
		want(t, f, "ben", bensLists)
		want(t, f, "carol", `{"yours":[{"playlist_id":"`+listPublic+`","name":"Public","song_count":1,"duration":10,"cover_hashes":[`+
			cover("1")+`],"owned":true,"editors":[]}],"shared":[],"members":[`+wireAna+`,`+wireBen+`]}`)
	})

	t.Run("the owner replaces the editors", func(t *testing.T) {
		f := newPlaylistFixture(t)
		for _, tt := range []struct {
			name, users string
			editors     []string
		}{
			{"one more, named twice", `"` + playCarol + `","` + playBen + `","` + playCarol + `"`, []string{wireBen, wireCarol}},
			{"one other", `"` + playCarol + `"`, []string{wireCarol}},
			{"no one", ``, nil},
		} {
			if code, got := f.post("ana", ops.OpSetPlaylistEditors, `{"playlist_id":"`+listRepeat+`","user_ids":[`+tt.users+`]}`); code != http.StatusOK || got != `{}` {
				t.Fatalf("%s: set_playlist_editors = %d %s, want 200 {}", tt.name, code, got)
			}
			want(t, f, "ana", anaLists(tt.editors...))
		}
	})

	const (
		notYours     = `{"error":{"code":"not_found","reason":"no playlist of yours has that playlist_id"}}`
		notShared    = `{"error":{"code":"not_found","reason":"no playlist shared with you has that playlist_id"}}`
		unknown      = `{"error":{"code":"invalid_request","reason":"a user_id names no other member","detail":"unknown_member"}}`
		noUsers      = `{"error":{"code":"invalid_request","reason":"user_ids is required"}}`
		anotherAdded = `"` + playCarol + `",`
	)
	t.Run("a refused set changes nothing", func(t *testing.T) {
		f := newPlaylistFixture(t)
		for _, tt := range []struct {
			name, who, list, users string
			status                 int
			body                   string
		}{
			{"a removed member", "ana", listRepeat, `[` + anotherAdded + `"` + playDan + `"]`, http.StatusBadRequest, unknown},
			{"an id no member has", "ana", listRepeat, `[` + anotherAdded + `"` + testHandle + `"]`, http.StatusBadRequest, unknown},
			{"the owner", "ana", listRepeat, `[` + anotherAdded + `"` + playAna + `"]`, http.StatusBadRequest, unknown},
			{"no user_ids", "ana", listRepeat, `null`, http.StatusBadRequest, noUsers},
			{"an editor", "ben", listRepeat, `["` + playCarol + `"]`, http.StatusNotFound, notYours},
			{"a member who sees nothing of it", "carol", listRepeat, `["` + playCarol + `"]`, http.StatusNotFound, notYours},
			{"a member who sees it as public", "ana", listPublic, `["` + playAna + `"]`, http.StatusNotFound, notYours},
			{"a playlist no one has", "ana", listUnknown, `[]`, http.StatusNotFound, notYours},
		} {
			t.Run(tt.name, func(t *testing.T) {
				code, got := f.post(tt.who, ops.OpSetPlaylistEditors, `{"playlist_id":"`+tt.list+`","user_ids":`+tt.users+`}`)
				if code != tt.status || got != tt.body {
					t.Errorf("set_playlist_editors = %d %s, want %d %s", code, got, tt.status, tt.body)
				}
				want(t, f, "ana", anaLists(wireBen))
			})
		}
	})

	t.Run("a named member leaves", func(t *testing.T) {
		f := newPlaylistFixture(t)
		for _, tt := range []struct{ name, who, list string }{
			{"the owner", "ana", listRepeat},
			{"a member not named", "carol", listRepeat},
			{"a member who sees it as public", "ana", listPublic},
			{"a removed owner's", "ana", listDans},
		} {
			if code, got := f.post(tt.who, ops.OpLeavePlaylist, `{"playlist_id":"`+tt.list+`"}`); code != http.StatusNotFound || got != notShared {
				t.Errorf("%s: leave_playlist = %d %s, want 404 %s", tt.name, code, got, notShared)
			}
		}
		want(t, f, "ben", bensLists)
		if code, got := f.post("ben", ops.OpLeavePlaylist, `{"playlist_id":"`+listRepeat+`"}`); code != http.StatusOK || got != `{}` {
			t.Fatalf("ben's leave_playlist = %d %s, want 200 {}", code, got)
		}
		want(t, f, "ben", `{"yours":[`+bensToBen+`],"shared":[],"members":[`+wireAna+`,`+wireCarol+`]}`)
		want(t, f, "ana", anaLists())
	})
}
