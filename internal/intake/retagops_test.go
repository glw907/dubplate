package intake

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

const (
	superApe       = "5f1c1a1e-2b0d-4c55-9f43-7a3b6a0e6c11"
	superApeThree  = "5f1c1a1e-2b0d-4c55-9f43-7a3b6a0e6c33"
	superApeArtist = "Lee “Scratch” Perry & The Upsetters"
	superApeDir    = "Lee “Scratch” Perry & The Upsetters/Super Ape"
)

// serveSuperApe points m at a MusicBrainz holding Super Ape as a release
// of these titles, and as another of three tracks.
func (m *moving) serveSuperApe(t *testing.T, titles ...string) *mbFake {
	t.Helper()
	fake := newMBFake(t, &mbFake{releases: map[string]string{
		superApe:      datedRelease(superApe, superApeArtist, "Super Ape", 372, titles...),
		superApeThree: datedRelease(superApeThree, superApeArtist, "Super Ape", 372, "Zion's Blood", "Croaking Lizard", "Black Vest"),
	}})
	m.serveFrom(t, fake)
	return fake
}

func (m *moving) change(t *testing.T, as identity.UserID, req ops.ChangeReleaseRequest) error {
	t.Helper()
	_, err := m.in.Service().ChangeRelease(deadline(t), actorOf(as), req)
	return err
}

// mustChange gives album Super Ape, as June.
func (m *moving) mustChange(t *testing.T, album id.ID) {
	t.Helper()
	if err := m.change(t, m.june, ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}); err != nil {
		t.Fatalf("ChangeRelease: %v", err)
	}
}

// assertComments checks that the FLAC file at path holds each of want as
// a whole comment, its length counted here.
func assertComments(t *testing.T, path string, want ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range want {
		if !bytes.Contains(data, append(binary.LittleEndian.AppendUint32(nil, uint32(len(c))), c...)) {
			t.Errorf("%s has no comment %q", filepath.Base(path), c)
		}
	}
}

// names lists the files under dir, each by its path below it.
func names(t *testing.T, dir string) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(fileSums(t, dir)))
}

// found searches the library as June and returns the ids of the albums
// and the songs text finds.
func (m *moving) found(t *testing.T, text string) (albums, songs []id.ID) {
	t.Helper()
	viewer, err := catalog.ViewerOf(deadline(t), m.h, m.june)
	if err != nil {
		t.Fatal(err)
	}
	page := catalog.Page{Count: 10}
	res, err := catalog.Search(deadline(t), m.h, viewer, catalog.SearchQuery{Text: text, Artists: page, Albums: page, Songs: page})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range res.Albums {
		albums = append(albums, a.ID)
	}
	for _, s := range res.Songs {
		songs = append(songs, s.ID)
	}
	return albums, songs
}

