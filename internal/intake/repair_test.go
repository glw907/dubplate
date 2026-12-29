package intake

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// coverFixture is an admitter over a library whose kept covers the shelf
// answers for.
func coverFixture(t *testing.T) (*admitFixture, *coverShelf, identity.UserID) {
	t.Helper()
	f := newAdmitFixture(t)
	shelf := newCoverShelf()
	f.in.cfg.Cover = shelf.read
	return f, shelf, member(t, f.h)
}

// admittedWith admits a two-track album whose walk kept c, its first
// track carrying a member's picture and its scan named folder.jpg. seed
// tells its audio from another album's.
func (f *admitFixture) admittedWith(t *testing.T, shelf *coverShelf, m identity.UserID, seed uint64, c Cover) id.ID {
	t.Helper()
	sub := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, seed), scan(t))...).id
	shelf.set(sub, c)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitted %d albums, want the one", n)
	}
	return sub
}

// scan is a member's scanned sleeve, no picture the library keeps.
func scan(t *testing.T) []byte {
	t.Helper()
	_, data := keptPicture(t, 7)
	return data
}

// pass runs one pass of the admitter and returns how many albums it
// took.
func (f *admitFixture) pass(t *testing.T) int {
	t.Helper()
	took, _, err := f.in.admitPass(deadline(t))
	if err != nil {
		t.Fatalf("admitter pass: %v", err)
	}
	f.clock.advance(time.Second)
	return took
}

// repairs lists sub's album's repairs, oldest first, each as its kind,
// state, and cover hash.
func repairs(t *testing.T, f *admitFixture, sub id.ID) []string {
	t.Helper()
	out, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (string, error) {
		var kind, state string
		var hash []byte
		err := rows.Scan(&kind, &state, &hash)
		return repairLine(kind, state, hash), err
	}, `SELECT r.kind, r.state, r.cover_hash FROM album_repairs r
		JOIN albums a ON a.id = r.album_id WHERE a.submission_id = ? ORDER BY r.requested_at`, sub)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func repairLine(kind, state string, hash []byte) string {
	return fmt.Sprintf("%s %s %x", kind, state, hash)
}

func assertRepairs(t *testing.T, f *admitFixture, sub id.ID, want ...string) {
	t.Helper()
	if got := repairs(t, f, sub); !slices.Equal(got, want) {
		t.Errorf("repairs of %s = %q, want %q", sub, got, want)
	}
}

