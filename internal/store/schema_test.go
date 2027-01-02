package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// sqliteUniqueCode through sqlitePrimaryKeyCode are SQLite's extended
// result codes this file pins beyond write_test.go's sqliteFKCode
// (sqlite.org/rescode.html): SQLITE_CONSTRAINT_UNIQUE; SQLITE_MISMATCH's
// type-affinity form, which a STRICT table answers when a bound value's
// storage class does not match a column's declared type;
// SQLITE_CONSTRAINT_NOTNULL; SQLITE_CONSTRAINT_CHECK; and
// SQLITE_CONSTRAINT_PRIMARYKEY, a second row's own extended code for a
// duplicate rowid-less primary key, distinct from SQLITE_CONSTRAINT_UNIQUE.
const (
	sqliteUniqueCode     = 2067
	sqliteDatatypeCode   = 3091
	sqliteNotNullCode    = 1299
	sqliteCheckCode      = 275
	sqlitePrimaryKeyCode = 1555
)

// fullyMigratedStore returns a store migrated to head and populated
// with every migration's fixture, so a test has one user
// (a1a1...a1), one collection (b1b1...b1) it owns, one album
// (c1c1...c1), and one track (d1d1...d1) to build on, plus each later
// migration's own fixture rows (0004's settings and audit rows, 0005's
// per-member and routed rows). Each fixture applies at its own
// migration's version, the schema it was written against, and the
// later migrations carry its rows forward.
func fullyMigratedStore(t *testing.T) (leaf, *Handle) {
	t.Helper()
	l, h := newMigrateStore(t)
	ctx := context.Background()
	for _, m := range readMigrationsT(t, migrationSource()) {
		if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, m.version)), defaultOpts()); err != nil {
			t.Fatalf("migrate to version %d: %v", m.version, err)
		}
		body, err := os.ReadFile(filepath.Join("testdata", "fixtures", m.name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", m.name, err)
		}
		if _, err := h.write.ExecContext(ctx, string(body)); err != nil {
			t.Fatalf("apply fixture %s: %v", m.name, err)
		}
	}
	return l, h
}

// TestSchemaApplicationIDMarksEveryFixture asserts the store marker
// reads back from application_id over every migration's populated
// fixture, not only an empty database.
func TestSchemaApplicationIDMarksEveryFixture(t *testing.T) {
	_, h := fullyMigratedStore(t)
	var marker int
	if err := h.write.QueryRowContext(context.Background(), "PRAGMA application_id").Scan(&marker); err != nil {
		t.Fatalf("read application_id: %v", err)
	}
	if marker != storeMarker {
		t.Errorf("application_id = %#x, want the store marker %#x", marker, storeMarker)
	}
}

// TestSchemaJobFixtureSnapshotSurvivesUpgrade is spec criterion 9's
// embedded half: migrating the populated job-records fixture (version
// 2) forward through the skeleton leaves pre-migrate-v2.db at
// user_version 2, holding the fixture's three job rows.
func TestSchemaJobFixtureSnapshotSurvivesUpgrade(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()

	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 2)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 2: %v", err)
	}
	fixture, err := os.ReadFile(filepath.Join("testdata", "fixtures", "0002_jobs.sql"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("apply fixture: %v", err)
	}

	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}

	snapPath := filepath.Join(l.snapshotsDir, preMigrateName(2))
	db, err := sql.Open(sqliteDriverName, inspectDSN(snapPath, migrateBusy))
	if err != nil {
		t.Fatalf("open snapshot %s: %v", snapPath, err)
	}
	defer func() { _ = db.Close() }()

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != 2 {
		t.Errorf("snapshot user_version = %d, want 2", version)
	}
	var jobs int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM jobs").Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 3 {
		t.Errorf("snapshot holds %d job rows, want the fixture's 3", jobs)
	}
}

// insertTrack inserts a track with id, album_id, collection_id, and
// rel_path bound and every other column a valid literal, so the bound
// four are the only values an insert can fail on.
const insertTrack = `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
	title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
	VALUES (?, ?, ?, ?, 1, 1, 'Title', 'Artist', 'title', x'02020202020202020202020202020202',
	x'0303030303030303030303030303030303030303030303030303030303030303', 1, 44100, 16, 2, 1)`