// trackIDs lists album's tracks in order.
func (m *moving) trackIDs(t *testing.T, album id.ID) []id.ID {
	t.Helper()
	ids, err := store.QueryAll(deadline(t), m.h, func(rows *sql.Rows) (id.ID, error) {
		var i id.ID
		return i, rows.Scan(&i)
	}, `SELECT id FROM tracks WHERE album_id = ? ORDER BY disc, track`, album)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// TestChangeRelease: an admin with a recent sign-in gives an album
// another release. Each refusal writes nothing, and the repair rewrites
// the files, the rows, and the search index under the same ids. Fixture
// state for each: Mara's two-track album with a scan and a cover,
// Portishead's Dummy, admitted to Unlisted music, and a MusicBrainz that
// holds Super Ape in two tracks and in three.
//
// Mutation: search-stale, the album keeps its old title in its row.
// Mutation: rows-reinserted, the repair deletes each track's row and
// inserts another.
// Mutation: place-counts-itself, an album's own directory counts as
// taken when it is placed.
func TestChangeRelease(t *testing.T) {
	for _, tc := range []struct {
		name string
		// request changes the fixture and returns what is asked of it.
		request  func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest
		byMember bool
		code     ops.Code
		detail   ops.Detail
		reason   string
	}{
		{name: "no release link", code: "invalid_request", detail: "not_a_release_link",
			reason: "release must be a MusicBrainz release id or a link to a release",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: album, Release: "Super Ape"}
			}},
		{name: "a release MusicBrainz lacks", code: "invalid_request", detail: "no_such_release",
			reason: "MusicBrainz has no release with that id",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: album, Release: unknownRelease}
			}},
		{name: "MusicBrainz is down", code: "unavailable", detail: "musicbrainz_unreachable",
			reason: "MusicBrainz did not answer; try again",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				m.serveFrom(t, newMBFake(t, &mbFake{status: 503}))
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
		{name: "a release of three tracks", code: "invalid_request",
			reason: "that release has 3 tracks, and the album has 2",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApeThree}
			}},
		{name: "a release another album has", code: "conflict", detail: "release_held",
			reason: "the library already has that release",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				m.album(t, 20, superApe)
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
		{name: "an album nobody has", code: "not_found", detail: "album_gone",
			reason: "no album you can see has that album_id",
			request: func(_ *testing.T, _ *moving, _ id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: id.New(), Release: superApe}
			}},
		{name: "an album the admin can't see", code: "not_found", detail: "album_gone",
			reason: "no album you can see has that album_id",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				m.exec(t, `UPDATE collections SET visibility = 'private', user_id = ? WHERE id = ?`, m.mara, m.unlisted)
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
		{name: "a report nobody opened", code: "not_found", reason: "no open report on this album has that report_id",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe, ReportID: new(id.New())}
			}},
		{name: "a closed report", code: "not_found", reason: "no open report on this album has that report_id",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				report := m.report(t, album)
				if err := m.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
					return queue.CloseReport(ctx, tx, report, m.june, queue.ReportDismissed, "", 30)
				}); err != nil {
					t.Fatal(err)
				}
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe, ReportID: &report}
			}},
		{name: "a report on another album", code: "not_found", reason: "no open report on this album has that report_id",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				_, other := m.album(t, 20, "")
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe, ReportID: new(m.report(t, other))}
			}},
		{name: "a second change while the first waits", code: "conflict", detail: "album_busy",
			reason: "another change to this album is unfinished",
			request: func(t *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				m.mustChange(t, album)
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
		{name: "a separate track", code: "invalid_request", reason: "a separate track can't take a release",
			request: func(t *testing.T, m *moving, _ id.ID) ops.ChangeReleaseRequest {
				c := m.acceptedTracks(t, m.mara, []string{"Roads"}, cdTrack(40, 1).encode(t))
				m.admitAll(t)
				return ops.ChangeReleaseRequest{AlbumID: albumIDOf(t, m.admitFixture, c.id), Release: superApe}
			}},
		{name: "a session past the window", code: "reauthentication_required", reason: "sign in again",
			request: func(_ *testing.T, m *moving, album id.ID) ops.ChangeReleaseRequest {
				m.stale = true
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
		{name: "a member who is no admin", byMember: true, code: "forbidden",
			reason: "only an admin can change an album's release",
			request: func(_ *testing.T, _ *moving, album id.ID) ops.ChangeReleaseRequest {
				return ops.ChangeReleaseRequest{AlbumID: album, Release: superApe}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t)
			m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
			_, album := m.album(t, 1, dummyRelease)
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
			e := opsError(t, m.change(t, as, req))
			if e.Code != tc.code || e.Detail != tc.detail || e.Reason != tc.reason {
				t.Errorf("error = %q %q %q, want %q %q %q", e.Code, e.Detail, e.Reason, tc.code, tc.detail, tc.reason)
			}
			if strings.HasPrefix(tc.reason, "that release has 3") && (e.Tracks == nil || *e.Tracks != ops.TrackCounts{Release: 3, Upload: 2}) {
				t.Errorf("track counts = %+v, want 3 and 2", e.Tracks)
			}
			for _, table := range tables {
				if got := rowsOf(t, m.h, table); !slices.Equal(got, before[table]) {
					t.Errorf("%s holds %q after the refusal, want %q", table, got, before[table])
				}
			}
			if poked(m.in.subs.admitWake) {
				t.Error("a refusal woke the admitter")
			}
		})
	}

	t.Run("a new release", func(t *testing.T) {
		m := newMoving(t)
		m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
		sub, album := m.album(t, 1, dummyRelease)
		tracks := m.trackIDs(t, album)
		before := plantMemberState(t, m.admitFixture, m.mara, album, tracks[0])
		report := m.report(t, album)
		poked(m.in.subs.admitWake)
		if err := m.change(t, m.june, ops.ChangeReleaseRequest{AlbumID: album, ReportID: &report,
			Release: "https://musicbrainz.org/release/" + superApe}); err != nil {
			t.Fatalf("ChangeRelease: %v", err)
		}
		if !poked(m.in.subs.admitWake) {
			t.Error("the change didn't wake the admitter")
		}
		var by, reported id.ID
		if err := m.h.QueryRow(deadline(t), `SELECT requested_by, report_id FROM album_repairs WHERE kind = 'release' AND state = 'waiting'`).
			Scan(&by, &reported); err != nil {
			t.Fatal(err)
		}
		if by != id.ID(m.june) || reported != report {
			t.Errorf("the repair names %s and report %s, want June and %s", by, reported, report)
		}
		m.pass(t)

		root := m.collectionRoot(t, m.unlisted)
		assertRepairState(t, m, album, "release done")
		if got, want := names(t, root), []string{
			superApeDir + "/01 Zion's Blood.flac", superApeDir + "/02 Croaking Lizard.flac",
			superApeDir + "/Artwork/folder.jpg", superApeDir + "/cover.jpg",
		}; !slices.Equal(got, want) {
			t.Fatalf("the collection holds %q, want %q", got, want)
		}
		dir := filepath.Join(root, filepath.FromSlash(superApeDir))
		assertComments(t, filepath.Join(dir, "01 Zion's Blood.flac"),
			"TITLE=Zion's Blood", "ARTIST="+superApeArtist, "ALBUM=Super Ape", "TRACKNUMBER=1",
			"MUSICBRAINZ_RELEASETRACKID=track-1", "MUSICBRAINZ_ALBUMID="+superApe)
		assertComments(t, filepath.Join(dir, "02 Croaking Lizard.flac"), "TITLE=Croaking Lizard", "TRACKNUMBER=2")

		var title, artist, release, relDir string
		var year int
		if err := m.h.QueryRow(deadline(t), `SELECT title, artist, year, mb_release_id, CAST(rel_dir AS TEXT) FROM albums WHERE id = ?`, album).
			Scan(&title, &artist, &year, &release, &relDir); err != nil {
			t.Fatal(err)
		}
		if title != "Super Ape" || artist != superApeArtist || year != 1975 || release != superApe || relDir != superApeDir {
			t.Errorf("the album's row = %q by %q, %d, release %s, at %q", title, artist, year, release, relDir)
		}
		for table, column := range map[string]string{"album_artists": "album_id", "track_artists": "track_id"} {
			var n int
			if err := m.h.QueryRow(deadline(t), `SELECT count(*) FROM `+table+` c JOIN artists a ON a.id = c.artist_id
				WHERE a.name = ? AND c.`+column+` IN (?, ?)`, superApeArtist, album, tracks[0]).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("%s credits the new artist %d times, want once", table, n)
			}
		}
		if got := m.trackIDs(t, album); !slices.Equal(got, tracks) {
			t.Errorf("track ids = %v, want %v", got, tracks)
		}
		assertMemberState(t, m.admitFixture, before)
		assertBuiltRecorded(t, m.admitFixture, sub, dir, fileSums(t, dir))

		if albums, _ := m.found(t, "Super Ape"); !slices.Equal(albums, []id.ID{album}) {
			t.Errorf("a search for the new title finds %v, want the album", albums)
		}
		if _, songs := m.found(t, "Croaking"); !slices.Equal(songs, tracks[1:]) {
			t.Errorf("a search for a new track finds %v, want %v", songs, tracks[1:])
		}
		for _, old := range []string{"Dummy", "Mysterons"} {
			if albums, songs := m.found(t, old); len(albums)+len(songs) != 0 {
				t.Errorf("a search for %s still finds %v and %v", old, albums, songs)
			}
		}
		m.assertNoRepairFiles(t)
	})

	t.Run("the release it has", func(t *testing.T) {
		m := newMoving(t)
		m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
		_, album := m.album(t, 1, "")
		m.mustChange(t, album)
		m.pass(t)
		fake := m.serveSuperApe(t, "Zion's Blood", "Curly Dub")
		m.mustChange(t, album)
		asked := len(fake.requests())
		m.pass(t)
		assertRepairState(t, m, album, "release done", "release done")
		if got, want := names(t, m.collectionRoot(t, m.unlisted)), []string{
			superApeDir + "/01 Zion's Blood.flac", superApeDir + "/02 Curly Dub.flac",
			superApeDir + "/Artwork/folder.jpg", superApeDir + "/cover.jpg",
		}; !slices.Equal(got, want) {
			t.Fatalf("the collection holds %q, want %q", got, want)
		}
		assertComments(t, filepath.Join(m.collectionRoot(t, m.unlisted), filepath.FromSlash(superApeDir), "02 Curly Dub.flac"), "TITLE=Curly Dub")
		if got := len(fake.requests()); got != asked {
			t.Errorf("the repair sent MusicBrainz %d requests, want none", got-asked)
		}
	})
}

