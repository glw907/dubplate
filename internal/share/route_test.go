package share

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/volume"
)

// A mail is one message the route sent.
type mail struct {
	to, subject, body string
}

// A routeFixture is a store holding the admin amy and the member bo, bo's
// song "Song" with both share copies on disk, bo's share of it, and the
// route over them.
type routeFixture struct {
	h       *store.Handle
	dir     string
	svc     *Service
	handler http.Handler
	share   Share
	track   id.ID
	sent    []mail
}

func newRouteFixture(t *testing.T) *routeFixture {
	t.Helper()
	dir := t.TempDir()
	h, err := store.OpenServe(t.Context(), dir, store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(h, nil, time.Now, slog.New(slog.DiscardHandler))
	if _, err := roster.AddMember(ctx, member.Member{Address: "amy@example.com", DisplayName: "Amy", Username: "amy", Admin: true},
		identity.LocalActor("operator")); err != nil {
		t.Fatalf("AddMember amy: %v", err)
	}
	bo, err := roster.AddMember(ctx, member.Member{Address: "bo@example.com", DisplayName: "Bo", Username: "bo"},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember bo: %v", err)
	}
	f := &routeFixture{h: h, dir: dir, track: id.New()}
	key := bytes.Repeat([]byte{0x5a}, 16)
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		coll, sub, album := id.New(), id.New(), id.New()
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, []any{coll, bo.ID}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes,
				reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
				[]any{sub, bo.ID, coll}},
			{`INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
				title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32),
				CAST('Artist/Album' AS BLOB), 'Album', 'Artist', 'album', 'artist', 1, 1)`, []any{album, coll, sub, bo.ID}},
			{`INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key, audio_key,
				file_hash, size, sample_rate, bits_per_sample, channels, samples) VALUES (?, ?, ?, CAST('Artist/Album/01.flac' AS BLOB),
				1, 1, 'Song', 'Artist', 'song', ?, zeroblob(32), 10, 44100, 16, 2, 0)`, []any{f.track, album, coll, key}},
		} {
			if _, err := tx.Exec(ctx, stmt.sql, stmt.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the store: %v", err)
	}
	copies := filepath.Join(dir, "copies", "5a", strings.Repeat("5a", 16))
	if err := os.MkdirAll(copies, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"128.ogg", "128.mp3"} {
		if err := os.WriteFile(filepath.Join(copies, name), []byte("OggS copy bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.svc = New(Config{Store: h, Now: time.Now, Token: shareStoreKey(t)})
	if f.share, err = f.svc.Create(ctx, "bo", []string{f.track.String()}, "", time.Time{}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	logger := slog.New(slog.DiscardHandler)
	start := time.Now()
	admins := func(ctx context.Context) ([]string, error) {
		members, err := roster.List(ctx)
		var out []string
		for _, m := range members {
			if m.Admin {
				out = append(out, m.Address)
			}
		}
		return out, err
	}
	f.handler = NewRoute(RouteConfig{
		Store: h, Prefix: "/dubplate", StateDir: dir,
		Picture: func(context.Context, []byte, int) ([]byte, error) { return nil, nil },
		Meter: volume.New(volume.Config{Store: h, Floor: func(context.Context) (int, error) { return 1000, nil }, Admins: admins,
			Send: func(context.Context, string, string, string) error { return nil }, Now: time.Now, Logger: logger}),
		Admins: admins,
		Send: func(_ context.Context, to, subject, body string) error {
			f.sent = append(f.sent, mail{to, subject, body})
			return nil
		},
		ClientIP: func(r *http.Request) string {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			return host
		},
		// The route's clock stands still, so no bucket refills while a
		// test spends it.
		Now:    func() time.Time { return start },
		Logger: logger,
	})
	return f
}

// listen asks for the song's audio as the listener whose cookie is n's,
// and returns the status.
func (f *routeFixture) listen(n int) int {
	r := httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token+"/audio/"+f.track.String(), nil)
	r.AddCookie(&http.Cookie{Name: listenerCookie, Value: strings.Repeat(string(rune('a'+n)), listenerLength)})
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Code
}

// listeners reads how many listeners the share has counted and whether it
// is paused.
func (f *routeFixture) listeners(t *testing.T) (n int, paused bool) {
	t.Helper()
	if err := f.h.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM share_listeners WHERE share_id = ?1),
		paused_at IS NOT NULL FROM shares WHERE id = ?1`, f.share.ID).Scan(&n, &paused); err != nil {
		t.Fatal(err)
	}
	return n, paused
}

// A pauseStep is one listener's request and what it must meet.
type pauseStep struct {
	name     string
	listener int
	want     int
	mails    []mail
}

// TestSharePause proves a share pauses at the listener who reaches its
// pause line, that the member and each admin then get one notice in the
// approved words, that the one resume doubles the line, and that the
// second pause is final. Fixture state: bo's share of one song whose
// copies are ready, with its pause line set to 2 (selected near the
// line).
func TestSharePause(t *testing.T) {
	f := newRouteFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE shares SET pause_at = 2 WHERE id = ?`, f.share.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	notices := func(n int) []mail {
		return []mail{
			{"bo@example.com", "Your shared link is paused", strconv.Itoa(n) + " people opened your link to Song, so dubplate paused it. " +
				"To let more people listen, edit the share in your music app once. A second pause is final.\n"},
			{"amy@example.com", "Bo’s shared link is paused", "Bo’s link to Song reached " + strconv.Itoa(n) + " listeners, and dubplate paused it.\n"},
		}
	}
	steps := []pauseStep{
		{"the first listener", 0, http.StatusOK, nil},
		{"the first listener again", 0, http.StatusOK, nil},
		{"the second listener reaches the line", 1, http.StatusOK, notices(2)},
		{"the third listener meets the pause", 2, http.StatusForbidden, nil},
		{"the first listener meets the pause", 0, http.StatusForbidden, nil},
	}
	run := func(steps []pauseStep) {
		for _, s := range steps {
			before := len(f.sent)
			if got := f.listen(s.listener); got != s.want {
				t.Errorf("%s: %d, want %d", s.name, got, s.want)
			}
			sent := f.sent[before:]
			if len(sent) != len(s.mails) {
				t.Errorf("%s: sent %q, want %q", s.name, sent, s.mails)
				continue
			}
			for i := range sent {
				if sent[i] != s.mails[i] {
					t.Errorf("%s: mail %d = %q, want %q", s.name, i, sent[i], s.mails[i])
				}
			}
		}
	}
	run(steps)

	if err := f.svc.Update(ctx, "bo", f.share.ID.String(), Edit{}); err != nil {
		t.Fatalf("resume: %v", err)
	}
	run([]pauseStep{
		{"after the resume, the third listener", 2, http.StatusOK, nil},
		{"the fourth listener reaches the doubled line", 3, http.StatusOK, notices(4)},
		{"the fifth listener meets the second pause", 4, http.StatusForbidden, nil},
	})

	if err := f.svc.Update(ctx, "bo", f.share.ID.String(), Edit{}); err != nil {
		t.Fatalf("a second update: %v", err)
	}
	if got := f.listen(5); got != http.StatusForbidden {
		t.Errorf("after the second pause and an update, a new listener = %d, want 403: the second pause is final", got)
	}
}

// TestShareRouteLimitsEachAddress proves the route answers a client
// address at most its bucket of requests, the next one 429 with the
// unindexed headers, while another address is still answered. Fixture
// state: bo's share, and a route clock that stands still.
func TestShareRouteLimitsEachAddress(t *testing.T) {
	f := newRouteFixture(t)
	send := func(addr string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token, nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		return w
	}
	for i := range 300 {
		if w := send("192.0.2.7:4000"); w.Code != http.StatusOK {
			t.Fatalf("request %d from one address = %d, want 200", i+1, w.Code)
		}
	}
	w := send("192.0.2.7:4001")
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), `"busy"`) ||
		w.Header().Get("X-Robots-Tag") != "noindex" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("request 301 from one address = %d %s %v, want 429 busy with the unindexed headers", w.Code, w.Body, w.Header())
	}
	if w := send("[2001:db8::1]:4000"); w.Code != http.StatusOK {
		t.Errorf("another address = %d, want 200", w.Code)
	}
}

