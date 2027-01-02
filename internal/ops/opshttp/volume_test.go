package opshttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/volume"
)

// volumeTotals answers served_volume over the store's served rows, as
// serve wires it: [volume.ReadTotals] read at the clock, each total
// converted to its wire row.
type volumeTotals struct {
	h   *store.Handle
	now func() time.Time
}

func (v volumeTotals) ServedVolume(ctx context.Context, _ identity.Actor, _ ops.ServedVolumeRequest) (ops.ServedVolumeResponse, error) {
	t, err := volume.ReadTotals(ctx, v.h, v.now())
	if err != nil {
		return ops.ServedVolumeResponse{}, err
	}
	resp := ops.ServedVolumeResponse{Rows: make([]ops.VolumeRow, 0, len(t.Rows)), WeekStreams: t.WeekStreams}
	for _, r := range t.Rows {
		resp.Rows = append(resp.Rows, ops.VolumeRow(r))
	}
	return resp, nil
}

// volumeFixture is a store holding cy, an admin, and dee, a member,
// with an app password each and one album of three tracks; a meter that
// writes served rows at the fixture's clock and records each notice
// subject it sends to cy; and a mount over the store for each of the
// two. The notice floor is 1000 until a test lowers it.
type volumeFixture struct {
	now       time.Time
	floor     int
	sent      []string
	meter     *volume.Meter
	mounts    map[string]http.Handler
	album     id.ID
	tracks    []id.ID
	passwords map[string]id.ID
}

// newVolumeFixture builds the fixture with no served row. passwords
// maps each app password's name to the member who holds it.
func newVolumeFixture(t *testing.T, passwords map[string]string) *volumeFixture {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(h, nil, time.Now, slog.New(slog.DiscardHandler))
	people := map[string]identity.Identity{}
	for _, m := range []member.Member{
		{Address: "cy@example.com", DisplayName: "Cy", Username: "cy", Admin: true},
		{Address: "dee@example.com", DisplayName: "Dee", Username: "dee"},
	} {
		added, err := roster.AddMember(ctx, m, identity.LocalActor("operator"))
		if err != nil {
			t.Fatalf("AddMember %s: %v", m.Username, err)
		}
		people[m.Username] = identity.Identity{Address: m.Address, UserID: added.ID, Username: m.Username, Channel: identity.ChannelCookie}
	}

	f := &volumeFixture{now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC), floor: 1000, mounts: map[string]http.Handler{},
		album: id.New(), passwords: map[string]id.ID{}}
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		i := 0
		for name, who := range passwords {
			i++
			cred := id.New()
			f.passwords[name] = cred
			if _, err := tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
				VALUES (?, ?, ?, zeroblob(52), ?, zeroblob(8), 1)`, cred, people[who].UserID, name, bytes.Repeat([]byte{byte(i)}, 32)); err != nil {
				return err
			}
		}
		coll, sub := id.New(), id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, people["dee"].UserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`, sub, people["dee"].UserID, coll); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
			rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32), CAST('Artist/Album' AS BLOB), 'Album', 'Artist',
				'album', 'artist', 1, 1)`, f.album, coll, sub, people["dee"].UserID); err != nil {
			return err
		}
		for n := range 3 {
			track := id.New()
			f.tracks = append(f.tracks, track)
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
				title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
				VALUES (?, ?, ?, ?, 1, ?, 'Title', 'Artist', 'title', randomblob(16), zeroblob(32), 0, 44100, 16, 2, 0)`,
				track, f.album, coll, fmt.Appendf(nil, "Artist/Album/%02d.flac", n+1), n+1); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the store: %v", err)
	}

	clock := func() time.Time { return f.now }
	f.meter = volume.New(volume.Config{
		Store:  h,
		Floor:  func(context.Context) (int, error) { return f.floor, nil },
		Admins: func(context.Context) ([]string, error) { return []string{"cy@example.com"}, nil },
		Send: func(_ context.Context, _, subject, _ string) error {
			f.sent = append(f.sent, subject)
			return nil
		},
		Now: clock, Logger: slog.New(slog.DiscardHandler),
	})
	for name, p := range map[string]ops.Privilege{"cy": ops.PrivilegeAdmin, "dee": ops.PrivilegeMember} {
		mounted, err := NewMount(&fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, &fakeAppPasswords{}, &fakeAppPasswords{},
			volumeTotals{h: h, now: clock}, &fakePlaylists{}, &fakeNotes{}, &fakeNotes{}, &fakeQueue{}, &fakeRepairs{}, &fakeGenres{}, testPrefix(t), grant(people[name], p), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("NewMount: %v", err)
		}
		f.mounts[name] = mounted
	}
	return f
}