// assertRepairState checks album's repairs, oldest first, each as its
// kind and its state.
func assertRepairState(t *testing.T, m *moving, album id.ID, want ...string) {
	t.Helper()
	got, err := store.QueryAll(deadline(t), m.h, func(rows *sql.Rows) (string, error) {
		var line string
		return line, rows.Scan(&line)
	}, `SELECT kind || ' ' || state FROM album_repairs WHERE album_id = ? ORDER BY requested_at, rowid`, album)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the album's repairs = %q, want %q", got, want)
	}
}

// releaseShelf stands in for the pictures store, which this package
// can't import: a cover belongs to a release, and a release the fill has
// not listed has none.
type releaseShelf struct {
	mu     sync.Mutex
	covers map[string]Cover
}

func (s *releaseShelf) read(_ context.Context, _ id.ID, release string) (Cover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.covers[release], nil
}

// fill gives each release the fill would walk a row, of the cover walk
// answers.
func (s *releaseShelf) fill(t *testing.T, m *moving, walk func(release string) Cover) {
	t.Helper()
	want := func(_ id.ID, release string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return !s.covers[release].Walked
	}
	albums, err := AcceptedAlbums(deadline(t), m.h, m.in.cfg.Staging, want)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := ReleaseRepairAlbums(deadline(t), m.h, m.in.cfg.Staging, want)
	if err != nil {
		t.Fatal(err)
	}
	albums = append(albums, changed...)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range albums {
		s.covers[a.ReleaseID] = walk(a.ReleaseID)
	}
}