// TestShareCountsListenersAtTheAudio proves a listener counts only when
// an answer sends audio, and once for each network a cookie arrives
// from. Fixture state: bo's share of one song whose copies are ready,
// its pause line set to 2 (selected near the line).
func TestShareCountsListenersAtTheAudio(t *testing.T) {
	f := newRouteFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE shares SET pause_at = 2 WHERE id = ?`, f.share.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cookie := strings.Repeat("Q", listenerLength)
	send := func(method, addr, rangeHeader string) int {
		r := httptest.NewRequest(method, "/dubplate/share/"+f.share.Token+"/audio/"+f.track.String(), nil)
		r.RemoteAddr = addr
		r.AddCookie(&http.Cookie{Name: listenerCookie, Value: cookie})
		if rangeHeader != "" {
			r.Header.Set("Range", rangeHeader)
		}
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		return w.Code
	}
	steps := []struct {
		name              string
		method, addr, rng string
		want, wantCounted int
		wantPaused        bool
	}{
		{"a range past the end sends no audio", http.MethodGet, "192.0.2.1:1", "bytes=99999-", http.StatusRequestedRangeNotSatisfiable, 0, false},
		{"a HEAD sends no audio", http.MethodHead, "192.0.2.1:1", "", http.StatusOK, 0, false},
		{"the first audio counts the listener", http.MethodGet, "192.0.2.1:1", "", http.StatusOK, 1, false},
		{"the same listener again", http.MethodGet, "192.0.2.1:2", "bytes=0-3", http.StatusPartialContent, 1, false},
		{"the cookie from another network is another listener", http.MethodGet, "[2001:db8::9]:1", "", http.StatusOK, 2, true},
	}
	for _, s := range steps {
		if got := send(s.method, s.addr, s.rng); got != s.want {
			t.Errorf("%s: %d, want %d", s.name, got, s.want)
		}
		if n, paused := f.listeners(t); n != s.wantCounted || paused != s.wantPaused {
			t.Errorf("%s: %d listeners, paused %v; want %d, %v", s.name, n, paused, s.wantCounted, s.wantPaused)
		}
	}
}

// TestShareCoverAnswersAFullQueue proves a cover the sizing queue has no
// room for answers 429 busy with a second's wait and logs no error,
// while any other sizing failure answers 500 and logs one. Fixture
// state: bo's share of one song whose album has a cover hash, and a
// stand-in picture reader that answers each failure.
func TestShareCoverAnswersAFullQueue(t *testing.T) {
	f := newRouteFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE albums SET cover_hash = zeroblob(32)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		err        error
		want       int
		body       string
		retryAfter string
		level      string
	}{
		{"the queue is full", fmt.Errorf("%w: too many covers to size at once", ErrCoverBusy),
			http.StatusTooManyRequests, `{"state":"busy"}`, "1", "level=WARN"},
		{"the picture cannot be read", errors.New("the disk is gone"),
			http.StatusInternalServerError, `{"state":"error"}`, "", "level=ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			rt, ok := f.handler.(*route)
			if !ok {
				t.Fatalf("the fixture's handler is a %T, want *route", f.handler)
			}
			rt.cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
			rt.cfg.Picture = func(context.Context, []byte, int) ([]byte, error) { return nil, tt.err }
			w := httptest.NewRecorder()
			f.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token+"/art", nil))
			if w.Code != tt.want || strings.TrimSpace(w.Body.String()) != tt.body {
				t.Errorf("the cover = %d %s, want %d %s", w.Code, w.Body, tt.want, tt.body)
			}
			if got := w.Header().Get("Retry-After"); got != tt.retryAfter {
				t.Errorf("Retry-After = %q, want %q", got, tt.retryAfter)
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := logs.String(); strings.Count(got, "level=") != 1 || !strings.Contains(got, tt.level) {
				t.Errorf("logged %q, want one line at %s", got, tt.level)
			}
		})
	}
}