// x decodes a hex literal into the bytes a BLOB column binds.
func x(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// TestSchemaPathChecks asserts collections.root_path and
// tracks.rel_path each refuse an absolute path, a path with an empty,
// ".", or ".." component, or a path carrying NUL, and accept a
// well-formed relative path.
func TestSchemaPathChecks(t *testing.T) {
	tests := []struct {
		name    string
		path    []byte
		wantErr bool
	}{
		{"a well-formed relative path", []byte("Artist/Album/01 Track.flac"), false},
		{"a component that merely contains dots", []byte("A/..B/.c/d..flac"), false},
		{"a non-UTF-8 byte", []byte("a\xffb"), false},
		{"absolute", []byte("/abs/path"), true},
		{"empty", []byte(""), true},
		{"NUL", []byte("a\x00b"), true},
		{"a single-dot component", []byte("a/./b"), true},
		{"a double-dot component", []byte("a/../b"), true},
		{"leading double-dot", []byte("../b"), true},
		{"trailing dot component", []byte("a/."), true},
		{"an empty component mid-path", []byte("a//b"), true},
		{"a trailing slash", []byte("a/b/"), true},
		{"exactly one dot", []byte("."), true},
	}

	for _, tt := range tests {
		t.Run("collections.root_path: "+tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			ctx := context.Background()
			_, err := h.write.ExecContext(ctx,
				`INSERT INTO collections (id, name, root_path, user_id, visibility, writer, writer_epoch, mirror_generation, last_mirror_at, duplicate_collapse, layout_template, tagging_policy, admission_format_allowlist, admission_match_threshold)
				 VALUES (?, 'Second', ?, x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server', 0, 0, NULL, 0, '', '', NULL, NULL)`,
				id.New(), tt.path,
			)
			if tt.wantErr && err == nil {
				t.Errorf("root_path %q: got nil error, want a CHECK refusal", tt.path)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("root_path %q: %v", tt.path, err)
			}
		})

		t.Run("tracks.rel_path: "+tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			ctx := context.Background()
			_, err := h.write.ExecContext(ctx, insertTrack,
				id.New(), x("c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1"), x("b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1"), tt.path)
			if tt.wantErr && err == nil {
				t.Errorf("rel_path %q: got nil error, want a CHECK refusal", tt.path)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("rel_path %q: %v", tt.path, err)
			}
		})
	}
}

// TestSchemaBlobColumnRefusesText is spec criterion 11's checklist
// line: a Go string bound into a BLOB column is refused. The
// mechanics review measured "cannot store TEXT value in BLOB column
// c.path (3091)" on a STRICT table.
func TestSchemaBlobColumnRefusesText(t *testing.T) {
	_, h := fullyMigratedStore(t)
	_, err := h.write.ExecContext(context.Background(), insertTrack,
		x("d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2d2"), x("c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1"), x("b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1"),
		"a Go string, not a []byte")
	assertErrNames(t, err, "cannot store TEXT value in BLOB column")
	if code := sqliteCode(err); code != sqliteDatatypeCode {
		t.Errorf("code = %d, want %d", code, sqliteDatatypeCode)
	}
}

