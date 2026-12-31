package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/share"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// TestServeMetersAStream proves serve wires the meter into the music
// API: a stream signed in with a member's app password writes one served
// row naming that app password, the track, and the bytes sent. Fixture
// state: the real serve shell over the member, who has made one app
// password through the API, and a library of one track whose file is
// on disk.
//
// Mutation: the Meter left out of wirePlayback's Config (no row).
func TestServeMetersAStream(t *testing.T) {
	a := newAPIHarness(t, apiMembers, nil)
	rec := a.call("create_app_password", a.session("member@example.com", time.Now()), `{"name":"Amperfy on my phone"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var made struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Password == "" {
		t.Fatalf("create answered %s (%v), want a password", rec.Body, err)
	}

	audio := append([]byte("fLaC"), bytes.Repeat([]byte{'x'}, 4096)...)
	file := filepath.Join(environValue(a.environ, "DUBPLATE_LIBRARY_ROOT"), "lib", "Artist", "Album", "01 Song.flac")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, audio, 0o644); err != nil {
		t.Fatal(err)
	}
	track, coll, sub, album := id.New(), id.New(), id.New(), id.New()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var user id.ID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM app_passwords`).Scan(&user); err != nil {
			return err
		}
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, []any{coll, user}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes,
				reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
				[]any{sub, user, coll}},
			{`INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
				title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32),
				CAST('Artist/Album' AS BLOB), 'Album', 'Artist', 'album', 'artist', 1, 1)`, []any{album, coll, sub, user}},
			{`INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key, audio_key,
				file_hash, size, sample_rate, bits_per_sample, channels, samples) VALUES (?, ?, ?, CAST('Artist/Album/01 Song.flac' AS BLOB),
				1, 1, 'Song', 'Artist', 'song', randomblob(16), zeroblob(32), ?, 44100, 16, 2, 0)`, []any{track, album, coll, len(audio)}},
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

	r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/stream.view?v=1.16.1&c=test&id="+track.String()+"&apiKey="+made.Password, nil)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), audio) {
		t.Fatalf("stream = %d with %d bytes, want 200 with the file's %d", w.Code, w.Body.Len(), len(audio))
	}

	var name, served string
	var n int64
	if err := a.h.QueryRow(t.Context(), `SELECT p.name, hex(s.track_id), s.bytes FROM served AS s
		JOIN app_passwords AS p ON p.id = s.credential_id`).Scan(&name, &served, &n); err != nil {
		t.Fatalf("read the served row: %v", err)
	}
	if name != "Amperfy on my phone" || served != strings.ToUpper(track.String()) || n != int64(len(audio)) {
		t.Errorf("served row = %q, %s, %d bytes; want the app password, track %s, and %d bytes", name, served, n, track, len(audio))
	}
}

// TestVolumeNoticeFloorIsRegistered proves the production registry
// carries the volume notice's floor: an integer from 1 to 1,000,000,
// 1,000 by default.
func TestVolumeNoticeFloorIsRegistered(t *testing.T) {
	s, ok := newProductionRegistry().Setting("DUBPLATE_VOLUME_NOTICE_FLOOR")
	if !ok {
		t.Fatal("DUBPLATE_VOLUME_NOTICE_FLOOR is not a registered setting")
	}
	if s.Kind != config.KindInt || s.Default != "1000" || s.Floor != "1" || s.Ceiling != "1000000" {
		t.Errorf("DUBPLATE_VOLUME_NOTICE_FLOOR = kind %v, default %q, floor %q, ceiling %q; want an int, 1000, 1, 1000000",
			s.Kind, s.Default, s.Floor, s.Ceiling)
	}
}

// TestServeBuildsShareLinksFromThePublicURL proves serve hands the music
// API the configured public URL: a share made with a member's app
// password links to the listen document under that origin and the serve
// prefix. Fixture state: the real serve shell over the member, who has
// made one app password through the API, and one album in a group
// collection.
//
// Mutation: PublicURL left out of wirePlayback's Config (a link with no
// origin).
func TestServeBuildsShareLinksFromThePublicURL(t *testing.T) {
	a := newAPIHarness(t, apiMembers, nil)
	origin := environValue(a.environ, "DUBPLATE_PUBLIC_URL")
	if origin == "" {
		t.Fatal("the harness sets no DUBPLATE_PUBLIC_URL")
	}
	rec := a.call("create_app_password", a.session("member@example.com", time.Now()), `{"name":"Amperfy on my phone"}`)
	var made struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Password == "" {
		t.Fatalf("create answered %d %s (%v), want a password", rec.Code, rec.Body, err)
	}
	coll, sub, album := id.New(), id.New(), id.New()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var user id.ID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM app_passwords`).Scan(&user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
			declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`,
			sub, user, coll); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title,
			artist, title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32),
			CAST('Artist/Album' AS BLOB), 'Album', 'Artist', 'album', 'artist', 1, 1)`, album, coll, sub, user)
		return err
	})
	if err != nil {
		t.Fatalf("seed the library: %v", err)
	}

	r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/createShare.view?f=json&v=1.16.1&c=test&id="+album.String()+"&apiKey="+made.Password, nil)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	var answer struct {
		Response struct {
			Shares struct {
				Share []struct {
					URL string `json:"url"`
				} `json:"share"`
			} `json:"shares"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || len(answer.Response.Shares.Share) != 1 {
		t.Fatalf("createShare = %d %s (%v), want one share", w.Code, w.Body, err)
	}
	if url := answer.Response.Shares.Share[0].URL; !strings.HasPrefix(url, origin+"/dubplate/listen#s=") {
		t.Errorf("url = %q, want it under %s/dubplate/listen#s=", url, origin)
	}
}

// failingPictures is a picture store whose every sizing answers err.
type failingPictures struct {
	subsonic.Pictures
	err error
}

func (p failingPictures) Sized(context.Context, []byte, int) ([]byte, error) { return nil, p.err }

// TestCoverBusyReachesTheRoutes proves the wiring hands each route a full
// sizing queue as that route's sentinel, and every other failure as it
// came. Fixture state: a stand-in picture store that answers each error.
func TestCoverBusyReachesTheRoutes(t *testing.T) {
	busy := ops.NewError(ops.CodeUnavailable, "too many covers to size at once; try again").WithDetail(ops.DetailBusy)
	damaged := errors.New("the stored picture is damaged")
	routes := []struct {
		name     string
		sized    func(error) func(context.Context, []byte, int) ([]byte, error)
		sentinel error
	}{
		{"share", func(err error) func(context.Context, []byte, int) ([]byte, error) {
			return shareCover(failingPictures{err: err}.Sized)
		}, share.ErrCoverBusy},
		{"music API", func(err error) func(context.Context, []byte, int) ([]byte, error) {
			return musicPictures{failingPictures{err: err}}.Sized
		}, subsonic.ErrPicturesBusy},
	}
	for _, r := range routes {
		t.Run(r.name, func(t *testing.T) {
			if _, err := r.sized(busy)(t.Context(), nil, 300); !errors.Is(err, r.sentinel) {
				t.Errorf("a busy sizing answers %v, want it to wrap %q", err, r.sentinel)
			}
			if _, err := r.sized(damaged)(t.Context(), nil, 300); err != damaged {
				t.Errorf("another failure answers %v, want %v unchanged", err, damaged)
			}
		})
	}
}
