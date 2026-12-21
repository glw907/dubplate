package store

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// memberStateWorld plants two members (a1... and a2...), a group collection
// (b1...), and an admitted submission (5f...), with two albums (c1...
// and c2...), a track on each (d1... and d2...), two artists no album
// credits (e1... and e2...), and a live app password (71...). The
// first album, track, and artist are the ones the cascades delete; the
// second of each carries the CHECK and unique-index cases.
const memberStateWorld = `
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES
	(x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 0, NULL, 1, 1),
	(x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', 'member2@example.invalid', 'Member Two', 'member2', 0, NULL, 1, 1);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, created_at, updated_at)
VALUES (x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'bought', 1, 0, 1, 1);

INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
VALUES
	(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f',
		'track', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought', zeroblob(32), x'61', 'One', 'A', 'one', 'a', 1, 1),
	(x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f',
		'track', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought', randomblob(32), x'62', 'Two', 'A', 'two', 'a', 1, 1);

INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist, title_sort_key,
	audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
VALUES
	(x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
		x'612f31', 1, 1, 'One', 'A', 'one', zeroblob(16), zeroblob(32), 1, 44100, 16, 2, 44100),
	(x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
		x'622f31', 1, 1, 'Two', 'A', 'two', zeroblob(16), zeroblob(32), 1, 44100, 16, 2, 44100);

INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key)
VALUES
	(x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', NULL, 'One', 'One', 'one'),
	(x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', NULL, 'Two', 'Two', 'two');

INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, last_used_at, revoked_at)
VALUES (x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Phone',
	zeroblob(52), zeroblob(32), x'7575757575757575', 1, NULL, NULL);
`

// memberStateRows names the first track, album, and artist from every
// member-state table that can: a star and a rating on each, a play, a
// now-playing row, a playlist entry, a queue entry, and the album's
// note.
const memberStateRows = `
INSERT INTO stars (id, user_id, track_id, album_id, artist_id, starred_at)
VALUES
	(x'01000000000000000000000000000001', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', NULL, NULL, 1),
	(x'01000000000000000000000000000002', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', NULL, 1),
	(x'01000000000000000000000000000003', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, NULL, x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 1);

INSERT INTO ratings (id, user_id, track_id, album_id, artist_id, rating)
VALUES
	(x'02000000000000000000000000000001', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', NULL, NULL, 5),
	(x'02000000000000000000000000000002', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', NULL, 4),
	(x'02000000000000000000000000000003', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, NULL, x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 3);

INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at)
VALUES (x'03000000000000000000000000000001', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1',
	x'71717171717171717171717171717171', 1, 2);

INSERT INTO now_playing (credential_id, user_id, track_id, player, reported_at)
VALUES (x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1', 'Phone', 1);

INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at)
VALUES (x'04000000000000000000000000000001', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Sunday dub', '', 0, 1, 1);

INSERT INTO playlist_entries (id, playlist_id, position, track_id)
VALUES (x'05000000000000000000000000000001', x'04000000000000000000000000000001', 0, x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1');

INSERT INTO play_queues (user_id, current, position_ms, changed_at, changed_by)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 0, 0, 1, 'Phone');

INSERT INTO play_queue_entries (id, user_id, position, track_id)
VALUES (x'06000000000000000000000000000001', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 0, x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1');

INSERT INTO album_notes (album_id, user_id, body, updated_at)
VALUES (x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'From my shelf.', 1);
`

