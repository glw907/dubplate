package intake

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

const (
	dummyRelease = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"
	otherRelease = "b3b7e934-445b-4c68-a097-730c6a6d47e6"
)

// moving is a library of Mara's albums, admitted to Unlisted music, for
// June to move.
type moving struct {
	*admitFixture
	shelf      *coverShelf
	mara, june identity.UserID
	// main is the Library and unlisted Unlisted music.
	main, unlisted id.ID
	// stale is set when June last signed in outside the window.
	stale bool
}

func newMoving(t *testing.T) *moving {
	t.Helper()
	f, shelf, _ := coverFixture(t)
	m := &moving{admitFixture: f, shelf: shelf, mara: person(t, f.h, "Mara", "mara.member", false),
		june: person(t, f.h, "June", "june.admin", true)}
	f.in.cfg.RequireFresh = func(_ context.Context, actor identity.Actor) error {
		if m.stale {
			return ops.NewError(ops.CodeReauthenticationRequired, "sign in again")
		}
		return nil
	}
	var err error
	if m.main, err = routeCollectionOnce(t, f.h, f.in.cfg.Log, routeDefault); err != nil {
		t.Fatal(err)
	}
	if m.unlisted, err = routeCollectionOnce(t, f.h, f.in.cfg.Log, routeUnlisted); err != nil {
		t.Fatal(err)
	}
	return m
}

// album admits an album with a cover to Unlisted music, and gives its
// row release unless that is empty. seed tells its audio from another's.
func (m *moving) album(t *testing.T, seed uint64, release string) (sub, album id.ID) {
	t.Helper()
	cover, _ := keptPicture(t, 40)
	sub = m.admittedWith(t, m.shelf, m.mara, seed, cover)
	album = albumIDOf(t, m.admitFixture, sub)
	if release != "" {
		m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, release, album)
	}
	return sub, album
}

func (m *moving) move(t *testing.T, as identity.UserID, req ops.MoveAlbumRequest) error {
	t.Helper()
	_, err := m.in.Service().MoveAlbum(deadline(t), actorOf(as), req)
	return err
}

func (m *moving) mustMove(t *testing.T, album, to id.ID) {
	t.Helper()
	if err := m.move(t, m.june, ops.MoveAlbumRequest{AlbumID: album, CollectionID: to}); err != nil {
		t.Fatalf("MoveAlbum: %v", err)
	}
}

// inMain moves another album, of the same artist and title, to the
// Library.
func (m *moving) inMain(t *testing.T) id.ID {
	t.Helper()
	_, album := m.album(t, 20, otherRelease)
	m.mustMove(t, album, m.main)
	m.pass(t)
	return album
}

// report opens a report by Mara on album.
func (m *moving) report(t *testing.T, album id.ID) id.ID {
	t.Helper()
	var report id.ID
	if err := m.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		var err error
		report, err = queue.OpenReport(ctx, tx, queue.Report{User: m.mara, Album: album, Kind: "other", Note: "Wrong shelf."}, 20)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return report
}

// collectionRoot is the directory of collection coll.
func (m *moving) collectionRoot(t *testing.T, coll id.ID) string {
	t.Helper()
	return filepath.Join(m.library, string(readCollection(t, m.h, coll).root))
}

// assertAt checks that sub's album lies whole at Portishead/Dummy in coll
// and nowhere else in the library: its row, its tracks' rows, each file
// by its hash in want, and the record of each uploaded file.
func (m *moving) assertAt(t *testing.T, sub, coll id.ID, want map[string]string) {
	t.Helper()
	const dir = "Portishead/Dummy"
	place := filepath.Join(m.collectionRoot(t, coll), filepath.FromSlash(dir))
	if got, whole := fileSums(t, m.library), m.inLibrary(t, place, want); !maps.Equal(got, whole) {
		t.Fatalf("the library holds %v, want %v", got, whole)
	}
	var in id.ID
	var rel []byte
	if err := m.h.QueryRow(deadline(t), `SELECT collection_id, rel_dir FROM albums WHERE submission_id = ?`, sub).Scan(&in, &rel); err != nil {
		t.Fatal(err)
	}
	if in != coll || string(rel) != dir {
		t.Errorf("the album's row names %s in %s, want %s in %s", rel, in, dir, coll)
	}
	var tracks int
	if err := m.h.QueryRow(deadline(t), `SELECT count(*) FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE a.submission_id = ? AND t.collection_id = ? AND t.rel_path IN (?, ?)`,
		sub, coll, []byte(dir+"/01 Mysterons.flac"), []byte(dir+"/02 Sour Times.flac")).Scan(&tracks); err != nil {
		t.Fatal(err)
	}
	if tracks != 2 {
		t.Errorf("%d track rows name the moved files, want both", tracks)
	}
	assertBuiltRecorded(t, m.admitFixture, sub, place, want)
}