// TestSchemaDuplicateAddressRefused is spec criterion 12: a duplicate
// address is refused whether the existing row is live or tombstoned,
// under extended code 2067, and a case-folded duplicate
// username is refused the same way.
func TestSchemaDuplicateAddressRefused(t *testing.T) {
	ctx := context.Background()

	t.Run("against a live row", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(ctx,
			`INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			 VALUES (?, 'member1@example.invalid', 'Someone Else', 'someoneelse', 0, NULL, 2, 2)`,
			id.New(),
		)
		assertErrNames(t, err, "UNIQUE constraint failed: users.address")
		if code := sqliteCode(err); code != sqliteUniqueCode {
			t.Errorf("code = %d, want %d", code, sqliteUniqueCode)
		}
	})

	t.Run("against a tombstoned row", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		if _, err := h.write.ExecContext(ctx,
			`INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			 VALUES (?, 'gone@example.invalid', 'Gone', 'gone', 0, 999, 2, 2)`,
			id.New(),
		); err != nil {
			t.Fatalf("insert the tombstoned baseline: %v", err)
		}
		_, err := h.write.ExecContext(ctx,
			`INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			 VALUES (?, 'gone@example.invalid', 'Someone Else', 'someoneelse2', 0, NULL, 3, 3)`,
			id.New(),
		)
		assertErrNames(t, err, "UNIQUE constraint failed: users.address")
		if code := sqliteCode(err); code != sqliteUniqueCode {
			t.Errorf("code = %d, want %d", code, sqliteUniqueCode)
		}
	})

	t.Run("a case-folded username", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(ctx,
			`INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			 VALUES (?, 'other@example.invalid', 'Other', 'Member1', 0, NULL, 2, 2)`,
			id.New(),
		)
		assertErrNames(t, err, "UNIQUE constraint failed: users.username")
		if code := sqliteCode(err); code != sqliteUniqueCode {
			t.Errorf("code = %d, want %d", code, sqliteUniqueCode)
		}
	})
}

// TestSchemaForeignKeyRefusals is the acceptance criterion for the
// tracks-to-albums composite key: a track whose collection_id differs
// from its album's is refused with 787, and a second collection owned
// by a missing user is refused with 787. Each case's fixture state
// holds only the row that failure names: the album, both collections,
// and the owning user of the first collection all exist, so the row
// under test is the only failure either insert can meet.
func TestSchemaForeignKeyRefusals(t *testing.T) {
	ctx := context.Background()

	t.Run("a track's collection differs from its album's", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		if _, err := h.write.ExecContext(ctx,
			`INSERT INTO collections (id, name, root_path, user_id, visibility, writer, writer_epoch, mirror_generation, last_mirror_at, duplicate_collapse, layout_template, tagging_policy, admission_format_allowlist, admission_match_threshold)
			 VALUES (x'b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2', 'Second', ?, x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server', 0, 0, NULL, 0, '', '', NULL, NULL)`,
			[]byte("second"),
		); err != nil {
			t.Fatalf("insert the second collection: %v", err)
		}
		_, err := h.write.ExecContext(ctx, insertTrack,
			x("d3d3d3d3d3d3d3d3d3d3d3d3d3d3d3d3"), x("c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1"), x("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"),
			[]byte("a/b.flac"))
		assertErrNames(t, err, "FOREIGN KEY constraint failed")
		if code := sqliteCode(err); code != sqliteFKCode {
			t.Errorf("code = %d, want %d", code, sqliteFKCode)
		}
	})

	t.Run("a collection owned by a missing user", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(ctx,
			`INSERT INTO collections (id, name, root_path, user_id, visibility, writer, writer_epoch, mirror_generation, last_mirror_at, duplicate_collapse, layout_template, tagging_policy, admission_format_allowlist, admission_match_threshold)
			 VALUES (x'b3b3b3b3b3b3b3b3b3b3b3b3b3b3b3b3', 'Second', ?, x'99999999999999999999999999999999', 'group', 'server', 0, 0, NULL, 0, '', '', NULL, NULL)`,
			[]byte("second"),
		)
		assertErrNames(t, err, "FOREIGN KEY constraint failed")
		if code := sqliteCode(err); code != sqliteFKCode {
			t.Errorf("code = %d, want %d", code, sqliteFKCode)
		}
	})
}

