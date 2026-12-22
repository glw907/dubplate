package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// shareFixture is a member's album shared through the music API, served
// by the real serve shell. The album holds two tracks: ready, whose
// Opus and MP3 128 copies are in the copies leaf, and waiting, which has
// none yet. Both originals are on disk, so an answer that served one
// would have bytes to send.
type shareFixture struct {
	a                   *apiHarness
	apiKey              string
	album, ready, other id.ID
	waiting             id.ID
	original, opus, mp3 []byte
}

// newShareFixture seeds the library and the copies, and checks the
// copies leaf holds them where the encoder writes them.
func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	a := newAPIHarness(t, apiMembers, nil)
	rec := a.call("create_app_password", a.session("member@example.com", time.Now()), `{"name":"Amperfy on my phone"}`)
	var made struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Password == "" {
		t.Fatalf("create_app_password = %d %s (%v), want a password", rec.Code, rec.Body, err)
	}
	f := &shareFixture{
		a: a, apiKey: made.Password, album: id.New(), ready: id.New(), waiting: id.New(), other: id.New(),
		original: append([]byte("fLaC"), bytes.Repeat([]byte{'f'}, 4096)...),
		opus:     append([]byte("OggS"), bytes.Repeat([]byte{'o'}, 2048)...),
		mp3:      append([]byte("ID3?"), bytes.Repeat([]byte{'m'}, 3072)...),
	}
	library := environValue(a.environ, "DUBPLATE_LIBRARY_ROOT")
	for _, name := range []string{"01 Ready.flac", "02 Waiting.flac", "01 Other.flac"} {
		dir := "Album"
		if name == "01 Other.flac" {
			dir = "Other"
		}
		file := filepath.Join(library, "lib", "Artist", dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, f.original, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readyKey := bytes.Repeat([]byte{0xab}, 16)
	copiesDir := filepath.Join(environValue(a.environ, "DUBPLATE_STATE_DIR"), "copies", "ab", strings.Repeat("ab", 16))
	if err := os.MkdirAll(copiesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"128.ogg": f.opus, "128.mp3": f.mp3} {
		if err := os.WriteFile(filepath.Join(copiesDir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	coll, sub, otherSub, otherAlbum := id.New(), id.New(), id.New(), id.New()
	err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var user id.ID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM app_passwords`).Scan(&user); err != nil {
			return err
		}
		album := `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
			title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (?, ?, ?, 'album', ?, 'own_recording', randomblob(32),
			CAST(? AS BLOB), ?, 'Artist', 'album', 'artist', 1, 1)`
		track := `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key, audio_key,
			file_hash, size, sample_rate, bits_per_sample, channels, samples) VALUES (?, ?, ?, CAST(? AS BLOB), 1, ?, ?, 'Artist',
			'song', ?, zeroblob(32), ?, 44100, 16, 2, 441000)`
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, []any{coll, user}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes,
				reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
				[]any{sub, user, coll}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes,
				reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
				[]any{otherSub, user, coll}},
			{album, []any{f.album, coll, sub, user, "Artist/Album", "Shared Album"}},
			{album, []any{otherAlbum, coll, otherSub, user, "Artist/Other", "Other Album"}},
			{track, []any{f.ready, f.album, coll, "Artist/Album/01 Ready.flac", 1, "Ready", readyKey, len(f.original)}},
			{track, []any{f.waiting, f.album, coll, "Artist/Album/02 Waiting.flac", 2, "Waiting", bytes.Repeat([]byte{0xcd}, 16), len(f.original)}},
			{track, []any{f.other, otherAlbum, coll, "Artist/Other/01 Other.flac", 1, "Other", bytes.Repeat([]byte{0xef}, 16), len(f.original)}},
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
	return f
}

// share makes the member's share of item through the music API and
// returns its id and its token, read from the link's fragment.
func (f *shareFixture) share(t *testing.T, item id.ID) (shareID, token string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/createShare.view?f=json&v=1.16.1&c=test&id="+item.String()+"&apiKey="+f.apiKey, nil)
	w := httptest.NewRecorder()
	f.a.handler.ServeHTTP(w, r)
	var answer struct {
		Response struct {
			Shares struct {
				Share []struct {
					ID  string `json:"id"`
					URL string `json:"url"`
				} `json:"share"`
			} `json:"shares"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || len(answer.Response.Shares.Share) != 1 {
		t.Fatalf("createShare = %d %s (%v), want one share", w.Code, w.Body, err)
	}
	sh := answer.Response.Shares.Share[0]
	_, token, ok := strings.Cut(sh.URL, "#s=")
	if !ok || token == "" {
		t.Fatalf("share url %q carries no token", sh.URL)
	}
	return sh.ID, token
}

// get sends a GET for path with listener as the listener cookie, when
// non-empty.
func (f *shareFixture) get(path, listener string) *httptest.ResponseRecorder {
	return f.send(http.MethodGet, path, listener)
}

func (f *shareFixture) send(method, path, listener string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	// Same-origin, so the shell's cross-site check passes a POST to the
	// route, which must refuse it itself.
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if listener != "" {
		r.AddCookie(&http.Cookie{Name: "dubplate_listener", Value: listener})
	}
	w := httptest.NewRecorder()
	f.a.handler.ServeHTTP(w, r)
	return w
}

// listenerCookie is a well-formed listener cookie value, distinct for
// each n.
func listenerCookie(n int) string {
	return strings.Repeat(string(rune('A'+n%26)), 21) + string(rune('a'+n/26%26))
}

// unindexed reports what an answer lacks of the two headers every share
// answer carries.
func unindexed(w *httptest.ResponseRecorder) string {
	var missing []string
	if got := w.Header().Get("X-Robots-Tag"); got != "noindex" {
		missing = append(missing, "X-Robots-Tag "+got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		missing = append(missing, "Referrer-Policy "+got)
	}
	return strings.Join(missing, ", ")
}

// TestShareStoreLinkFromTheKey proves serve derives a share's token under
// the app password key in its state directory (record 0093): the link
// createShare answers carries that key's token for the share's id,
// getShares answers the same link, the store holds only the token's
// SHA-256, and the link serves. Fixture state: the real serve shell over
// the member's album, shared once through the music API.
func TestShareStoreLinkFromTheKey(t *testing.T) {
	f := newShareFixture(t)
	shareID, token := f.share(t, f.album)
	raw, err := id.Parse(shareID)
	if err != nil {
		t.Fatal(err)
	}
	key, err := apppass.LoadKey(environValue(f.a.environ, "DUBPLATE_STATE_DIR"))
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	derived := key.ShareToken(raw)
	if want := base64.RawURLEncoding.EncodeToString(derived[:]); token != want {
		t.Errorf("link token = %s, want the key's %s", token, want)
	}

	var stored []byte
	if err := f.a.h.QueryRow(t.Context(), `SELECT lookup FROM shares WHERE id = ?`, raw).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(derived[:]); !bytes.Equal(stored, sum[:]) {
		t.Errorf("stored lookup = %x, want the token's SHA-256 %x", stored, sum)
	}

	r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/getShares.view?f=json&v=1.16.1&c=test&apiKey="+f.apiKey, nil)
	w := httptest.NewRecorder()
	f.a.handler.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `#s=`+token+`"`) {
		t.Errorf("getShares = %s, want the link carrying %s", w.Body, token)
	}
	if w := f.get("/dubplate/share/"+token, ""); w.Code != http.StatusOK {
		t.Errorf("the link on the share route = %d, want 200", w.Code)
	}
}

// TestShareRoute proves the share subtree serves a share's metadata and
// its 128 kbps copies and nothing else, to anyone holding the link and
// only while the share stands. Fixture states: an album share whose one
// track has both copies and whose other has none (populated, and a copy
// missing); a song share whose expiry is set in the past (expired); one
// the member deleted (removed); and a share holding 49 listeners
// (selected at the pause line).
//
// Mutations: the original served when a copy is missing (the
// original-on-missing-copy subtest fails); the expiry check removed (the
// expired subtest fails).
func TestShareRoute(t *testing.T) {
	f := newShareFixture(t)
	shareID, token := f.share(t, f.album)
	base := "/dubplate/share/" + token

	t.Run("metadata", func(t *testing.T) {
		w := f.get(base, "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("GET %s = %d %q %s, want 200 JSON", base, w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		if m := unindexed(w); m != "" {
			t.Errorf("metadata lacks %s", m)
		}
		var meta struct {
			Kind     string `json:"kind"`
			Title    string `json:"title"`
			SharedBy string `json:"sharedBy"`
			Paused   bool   `json:"paused"`
			Tracks   []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Ready bool   `json:"ready"`
			} `json:"tracks"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil {
			t.Fatalf("metadata %s: %v", w.Body, err)
		}
		if meta.Kind != "album" || meta.Title != "Shared Album" || meta.SharedBy != "Member" || meta.Paused || len(meta.Tracks) != 2 {
			t.Fatalf("metadata = %+v, want the album Shared Album, shared by Member, not paused, with two tracks", meta)
		}
		if meta.Tracks[0].ID != f.ready.String() || !meta.Tracks[0].Ready || meta.Tracks[1].ID != f.waiting.String() || meta.Tracks[1].Ready {
			t.Errorf("tracks = %+v, want %s ready and %s not", meta.Tracks, f.ready, f.waiting)
		}
		if bytes.Contains(w.Body.Bytes(), []byte("member@example.com")) || bytes.Contains(w.Body.Bytes(), []byte(shareID)) {
			t.Errorf("metadata %s names the member's address or the share's id", w.Body)
		}
	})

	t.Run("copies", func(t *testing.T) {
		for _, tt := range []struct {
			query, typ string
			want       []byte
		}{
			{"", "audio/ogg", f.opus},
			{"?f=opus", "audio/ogg", f.opus},
			{"?f=mp3", "audio/mpeg", f.mp3},
		} {
			path := base + "/audio/" + f.ready.String() + tt.query
			w := f.get(path, listenerCookie(0))
			if w.Code != http.StatusOK || w.Header().Get("Content-Type") != tt.typ || !bytes.Equal(w.Body.Bytes(), tt.want) {
				t.Errorf("GET %s = %d %q with %d bytes, want 200 %s with the copy's %d", path, w.Code, w.Header().Get("Content-Type"),
					w.Body.Len(), tt.typ, len(tt.want))
			}
			if m := unindexed(w); m != "" {
				t.Errorf("GET %s lacks %s", path, m)
			}
		}
	})

	t.Run("original-on-missing-copy", func(t *testing.T) {
		for _, path := range []string{
			base + "/audio/" + f.waiting.String(),
			base + "/audio/" + f.waiting.String() + "?f=mp3",
			base + "/audio/" + f.ready.String() + "?f=raw",
			base + "/audio/" + f.ready.String() + "?f=flac",
			base + "/audio/" + f.other.String(),
		} {
			w := f.get(path, listenerCookie(1))
			if w.Code != http.StatusNotFound || bytes.Contains(w.Body.Bytes(), []byte("fLaC")) {
				t.Errorf("GET %s = %d with %d bytes, want 404 and no original", path, w.Code, w.Body.Len())
			}
			if m := unindexed(w); m != "" {
				t.Errorf("GET %s lacks %s", path, m)
			}
		}
	})

	t.Run("meter", func(t *testing.T) {
		var credentials, shares int
		if err := f.a.h.QueryRow(t.Context(), `SELECT count(credential_id), count(share_id) FROM served WHERE share_id = ?`,
			mustParse(t, shareID)).Scan(&credentials, &shares); err != nil {
			t.Fatal(err)
		}
		if credentials != 0 || shares != 3 {
			t.Errorf("served rows under the share = %d with a credential, %d with the share; want 0 and 3", credentials, shares)
		}
	})

	t.Run("method", func(t *testing.T) {
		w := f.send(http.MethodPost, base+"/audio/"+f.ready.String(), "")
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST = %d, want 405", w.Code)
		}
	})

	t.Run("expired", func(t *testing.T) {
		gone, goneToken := f.share(t, f.ready)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if err := f.a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE shares SET expires_at = created_at + 1 WHERE id = ?`, mustParse(t, gone))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/dubplate/share/" + goneToken, "/dubplate/share/" + goneToken + "/audio/" + f.ready.String(),
			"/dubplate/share/" + goneToken + "/art"} {
			w := f.get(path, listenerCookie(2))
			if w.Code != http.StatusNotFound {
				t.Errorf("GET %s on an expired share = %d, want 404", path, w.Code)
			}
			if m := unindexed(w); m != "" {
				t.Errorf("GET %s lacks %s", path, m)
			}
		}
	})

	t.Run("deleted", func(t *testing.T) {
		gone, goneToken := f.share(t, f.ready)
		r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/deleteShare.view?f=json&v=1.16.1&c=test&id="+gone+"&apiKey="+f.apiKey, nil)
		f.a.handler.ServeHTTP(httptest.NewRecorder(), r)
		if w := f.get("/dubplate/share/"+goneToken+"/audio/"+f.ready.String(), listenerCookie(3)); w.Code != http.StatusNotFound {
			t.Errorf("audio on a deleted share = %d, want 404", w.Code)
		}
	})

	t.Run("unknown-token", func(t *testing.T) {
		// Another base64url character in the first place, so the path
		// still reaches the route.
		wrong := []byte(token)
		wrong[0] = 'A'
		if token[0] == 'A' {
			wrong[0] = 'B'
		}
		for _, path := range []string{"/dubplate/share/" + string(wrong), "/dubplate/share/short", "/dubplate/share/"} {
			if w := f.get(path, ""); w.Code != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", path, w.Code)
			}
		}
	})

	t.Run("pause", func(t *testing.T) {
		paused, pausedToken := f.share(t, f.ready)
		sid := mustParse(t, paused)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		err := f.a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			for i := range 49 {
				if _, err := tx.Exec(ctx, `INSERT INTO share_listeners (id, share_id, listener, first_at) VALUES (?, ?, ?, 1)`,
					id.New(), sid, bytes.Repeat([]byte{byte(i + 1)}, 32)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		audio := "/dubplate/share/" + pausedToken + "/audio/" + f.ready.String()
		if w := f.get(audio, listenerCookie(50)); w.Code != http.StatusOK {
			t.Fatalf("the 50th listener = %d, want 200", w.Code)
		}
		var listeners int
		var pausedAt *int64
		if err := f.a.h.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM share_listeners WHERE share_id = ?1), paused_at
			FROM shares WHERE id = ?1`, sid).Scan(&listeners, &pausedAt); err != nil {
			t.Fatal(err)
		}
		if listeners != 50 || pausedAt == nil {
			t.Fatalf("after the 50th listener: %d listeners, paused_at %v; want 50 and set", listeners, pausedAt)
		}
		for who, cookie := range map[string]string{"the 51st listener": listenerCookie(51), "a request with no cookie": "",
			"the 50th listener again": listenerCookie(50)} {
			w := f.get(audio, cookie)
			if w.Code != http.StatusForbidden || w.Body.Len() > 0 && bytes.HasPrefix(w.Body.Bytes(), []byte("OggS")) {
				t.Errorf("%s on the paused share = %d with %d bytes, want 403 and no audio", who, w.Code, w.Body.Len())
			}
			if m := unindexed(w); m != "" {
				t.Errorf("%s: the pause lacks %s", who, m)
			}
		}
		w := f.get("/dubplate/share/"+pausedToken, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"paused":true`) {
			t.Errorf("metadata of the paused share = %d %s, want 200 with paused true", w.Code, w.Body)
		}
	})

	t.Run("listener-cookie", func(t *testing.T) {
		w := f.get(base, "")
		var cookie *http.Cookie
		for _, c := range w.Result().Cookies() {
			if c.Name == "dubplate_listener" {
				cookie = c
			}
		}
		if cookie == nil || len(cookie.Value) != 22 || !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/dubplate/share/" {
			t.Fatalf("listener cookie = %+v, want a 22-character HttpOnly Secure cookie on /dubplate/share/", cookie)
		}
		if again := f.get(base, cookie.Value); len(again.Result().Cookies()) != 0 {
			t.Errorf("a request carrying the cookie is sent another: %v", again.Result().Cookies())
		}
	})
}

func mustParse(t *testing.T, s string) id.ID {
	t.Helper()
	v, err := id.Parse(s)
	if err != nil {
		t.Fatalf("parse id %q: %v", s, err)
	}
	return v
}