// TestReleaseRepairCover: an album given another release takes that
// release's cover. Fixture state for each: Mara's two-track album,
// admitted with its old release's cover, and a change to Super Ape
// waiting, whose cover no walk has looked for.
//
// Mutation: old-release-cover, the repair embeds the cover the store
// keeps for the album's old release.
func TestReleaseRepairCover(t *testing.T) {
	waiting := func(t *testing.T) (m *moving, shelf *releaseShelf, sub, album id.ID, old, next Cover) {
		t.Helper()
		m = newMoving(t)
		m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
		sub, album = m.album(t, 1, dummyRelease)
		m.exec(t, `UPDATE submissions SET mb_release_id = ? WHERE id = ?`, dummyRelease, sub)
		old, _ = keptPicture(t, 40)
		next, _ = keptPicture(t, 200)
		shelf = &releaseShelf{covers: map[string]Cover{dummyRelease: old}}
		m.in.cfg.Cover = shelf.read
		m.mustChange(t, album)
		return m, shelf, sub, album, old, next
	}
	dirOf := func(t *testing.T, m *moving) string {
		return filepath.Join(m.collectionRoot(t, m.unlisted), filepath.FromSlash(superApeDir))
	}
	assertCover := func(t *testing.T, m *moving, sub id.ID, want Cover) {
		t.Helper()
		m.assertCover(t, sub, want.Hash, "01 Zion's Blood.flac", "02 Croaking Lizard.flac")
	}

	t.Run("walked within the wait", func(t *testing.T) {
		m, shelf, sub, album, _, next := waiting(t)
		m.pass(t)
		assertRepairState(t, m, album, "release waiting")
		shelf.fill(t, m, func(release string) Cover {
			if release != superApe {
				t.Errorf("the fill walks %s, want the new release", release)
			}
			return next
		})
		if !shelf.covers[superApe].Walked {
			t.Fatal("the fill gave the new release no cover row")
		}
		m.pass(t)
		assertRepairState(t, m, album, "release done")
		assertCover(t, m, sub, next)
	})

	t.Run("walked and none found", func(t *testing.T) {
		m, shelf, _, album, _, _ := waiting(t)
		shelf.fill(t, m, func(string) Cover { return Cover{Walked: true} })
		m.pass(t)
		assertRepairState(t, m, album, "release done")
		if got, want := names(t, dirOf(t, m)), []string{"01 Zion's Blood.flac", "02 Croaking Lizard.flac", "Artwork/folder.jpg"}; !slices.Equal(got, want) {
			t.Errorf("the album holds %q, want %q", got, want)
		}
		if pics := filePictures(t, filepath.Join(dirOf(t, m), "01 Zion's Blood.flac")); len(pics) != 0 {
			t.Errorf("track 1 carries %d pictures, want none", len(pics))
		}
	})

	t.Run("walked later", func(t *testing.T) {
		m, shelf, sub, album, _, next := waiting(t)
		m.clock.advance(2*time.Minute + time.Second)
		m.pass(t)
		assertRepairState(t, m, album, "release done")
		if strings.Contains(strings.Join(names(t, dirOf(t, m)), " "), "cover.jpg") {
			t.Error("the album still has its old release's cover.jpg")
		}
		shelf.fill(t, m, func(string) Cover { return next })
		if !shelf.covers[superApe].Walked {
			t.Fatal("the fill gave the new release no cover row once the repair was done")
		}
		m.pass(t)
		assertRepairState(t, m, album, "release done", "cover done")
		assertCover(t, m, sub, next)
	})

	t.Run("another repair goes ahead", func(t *testing.T) {
		m, shelf, _, album, old, _ := waiting(t)
		shelf.covers[""] = old // the other upload names no release
		_, other := m.album(t, 20, otherRelease)
		m.exec(t, `UPDATE album_repairs SET requested_at = requested_at - 1 WHERE album_id = ?`, album)
		m.mustMove(t, other, m.main)
		m.pass(t)
		assertRepairState(t, m, album, "release waiting")
		assertRepairState(t, m, other, "move done")
	})
}