// migrationHashes pins every embedded migration's SHA-256, each
// computed once by an independent sha256sum run over the merged file,
// never by this package's own readMigrations: an edit to a merged
// file, a trailing newline included, then fails this table instead of
// every existing store's ledger check at its next start.
var migrationHashes = map[string]string{
	"0001_ledger.sql":              "9c0accd382e16f0a546ade4e76231c2235977e27bfc30106f69fa4516566291a",
	"0002_jobs.sql":                "d91729ec63c3fa4132f4af9fc19325d2077a135f4116d7bdd13178a6bfa2e1d5",
	"0003_catalog.sql":             "42834b8f62df9727bea686bbc02030f1b9af0de2a6c61a59050be72399c7b7fd",
	"0004_settings.sql":            "9d312b17c391dc7e4a4059ac2c302d4affa381b5955fc1038dedb099e74bfc1f",
	"0005_routed.sql":              "e3eeb662f78b5142f23729d69fc59db332fc04305f1618269347e06a5d2a8a4c",
	"0006_intake.sql":              "e688d90185ae70c7ced94f775124d7e599961f50fa050a7f1b83c3378f728b38",
	"0007_snake_case.sql":          "e062bcc40080d381813dd635786a8185e61f21306fcc7116d1785d64604101c4",
	"0008_pictures.sql":            "d929c1b132877f5cc1843adcc2217fb56fc2636ddb496dd4ba0779626c513f83",
	"0009_artist_photos.sql":       "e5ece622f09adbe45de16e4d2f0f939f2c4e04ff5332dc459a5e2485a48828d8",
	"0010_picture_walks.sql":       "1d2e2f7dae806ec8e19d7db5f46fc964b91e44cc3d96af3649902b29692225e2",
	"0011_gate_facts.sql":          "18bd2406eabc15bf00cab9036f8b49a51ec31dff33a76ebade5bc3833af19cc0",
	"0012_catalog.sql":             "47503c10e3a2e49c62c3e118cdda93c0f7e4afe5c54a684c5bd0f6b7762330cb",
	"0013_matched.sql":             "2a2a8abf61235efd0c1d3bf6cbb6eb8c92273a0a24d64a3a81f6b945a3130926",
	"0014_cover_hash.sql":          "5459d44b654f4d29bfec92601069de2e94c00587bb7bfb0c1d7afc880cc5dcb9",
	"0015_origin.sql":              "2d428f4b58728f26d055d5a4093be5b3fc9d42aabdf0e0bc8dd47cfce467daf1",
	"0016_app_passwords.sql":       "f8569da9dd074c92e70df9faf89fed43294eaed91a89ad77683492773d0b37b7", // a file hash; gitleaks:allow
	"0017_wire_ids.sql":            "76282db5e49bccd382fd199a2ec328e7fdec8c6ac4427219655ac012ebe8a639", // a file hash; gitleaks:allow
	"0018_search.sql":              "e68dcc46d147425b20fb45facafa001c02b453678be4f78dfde9b768d08b4c7a", // a file hash; gitleaks:allow
	"0019_served.sql":              "e5c284da56f8109e39a41cc6fc7b000e2722380c43c529faa44b1d006436ce10", // a file hash; gitleaks:allow
	"0020_shares.sql":              "643e44a4de618d284446da20ba4ee5d23ccee076f4496f2f888999752c95de47", // a file hash; gitleaks:allow
	"0021_member_state.sql":        "8d8b4f87d05ab2a9cd269f89671af5cb9e4adaa1a08e0cd514eb994e71bae535", // a file hash; gitleaks:allow
	"0022_share_lookup.sql":        "5783b32f85fc631245b41d5ddb83411094f7c28a9a6e7e63d0ed5f50bba2b862", // a file hash; gitleaks:allow
	"0023_removal_ends_access.sql": "908e8935be175520e1a7fc3f399ddaf73f7828f51ec1d724288d6df4fb2f559b", // a file hash; gitleaks:allow
	"0024_decision_queue.sql":      "24bb7ab029c897b402f9f6c4d5d193b94e006904d2a07e0f8fdfab4a4b08397a", // a file hash; gitleaks:allow
	"0025_album_kinds.sql":         "694a9cf77456e24c819257279182cc0b0a5e732663a8daf0edc8c765e9770b78", // a file hash; gitleaks:allow
	"0026_genres.sql":              "7e92f417e0121705590eb2cae48546a6c3a904faa1996fbb9b4469cb6fecd3bb", // a file hash; gitleaks:allow
	"0027_entered_kind.sql":        "5c7dc07bffc5d66ae4dd5bac96e6a3f31ea165ccfba9d7352346ec5adc28dc44", // a file hash; gitleaks:allow
}