// fileSums is the SHA-256 of every file under dir, by its path there.
// An absent dir holds none.
func fileSums(t *testing.T, dir string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && name == dir {
			return nil
		}
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(name) //nolint:gosec // The path is one the walk found under a test directory.
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		sums[rel] = fmt.Sprintf("%x", sha(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

// rowsOf is every row of table, each column printed, in id order.
func rowsOf(t *testing.T, h *store.Handle, table string) []string {
	t.Helper()
	out, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (string, error) {
		cols, err := rows.Columns()
		if err != nil {
			return "", err
		}
		row := make([]any, len(cols))
		into := make([]any, len(cols))
		for i := range row {
			into[i] = &row[i]
		}
		if err := rows.Scan(into...); err != nil {
			return "", err
		}
		var line strings.Builder
		for i, c := range cols {
			fmt.Fprintf(&line, "%s=%x ", c, fmt.Sprint(row[i]))
		}
		return line.String(), nil
	}, `SELECT * FROM `+table+` ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// libraryRows is every row a repair may write, by its table.
func libraryRows(t *testing.T, h *store.Handle) map[string][]string {
	t.Helper()
	all := map[string][]string{}
	for _, table := range []string{"albums", "tracks", "artists", "submission_files"} {
		all[table] = rowsOf(t, h, table)
		if len(all[table]) == 0 && table != "artists" {
			t.Fatalf("fixture has no rows in %s", table)
		}
	}
	return all
}

// decodedKey decodes the FLAC file at path whole and returns the MD5 of
// its audio, worked out by the gate's decoder and not read from the
// file's header.
func decodedKey(t *testing.T, path string) []byte {
	t.Helper()
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(path)
	res, err := gate.CheckFile(deadline(t), gate.StagedFile{Root: root, Name: name, Path: name}, testLimits().policy, gate.UnitAlbum)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return res.AudioKey
}

// TestCoverRepair: an album whose kept cover changes after admission is
// rebuilt once with the new picture, and nothing else about it changes.
// Fixture states: an album of two tracks and a scan, admitted with one
// kept picture, whose shelf then holds another; a separate-tracks upload
// whose shelf holds a picture; and an album whose walk kept none.
//
// Mutation: cover-jpg-stale, the build keeps the old cover.jpg.
// Mutation: audio-reencoded, the build changes a track's audio.
func TestCoverRepair(t *testing.T) {
	f, shelf, m := coverFixture(t)
	first, _ := keptPicture(t, 40)
	second, _ := keptPicture(t, 200)

	sub := f.admittedWith(t, shelf, m, 1, first)
	bare := f.admittedWith(t, shelf, m, 20, Cover{Walked: true})
	tracks := f.acceptedTracks(t, m, []string{"Roads", "Numb"}, cdTrack(40, 1).encode(t), cdTrack(41, 2).encode(t)).id
	f.admitAll(t)

	f.assertCover(t, sub, first.Hash)
	f.pass(t)
	assertRepairs(t, f, sub)

	dir := f.albumDir(t, sub)
	before := fileSums(t, dir)
	rowsBefore := readTracks(t, f, sub)
	tagsBefore := map[string]tagio.TagSet{}
	for _, name := range []string{"01 Mysterons.flac", "02 Sour Times.flac"} {
		tagsBefore[name] = mustTags(t, filepath.Join(dir, name))
	}
	others := [][]string{rowsOfAlbum(t, f, bare), rowsOfAlbum(t, f, tracks)}
	otherFiles := fileSums(t, f.albumDir(t, bare))

	shelf.set(sub, second)
	shelf.set(tracks, second)
	if took := f.pass(t); took != 0 {
		t.Errorf("the pass counts %d admissions, want none", took)
	}
	done := repairLine("cover", "done", second.Hash)
	assertRepairs(t, f, sub, done)
	f.assertCover(t, sub, second.Hash)
	if got := f.albumDir(t, sub); got != dir {
		t.Errorf("the album moved from %s to %s", dir, got)
	}

	after := fileSums(t, dir)
	if got, want := slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before)); !slices.Equal(got, want) {
		t.Errorf("the album holds %q, want %q as before", got, want)
	}
	extra := filepath.Join("Artwork", "folder.jpg")
	if before[extra] == "" || after[extra] != before[extra] {
		t.Errorf("the scan hashes to %q, want %q as before", after[extra], before[extra])
	}
	rows := readTracks(t, f, sub)
	if len(rows) != 2 || len(rowsBefore) != 2 {
		t.Fatalf("%d track rows, %d before, want 2 each", len(rows), len(rowsBefore))
	}
	for i, r := range rows {
		name := filepath.Base(string(r.relPath))
		file := filepath.Join(dir, name)
		if !reflect.DeepEqual(mustTags(t, file), tagsBefore[name]) {
			t.Errorf("%s carries tags %+v, want %+v as before", name, mustTags(t, file), tagsBefore[name])
		}
		if got := decodedKey(t, file); !bytes.Equal(got, r.audioKey) || !bytes.Equal(r.audioKey, rowsBefore[i].audioKey) {
			t.Errorf("%s decodes to %x, its row holds %x, want %x as before", name, got, r.audioKey, rowsBefore[i].audioKey)
		}
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", r.fileHash) != after[name] || r.size != info.Size() {
			t.Errorf("%s's row holds %d bytes and %x, the file %d and %s", name, r.size, r.fileHash, info.Size(), after[name])
		}
		// Every other column stays.
		r.fileHash, r.size = rowsBefore[i].fileHash, rowsBefore[i].size
		if fmt.Sprint(r) != fmt.Sprint(rowsBefore[i]) {
			t.Errorf("%s's row = %+v, want %+v", name, r, rowsBefore[i])
		}
	}
	assertBuiltRecorded(t, f, sub, dir, after)

	if got := fileSums(t, f.path("repair")); len(got) != 0 {
		t.Errorf("staging still holds %v", got)
	}
	f.pass(t)
	assertRepairs(t, f, sub, done)
	assertRepairs(t, f, bare)
	assertRepairs(t, f, tracks)
	if got := [][]string{rowsOfAlbum(t, f, bare), rowsOfAlbum(t, f, tracks)}; fmt.Sprint(got) != fmt.Sprint(others) {
		t.Errorf("the other albums' rows = %q, want %q", got, others)
	}
	if got := fileSums(t, f.albumDir(t, bare)); !maps.Equal(got, otherFiles) {
		t.Errorf("the coverless album holds %v, want %v", got, otherFiles)
	}

	// Going back to the first cover gives back every file byte for byte,
	// so a repair loses nothing a comparison of tags would miss.
	shelf.set(sub, first)
	f.pass(t)
	assertRepairs(t, f, sub, done, repairLine("cover", "done", first.Hash))
	if got := fileSums(t, dir); !maps.Equal(got, before) {
		t.Errorf("under its first cover again the album holds %v, want %v", got, before)
	}

	t.Run("progress and place", func(t *testing.T) {
		var from, final, build []byte
		var total, counted int
		if err := f.h.QueryRow(deadline(t), `SELECT from_dir, final_dir, build_dir, files_total, files_done FROM album_repairs LIMIT 1`).
			Scan(&from, &final, &build, &total, &counted); err != nil {
			t.Fatal(err)
		}
		// Two tracks, the scan, and cover.jpg.
		if total != 4 || counted != 4 {
			t.Errorf("the repair counts %d of %d files, want 4 of 4", counted, total)
		}
		rel := string(readAlbum(t, f, sub).relDir)
		if string(from) != rel || string(final) != rel || !strings.HasPrefix(string(build), "repair/") {
			t.Errorf("the repair ran from %q to %q through %q, want %q both ways through repair/", from, final, build, rel)
		}
	})
}

// rowsOfAlbum prints the album and track rows of sub, whose cover and
// files a repair of it would change.
func rowsOfAlbum(t *testing.T, f *admitFixture, sub id.ID) []string {
	t.Helper()
	rows, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (string, error) {
		var line string
		return line, rows.Scan(&line)
	}, `SELECT hex(a.id) || ' ' || coalesce(hex(a.cover_hash), '') || ' ' || hex(t.id) || ' ' || hex(t.file_hash) || ' ' || t.size
			|| ' ' || hex(a.rel_dir) || ' ' || hex(t.rel_path)
		FROM albums a JOIN tracks t ON t.album_id = a.id WHERE a.submission_id = ? ORDER BY 1`, sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("submission %s has %d tracks, want 2", sub, len(rows))
	}
	return rows
}

// assertBuiltRecorded checks that submission_files names each of sub's
// files in the library by the hash it holds now.
func assertBuiltRecorded(t *testing.T, f *admitFixture, sub id.ID, dir string, sums map[string]string) {
	t.Helper()
	type record struct {
		place, hash []byte
		size        int64
	}
	records, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (record, error) {
		var r record
		return r, rows.Scan(&r.place, &r.hash, &r.size)
	}, `SELECT built_path, built_hash, built_size FROM submission_files
		WHERE submission_id = ? AND built_path IS NOT NULL`, sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Errorf("%d files recorded, want both tracks and the scan", len(records))
	}
	for _, r := range records {
		rel, err := filepath.Rel(dir, string(r.place))
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(string(r.place))
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", r.hash) != sums[rel] || r.size != info.Size() {
			t.Errorf("the record of %s holds %d bytes and %x, the file %d and %s", rel, r.size, r.hash, info.Size(), sums[rel])
		}
	}
}

// TestRepairKeepsMemberState: what members keep about an album and its
// tracks outlives a repair, under the same ids. Fixture state: an album
// admitted with one kept picture, then a starred track, a rated album, a
// play, a playlist entry, a play queue entry, and an album note, then
// another kept picture.
//
// Mutation: rows-reinserted, the repair deletes the album's rows and
// writes them again.
func TestRepairKeepsMemberState(t *testing.T) {
	f, shelf, m := coverFixture(t)
	first, _ := keptPicture(t, 40)
	second, _ := keptPicture(t, 200)
	sub := f.admittedWith(t, shelf, m, 1, first)
	album := albumIDOf(t, f, sub)
	var track id.ID
	if err := f.h.QueryRow(deadline(t), `SELECT id FROM tracks WHERE album_id = ? AND track = 1`, album).Scan(&track); err != nil {
		t.Fatal(err)
	}

	before := plantMemberState(t, f, m, album, track)
	idsBefore := idsOf(t, f)

	shelf.set(sub, second)
	f.pass(t)
	assertRepairs(t, f, sub, repairLine("cover", "done", second.Hash))
	f.assertCover(t, sub, second.Hash)
	assertMemberState(t, f, before)
	if got := idsOf(t, f); !slices.Equal(got, idsBefore) {
		t.Errorf("album and track ids = %q, want %q", got, idsBefore)
	}
}

// memberState lists the tables that name a member's albums and tracks.
var memberState = []string{"stars", "ratings", "plays", "playlists", "playlist_entries", "play_queues", "play_queue_entries", "album_notes"}

// plantMemberState gives m one row in each of the memberState tables, on
// album or on track, and returns each table's rows.
func plantMemberState(t *testing.T, f *admitFixture, m identity.UserID, album, track id.ID) map[string][]string {
	t.Helper()
	credential, playlist := id.New(), id.New()
	for _, w := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at) VALUES (?, ?, 'player', ?, ?, ?, 1)`,
			[]any{credential, m, bytes.Repeat([]byte{1}, 52), bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{3}, 8)}},
		{`INSERT INTO stars (id, user_id, track_id, starred_at) VALUES (?, ?, ?, 1)`, []any{id.New(), m, track}},
		{`INSERT INTO ratings (id, user_id, album_id, rating) VALUES (?, ?, ?, 5)`, []any{id.New(), m, album}},
		{`INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at) VALUES (?, ?, ?, ?, 1, 2)`,
			[]any{id.New(), m, track, credential}},
		{`INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at) VALUES (?, ?, 'Late', '', 0, 1, 1)`,
			[]any{playlist, m}},
		{`INSERT INTO playlist_entries (id, playlist_id, position, track_id) VALUES (?, ?, 0, ?)`, []any{id.New(), playlist, track}},
		{`INSERT INTO play_queues (user_id, current, position_ms, changed_at, changed_by) VALUES (?, 0, 0, 1, 'player')`, []any{m}},
		{`INSERT INTO play_queue_entries (id, user_id, position, track_id) VALUES (?, ?, 0, ?)`, []any{id.New(), m, track}},
		{`INSERT INTO album_notes (album_id, user_id, body, updated_at) VALUES (?, ?, 'The first pressing.', 1)`, []any{album, m}},
	} {
		if err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, w.sql, w.args...)
			return err
		}); err != nil {
			t.Fatalf("%s: %v", w.sql, err)
		}
	}
	before := map[string][]string{}
	for _, table := range memberState {
		if before[table] = rowsOf(t, f.h, table); len(before[table]) != 1 {
			t.Fatalf("fixture has %d rows in %s, want 1", len(before[table]), table)
		}
	}
	return before
}