// TestMoveAlbum: an admin with a recent sign-in moves an album between
// the Library and Unlisted music, whole and under the same ids, and each
// refusal writes nothing. Fixture state for each: Mara's two-track album
// with a scan and a cover, admitted to Unlisted music, changed as the
// case says.
//
// Mutation: library-without-release, the Library takes an album with no
// release.
// Mutation: busy-unchecked, a move doesn't look for an unfinished repair.
func TestMoveAlbum(t *testing.T) {
	for _, tc := range []struct {
		name string
		// request changes the fixture and returns what is asked of it: with
		// no change, album to the Library.
		request func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest
		// release is the album's own.
		release  string
		byMember bool
		code     ops.Code
		detail   ops.Detail
	}{
		{name: "an album nobody has", release: dummyRelease, code: "not_found", detail: "album_gone",
			request: func(_ *testing.T, m *moving, _ id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: id.New(), CollectionID: m.main}
			}},
		{name: "an album the admin can't see", release: dummyRelease, code: "not_found", detail: "album_gone",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				m.exec(t, `UPDATE collections SET visibility = 'private', user_id = ? WHERE id = ?`, m.mara, m.unlisted)
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "a collection nobody has", release: dummyRelease, code: "not_found",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: id.New()}
			}},
		{name: "a collection of no route", release: dummyRelease, code: "not_found",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: seedAcceptedCollection(t, m.h, m.june)}
			}},
		{name: "a report nobody opened", release: dummyRelease, code: "not_found",
			request: func(_ *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main, ReportID: new(id.New())}
			}},
		{name: "a closed report", release: dummyRelease, code: "not_found",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				report := m.report(t, album)
				if err := m.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
					return queue.CloseReport(ctx, tx, report, m.june, queue.ReportDismissed, "", 30)
				}); err != nil {
					t.Fatal(err)
				}
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main, ReportID: &report}
			}},
		{name: "a report on another album", release: dummyRelease, code: "not_found",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				_, other := m.album(t, 20, "")
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main, ReportID: new(m.report(t, other))}
			}},
		{name: "a second move while the first waits", release: dummyRelease, code: "conflict", detail: "album_busy",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				m.mustMove(t, album, m.main)
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "a cover repair waits", release: dummyRelease, code: "conflict", detail: "album_busy",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				m.exec(t, `INSERT INTO album_repairs (id, album_id, kind, cover_hash, state, requested_at, at)
					VALUES (?, ?, 'cover', ?, 'waiting', 1, 1)`, id.New(), album, bytes.Repeat([]byte{1}, 32))
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "no release for the Library", code: "invalid_request", detail: "needs_release",
			request: func(_ *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "the Library holds the release", release: dummyRelease, code: "conflict", detail: "release_held",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				other := m.inMain(t)
				m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, dummyRelease, other)
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "the Library holds the audio", release: dummyRelease, code: "conflict", detail: "release_held",
			request: func(t *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				other := m.inMain(t)
				m.exec(t, `UPDATE albums SET album_key = (SELECT album_key FROM albums WHERE id = ?) WHERE id = ?`, other, album)
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "the album's own collection", release: dummyRelease, code: "invalid_request",
			request: func(_ *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.unlisted}
			}},
		{name: "a separate track", code: "invalid_request",
			request: func(t *testing.T, m *moving, _ id.ID) ops.MoveAlbumRequest {
				c := m.acceptedTracks(t, m.mara, []string{"Roads"}, cdTrack(40, 1).encode(t))
				m.admitAll(t)
				return ops.MoveAlbumRequest{AlbumID: albumIDOf(t, m.admitFixture, c.id), CollectionID: m.main}
			}},
		{name: "a session past the window", release: dummyRelease, code: "reauthentication_required",
			request: func(_ *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				m.stale = true
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
		{name: "a member who is no admin", release: dummyRelease, byMember: true, code: "forbidden",
			request: func(_ *testing.T, m *moving, album id.ID) ops.MoveAlbumRequest {
				return ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t)
			_, album := m.album(t, 1, tc.release)
			req := tc.request(t, m, album)
			as := m.june
			if tc.byMember {
				as = m.mara
			}
			tables := []string{"album_repairs", "albums", "tracks", "queue_items", "submissions", "submission_files"}
			before := map[string][]string{}
			for _, table := range tables {
				before[table] = rowsOf(t, m.h, table)
			}
			poked(m.in.subs.admitWake)

			err := m.move(t, as, req)
			if err == nil {
				t.Fatal("the move was taken, want a refusal")
			}
			if e := opsError(t, err); e.Code != tc.code || e.Detail != tc.detail {
				t.Errorf("refusal = %s %q (%s), want %s %q", e.Code, e.Detail, e.Reason, tc.code, tc.detail)
			}
			for _, table := range tables {
				if got := rowsOf(t, m.h, table); !slices.Equal(got, before[table]) {
					t.Errorf("the refusal changed %s:\n%q\nfrom\n%q", table, got, before[table])
				}
			}
			if poked(m.in.subs.admitWake) {
				t.Error("the refusal poked the admitter")
			}
		})
	}

	t.Run("from Unlisted music to the Library and back", func(t *testing.T) {
		m := newMoving(t)
		sub, album := m.album(t, 1, dummyRelease)
		sums := fileSums(t, m.albumDir(t, sub))
		if len(sums) != 4 {
			t.Fatalf("the album holds %v, want two tracks, a scan, and a cover", sums)
		}
		m.assertAt(t, sub, m.unlisted, sums)
		m.exec(t, `INSERT INTO stars (id, user_id, track_id, starred_at)
			SELECT ?, ?, id, 1 FROM tracks WHERE album_id = ? AND track = 1`, id.New(), m.mara, album)
		m.exec(t, `INSERT INTO album_notes (album_id, user_id, body, updated_at) VALUES (?, ?, 'The first pressing.', 1)`,
			album, m.mara)
		stars, notes := rowsOf(t, m.h, "stars"), rowsOf(t, m.h, "album_notes")
		if len(stars) != 1 || len(notes) != 1 {
			t.Fatalf("fixture has %d stars and %d notes, want one of each", len(stars), len(notes))
		}
		ids := idsOf(t, m.admitFixture)
		cover := coverHash(t, m.h, sub)

		for _, to := range []id.ID{m.main, m.unlisted} {
			poked(m.in.subs.admitWake)
			m.mustMove(t, album, to)
			if !poked(m.in.subs.admitWake) {
				t.Error("the move didn't poke the admitter")
			}
			m.pass(t)
			m.assertAt(t, sub, to, sums)
			if got := rowsOf(t, m.h, "stars"); !slices.Equal(got, stars) {
				t.Errorf("stars = %q after the move, want %q", got, stars)
			}
			if got := rowsOf(t, m.h, "album_notes"); !slices.Equal(got, notes) {
				t.Errorf("album notes = %q after the move, want %q", got, notes)
			}
			if got := idsOf(t, m.admitFixture); !slices.Equal(got, ids) {
				t.Errorf("album and track ids = %q after the move, want %q", got, ids)
			}
			if got := coverHash(t, m.h, sub); !bytes.Equal(got, cover) {
				t.Errorf("cover hash = %x after the move, want %x", got, cover)
			}
			if t.Failed() {
				t.FailNow()
			}
		}
		assertRepairs(t, m.admitFixture, sub, repairLine("move", "done", nil), repairLine("move", "done", nil))
		m.pass(t)
		m.assertNoRepairFiles(t)
	})
}