// TestSchemaMigrationHashPins asserts readMigrations, which every
// production ledger check trusts, computes the pinned hash for each
// embedded file, and that migrationHashes names no file readMigrations
// does not also find.
func TestSchemaMigrationHashPins(t *testing.T) {
	files, err := readMigrations(migrationSource())
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	if len(files) != len(migrationHashes) {
		t.Fatalf("readMigrations found %d files, migrationHashes pins %d", len(files), len(migrationHashes))
	}
	for _, m := range files {
		want, ok := migrationHashes[m.name]
		if !ok {
			t.Errorf("%s: no pinned hash", m.name)
			continue
		}
		if m.sum != want {
			t.Errorf("%s: sha256 %s, want the pinned %s", m.name, m.sum, want)
		}
	}
}

// TestSchemaAdmissionMovePathRefusesGoString is spec criterion 11's
// checklist line repeated for the admission journal:
// admission_moves.build_dir and .final_dir are BLOB columns on a STRICT
// table, so a Go string bound into either is refused under the
// datatype-mismatch code, the same one TestSchemaBlobColumnRefusesText
// proves for tracks.rel_path. The fixture's submission and collection
// exist, so the path is the only failure the insert can meet.
func TestSchemaAdmissionMovePathRefusesGoString(t *testing.T) {
	for _, tt := range []struct {
		name     string
		buildDir any
		finalDir any
	}{
		{"build_dir", "a Go string, not a []byte", []byte("Artist/Album")},
		{"final_dir", []byte("build/x"), "a Go string, not a []byte"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(),
				`INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
				 VALUES (?, x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', ?, ?, 'done', 1)`,
				id.New(), tt.buildDir, tt.finalDir,
			)
			assertErrNames(t, err, "cannot store TEXT value in BLOB column")
			if code := sqliteCode(err); code != sqliteDatatypeCode {
				t.Errorf("code = %d, want %d", code, sqliteDatatypeCode)
			}
		})
	}
}

// TestSchemaMemberOverridesForeignKeyRefusals is criterion 2's proof
// over member_overrides: a user_id naming no users row is refused under
// the foreign-key code, and a NULL user_id is refused under the
// NOT NULL code (member_overrides has no other primary key to fall
// back to). Fixture state: the fully migrated store already carries a
// member_overrides row for the fixture's own user, so each subtest's
// user_id differs from it to isolate the failure under test.
func TestSchemaMemberOverridesForeignKeyRefusals(t *testing.T) {
	t.Run("a user_id with no users row", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(context.Background(),
			`INSERT INTO member_overrides (user_id, quota_bytes, may_upload, may_create_collections, upload_concurrency_cap, updated_at)
			 VALUES (?, NULL, NULL, NULL, NULL, 1)`,
			[]byte("\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99\x99"),
		)
		assertErrNames(t, err, "FOREIGN KEY constraint failed")
		if code := sqliteCode(err); code != sqliteFKCode {
			t.Errorf("code = %d, want %d", code, sqliteFKCode)
		}
	})

	t.Run("a NULL user_id", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(context.Background(),
			`INSERT INTO member_overrides (user_id, quota_bytes, may_upload, may_create_collections, upload_concurrency_cap, updated_at)
			 VALUES (NULL, NULL, NULL, NULL, NULL, 1)`,
		)
		assertErrNames(t, err, "NOT NULL constraint failed: member_overrides.user_id")
		if code := sqliteCode(err); code != sqliteNotNullCode {
			t.Errorf("code = %d, want %d", code, sqliteNotNullCode)
		}
		assertColumnNotNull(t, h, "member_overrides", "user_id")
	})
}

// assertColumnNotNull fails the test unless pragma_table_info reports
// table.column as declared NOT NULL, the schema-level half of a NOT
// NULL refusal proof: an insert failing is not proof the column is
// declared NOT NULL rather than refused some other way.
func assertColumnNotNull(t *testing.T, h *Handle, table, column string) {
	t.Helper()
	cols, err := tableColumns(context.Background(), h.write, table)
	if err != nil {
		t.Fatalf("read columns of %s: %v", table, err)
	}
	for _, c := range cols {
		if c.name == column {
			if !c.notNull {
				t.Errorf("%s.%s is not declared NOT NULL", table, column)
			}
			return
		}
	}
	t.Fatalf("%s has no column %s", table, column)
}

