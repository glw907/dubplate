package volume

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// testStart is the fixture clock's first reading.
var testStart = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// A clock is the fixture's time, moved by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// A mail is one message the meter sent.
type mail struct {
	to, subject, body string
}

// A fixture is a store holding the admin amy and the member bo, bo's
// app passwords, and an album of tracks, with a meter over it.
type fixture struct {
	h      *store.Handle
	clock  *clock
	floor  int
	sent   []mail
	log    *bytes.Buffer
	meter  *Meter
	bo     identity.UserID
	album  id.ID
	tracks []id.ID
	// passwords holds bo's app passwords by name.
	passwords map[string]id.ID
}

// newFixture opens a fresh store holding amy, an admin, and bo, a
// member with an app password for each of names, and one album of n
// tracks. The meter's floor reads 1000 until a test sets f.floor.
func newFixture(t *testing.T, n int, names ...string) *fixture {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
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
	if _, err := roster.AddMember(ctx, member.Member{Address: "cy@example.com", DisplayName: "Cy", Username: "cy"},
		identity.LocalActor("operator")); err != nil {
		t.Fatalf("AddMember cy: %v", err)
	}
	bo, err := roster.AddMember(ctx, member.Member{Address: "bo@example.com", DisplayName: "Bo", Username: "bo"},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember bo: %v", err)
	}

	f := &fixture{h: h, clock: &clock{now: testStart}, floor: 1000, log: &bytes.Buffer{}, bo: bo.ID,
		album: id.New(), passwords: map[string]id.ID{}}
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for i, name := range names {
			cred := id.New()
			f.passwords[name] = cred
			if _, err := tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
				VALUES (?, ?, ?, zeroblob(52), ?, zeroblob(8), 1)`, cred, bo.ID, name, bytes.Repeat([]byte{byte(i + 1)}, 32)); err != nil {
				return err
			}
		}
		coll, sub := id.New(), id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, bo.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`, sub, bo.ID, coll); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
			rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32), CAST('Artist/Album' AS BLOB), 'Album', 'Artist',
				'album', 'artist', 1, 1)`, f.album, coll, sub, bo.ID); err != nil {
			return err
		}
		for i := range n {
			track := id.New()
			f.tracks = append(f.tracks, track)
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
				title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
				VALUES (?, ?, ?, ?, 1, ?, 'Title', 'Artist', 'title', randomblob(16), zeroblob(32), 0, 44100, 16, 2, 0)`,
				track, f.album, coll, fmt.Appendf(nil, "Artist/Album/%02d.flac", i+1), i+1); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the store: %v", err)
	}

	f.meter = New(Config{
		Store: h,
		Floor: func(context.Context) (int, error) { return f.floor, nil },
		Admins: func(ctx context.Context) ([]string, error) {
			members, err := roster.List(ctx)
			var admins []string
			for _, m := range members {
				if m.Admin {
					admins = append(admins, m.Address)
				}
			}
			return admins, err
		},
		Send: func(_ context.Context, to, subject, body string) error {
			f.sent = append(f.sent, mail{to: to, subject: subject, body: body})
			return nil
		},
		Now:    f.clock.read,
		Logger: slog.New(slog.NewTextHandler(f.log, nil)),
	})
	return f
}

// A servedRow is one served row as the tests read it: hex ids, or "-"
// for a column that holds none.
type servedRow struct {
	user, credential, track, album string
	bytes                          int64
	at                             time.Time
}

// rows reads every served row in the order it was written.
func (f *fixture) rows(t *testing.T) []servedRow {
	t.Helper()
	rows, err := store.QueryAll(t.Context(), f.h, func(r *sql.Rows) (servedRow, error) {
		var s servedRow
		var at int64
		err := r.Scan(&s.user, &s.credential, &s.track, &s.album, &s.bytes, &at)
		s.at = time.UnixMicro(at).UTC()
		return s, err
	}, `SELECT hex(user_id), iif(credential_id IS NULL, '-', hex(credential_id)), iif(track_id IS NULL, '-', hex(track_id)),
		iif(album_id IS NULL, '-', hex(album_id)), bytes, served_at FROM served ORDER BY rowid`)
	if err != nil {
		t.Fatalf("read served: %v", err)
	}
	return rows
}

// hexOf is v's id as SQLite's hex() spells it.
func hexOf(v [16]byte) string {
	return fmt.Sprintf("%X", v[:])
}