// TestMemberStateSchema proves migration 0021's rules: its ten tables
// exist, a catalog row's deletion removes every member row that names
// it, and a star or rating names exactly one item, once for each
// member. Fixture state: memberStateWorld with memberStateRows on its
// first track, album, and artist.
//
// Mutation: a catalog reference without the cascade (stars.track_id).
func TestMemberStateSchema(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}

	t.Run("the ten tables", func(t *testing.T) {
		want := []string{
			"album_notes", "now_playing", "play_queue_entries", "play_queues", "playlist_collaborators",
			"playlist_entries", "playlists", "plays", "ratings", "stars",
		}
		got := queryStrings(t, h.write, `SELECT name FROM sqlite_master WHERE type = 'table' AND name IN (
			'album_notes', 'now_playing', 'play_queue_entries', 'play_queues', 'playlist_collaborators',
			'playlist_entries', 'playlists', 'plays', 'ratings', 'stars') ORDER BY name`)
		if !slices.Equal(got, want) {
			t.Errorf("tables = %q, want %q", got, want)
		}
	})

	if _, err := h.write.ExecContext(ctx, memberStateWorld); err != nil {
		t.Fatalf("plant the world: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, memberStateRows); err != nil {
		t.Fatalf("plant the member rows: %v", err)
	}

	// The cases run in order: a track goes before its album, which
	// tracks reference with no cascade.
	cascades := []struct {
		name   string
		delete string
		counts []string
	}{
		{
			name:   "a track",
			delete: `DELETE FROM tracks WHERE id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
			counts: []string{
				`SELECT count(*) FROM stars WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
				`SELECT count(*) FROM ratings WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
				`SELECT count(*) FROM plays WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
				`SELECT count(*) FROM now_playing WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
				`SELECT count(*) FROM playlist_entries WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
				`SELECT count(*) FROM play_queue_entries WHERE track_id = x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`,
			},
		},
		{
			name:   "an album",
			delete: `DELETE FROM albums WHERE id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1'`,
			counts: []string{
				`SELECT count(*) FROM album_notes WHERE album_id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1'`,
				`SELECT count(*) FROM stars WHERE album_id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1'`,
				`SELECT count(*) FROM ratings WHERE album_id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1'`,
			},
		},
		{
			name:   "an artist",
			delete: `DELETE FROM artists WHERE id = x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1'`,
			counts: []string{
				`SELECT count(*) FROM stars WHERE artist_id = x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1'`,
				`SELECT count(*) FROM ratings WHERE artist_id = x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1'`,
			},
		},
	}
	for _, tt := range cascades {
		t.Run("deleting "+tt.name, func(t *testing.T) {
			for _, q := range tt.counts {
				if got := queryStrings(t, h.write, q); !slices.Equal(got, []string{"1"}) {
					t.Errorf("before: %s = %q, want [1]", q, got)
				}
			}
			if _, err := h.write.ExecContext(ctx, tt.delete); err != nil {
				t.Fatalf("%s: %v", tt.delete, err)
			}
			for _, q := range tt.counts {
				if got := queryStrings(t, h.write, q); !slices.Equal(got, []string{"0"}) {
					t.Errorf("after: %s = %q, want [0]", q, got)
				}
			}
		})
	}

	refusals := []struct {
		name, insert, want string
	}{
		{
			name: "a star naming two items",
			insert: `INSERT INTO stars (id, user_id, track_id, album_id, artist_id, starred_at) VALUES (randomblob(16),
				x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', NULL, 1)`,
			want: "CHECK constraint failed",
		},
		{
			name: "a star naming none",
			insert: `INSERT INTO stars (id, user_id, track_id, album_id, artist_id, starred_at) VALUES (randomblob(16),
				x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, NULL, NULL, 1)`,
			want: "CHECK constraint failed",
		},
		{
			name: "a rating naming two items",
			insert: `INSERT INTO ratings (id, user_id, track_id, album_id, artist_id, rating) VALUES (randomblob(16),
				x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', 3)`,
			want: "CHECK constraint failed",
		},
		{
			name: "a rating naming none",
			insert: `INSERT INTO ratings (id, user_id, track_id, album_id, artist_id, rating) VALUES (randomblob(16),
				x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', NULL, NULL, NULL, 3)`,
			want: "CHECK constraint failed",
		},
		{
			name: "a play under another member's app password",
			insert: `INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at) VALUES (randomblob(16),
				x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', x'71717171717171717171717171717171', 1, 1)`,
			want: "FOREIGN KEY constraint failed",
		},
		{
			name: "a now-playing row under another member's app password",
			insert: `INSERT INTO now_playing (credential_id, user_id, track_id, player, reported_at) VALUES (
				x'71717171717171717171717171717171', x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', 'Phone', 1)`,
			want: "FOREIGN KEY constraint failed",
		},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			_, err := h.write.ExecContext(ctx, tt.insert)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("insert = %v, want an error naming %q", err, tt.want)
			}
		})
	}

	// Each second row is refused only by its unique index: the first
	// insert of the pair must succeed.
	seconds := []struct {
		name, insert string
	}{
		{"a second star on one track", `INSERT INTO stars (id, user_id, track_id, starred_at) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', 1)`},
		{"a second star on one album", `INSERT INTO stars (id, user_id, album_id, starred_at) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', 1)`},
		{"a second star on one artist", `INSERT INTO stars (id, user_id, artist_id, starred_at) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', 1)`},
		{"a second rating on one track", `INSERT INTO ratings (id, user_id, track_id, rating) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'd2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2', 2)`},
		{"a second rating on one album", `INSERT INTO ratings (id, user_id, album_id, rating) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', 2)`},
		{"a second rating on one artist", `INSERT INTO ratings (id, user_id, artist_id, rating) VALUES (randomblob(16),
			x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', 2)`},
	}
	for _, tt := range seconds {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := h.write.ExecContext(ctx, tt.insert); err != nil {
				t.Fatalf("first insert: %v", err)
			}
			_, err := h.write.ExecContext(ctx, tt.insert)
			if err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
				t.Errorf("second insert = %v, want a UNIQUE constraint error", err)
			}
		})
	}
}