// assertMemberState asserts each memberState table still holds before.
func assertMemberState(t *testing.T, f *admitFixture, before map[string][]string) {
	t.Helper()
	for _, table := range memberState {
		if got := rowsOf(t, f.h, table); !slices.Equal(got, before[table]) {
			t.Errorf("%s holds %q after the repair, want %q", table, got, before[table])
		}
	}
}

// idsOf lists every album's and track's id, tracks with their paths.
func idsOf(t *testing.T, f *admitFixture) []string {
	t.Helper()
	out, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (string, error) {
		var line string
		return line, rows.Scan(&line)
	},
		`SELECT hex(id) FROM albums UNION ALL SELECT hex(id) || ' ' || CAST(rel_path AS TEXT) FROM tracks ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 {
		t.Fatalf("%d album and track rows, want 3", len(out))
	}
	return out
}

// TestRepairRefused: a repair that fails with nothing moved for good
// closes refused, leaves the album as it was, and is not tried again
// until the kept cover changes. Fixture state for each: an album
// admitted with one kept picture whose shelf then holds a second.
//
// Mutation: refused-requeued, a refused cover is queued again.
// Mutation: lost-put-back-closed, a put-back that fails closes the entry.
// Mutation: landed-closed, a failure with the new directory in closes it.
// Mutation: rename-unsynced, a move does not sync the parents.
func TestRepairRefused(t *testing.T) {
	first, _ := keptPicture(t, 40)
	errDisk := errors.New("the disk refused")

	for _, tc := range []struct {
		name string
		// fail breaks the repair, and returns the rename the pass runs
		// under and the step that mends what it broke.
		fail func(t *testing.T, f *admitFixture, sub id.ID, second Cover) (rename renameFunc, mend func())
	}{
		{"a build that fails", func(t *testing.T, _ *admitFixture, _ id.ID, second Cover) (renameFunc, func()) {
			// The kept picture's file no longer holds the bytes its record
			// names.
			if err := os.WriteFile(second.Path, []byte("not the picture"), 0o600); err != nil {
				t.Fatal(err)
			}
			return fsys.RenameNoReplace, func() {}
		}},
		{"a track that changed in the library", func(t *testing.T, f *admitFixture, sub id.ID, _ Cover) (renameFunc, func()) {
			name := filepath.Join(f.albumDir(t, sub), "02 Sour Times.flac")
			whole, err := os.ReadFile(name) //nolint:gosec // The path is the fixture's album.
			if err != nil {
				t.Fatal(err)
			}
			changed := bytes.Clone(whole)
			changed[len(changed)-1] ^= 1
			f.overwrite(t, name, changed)
			return fsys.RenameNoReplace, func() { f.overwrite(t, name, whole) }
		}},
		{"a first rename that fails", func(*testing.T, *admitFixture, id.ID, Cover) (renameFunc, func()) {
			return failRenames(errDisk, 1), func() {}
		}},
		{"a second rename that fails", func(*testing.T, *admitFixture, id.ID, Cover) (renameFunc, func()) {
			return failRenames(errDisk, 2), func() {}
		}},
		{"a first rename that is not synced", func(*testing.T, *admitFixture, id.ID, Cover) (renameFunc, func()) {
			return failSyncs(1), func() {}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, shelf, m := coverFixture(t)
			second, _ := keptPicture(t, 200)
			third, _ := keptPicture(t, 120)
			sub := f.admittedWith(t, shelf, m, 1, first)

			shelf.set(sub, second)
			rename, mend := tc.fail(t, f, sub, second)
			files, rows := fileSums(t, f.library), libraryRows(t, f.h)
			f.in.repairPass(deadline(t), rename)
			f.clock.advance(time.Second)
			refused := repairLine("cover", "refused", second.Hash)
			assertRepairs(t, f, sub, refused)
			if got := fileSums(t, f.library); !maps.Equal(got, files) {
				t.Errorf("the library holds %v, want %v as before", got, files)
			}
			if got := libraryRows(t, f.h); !maps.EqualFunc(got, rows, slices.Equal) {
				t.Errorf("the rows are %q, want %q as before", got, rows)
			}
			if got := fileSums(t, f.path("repair")); len(got) != 0 {
				t.Errorf("staging still holds %v", got)
			}

			mend()
			f.pass(t)
			assertRepairs(t, f, sub, refused)

			shelf.set(sub, third)
			f.pass(t)
			assertRepairs(t, f, sub, refused, repairLine("cover", "done", third.Hash))
			f.assertCover(t, sub, third.Hash)
		})
	}

	for _, tc := range []struct {
		name   string
		rename renameFunc
		// landed says the new directory is left in the library, and not in
		// staging.
		landed bool
	}{
		{"a put-back that fails too", failRenames(errDisk, 2, 3), false},
		{"a second rename that is not synced", failSyncs(2), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, shelf, m := coverFixture(t)
			second, _ := keptPicture(t, 200)
			sub := f.admittedWith(t, shelf, m, 1, first)
			waiting := f.admittedWith(t, shelf, m, 20, first)
			dir := f.albumDir(t, sub)
			old, rows := fileSums(t, dir), libraryRows(t, f.h)

			shelf.set(sub, second)
			f.in.repairPass(deadline(t), tc.rename)
			f.clock.advance(time.Second)
			assertRepairs(t, f, sub, repairLine("cover", "open", second.Hash))
			if got := libraryRows(t, f.h); !maps.EqualFunc(got, rows, slices.Equal) {
				t.Errorf("the rows are %q, want %q as before", got, rows)
			}
			var repair id.ID
			if err := f.h.QueryRow(deadline(t), `SELECT id FROM album_repairs`).Scan(&repair); err != nil {
				t.Fatal(err)
			}
			staged := f.path(filepath.Join("repair", repair.String()))
			if got := fileSums(t, filepath.Join(staged, "old")); !maps.Equal(got, old) {
				t.Errorf("the old directory holds %v, want %v whole", got, old)
			}
			place, empty := filepath.Join(staged, "new"), dir
			if tc.landed {
				place, empty = empty, place
			}
			built := fileSums(t, place)
			if got, want := slices.Sorted(maps.Keys(built)), slices.Sorted(maps.Keys(old)); !slices.Equal(got, want) {
				t.Errorf("the new directory holds %q, want %q", got, want)
			}
			if got, want := built["cover.jpg"], fmt.Sprintf("%x", second.Hash); got != want {
				t.Errorf("the new cover.jpg hashes to %s, want %s", got, want)
			}
			if got := fileSums(t, empty); len(got) != 0 {
				t.Errorf("%s holds %v, want nothing", empty, got)
			}

			// The entry holds the one open place, so another album's repair
			// waits and is not refused for it.
			shelf.set(waiting, second)
			f.in.repairPass(deadline(t), fsys.RenameNoReplace)
			assertRepairs(t, f, waiting, repairLine("cover", "waiting", second.Hash))
			assertRepairs(t, f, sub, repairLine("cover", "open", second.Hash))

			// The next whole pass finishes the entry and then takes the other.
			f.pass(t)
			assertRepairs(t, f, sub, repairLine("cover", "done", second.Hash))
			f.assertCover(t, sub, second.Hash)
			assertRepairs(t, f, waiting, repairLine("cover", "done", second.Hash))
		})
	}
}

// failRenames is a rename that fails with cause, moving nothing, at each
// of its calls numbered in calls from 1, and otherwise renames.
func failRenames(cause error, calls ...int) renameFunc {
	n := 0
	return func(from *os.File, name string, to *os.File, target string) error {
		n++
		if slices.Contains(calls, n) {
			return cause
		}
		return fsys.RenameNoReplace(from, name, to, target)
	}
}

// failSyncs is a rename that runs each time, and at each of its calls
// numbered in calls from 1 leaves the parent it moved into closed, so that
// the sync after it fails.
func failSyncs(calls ...int) renameFunc {
	n := 0
	return func(from *os.File, name string, to *os.File, target string) error {
		n++
		err := fsys.RenameNoReplace(from, name, to, target)
		if err == nil && slices.Contains(calls, n) {
			err = to.Close()
		}
		return err
	}
}

// overwrite replaces the bytes of the file at name.
func (f *admitFixture) overwrite(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRepairWaitsItsTurn: a pass admits every album that waits before it
// takes one repair, the oldest, and wakes the admitter for the next.
// Fixture state: two admitted albums whose kept covers changed, and a
// third album accepted.
//
// Mutation: all-repairs-a-pass, a pass runs every waiting repair.
func TestRepairWaitsItsTurn(t *testing.T) {
	f, shelf, m := coverFixture(t)
	first, _ := keptPicture(t, 40)
	second, _ := keptPicture(t, 200)
	a := f.admittedWith(t, shelf, m, 1, first)
	b := f.admittedWith(t, shelf, m, 20, first)
	accepted := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 40), scan(t))...).id
	shelf.set(accepted, first)
	shelf.set(a, second)
	shelf.set(b, second)
	poked(f.in.subs.admitWake)

	if took := f.pass(t); took != 1 {
		t.Errorf("the first pass admitted %d albums, want 1", took)
	}
	if got := stateOf(t, f.h, accepted); got != "admitted" {
		t.Errorf("the accepted album is %s, want admitted", got)
	}
	done, waiting := repairLine("cover", "done", second.Hash), repairLine("cover", "waiting", second.Hash)
	assertRepairs(t, f, a, done)
	assertRepairs(t, f, b, waiting)
	f.assertCover(t, b, first.Hash)
	if !poked(f.in.subs.admitWake) {
		t.Error("the pass left a repair waiting and woke no one")
	}

	f.pass(t)
	assertRepairs(t, f, b, done)
	f.assertCover(t, b, second.Hash)
	if poked(f.in.subs.admitWake) {
		t.Error("the last repair woke the admitter again")
	}
}

// poked empties c and reports whether a poke waited there.
func poked(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}
