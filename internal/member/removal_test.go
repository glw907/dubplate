package member

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// newRemovalCleanupFixture returns a rosterFixture whose store holds two live
// shares, one deleted at 1000, two live app passwords, and one revoked
// at 2000 for alice, and a live share and a live app password for bo, an
// admin. Each row is named by its first id byte.
func newRemovalCleanupFixture(t *testing.T) rosterFixture {
	t.Helper()
	bo := userRow{id: plainID, address: "bo@example.com", displayName: "Bo", username: "bo", admin: true, createdAt: 120}
	fx := newRosterFixture(t, liveAdmin, aliceRow, bo)
	collection, submission, album := id.ID{0xb1}, id.ID{0x5f}, id.ID{0xc1}
	const share = `INSERT INTO shares (id, user_id, lookup, album_id, description, created_at, expires_at, pause_at, deleted_at)
		VALUES (?, ?, ?, ?, '', 500, 9000, 50, ?)`
	const password = `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at, revoked_at)
		VALUES (?, ?, 'Amperfy', ?, ?, zeroblob(8), 500, ?)`
	secret := make([]byte, 52)
	hash := func(b byte) []byte { return slices.Repeat([]byte{b}, 32) }
	for _, stmt := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'Group Library', x'67', ?, 'group', 'server')`, []any{collection, adminID}},
		{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
			declared_bytes, reserved_bytes, created_at, updated_at)
			VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, []any{submission, adminID, collection}},
		{`INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
			title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			VALUES (?, ?, ?, 'album', ?, 'bought', zeroblob(32), x'61', 'One', 'A', 'one', 'a', 1, 1)`,
			[]any{album, collection, submission, adminID}},
		{share, []any{id.ID{0x11}, aliceID, hash(0x11), album, nil}},
		{share, []any{id.ID{0x12}, aliceID, hash(0x12), album, nil}},
		{share, []any{id.ID{0x13}, aliceID, hash(0x13), album, 1000}},
		{share, []any{id.ID{0x14}, plainID, hash(0x14), album, nil}},
		{password, []any{id.ID{0x21}, aliceID, secret, hash(0x21), nil}},
		{password, []any{id.ID{0x22}, aliceID, secret, hash(0x22), nil}},
		{password, []any{id.ID{0x23}, aliceID, nil, nil, 2000}},
		{password, []any{id.ID{0x24}, plainID, secret, hash(0x24), nil}},
	} {
		fx.removalCleanupExec(t, stmt.query, stmt.args...)
	}
	return fx
}

func (fx rosterFixture) removalCleanupExec(t *testing.T, query string, args ...any) {
	t.Helper()
	err := fx.h.Update(writeCtx(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// removalCleanupAccess renders every share as its first id byte and
// deleted_at, and every app password as its first id byte, revoked_at,
// and the lengths of its secret and lookup, with "live" and "none" for
// NULL.
func (fx rosterFixture) removalCleanupAccess(t *testing.T) []string {
	t.Helper()
	rows, err := fx.h.Query(t.Context(), `
		SELECT 'share ' || substr(hex(id), 1, 2) || ' ' || coalesce(deleted_at, 'live') FROM shares
		UNION ALL
		SELECT 'password ' || substr(hex(id), 1, 2) || ' ' || coalesce(revoked_at, 'live')
			|| ' ' || coalesce(length(secret), 'none') || ' ' || coalesce(length(lookup), 'none') FROM app_passwords
		ORDER BY 1`)
	if err != nil {
		t.Fatalf("read the shares and app passwords: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func wantRemovalCleanup(t *testing.T, when string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", when, got, want)
	}
}

// TestRemovalEndsSharesAndAppPasswords proves a removal ends the
// member's live shares and app passwords at the removal's time, in the
// removal's transaction, and that nothing else does (record 0094).
// Fixture state: newRemovalCleanupFixture's rows, at rosterNow, which is
// 1780315200000000 in Unix microseconds.
//
// Mutations: no-share-update, the trigger leaving shares alone (alice's
// shares stay live); fires-on-any-update, the trigger on every update of
// users with no condition (bo's demotion fails on a CHECK).
func TestRemovalEndsSharesAndAppPasswords(t *testing.T) {
	untouched := []string{
		"password 21 live 52 32", "password 22 live 52 32", "password 23 2000 none none", "password 24 live 52 32",
		"share 11 live", "share 12 live", "share 13 1000", "share 14 live",
	}
	ended := []string{
		"password 21 1780315200000000 none none", "password 22 1780315200000000 none none",
		"password 23 2000 none none", "password 24 live 52 32",
		"share 11 1780315200000000", "share 12 1780315200000000", "share 13 1000", "share 14 live",
	}

	t.Run("a removal, then a re-add", func(t *testing.T) {
		fx := newRemovalCleanupFixture(t)
		wantRemovalCleanup(t, "before the removal", fx.removalCleanupAccess(t), untouched)
		if err := fx.roster.RemoveMember(writeCtx(t), aliceID, adminActor); err != nil {
			t.Fatalf("RemoveMember: %v", err)
		}
		wantRemovalCleanup(t, "after the removal", fx.removalCleanupAccess(t), ended)

		fx.clock.set(rosterNow.Add(time.Hour))
		readd := Member{Address: "alice@example.com", DisplayName: "Alice", Username: "alice"}
		got, err := fx.roster.AddMember(writeCtx(t), readd, adminActor)
		if err != nil {
			t.Fatalf("re-add: %v", err)
		}
		if got.ID != aliceID {
			t.Fatalf("the re-add answers id %s, want alice's old id", got.ID)
		}
		wantRemovalCleanup(t, "after the re-add", fx.removalCleanupAccess(t), ended)
	})

	t.Run("a failed revocation", func(t *testing.T) {
		fx := newRemovalCleanupFixture(t)
		fx.revoker.fail()
		if err := fx.roster.RemoveMember(writeCtx(t), aliceID, adminActor); !errors.Is(err, errFixtureRevoke) {
			t.Fatalf("RemoveMember = %v, want the revoker's error", err)
		}
		wantRemovalCleanup(t, "after a removal that rolled back", fx.removalCleanupAccess(t), untouched)
	})

	t.Run("a write that removes no one", func(t *testing.T) {
		fx := newRemovalCleanupFixture(t)
		if err := fx.roster.DemoteMember(writeCtx(t), plainID, adminActor); err != nil {
			t.Fatalf("DemoteMember: %v", err)
		}
		wantRemovalCleanup(t, "after a demotion", fx.removalCleanupAccess(t), untouched)
	})
}
