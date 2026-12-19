package copies

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// TestReadTracks plants three tracks in one collection, the first and
// the third sharing an audio key, and reads one track a key: the first
// written for each, under the library root.
func TestReadTracks(t *testing.T) {
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1,
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })

	shared, other := bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x22}, 16)
	planted := []struct {
		rel string
		key []byte
	}{
		{"Artist/Album/01 One.flac", shared},
		{"Artist/Album/02 Two.flac", other},
		{"Artist/Album/03 One again.flac", shared},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		user, coll, sub, album := id.New(), id.New(), id.New(), id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, 'a@example.invalid', 'Member', 'member', 1, 1, 1)`, user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'lib', CAST('lib' AS BLOB), ?, 'group', 'server')`, coll, user); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'own_recording', 0, 0, 1, 1)`, sub, user, coll); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
			rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'own_recording', zeroblob(32), CAST('Artist/Album' AS BLOB), 'Album', 'Artist',
				'album', 'artist', 1, 1)`, album, coll, sub, user); err != nil {
			return err
		}
		for i, p := range planted {
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
				title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
				VALUES (?, ?, ?, ?, 1, ?, 'Title', 'Artist', 'title', ?, zeroblob(32), 0, 44100, 16, 2, 0)`,
				id.New(), album, coll, []byte(p.rel), i+1, p.key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant tracks: %v", err)
	}

	got, err := readTracks(t.Context(), h, "/music")
	if err != nil {
		t.Fatalf("readTracks: %v", err)
	}
	want := []track{
		{key: shared, path: "/music/lib/Artist/Album/01 One.flac"},
		{key: other, path: "/music/lib/Artist/Album/02 Two.flac"},
	}
	if len(got) != len(want) {
		t.Fatalf("readTracks = %d tracks %v, want %v", len(got), got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].key, want[i].key) || got[i].path != want[i].path {
			t.Errorf("track %d = %x %q, want %x %q", i, got[i].key, got[i].path, want[i].key, want[i].path)
		}
	}
}