// TestFixKeepsReportOpen: a move sent from a report carries the report on
// its repair, and only an admin closes the report. Fixture state: Mara's
// open report on an album of Unlisted music that has a release.
//
// Mutation: fix-closes-report, the end of a repair closes its report.
func TestFixKeepsReportOpen(t *testing.T) {
	m := newMoving(t)
	sub, album := m.album(t, 1, dummyRelease)
	report := m.report(t, album)
	before := rowsOf(t, m.h, "queue_items")
	if len(before) != 1 {
		t.Fatalf("fixture has %d queue items, want the report", len(before))
	}

	if err := m.move(t, m.june, ops.MoveAlbumRequest{AlbumID: album, CollectionID: m.main, ReportID: &report}); err != nil {
		t.Fatalf("MoveAlbum: %v", err)
	}
	m.pass(t)
	assertRepairs(t, m.admitFixture, sub, repairLine("move", "done", nil))

	var kept, by id.ID
	if err := m.h.QueryRow(deadline(t), `SELECT report_id, requested_by FROM album_repairs`).Scan(&kept, &by); err != nil {
		t.Fatal(err)
	}
	if kept != report || by != id.ID(m.june) {
		t.Errorf("the repair names report %s and admin %s, want %s and June, %s", kept, by, report, m.june)
	}
	if got := rowsOf(t, m.h, "queue_items"); !slices.Equal(got, before) {
		t.Errorf("queue_items = %q after the move, want %q", got, before)
	}
	var open bool
	if err := m.h.QueryRow(deadline(t), `SELECT closed_at IS NULL FROM queue_items WHERE id = ?`, report).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if !open {
		t.Error("the report is closed after the move, want it open")
	}
}