// TestAcceptedNamesTheAlbumsRelease: the accepted listings name the
// release each album has now. Fixture state: an upload that named Dummy
// and one that named no release, each with an older finished change to
// one release, a newer one to Super Ape, and a refused one after both;
// and an upload no change touched.
//
// Mutation: the listings read the upload's match alone.
// Mutation: the older finished change wins.
func TestAcceptedNamesTheAlbumsRelease(t *testing.T) {
	m := newMoving(t)
	listed, listedAlbum := m.album(t, 1, dummyRelease)
	unlisted, unlistedAlbum := m.album(t, 20, "")
	untouched, _ := m.album(t, 40, otherRelease)
	m.exec(t, `UPDATE submissions SET mb_release_id = ? WHERE id = ?`, dummyRelease, listed)
	m.exec(t, `UPDATE submissions SET mb_release_id = ? WHERE id = ?`, otherRelease, untouched)
	candidate := func(release, artist string) string {
		return `{"release_id":"` + release + `","credits":{"barcode":"0123","artists":[{"id":"` + release + `","name":"` + artist + `"}]}}`
	}
	for _, album := range []id.ID{listedAlbum, unlistedAlbum} {
		for _, r := range []struct {
			candidate, state string
			at               int
		}{
			{candidate(superApe, "The Upsetters"), "done", 20},
			{candidate(otherRelease, "Nobody"), "done", 10},
			{candidate(otherRelease, "Nobody"), "refused", 30},
		} {
			m.exec(t, `INSERT INTO album_repairs (id, album_id, kind, release_candidate, state, requested_at, at)
				VALUES (?, ?, 'release', ?, ?, ?, ?)`, id.New(), album, r.candidate, r.state, r.at, r.at)
		}
	}
	all := func(id.ID) bool { return true }
	want := map[id.ID]string{listed: superApe, unlisted: superApe, untouched: otherRelease}

	albums, err := AcceptedAlbums(deadline(t), m.h, m.in.cfg.Staging, func(id.ID, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) != len(want) {
		t.Errorf("AcceptedAlbums() lists %d uploads, want each of the %d once", len(albums), len(want))
	}
	for _, a := range albums {
		if a.ReleaseID != want[a.Submission] {
			t.Errorf("AcceptedAlbums() gives %s release %q, want %q", a.Submission, a.ReleaseID, want[a.Submission])
		}
		if a.ReleaseID == superApe && a.Barcode != "0123" {
			t.Errorf("AcceptedAlbums() gives %s barcode %q, want the new release's 0123", a.Submission, a.Barcode)
		}
	}
	subs, err := AcceptedSubmissions(deadline(t), m.h, all)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != len(want) {
		t.Errorf("AcceptedSubmissions() lists %d uploads, want each of the %d once", len(subs), len(want))
	}
	for _, s := range subs {
		if s.ReleaseID != want[s.Submission] {
			t.Errorf("AcceptedSubmissions() gives %s release %q, want %q", s.Submission, s.ReleaseID, want[s.Submission])
		}
		if s.ReleaseID == superApe && (len(s.Credited) != 1 || s.Credited[0].Name != "The Upsetters") {
			t.Errorf("AcceptedSubmissions() credits %s to %v, want The Upsetters", s.Submission, s.Credited)
		}
	}
}

// TestReleaseRepairCutShort: a release repair the server's stop cut short
// leaves one whole copy of the album, as its rows name it. Fixture state:
// the build of a change to Super Ape, its entry open, and the directories
// where the case puts them.
func TestReleaseRepairCutShort(t *testing.T) {
	type cut struct {
		from, old, build, final string
		rival                   id.ID
	}
	for _, tc := range []struct {
		name string
		// bare is set when no cover was found for the new release.
		bare bool
		cut  func(t *testing.T, m *moving, c cut)
		done bool
	}{
		{"before a rename", false, func(*testing.T, *moving, cut) {}, true},
		{"between the renames", false, func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
		}, true},
		{"after both renames", false, func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
		}, true},
		{"after both renames, with no cover", true, func(t *testing.T, _ *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
		}, true},
		{"with the release taken since", false, func(t *testing.T, m *moving, c cut) {
			rename(t, c.from, c.old)
			rename(t, c.build, c.final)
			m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, superApe, c.rival)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMoving(t)
			m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
			_, rival := m.album(t, 20, otherRelease)
			sub, album := m.album(t, 1, dummyRelease)
			from := m.albumDir(t, sub)
			sums := fileSums(t, from)
			next, _ := keptPicture(t, 200)
			want := []string{"01 Zion's Blood.flac", "02 Croaking Lizard.flac", "Artwork/folder.jpg", "cover.jpg"}
			if tc.bare {
				next, want = Cover{Walked: true}, want[:3]
			}
			m.in.cfg.Cover = (&releaseShelf{covers: map[string]Cover{superApe: next}}).read
			m.mustChange(t, album)
			r, ok, err := catalog.NextRepair(deadline(t), m.h)
			if err != nil || !ok {
				t.Fatalf("next repair = %v, %v, want the change", ok, err)
			}
			lib, err := os.OpenRoot(m.library)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = lib.Close() }()
			if _, err := m.in.buildRepair(deadline(t), lib, r); err != nil {
				t.Fatalf("build the change: %v", err)
			}
			staged := m.path(filepath.Join("repair", r.ID.String()))
			c := cut{from: from, old: filepath.Join(staged, "old"), build: filepath.Join(staged, "new"), rival: rival,
				final: filepath.Join(m.collectionRoot(t, m.unlisted), filepath.FromSlash(superApeDir))}
			tc.cut(t, m, c)

			m.pass(t)
			m.pass(t)
			var title string
			var hash []byte
			if err := m.h.QueryRow(deadline(t), `SELECT title, cover_hash FROM albums WHERE id = ?`, album).Scan(&title, &hash); err != nil {
				t.Fatal(err)
			}
			if !tc.done {
				assertRepairState(t, m, album, "release refused")
				if title == "Super Ape" {
					t.Error("the album has the release another album holds")
				}
				if got := fileSums(t, from); !maps.Equal(got, sums) {
					t.Errorf("the album's files = %v, want them untouched", got)
				}
				m.assertNoRepairFiles(t)
				return
			}
			assertRepairState(t, m, album, "release done")
			if title != "Super Ape" || !bytes.Equal(hash, next.Hash) {
				t.Errorf("the album is %q with cover %x, want Super Ape with %x", title, hash, next.Hash)
			}
			if got := names(t, c.final); !slices.Equal(got, want) {
				t.Errorf("the album holds %q, want %q", got, want)
			}
			assertBuiltRecorded(t, m.admitFixture, sub, c.final, fileSums(t, c.final))
			m.assertNoRepairFiles(t)
		})
	}
}