// TestSchemaCollectionVisibilityCheck is criterion 3's proof over
// collections.visibility (declared at 6a): 'public' and the empty
// string are both outside the CHECK's closed set and refused, while
// 'group' and 'private' are both accepted. Each subtest's root_path
// differs to keep the UNIQUE constraint from masking the row under
// test.
func TestSchemaCollectionVisibilityCheck(t *testing.T) {
	insert := func(t *testing.T, h *Handle, rootPath []byte, visibility string) error {
		t.Helper()
		_, err := h.write.ExecContext(context.Background(),
			`INSERT INTO collections (id, name, root_path, user_id, visibility, writer, writer_epoch, mirror_generation, last_mirror_at, duplicate_collapse, layout_template, tagging_policy, admission_format_allowlist, admission_match_threshold)
			 VALUES (?, 'Second', ?, x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', ?, 'server', 0, 0, NULL, 0, '', '', NULL, NULL)`,
			id.New(), rootPath, visibility,
		)
		return err
	}

	for _, tt := range []struct {
		visibility string
		wantErr    bool
	}{
		{"public", true},
		{"", true},
		{"group", false},
		{"private", false},
	} {
		t.Run("visibility "+tt.visibility, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			err := insert(t, h, []byte("second-"+tt.visibility), tt.visibility)
			if tt.wantErr {
				assertErrNames(t, err, "CHECK constraint failed")
				if code := sqliteCode(err); code != sqliteCheckCode {
					t.Errorf("code = %d, want %d", code, sqliteCheckCode)
				}
				return
			}
			if err != nil {
				t.Errorf("visibility %q: %v", tt.visibility, err)
			}
		})
	}
}

// TestSchemaAtKindNotNull is invariant 3's proof over the two routed
// event-shaped tables criterion 1 names: settings_audit (named _audit)
// and move_intents (carries a kind column), each refusing a NULL at or
// a NULL kind under the NOT NULL code, four subtests over the two
// tables and two columns.
func TestSchemaAtKindNotNull(t *testing.T) {
	tests := []struct {
		name   string
		table  string
		column string
		query  string
		args   []any
		want   string
	}{
		{
			name:   "settings_audit.at NULL",
			table:  "settings_audit",
			column: "at",
			query:  `INSERT INTO settings_audit (id, at, kind, actor, channel, key, old_value, new_value) VALUES (?, NULL, 'seed', 'system', 'env_seed', 'K', NULL, 'v')`,
			args:   []any{id.New()},
			want:   "NOT NULL constraint failed: settings_audit.at",
		},
		{
			name:   "settings_audit.kind NULL",
			table:  "settings_audit",
			column: "kind",
			query:  `INSERT INTO settings_audit (id, at, kind, actor, channel, key, old_value, new_value) VALUES (?, 1, NULL, 'system', 'env_seed', 'K', NULL, 'v')`,
			args:   []any{id.New()},
			want:   "NOT NULL constraint failed: settings_audit.kind",
		},
		{
			name:   "admission_moves.at NULL",
			table:  "admission_moves",
			column: "at",
			query: `INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
				VALUES (?, x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', ?, ?, 'done', NULL)`,
			args: []any{id.New(), []byte("a/b"), []byte("a/c")},
			want: "NOT NULL constraint failed: admission_moves.at",
		},
		{
			name:   "admission_moves.state NULL",
			table:  "admission_moves",
			column: "state",
			query: `INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
				VALUES (?, x'5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', ?, ?, NULL, 1)`,
			args: []any{id.New(), []byte("a/b"), []byte("a/c")},
			want: "NOT NULL constraint failed: admission_moves.state",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(), tt.query, tt.args...)
			assertErrNames(t, err, tt.want)
			if code := sqliteCode(err); code != sqliteNotNullCode {
				t.Errorf("code = %d, want %d", code, sqliteNotNullCode)
			}
			assertColumnNotNull(t, h, tt.table, tt.column)
		})
	}
}