// TestMoveBesideAnother: a move into a collection that has another album
// of the same artist and title puts the album beside it. Fixture state:
// two albums at Portishead/Dummy, one in each collection, whose tracks
// therefore share their paths. The one that moves has no cover.
func TestMoveBesideAnother(t *testing.T) {
	m := newMoving(t)
	m.inMain(t)
	there := fileSums(t, m.library)

	sub := m.admittedWith(t, m.shelf, m.mara, 1, Cover{Walked: true})
	album := albumIDOf(t, m.admitFixture, sub)
	m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, dummyRelease, album)
	sums := fileSums(t, m.albumDir(t, sub))
	if _, ok := sums["cover.jpg"]; ok || len(sums) != 3 {
		t.Fatalf("the album holds %v, want two tracks and a scan", sums)
	}

	m.mustMove(t, album, m.main)
	m.pass(t)
	assertRepairs(t, m.admitFixture, sub, repairLine("move", "done", nil))
	dir := fmt.Sprintf("Portishead/Dummy [%x]", album[:4])
	want := m.inLibrary(t, filepath.Join(m.collectionRoot(t, m.main), filepath.FromSlash(dir)), sums)
	maps.Copy(want, there)
	if got := fileSums(t, m.library); !maps.Equal(got, want) {
		t.Errorf("the library holds %v, want %v", got, want)
	}
	var tracks int
	if err := m.h.QueryRow(deadline(t), `SELECT count(*) FROM tracks WHERE album_id = ? AND collection_id = ? AND rel_path IN (?, ?)`,
		album, m.main, []byte(dir+"/01 Mysterons.flac"), []byte(dir+"/02 Sour Times.flac")).Scan(&tracks); err != nil {
		t.Fatal(err)
	}
	if tracks != 2 {
		t.Errorf("%d track rows name the moved files, want both", tracks)
	}
}

// TestMoveRefusedInPlace: a move whose files can't go leaves the album
// where it was, whole, and closes refused. Fixture state: an album of
// Unlisted music whose move to the Library waits, and another in the
// Library.
func TestMoveRefusedInPlace(t *testing.T) {
	broken := errors.New("the disk is away")
	for _, tc := range []struct {
		name string
		// prepare changes the fixture once the move waits.
		prepare func(t *testing.T, m *moving, rival id.ID)
		rename  renameFunc
	}{
		{"the album can't move out", nil, failRenames(broken, 1)},
		{"the build can't move in", nil, failRenames(broken, 2)},
		{"the collection gained the release", func(t *testing.T, m *moving, rival id.ID) {
			m.gainRelease(t, rival)
		}, fsys.RenameNoReplace},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t)
			rival := m.rival(t)
			sub, album := m.album(t, 1, dummyRelease)
			sums := fileSums(t, m.albumDir(t, sub))
			m.mustMove(t, album, m.main)
			if tc.prepare != nil {
				tc.prepare(t, m, rival)
			}
			m.in.repairPass(deadline(t), tc.rename)
			assertRepairs(t, m.admitFixture, sub, repairLine("move", "refused", nil))
			m.assertAt(t, sub, m.unlisted, sums)
			m.assertNoRepairFiles(t)
		})
	}
}