// serve sends n bytes of s through the meter at at, as one answer.
func (f *volumeFixture) serve(t *testing.T, at time.Time, s volume.Source, n int) {
	t.Helper()
	f.now = at
	rec := httptest.NewRecorder()
	c := f.meter.Count(rec, httptest.NewRequest(http.MethodGet, "/rest/stream", nil), s)
	if _, err := c.Write(bytes.Repeat([]byte{'a'}, n)); err != nil {
		t.Fatalf("write the answer: %v", err)
	}
	c.Done()
}

// post sends served_volume as who at the fixture's reading time.
func (f *volumeFixture) post(who string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, mountPrefix+"/api/v1/"+string(ops.OpServedVolume), strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mounts[who].ServeHTTP(rec, req)
	return rec
}

// TestServedVolume proves served_volume end to end over the meter's
// rows: a member is refused; an admin's answer holds, for each member
// and app password that sent bytes in the 24 whole hours before the
// reading, the literal bytes rounded up to a multiple of 10 MB and the
// distinct tracks rounded up to a multiple of 25, an album zip counted
// as its tracks, while the notice to the admins names the exact count;
// the week's
// streams are one total for everyone; both windows end at the start of
// the reading's hour; and no row names a track, an album, or a time. An
// empty store answers no rows and no streams.
//
// Fixture state, read at 09:30, so both windows end at 09:00: cy, an
// admin, streamed track 1 through Tempus (4,000 bytes) at 08:30, and
// track 2 (5,000 bytes) at 09:20, inside the reading's own hour. dee
// streamed track 1 through Amperfy (6,000,000 bytes) at 09:10 the day
// before, 24 hours 20 minutes back and inside the whole-hour window,
// track 2 (9,000,000 bytes) at 06:30, and 500 bytes of a range that
// began past the first byte at 07:30, and track 3 two days back
// (7,000,000 bytes); and downloaded the album as a zip through Feishin
// (30,000,000 bytes) at 08:00.
//
// Mutations: a track id added to a row (its key, and the track's id,
// reach the body); the bytes left unrounded (Amperfy reads 15,000,500);
// the window rolling from the reading (Amperfy's 09:10 song falls out,
// and Tempus's 09:20 song counts); the tracks left unbanded (Feishin's
// zip reads 3).
func TestServedVolume(t *testing.T) {
	type row struct {
		Username        string `json:"username"`
		DisplayName     string `json:"display_name"`
		AppPasswordName string `json:"app_password_name"`
		Bytes           int64  `json:"bytes"`
		Tracks          int    `json:"tracks"`
	}
	type answer struct {
		Rows        []row `json:"rows"`
		WeekStreams int   `json:"week_streams"`
	}

	t.Run("a member is refused", func(t *testing.T) {
		f := newVolumeFixture(t, map[string]string{"Amperfy": "dee"})
		f.serve(t, f.now.Add(-time.Hour), volume.Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[0]}, 1000)
		rec := f.post("dee")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("dee's served_volume = %d %s, want 403", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "Amperfy") || strings.Contains(rec.Body.String(), "bytes") {
			t.Errorf("dee's refusal carries volume: %s", rec.Body)
		}
	})

	t.Run("an empty store", func(t *testing.T) {
		f := newVolumeFixture(t, map[string]string{"Amperfy": "dee"})
		rec := f.post("cy")
		if rec.Code != http.StatusOK {
			t.Fatalf("cy's served_volume = %d %s, want 200", rec.Code, rec.Body)
		}
		if got, want := strings.TrimSpace(rec.Body.String()), `{"rows":[],"week_streams":0}`; got != want {
			t.Errorf("body = %s, want %s", got, want)
		}
	})

	t.Run("the admin's totals", func(t *testing.T) {
		f := newVolumeFixture(t, map[string]string{"Tempus": "cy", "Amperfy": "dee", "Feishin": "dee"})
		reading := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
		f.serve(t, reading.Add(-48*time.Hour), volume.Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[2]}, 7_000_000)
		f.serve(t, reading.Add(-24*time.Hour-20*time.Minute), volume.Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[0]}, 6_000_000)
		f.serve(t, reading.Add(-3*time.Hour), volume.Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[1]}, 9_000_000)
		f.serve(t, reading.Add(-2*time.Hour), volume.Source{AppPassword: f.passwords["Amperfy"]}, 500)
		f.serve(t, reading.Add(-90*time.Minute), volume.Source{AppPassword: f.passwords["Feishin"], Album: f.album}, 30_000_000)
		f.serve(t, reading.Add(-time.Hour), volume.Source{AppPassword: f.passwords["Tempus"], Track: f.tracks[0]}, 4000)
		f.serve(t, reading.Add(-10*time.Minute), volume.Source{AppPassword: f.passwords["Tempus"], Track: f.tracks[1]}, 5000)
		f.now = reading

		rec := f.post("cy")
		if rec.Code != http.StatusOK {
			t.Fatalf("cy's served_volume = %d %s, want 200", rec.Code, rec.Body)
		}
		var got answer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		want := answer{
			Rows: []row{
				{Username: "cy", DisplayName: "Cy", AppPasswordName: "Tempus", Bytes: 10_000_000, Tracks: 25},
				{Username: "dee", DisplayName: "Dee", AppPasswordName: "Amperfy", Bytes: 20_000_000, Tracks: 25},
				{Username: "dee", DisplayName: "Dee", AppPasswordName: "Feishin", Bytes: 30_000_000, Tracks: 25},
			},
			WeekStreams: 4,
		}
		if !slices.Equal(got.Rows, want.Rows) || got.WeekStreams != want.WeekStreams {
			t.Errorf("answer = %+v, want %+v", got, want)
		}

		// Each row carries exactly these keys: none names a track, an
		// album, or a time.
		var raw struct {
			Rows []map[string]json.RawMessage `json:"rows"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		keys := []string{"app_password_id", "app_password_name", "bytes", "display_name", "share_id", "tracks", "user_id", "username"}
		for i, r := range raw.Rows {
			if have := slices.Sorted(maps.Keys(r)); !slices.Equal(have, keys) {
				t.Errorf("row %d keys = %v, want %v", i, have, keys)
			}
		}
		for _, v := range append(slices.Clone(f.tracks), f.album) {
			if s := v.String(); strings.Contains(strings.ToLower(rec.Body.String()), s) {
				t.Errorf("body names the track or album %s: %s", s, rec.Body)
			}
		}
	})
	// An album's exact track count would name the album a zip row
	// downloaded, so the row shows its band while the notice, which goes
	// to the admins and names no album, counts the tracks themselves.
	// Fixture state: the floor at 2, so the 3-track zip at 08:00 crosses
	// the line; read at 09:30.
	t.Run("an album zip's tracks are banded and its notice is exact", func(t *testing.T) {
		f := newVolumeFixture(t, map[string]string{"Feishin": "dee"})
		f.floor = 2
		reading := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
		f.serve(t, reading.Add(-90*time.Minute), volume.Source{AppPassword: f.passwords["Feishin"], Album: f.album}, 30_000_000)
		f.now = reading

		if want := []string{"Dee streamed 3 tracks today"}; !slices.Equal(f.sent, want) {
			t.Errorf("notices = %q, want %q", f.sent, want)
		}
		rec := f.post("cy")
		if rec.Code != http.StatusOK {
			t.Fatalf("cy's served_volume = %d %s, want 200", rec.Code, rec.Body)
		}
		var got answer
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		want := []row{{Username: "dee", DisplayName: "Dee", AppPasswordName: "Feishin", Bytes: 30_000_000, Tracks: 25}}
		if !slices.Equal(got.Rows, want) {
			t.Errorf("rows = %+v, want %+v", got.Rows, want)
		}
	})
}