// TestSchemaSettingsSourceCheck is R-6c6's proof that settings.source
// admits only 'env_seed' and 'admin': a row stored with no source means
// the value is the registry's default (R-6c7), so 'default' as a
// literal source value is outside the CHECK's closed set.
func TestSchemaSettingsSourceCheck(t *testing.T) {
	_, h := fullyMigratedStore(t)
	_, err := h.write.ExecContext(context.Background(),
		`INSERT INTO settings (key, value, source, seed_value, actor, updated_at) VALUES ('K', 'v', 'default', 'v', 'system', 1)`,
	)
	assertErrNames(t, err, "CHECK constraint failed")
	if code := sqliteCode(err); code != sqliteCheckCode {
		t.Errorf("code = %d, want %d", code, sqliteCheckCode)
	}
}

// TestSchemaSettingsGenerationSingleton is R-6c6's proof that
// settings_generation never holds more than the one row the migration
// inserts: a second row under a different key is outside the CHECK
// pinning singleton to 1, and a second row repeating the pinned key
// collides on the primary key itself, a different extended code from
// the CHECK refusal.
func TestSchemaSettingsGenerationSingleton(t *testing.T) {
	t.Run("a second row, a different key", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(context.Background(),
			`INSERT INTO settings_generation (singleton, generation) VALUES (2, 0)`,
		)
		assertErrNames(t, err, "CHECK constraint failed")
		if code := sqliteCode(err); code != sqliteCheckCode {
			t.Errorf("code = %d, want %d", code, sqliteCheckCode)
		}
	})

	t.Run("a second row repeating the pinned key", func(t *testing.T) {
		_, h := fullyMigratedStore(t)
		_, err := h.write.ExecContext(context.Background(),
			`INSERT INTO settings_generation (singleton, generation) VALUES (1, 99)`,
		)
		assertErrNames(t, err, "UNIQUE constraint failed: settings_generation.singleton")
		if code := sqliteCode(err); code != sqlitePrimaryKeyCode {
			t.Errorf("code = %d, want %d", code, sqlitePrimaryKeyCode)
		}
	})
}

// TestSchemaArtistLinksAreAnArray proves artist_photos.links holds only
// a JSON array: an object or a bare string is valid JSON, and the CHECK
// still refuses it, so no reader meets links in another shape.
//
// Mutation: the CHECK keeps only json_valid, so the object is admitted
// and the insert fails on another constraint instead.
func TestSchemaArtistLinksAreAnArray(t *testing.T) {
	for _, links := range []string{`{}`, `"https://example.com"`} {
		t.Run(links, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(),
				`INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, links, links_at, state, updated_at)
				VALUES (?, '8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11', 'Portishead', ?, ?, 1, 'pending', 1)`,
				id.New(), id.New(), links)
			assertErrNames(t, err, "CHECK constraint failed")
			if code := sqliteCode(err); code != sqliteCheckCode {
				t.Errorf("code = %d, want %d", code, sqliteCheckCode)
			}
		})
	}
}

// TestSchemaArtistLinksRetryPairs proves a failed lookup's count and its
// retry instant are set together: a count with no instant, or an
// instant with no count, is refused.
//
// Mutation: the CHECK tying links_tries to links_retry_at is dropped,
// so each insert fails on another constraint instead.
func TestSchemaArtistLinksRetryPairs(t *testing.T) {
	for _, pair := range []struct {
		name  string
		tries any
		retry any
	}{{"a count with no instant", 1, nil}, {"an instant with no count", 0, 5}} {
		t.Run(pair.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(),
				`INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, links_tries, links_retry_at, state, updated_at)
				VALUES (?, '8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11', 'Portishead', ?, ?, ?, 'pending', 1)`,
				id.New(), id.New(), pair.tries, pair.retry)
			assertErrNames(t, err, "CHECK constraint failed")
			if code := sqliteCode(err); code != sqliteCheckCode {
				t.Errorf("code = %d, want %d", code, sqliteCheckCode)
			}
		})
	}
}