// rival puts another album's row in the Library, with no file or track,
// for a case to give the release of the one that moves there, as an
// upload admitted meanwhile has it.
func (m *moving) rival(t *testing.T) id.ID {
	t.Helper()
	album := m.inMain(t)
	m.exec(t, `DELETE FROM tracks WHERE album_id = ?`, album)
	m.exec(t, `UPDATE albums SET rel_dir = ? WHERE id = ?`, []byte("Portishead/Dummy (1994)"), album)
	removeAll(t, filepath.Join(m.collectionRoot(t, m.main), "Portishead"))
	return album
}

func (m *moving) gainRelease(t *testing.T, rival id.ID) {
	t.Helper()
	m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, dummyRelease, rival)
}

// TestMoveCutShort: a move the server's stop cut short leaves one whole
// copy of the album, in the collection its row names. Fixture state: the
// build of a move from Unlisted music to the Library, its entry open,
// and the directories where the case puts them.
func TestMoveCutShort(t *testing.T) {
	type cut struct {
		from, old, build, final string
		rival                   id.ID
	}
	for _, tc := range []struct {
		name string
		cut  func(t *testing.T, m *moving, c cut)
		// moved is set when the album ends in the Library.
		moved bool
		// taken is set when the rival's files lie at the move's place.
		taken bool
	}{
		{"before a rename", func(*testing.T, *moving, cut) {}, true, false},
		{"between the renames", func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
		}, true, false},
		{"after both renames", func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
		}, true, false},
		{"with its build lost", func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			removeAll(t, c.build)
		}, false, false},
		// Dropping a stopped album of the artist's removes the directory the
		// move took this one from.
		{"with the artist's old directory gone", func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			if err := os.Remove(filepath.Dir(c.from)); err != nil {
				t.Fatal(err)
			}
		}, true, false},
		{"with the artist's old directory gone and its build lost", func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			removeAll(t, c.build)
			if err := os.Remove(filepath.Dir(c.from)); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		{"with a track of its build damaged", func(t *testing.T, m *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
			m.damage(t, c.final)
		}, false, false},
		{"with the release in the Library since", func(t *testing.T, m *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
			m.gainRelease(t, c.rival)
		}, false, false},
		{"with its build lost and another album in its place", func(t *testing.T, m *moving, c cut) {
			rename(t, c.from, c.old)
			removeAll(t, c.build)
			m.exec(t, `UPDATE albums SET rel_dir = ? WHERE id = ?`, []byte("Portishead/Dummy"), c.rival)
			if err := os.MkdirAll(c.final, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(c.final, "01 Mysterons.flac"), []byte("the rival's audio"), 0o640); err != nil {
				t.Fatal(err)
			}
		}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t)
			rival := m.rival(t)
			sub, album := m.album(t, 1, dummyRelease)
			c := cut{rival: rival, from: m.albumDir(t, sub), final: filepath.Join(m.collectionRoot(t, m.main), "Portishead", "Dummy")}
			sums := fileSums(t, c.from)
			m.mustMove(t, album, m.main)
			r, ok, err := catalog.NextRepair(deadline(t), m.h)
			if err != nil || !ok {
				t.Fatalf("next repair = %v, %v, want the move", ok, err)
			}
			lib, err := os.OpenRoot(m.library)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = lib.Close() }()
			if _, err := m.in.buildRepair(deadline(t), lib, r); err != nil {
				t.Fatalf("build the move: %v", err)
			}
			staged := m.path(filepath.Join("repair", r.ID.String()))
			c.old, c.build = filepath.Join(staged, "old"), filepath.Join(staged, "new")
			tc.cut(t, m, c)

			m.pass(t)
			if tc.taken {
				got, err := os.ReadFile(filepath.Join(c.final, "01 Mysterons.flac"))
				if err != nil || string(got) != "the rival's audio" {
					t.Fatalf("the other album's file = %q, %v, want it untouched", got, err)
				}
				removeAll(t, filepath.Dir(c.final))
			}
			if tc.moved {
				assertRepairs(t, m.admitFixture, sub, repairLine("move", "done", nil))
				m.assertAt(t, sub, m.main, sums)
			} else {
				assertRepairs(t, m.admitFixture, sub, repairLine("move", "refused", nil))
				m.assertAt(t, sub, m.unlisted, sums)
			}
			m.pass(t)
			m.assertNoRepairFiles(t)
		})
	}
}
