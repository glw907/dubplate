package store

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// queueItem returns an insert of one queue item member a1... opens,
// with the further columns and values given.
func queueItem(columns, values string) string {
	return `INSERT INTO queue_items (id, user_id, opened_at, ` + columns + `)
		VALUES (randomblob(16), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 1, ` + values + `)`
}

// albumRepair returns an insert of one repair on album, a hex id, with
// the further columns and values given.
func albumRepair(album, columns, values string) string {
	return `INSERT INTO album_repairs (id, album_id, requested_at, at, ` + columns + `)
		VALUES (randomblob(16), x'` + album + `', 1, 1, ` + values + `)`
}

// TestDecisionQueueSchema proves migration 0024's rules: what an ask, a
// report, and a repair must carry, how each closes, how many may be open
// at once, and what an album's deletion takes with it. Fixture state:
// memberStateWorld, whose submission 5f... each ask names and whose
// albums c1... and c2... each report and repair names. Every case runs
// in a transaction it rolls back, so each starts from that world.
//
// Mutation: a queue_items index that is not unique among open asks.
func TestDecisionQueueSchema(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, memberStateWorld); err != nil {
		t.Fatalf("plant the world: %v", err)
	}
	begin := func(t *testing.T) *sql.Tx {
		t.Helper()
		tx, err := h.write.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })
		return tx
	}

	const (
		sub    = `x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f'`
		member = `x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1'`
		other  = `x'a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2a2'`
		coll   = `x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1'`
		c1     = `c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1`
		c2     = `c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2`
		d1     = `x'd1d1d1d1d1d1d1d1d1d1d1d1d1d1d1d1'`
	)
	ask := queueItem("kind, submission_id", "'ask', "+sub)
	report := queueItem("kind, album_id, report_kind", "'report', x'"+c1+"', 'audio'")
	waiting := func(album string) string {
		return albumRepair(album, "kind, release_candidate, state", "'release', '{}', 'waiting'")
	}
	const openColumns = "kind, cover_hash, state, from_dir, build_dir, final_dir, built"
	open := func(album string) string {
		return albumRepair(album, openColumns, "'cover', zeroblob(32), 'open', x'61', x'62', x'61', '[]'")
	}

	cases := []struct {
		name string
		// before are statements that must succeed.
		before []string
		insert string
		// want is part of the refusal's text, empty when the insert is
		// taken.
		want string
	}{
		{name: "an ask", insert: ask},
		{name: "an ask with no submission", insert: queueItem("kind", "'ask'"), want: "submission_id IS NOT NULL"},
		{name: "a report", insert: report},
		{name: "a report with no album", insert: queueItem("kind, report_kind", "'report', 'audio'"), want: "album_id IS NOT NULL"},
		{name: "a report with no report kind", insert: queueItem("kind, album_id", "'report', x'"+c1+"'"), want: "report_kind IS NOT NULL"},
		{name: "an open item of a kind the file never names", insert: queueItem("kind", "'wish'")},

		{
			name:   "an ask closed release",
			insert: queueItem("kind, submission_id, closed_at, outcome, decided_by", "'ask', "+sub+", 2, 'release', "+other),
		},
		{
			name:   "an ask closed answered",
			insert: queueItem("kind, submission_id, closed_at, outcome", "'ask', "+sub+", 2, 'answered'"),
			want:   "outcome IN ('release'",
		},
		{
			name:   "an ask closed cancelled by an admin",
			insert: queueItem("kind, submission_id, closed_at, outcome, decided_by", "'ask', "+sub+", 2, 'cancelled', "+other),
			want:   "decided_by IS NULL",
		},
		{
			name: "a report closed answered",
			insert: queueItem("kind, album_id, report_kind, closed_at, outcome, decided_by",
				"'report', x'"+c1+"', 'audio', 2, 'answered', "+other),
		},
		{
			name:   "a report closed release",
			insert: queueItem("kind, album_id, report_kind, closed_at, outcome", "'report', x'"+c1+"', 'audio', 2, 'release'"),
			want:   "outcome IN ('answered'",
		},
		{
			name:   "an outcome with no closed_at",
			insert: queueItem("kind, submission_id, outcome", "'ask', "+sub+", 'back'"),
			want:   "(closed_at IS NULL) = (outcome IS NULL)",
		},
		{
			name:   "a closed_at with no outcome",
			insert: queueItem("kind, submission_id, closed_at", "'ask', "+sub+", 2"),
			want:   "(closed_at IS NULL) = (outcome IS NULL)",
		},
		{
			name:   "a named release on an open ask",
			insert: queueItem("kind, submission_id, named_by, named_at, named_dropped_at", "'ask', "+sub+", "+other+", 2, 3"),
		},

		{
			name:   "a 1,000-character note of two-byte characters",
			insert: queueItem("kind, submission_id, note", "'ask', "+sub+", replace(hex(zeroblob(1000)), '00', 'é')"),
		},
		{
			name:   "a 1,001-character note",
			insert: queueItem("kind, submission_id, note", "'ask', "+sub+", replace(hex(zeroblob(1001)), '00', 'n')"),
			want:   "length(note) <= 1000",
		},
		{
			name: "a 1,000-character answer",
			insert: queueItem("kind, submission_id, closed_at, outcome, answer",
				"'ask', "+sub+", 2, 'back', replace(hex(zeroblob(1000)), '00', 'n')"),
		},
		{
			name: "a 1,001-character answer",
			insert: queueItem("kind, submission_id, closed_at, outcome, answer",
				"'ask', "+sub+", 2, 'back', replace(hex(zeroblob(1001)), '00', 'n')"),
			want: "length(answer) <= 1000",
		},

		{
			name:   "a second open ask for one submission",
			before: []string{ask},
			insert: ask,
			want:   "UNIQUE constraint failed: queue_items.submission_id",
		},
		{
			name:   "a new ask after the first closes",
			before: []string{ask, `UPDATE queue_items SET closed_at = 2, outcome = 'back'`},
			insert: ask,
		},
		{
			name:   "a second open report for one member, album, and kind",
			before: []string{report},
			insert: report,
			want:   "UNIQUE constraint failed: queue_items.album_id",
		},
		{
			name:   "a new report after the first closes",
			before: []string{report, `UPDATE queue_items SET closed_at = 2, outcome = 'dismissed'`},
			insert: report,
		},
		{
			name:   "a report of another kind",
			before: []string{report},
			insert: queueItem("kind, album_id, report_kind", "'report', x'"+c1+"', 'cover'"),
		},
		{
			name:   "another member's report",
			before: []string{report, `UPDATE queue_items SET user_id = ` + other},
			insert: report,
		},

		{name: "a waiting repair", insert: waiting(c1)},
		{
			name:   "a release repair with no release",
			insert: albumRepair(c1, "kind, state", "'release', 'waiting'"),
			want:   "release_candidate IS NOT NULL",
		},
		{
			name:   "a move repair",
			insert: albumRepair(c1, "kind, to_collection_id, requested_by, state", "'move', "+coll+", "+member+", 'waiting'"),
		},
		{
			name:   "a move repair with no library",
			insert: albumRepair(c1, "kind, state", "'move', 'waiting'"),
			want:   "to_collection_id IS NOT NULL",
		},
		{
			name:   "a cover repair with no cover",
			insert: albumRepair(c1, "kind, state", "'cover', 'waiting'"),
			want:   "cover_hash IS NOT NULL",
		},
		{
			name:   "a cover repair a member asked for",
			insert: albumRepair(c1, "kind, cover_hash, requested_by, state", "'cover', zeroblob(32), "+member+", 'waiting'"),
			want:   "requested_by IS NULL",
		},
		{name: "an open repair", insert: open(c1)},
		{
			name:   "an open repair with no built files",
			insert: albumRepair(c1, "kind, cover_hash, state", "'cover', zeroblob(32), 'open'"),
			want:   "built IS NOT NULL",
		},
		{
			name:   "a repair building above staging",
			insert: albumRepair(c1, openColumns, "'cover', zeroblob(32), 'open', x'61', x'2e2e2f62', x'61', '[]'"),
			want:   "build_dir",
		},
		{
			name:   "a repair from an absolute directory",
			insert: albumRepair(c1, openColumns, "'cover', zeroblob(32), 'open', x'2f61', x'62', x'61', '[]'"),
			want:   "from_dir",
		},
		{
			name:   "a repair to an empty directory",
			insert: albumRepair(c1, openColumns, "'cover', zeroblob(32), 'open', x'61', x'62', x'', '[]'"),
			want:   "final_dir",
		},
		{
			name:   "a second unfinished repair for one album",
			before: []string{waiting(c1)},
			insert: open(c1),
			want:   "UNIQUE constraint failed: album_repairs.album_id",
		},
		{
			name:   "a repair once the first is done",
			before: []string{waiting(c1), `UPDATE album_repairs SET state = 'done'`},
			insert: waiting(c1),
		},
		{
			name:   "a second open repair",
			before: []string{open(c1)},
			insert: open(c2),
			want:   "UNIQUE constraint failed: album_repairs.state",
		},
		{
			name:   "a second album's waiting repair",
			before: []string{open(c1)},
			insert: waiting(c2),
		},

		{
			name: "a named release's fields",
			insert: `UPDATE submissions SET requested_release =
				'{"title":"Super Ape","label":"Island","year":"1976","country":"GB"}'`,
		},
		{
			name:   "a named release that is not JSON",
			insert: `UPDATE submissions SET requested_release = 'Super Ape'`,
			want:   "CHECK constraint failed",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			tx := begin(t)
			for _, stmt := range tt.before {
				if _, err := tx.ExecContext(ctx, stmt); err != nil {
					t.Fatalf("before: %s: %v", stmt, err)
				}
			}
			_, err := tx.ExecContext(ctx, tt.insert)
			if tt.want == "" {
				if err != nil {
					t.Errorf("insert = %v, want it taken", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "constraint failed") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("insert = %v, want a constraint error naming %q", err, tt.want)
			}
		})
	}

	deletions := []struct {
		name   string
		delete []string
		// query counts the rows the deletion leaves, and want is that
		// count.
		query string
		want  int
	}{
		{
			// A track goes before its album, which tracks reference with
			// no cascade.
			name: "an album takes its reports",
			delete: []string{
				`DELETE FROM tracks WHERE id = ` + d1,
				`DELETE FROM albums WHERE id = x'` + c1 + `'`,
			},
			query: `SELECT count(*) FROM queue_items WHERE kind = 'report'`,
		},
		{
			name: "an album takes its repairs",
			delete: []string{
				`DELETE FROM tracks WHERE id = ` + d1,
				`DELETE FROM albums WHERE id = x'` + c1 + `'`,
			},
			query: `SELECT count(*) FROM album_repairs WHERE album_id = x'` + c1 + `'`,
		},
		{
			name:   "a track takes the report that names it",
			delete: []string{`DELETE FROM tracks WHERE id = ` + d1},
			query:  `SELECT count(*) FROM queue_items WHERE track_id = ` + d1,
		},
		{
			name:   "a report leaves the repair it asked for",
			delete: []string{`DELETE FROM queue_items WHERE report_kind = 'audio'`},
			query:  `SELECT count(*) FROM album_repairs WHERE album_id = x'` + c1 + `' AND report_id IS NULL`,
			want:   1,
		},
	}
	for _, tt := range deletions {
		t.Run("deleting "+tt.name, func(t *testing.T) {
			tx := begin(t)
			plant := []string{
				queueItem("kind, album_id, track_id, report_kind", "'report', x'"+c1+"', "+d1+", 'audio'"),
				queueItem("kind, album_id, report_kind", "'report', x'"+c1+"', 'cover'"),
				albumRepair(c1, "kind, release_candidate, report_id, state",
					"'release', '{}', (SELECT id FROM queue_items WHERE report_kind = 'audio'), 'waiting'"),
			}
			for _, stmt := range plant {
				if _, err := tx.ExecContext(ctx, stmt); err != nil {
					t.Fatalf("plant: %s: %v", stmt, err)
				}
			}
			for _, stmt := range tt.delete {
				if _, err := tx.ExecContext(ctx, stmt); err != nil {
					t.Fatalf("%s: %v", stmt, err)
				}
			}
			var got int
			if err := tx.QueryRowContext(ctx, tt.query).Scan(&got); err != nil {
				t.Fatalf("%s: %v", tt.query, err)
			}
			if got != tt.want {
				t.Errorf("%s = %d, want %d", tt.query, got, tt.want)
			}
		})
	}
}