// TestReleaseRepairTaken: a release another album took while the change
// waited is refused, and the album stays as it was.
func TestReleaseRepairTaken(t *testing.T) {
	m := newMoving(t)
	m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
	_, rival := m.album(t, 20, otherRelease)
	sub, album := m.album(t, 1, dummyRelease)
	dir := m.albumDir(t, sub)
	sums := fileSums(t, dir)
	m.mustChange(t, album)
	m.exec(t, `UPDATE albums SET mb_release_id = ? WHERE id = ?`, superApe, rival)
	m.pass(t)
	assertRepairState(t, m, album, "release refused")
	if got := fileSums(t, dir); !maps.Equal(got, sums) {
		t.Errorf("the album's files = %v, want them untouched", got)
	}
}

// TestReleaseRepairSwapsNames: a release whose names are the album's two
// file names, each on the other track, keeps every upload file's record
// on the file it came from. Fixture state: an album of Super
// Ape and a waiting change to the same release, its pairs swapped.
func TestReleaseRepairSwapsNames(t *testing.T) {
	m := newMoving(t)
	m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
	sub, album := m.album(t, 1, "")
	m.mustChange(t, album)
	m.pass(t)
	dir := m.albumDir(t, sub)
	recorded := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		if _, err := store.QueryAll(deadline(t), m.h, func(rows *sql.Rows) (struct{}, error) {
			var rel, built string
			err := rows.Scan(&rel, &built)
			out[rel] = filepath.Base(built)
			return struct{}{}, err
		}, `SELECT CAST(rel_path AS TEXT), CAST(built_path AS TEXT) FROM submission_files WHERE submission_id = ? AND role = 'audio'`, sub); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := recorded()
	m.mustChange(t, album)
	// The pairs are swapped as stored, as a check that paired the files
	// the other way round stores them.
	m.exec(t, `UPDATE album_repairs SET release_candidate = json_set(release_candidate,
		'$.pairs[0].track', json_extract(release_candidate, '$.pairs[1].track'),
		'$.pairs[1].track', json_extract(release_candidate, '$.pairs[0].track')) WHERE state = 'waiting'`)
	m.pass(t)
	assertRepairState(t, m, album, "release done", "release done")
	after := recorded()
	if len(before) != 2 {
		t.Fatalf("the upload's audio files = %v, want two", before)
	}
	for rel, was := range before {
		if after[rel] == was {
			t.Errorf("%s is recorded at %s still, want the other name", rel, was)
		}
	}
	assertBuiltRecorded(t, m.admitFixture, sub, dir, fileSums(t, dir))
}
