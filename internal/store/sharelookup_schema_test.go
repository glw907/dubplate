package store

import (
	"context"
	"slices"
	"testing"
)

// shareStoreWorld plants a member (a1...), a group collection (b1...),
// an admitted submission (5f...), and an album (c1...), then two of the
// member's shares of it as 0020 stored them: 9191... live, created at
// 500, and 9292... deleted at 1000.
const shareStoreWorld = `
INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 0, NULL, 1, 1);

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
	declared_bytes, reserved_bytes, created_at, updated_at)
VALUES (x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
	'album', 'files', 'admitted', 'bought', 1, 0, 1, 1);

INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
	title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
VALUES (x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f',
	'album', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought', zeroblob(32), x'61', 'One', 'A', 'one', 'a', 1, 1);

INSERT INTO shares (id, user_id, token, lookup, track_id, album_id, description, created_at, expires_at, pause_at, deleted_at)
VALUES
	(x'91919191919191919191919191919191', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'93939393939393939393939393939393',
		x'9393939393939393939393939393939393939393939393939393939393939393', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1',
		'', 500, 5000, 50, NULL),
	(x'92929292929292929292929292929292', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'94949494949494949494949494949494',
		x'9494949494949494949494949494949494949494949494949494949494949494', NULL, x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1',
		'', 400, 5000, 50, 1000);
`

// TestShareLookupMigration proves 0022 leaves shares with no token
// column and ends every share it cannot derive a link for at its
// creation, while a share already deleted keeps its time. Fixture state:
// a store migrated through 0021 holding one live share created at 500
// and one deleted at 1000.
func TestShareLookupMigration(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 21)), defaultOpts()); err != nil {
		t.Fatalf("migrate through 0021: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, shareStoreWorld); err != nil {
		t.Fatalf("plant the shares: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 22)), defaultOpts()); err != nil {
		t.Fatalf("migrate through 0022: %v", err)
	}

	columns := queryStrings(t, h.write, `SELECT name FROM pragma_table_info('shares')`)
	if slices.Contains(columns, "token") {
		t.Errorf("shares columns = %v, want no token", columns)
	}
	if !slices.Contains(columns, "lookup") {
		t.Errorf("shares columns = %v, want lookup kept", columns)
	}
	for _, c := range []struct {
		share string
		want  int64
	}{
		{"91919191919191919191919191919191", 500},
		{"92929292929292929292929292929292", 1000},
	} {
		var got int64
		if err := h.write.QueryRowContext(ctx, `SELECT deleted_at FROM shares WHERE hex(id) = upper(?)`, c.share).Scan(&got); err != nil {
			t.Errorf("share %s: %v", c.share, err)
			continue
		}
		if got != c.want {
			t.Errorf("share %s deleted_at = %d, want %d", c.share, got, c.want)
		}
	}
}
