package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/store"
)

// openTestPictures opens a store in a fresh state directory with its
// pictures leaf, and the Store over both.
func openTestPictures(t *testing.T) (*Store, *store.Handle, string) {
	t.Helper()
	stateDir := t.TempDir()
	h, err := store.OpenServe(t.Context(), stateDir, store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := os.Mkdir(filepath.Join(stateDir, "pictures"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := Open(stateDir, h, func() time.Time { return time.UnixMicro(1_700_000_000_000_000) })
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return s, h, stateDir
}

func exec(t *testing.T, h *store.Handle, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// solid is a w x h JPEG of one color, so a stored picture's source can
// be told by its color alone.
func solid(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return encodeJPEG(t, img)
}

var (
	red    = color.RGBA{R: 220, A: 255}
	blue   = color.RGBA{B: 220, A: 255}
	green  = color.RGBA{G: 200, A: 255}
	yellow = color.RGBA{R: 230, G: 220, A: 255}
)

// fillFixture is a store, its staging directory, and two members, in
// which a test seeds submissions as intake leaves them.
type fillFixture struct {
	s          *Store
	h          *store.Handle
	stateDir   string
	staging    string
	collection id.ID
	a, b       id.ID
}

func newFillFixture(t *testing.T) *fillFixture {
	t.Helper()
	s, h, stateDir := openTestPictures(t)
	f := &fillFixture{s: s, h: h, stateDir: stateDir, staging: t.TempDir(), collection: id.New(), a: id.New(), b: id.New()}
	// The default plan asks the Cover Art Archive first; a fake one that
	// holds no cover leaves the files source to decide each test.
	useFakeHosts(t, http.NotFoundHandler())
	for i, m := range []id.ID{f.a, f.b} {
		exec(t, h, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, ?, 'Member', ?, 0, ?, ?)`, m, m.String()+"@example.invalid", m.String(), i, i)
	}
	exec(t, h, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'Library', ?, ?, 'group', 'server')`, f.collection, []byte("library"), f.a)
	if err := os.Mkdir(filepath.Join(f.staging, "tus"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// file is one kept file of a seeded submission and its staged bytes.
type file struct {
	rel  string
	role string
	data []byte
}

// album seeds an album submission sub by member in state st, accepted
// at acceptedAt, with files staged as tus uploads.
func (f *fillFixture) album(t *testing.T, sub, member id.ID, st, release string, acceptedAt int64, files ...file) {
	t.Helper()
	var mb any
	if release != "" {
		mb = release
	}
	exec(t, f.h, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		declared_bytes, reserved_bytes, mb_release_id, created_at, updated_at)
		VALUES (?, ?, ?, 'album', 'files', ?, 'own_recording', 1, 1, ?, 1, 1)`, sub, member, f.collection, st, mb)
	exec(t, f.h, `INSERT INTO submission_events (id, submission_id, seq, at, kind) VALUES (?, ?, 1, ?, ?)`,
		id.New(), sub, acceptedAt, st)
	for _, fl := range files {
		fid := id.New()
		exec(t, f.h, `INSERT INTO submission_files (id, submission_id, rel_path, size, role) VALUES (?, ?, ?, ?, ?)`,
			fid, sub, []byte(fl.rel), len(fl.data), fl.role)
		if err := os.WriteFile(filepath.Join(f.staging, "tus", fid.String()), fl.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// flacWith returns the fixture FLAC with pictures as its only PICTURE
// blocks.
func flacWith(t *testing.T, pictures ...tagio.Picture) []byte {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "track.flac"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "track.flac")
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := tagio.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if pictures == nil {
		pictures = []tagio.Picture{}
	}
	if err := tagio.Write(path, c.Tags(), pictures, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// coverRow is one covers row as the test reads it back.
type coverRow struct {
	release, state, source string
	unlisted, submission   []byte
	user                   []byte
	hash                   []byte
}

func (f *fillFixture) covers(t *testing.T) []coverRow {
	t.Helper()
	rows, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (coverRow, error) {
		var r coverRow
		var release, source sql.NullString
		err := rows.Scan(&release, &r.unlisted, &r.submission, &r.user, &r.state, &source, &r.hash)
		r.release, r.source = release.String, source.String
		return r, err
	}, `SELECT c.mb_release_id, c.unlisted_submission_id, c.submission_id, c.user_id, c.state, c.source, p.hash
		FROM covers c LEFT JOIN pictures p ON p.id = c.picture_id ORDER BY c.submission_id`)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// storedColor reads the stored file a row's hash names, checks that it
// is that hash's bytes, and returns its center pixel.
func (f *fillFixture) storedColor(t *testing.T, hash []byte) color.RGBA {
	t.Helper()
	name := hex.EncodeToString(hash)
	data, err := os.ReadFile(filepath.Join(f.stateDir, "pictures", name[:2], name+".jpg"))
	if err != nil {
		t.Fatalf("read the stored picture: %v", err)
	}
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], hash) {
		t.Fatalf("stored file hashes to %x, its row names %x", sum, hash)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode the stored picture: %v", err)
	}
	b := img.Bounds()
	r, g, bl, _ := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: 255}
}

// near reports whether two colors are within JPEG's loss of each other.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
	return d(a.R, b.R) <= 8 && d(a.G, b.G) <= 8 && d(a.B, b.B) <= 8
}

func TestFillTakesTheUploadedCover(t *testing.T) {
	f := newFillFixture(t)
	frontCover := func(c color.Color) tagio.Picture { return tagio.Picture{Type: 3, Data: solid(t, 600, 600, c)} }

	withExtra := id.ID{0x01}
	f.album(t, withExtra, f.a, "accepted", "", 10,
		file{rel: "01.flac", role: "audio", data: flacWith(t, frontCover(blue))},
		file{rel: "back.jpg", role: "extra", data: solid(t, 700, 700, green)},
		file{rel: "scans/Cover.JPG", role: "extra", data: solid(t, 800, 800, red)},
	)
	byName := id.ID{0x02}
	f.album(t, byName, f.a, "accepted", "", 11,
		file{rel: "01.flac", role: "audio", data: flacWith(t)},
		file{rel: "cover.jpg", role: "extra", data: []byte("not a picture at all")},
		file{rel: "front.png", role: "extra", data: encodePNG(t, gradient(700, 700))},
		file{rel: "folder.jpg", role: "extra", data: solid(t, 700, 700, yellow)},
	)
	embedded := id.ID{0x03}
	f.album(t, embedded, f.b, "accepted", "", 12,
		file{rel: "01.flac", role: "audio", data: flacWith(t, tagio.Picture{Type: 4, Data: solid(t, 600, 600, green)}, frontCover(blue))},
		file{rel: "notes.txt", role: "extra", data: []byte("liner notes")},
	)
	neither := id.ID{0x04}
	f.album(t, neither, f.b, "accepted", "", 13, file{rel: "01.flac", role: "audio", data: flacWith(t)})
	pushedBack := id.ID{0x05}
	f.album(t, pushedBack, f.a, "pushed_back", "", 14,
		file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})

	// Two uploads of one release: later has the smaller id and is listed
	// first by id, but reached accepted second.
	const release = "b1a9c0e9-d987-4042-ae91-78d6a3267d69"
	earlier, later := id.ID{0x7f}, id.ID{0x06}
	f.album(t, earlier, f.b, "accepted", release, 20, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
	f.album(t, later, f.a, "accepted", release, 30, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, blue)})

	if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("fillOnce() error = %v", err)
	}
	rows := f.covers(t)
	bySub := map[id.ID]coverRow{}
	for _, r := range rows {
		bySub[id.ID(r.submission)] = r
	}
	if len(rows) != 5 {
		t.Errorf("covers holds %d rows, want 5: one per accepted album and one per release", len(rows))
	}

	tests := []struct {
		name  string
		sub   id.ID
		state string
		color color.RGBA
	}{
		{name: "a cover extra wins over the embedded cover", sub: withExtra, state: "found", color: red},
		{name: "folder ranks after a cover that is no image, front after folder", sub: byName, state: "found", color: yellow},
		{name: "only an embedded front cover", sub: embedded, state: "found", color: blue},
		{name: "neither", sub: neither, state: "none"},
		{name: "the earlier accepted upload of a release", sub: earlier, state: "found", color: red},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := bySub[tt.sub]
			if !ok {
				t.Fatalf("no covers row names submission %s", tt.sub)
			}
			if r.state != tt.state {
				t.Fatalf("state = %q, want %q", r.state, tt.state)
			}
			if tt.state == "none" {
				if r.hash != nil || r.source != "" {
					t.Errorf("a none row names picture %x from %q, want neither", r.hash, r.source)
				}
				return
			}
			if r.source != "files" {
				t.Errorf("source = %q, want files", r.source)
			}
			if got := f.storedColor(t, r.hash); !near(got, tt.color) {
				t.Errorf("stored picture's color = %v, want near %v", got, tt.color)
			}
		})
	}

	t.Run("one row a release, naming the earlier accepted event's member", func(t *testing.T) {
		if _, ok := bySub[later]; ok {
			t.Error("the later upload of the release has its own row")
		}
		r := bySub[earlier]
		if r.release != release || r.unlisted != nil {
			t.Errorf("release row keys = %q, %x; want the release id alone", r.release, r.unlisted)
		}
		if !bytes.Equal(r.user, f.b[:]) {
			t.Errorf("user_id = %x, want the earlier upload's member %x", r.user, f.b)
		}
	})
	t.Run("an unlisted album is keyed by its submission", func(t *testing.T) {
		r := bySub[withExtra]
		if r.release != "" || !bytes.Equal(r.unlisted, withExtra[:]) || !bytes.Equal(r.user, f.a[:]) {
			t.Errorf("row keys = %q, %x, user %x; want the submission %x and its member", r.release, r.unlisted, r.user, withExtra)
		}
	})
	t.Run("a pushed-back album has no row", func(t *testing.T) {
		if _, ok := bySub[pushedBack]; ok {
			t.Error("the pushed-back album has a covers row")
		}
	})
	t.Run("a second fill writes nothing", func(t *testing.T) {
		if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatalf("fillOnce() error = %v", err)
		}
		if again := f.covers(t); len(again) != len(rows) {
			t.Errorf("covers holds %d rows after a second fill, want %d", len(again), len(rows))
		}
	})
}

// TestFillWaitsForTheDecodeGate proves the fill's decode takes the
// process's one slot under the fill's context.
func TestFillWaitsForTheDecodeGate(t *testing.T) {
	f := newFillFixture(t)
	f.album(t, id.ID{0x01}, f.a, "accepted", "", 10, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
	release, err := acquireDecode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := f.s.fillOnce(ctx, f.staging, slog.New(slog.DiscardHandler)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("fillOnce() under a held slot = %v, want the context's deadline", err)
	}
	if rows := f.covers(t); len(rows) != 0 {
		t.Errorf("covers holds %d rows after a fill that never decoded, want 0", len(rows))
	}
}

// TestFillTriesOneFileAName proves the fill decodes at most the first
// extra of each cover name, so an album of many cover files can't hold
// the decode slot. Fixture: the first cover.jpg is no image and a
// second one is, so trying both would take the second.
func TestFillTriesOneFileAName(t *testing.T) {
	f := newFillFixture(t)
	sub := id.ID{0x01}
	f.album(t, sub, f.a, "accepted", "", 10,
		file{rel: "a/cover.jpg", role: "extra", data: []byte("not a picture")},
		file{rel: "b/cover.jpg", role: "extra", data: solid(t, 800, 800, red)},
		file{rel: "folder.jpg", role: "extra", data: solid(t, 800, 800, yellow)},
	)
	if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("fillOnce() error = %v", err)
	}
	rows := f.covers(t)
	if len(rows) != 1 || rows[0].state != "found" {
		t.Fatalf("covers = %+v, want one found row", rows)
	}
	if got := f.storedColor(t, rows[0].hash); !near(got, yellow) {
		t.Errorf("stored picture's color = %v, want the folder's %v", got, yellow)
	}
}

// TestFillPassesOverFilesItCannotRead proves an album whose staged
// cover can't be read is a failed files source: its walk keeps nothing
// and leaves a none row, and holds up no album accepted after it.
// Fixture: the first album's cover.jpg is staged as a directory, so its
// read fails.
func TestFillPassesOverFilesItCannotRead(t *testing.T) {
	f := newFillFixture(t)
	broken, fine := id.ID{0x01}, id.ID{0x02}
	f.album(t, broken, f.a, "accepted", "", 10, file{rel: "cover.jpg", role: "extra", data: []byte("placeholder")})
	f.album(t, fine, f.a, "accepted", "", 20, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
	staged, err := filepath.Glob(filepath.Join(f.staging, "tus", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range staged {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "placeholder" {
			continue
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("fillOnce() error = %v", err)
	}
	t.Run("the files source fails rather than finding nothing", func(t *testing.T) {
		src := newFiles(sourceDeps{log: slog.New(slog.DiscardHandler)})
		got, err := src.find(t.Context(), target{kind: kindCover, extras: []intake.StagedFile{{Name: "cover.jpg", Path: f.staging}}}, modeWalk)
		if err == nil || got != nil {
			t.Errorf("find over an unreadable cover.jpg = %v, %v; want a failure", got, err)
		}
	})
	rows := f.covers(t)
	if len(rows) != 2 || !bytes.Equal(rows[0].submission, broken[:]) || rows[0].state != "none" ||
		!bytes.Equal(rows[1].submission, fine[:]) || rows[1].state != "found" {
		t.Errorf("covers = %+v, want a none row for the unreadable album and a found row for the other", rows)
	}
}

// TestFillKeepsAWalkedCover proves the cover fill walks the admin's
// sources: a matched album takes the Cover Art Archive's picture, with
// its source and page, ahead of its own files, and a refused fetch
// stores no byte. Fixture: a fake archive that holds one release's cover
// and redirects another release off its hosts.
func TestFillKeepsAWalkedCover(t *testing.T) {
	f := newFillFixture(t)
	const offsite = "11111111-2222-3333-4444-555555555555"
	cover := solid(t, 1200, 1200, blue)
	useFakeHosts(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release/" + caaRelease + "/front-1200":
			_, _ = w.Write(cover)
		case "/release/" + offsite + "/front-1200":
			http.Redirect(w, r, "https://images.example/cover.jpg", http.StatusTemporaryRedirect)
		default:
			http.NotFound(w, r)
		}
	}))
	walked, refused := id.ID{0x01}, id.ID{0x02}
	f.album(t, walked, f.a, "accepted", caaRelease, 10, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
	f.album(t, refused, f.a, "accepted", offsite, 20)
	if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("fillOnce() error = %v", err)
	}
	var source, page string
	var credit, license sql.NullString
	if err := f.h.QueryRow(t.Context(), `SELECT source, credit, license, source_url FROM covers WHERE submission_id = ?`, walked).
		Scan(&source, &credit, &license, &page); err != nil {
		t.Fatal(err)
	}
	if source != "cover_art_archive" || credit.Valid || license.Valid ||
		page != "https://musicbrainz.org/release/76df3287-6cda-33eb-8e9a-044b5e15ffdd/cover-art" {
		t.Errorf("walked cover = %q, credit %v, license %v, page %q; want the archive's, with its page", source, credit, license, page)
	}
	rows := f.covers(t)
	if len(rows) != 2 || !near(f.storedColor(t, rows[0].hash), blue) {
		t.Fatalf("covers = %+v, want the archive's blue cover first", rows)
	}
	if rows[1].state != "none" || rows[1].hash != nil {
		t.Errorf("the refused release's row = %+v, want none", rows[1])
	}
	var pictures int
	if err := f.h.QueryRow(t.Context(), `SELECT count(*) FROM pictures`).Scan(&pictures); err != nil {
		t.Fatal(err)
	}
	stored, err := filepath.Glob(filepath.Join(f.stateDir, "pictures", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if pictures != 1 || len(stored) != 1 {
		t.Errorf("%d picture rows and %d files, want the one walked cover alone", pictures, len(stored))
	}
}

// TestFillWalksPhotos proves the photo fill walks each artist row once
// its links are stored, and an unlisted one at once, keeping the
// source's credit, license, and page; that an unlisted artist, with no
// link, keeps none; and that a row still waiting on its links is left
// pending. Fixture: three rows, a fake Commons in place of the adapter.
func TestFillWalksPhotos(t *testing.T) {
	f := newFillFixture(t)
	var calls []string
	useAdapters(t, map[string]fakeSource{"wikimedia_commons": {
		name: "wikimedia_commons", calls: &calls,
		cands: []candidate{{data: solid(t, 600, 450, green), credit: "Photo: Black Kite, CC BY-SA 3.0", license: "CC BY-SA 3.0",
			sourceURL: "https://commons.wikimedia.org/wiki/File:Portishead_Wolverhampton_20080413-1.jpg"}},
	}})
	sub := id.ID{0x01}
	f.album(t, sub, f.a, "accepted", "", 10)
	linked, unlisted, waiting := id.ID{0x0a}, id.ID{0x0b}, id.ID{0x0c}
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
		VALUES (?, ?, 'Portishead', ?, ?, ?, 1, 'pending', 1)`, linked, portishead, sub, f.a,
		`[{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`)
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, updated_at)
		VALUES (?, NULL, 'Beth Gibbons', ?, ?, 'pending', 1)`, unlisted, sub, f.a)
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, updated_at)
		VALUES (?, '00000000-0000-0000-0000-000000000001', 'Adrian Utley', ?, ?, 'pending', 1)`, waiting, sub, f.a)
	// A row whose links don't decode, written before the linked one, must
	// not hold it up. The schema checks that links is a JSON array, so
	// the fixture is an array of the wrong shape.
	exec(t, f.h, `UPDATE artist_photos SET rowid = 0 WHERE id = ?`, linked)
	broken := id.ID{0x09}
	exec(t, f.h, `INSERT INTO artist_photos (rowid, id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
		VALUES (-1, ?, '00000000-0000-0000-0000-000000000002', 'Geoff Barrow', ?, ?, '[1, 2]', 1, 'pending', 1)`, broken, sub, f.a)

	if err := f.s.fillPhotos(t.Context(), f.s.newWalker(slog.New(slog.DiscardHandler))); err != nil {
		t.Fatalf("fillPhotos() error = %v", err)
	}
	type photo struct {
		state                         string
		source, credit, license, page sql.NullString
		hash                          []byte
	}
	read := func(row id.ID) photo {
		t.Helper()
		var p photo
		if err := f.h.QueryRow(t.Context(), `SELECT a.state, a.source, a.credit, a.license, a.source_url, p.hash
			FROM artist_photos a LEFT JOIN pictures p ON p.id = a.picture_id WHERE a.id = ?`, row).
			Scan(&p.state, &p.source, &p.credit, &p.license, &p.page, &p.hash); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := read(linked); p.state != "found" || p.source.String != "wikimedia_commons" ||
		p.credit.String != "Photo: Black Kite, CC BY-SA 3.0" || p.license.String != "CC BY-SA 3.0" ||
		p.page.String != "https://commons.wikimedia.org/wiki/File:Portishead_Wolverhampton_20080413-1.jpg" ||
		!near(f.storedColor(t, p.hash), green) {
		t.Errorf("linked artist = %+v, want Commons' green photo with its credit, license, and page", p)
	}
	if p := read(unlisted); p.state != "none" || p.hash != nil || p.source.Valid {
		t.Errorf("unlisted artist = %+v, want none", p)
	}
	if p := read(broken); p.state != "none" {
		t.Errorf("artist with undecodable links = %+v, want none", p)
	}
	if p := read(waiting); p.state != "pending" {
		t.Errorf("artist waiting on links = %+v, want pending", p)
	}
	if !slices.Equal(calls, []string{"wikimedia_commons"}) {
		t.Errorf("sources called = %q, want Commons once, for the linked artist", calls)
	}
}

// TestFillListsAReleaseRepair: an album an admin gave another release has
// that release's cover row filled from its files in the library, while
// the repair waits and once it is done, and not once it was refused.
// Fixture state: three admitted albums whose old release has a row, each
// with one repair, and no cover at the first source.
func TestFillListsAReleaseRepair(t *testing.T) {
	const old = "b1a9c0e9-d987-4042-ae91-78d6a3267d69"
	for _, tc := range []struct {
		name, state, holds, next string
		listed                   bool
	}{
		{"waiting", "waiting", old, "aaaaaaaa-0000-4000-8000-000000000001", true},
		{"done", "done", "aaaaaaaa-0000-4000-8000-000000000002", "aaaaaaaa-0000-4000-8000-000000000002", true},
		{"done and changed since", "done", old, "aaaaaaaa-0000-4000-8000-000000000003", false},
		{"refused", "refused", old, "aaaaaaaa-0000-4000-8000-000000000004", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFillFixture(t)
			sub, album := id.New(), id.New()
			f.album(t, sub, f.a, "admitted", old, 10,
				file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
			if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
				t.Fatalf("fillOnce() before the change: %v", err)
			}
			kept := filepath.Join(t.TempDir(), "cover.jpg")
			if err := os.WriteFile(kept, solid(t, 800, 800, blue), 0o644); err != nil {
				t.Fatal(err)
			}
			exec(t, f.h, `UPDATE submission_files SET built_path = ? WHERE submission_id = ?`, []byte(kept), sub)
			exec(t, f.h, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
				title_sort_key, artist_sort_key, disc_total, admitted_at, mb_release_id)
				VALUES (?, ?, ?, 'album', ?, 'own_recording', ?, ?, 'Album', 'Artist', 'album', 'artist', 1, 1, ?)`,
				album, f.collection, sub, f.a, bytes.Repeat([]byte{1}, 32), []byte("Artist/Album"), tc.holds)
			exec(t, f.h, `INSERT INTO album_repairs (id, album_id, kind, release_candidate, state, requested_at, at)
				VALUES (?, ?, 'release', json_object('release_id', ?), ?, 1, 1)`, id.New(), album, tc.next, tc.state)

			if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
				t.Fatalf("fillOnce(): %v", err)
			}
			rows := f.covers(t)
			i := slices.IndexFunc(rows, func(r coverRow) bool { return r.release == tc.next })
			if (i >= 0) != tc.listed {
				t.Fatalf("a row for the new release: %v, want %v", i >= 0, tc.listed)
			}
			if tc.listed && rows[i].state != "found" {
				t.Errorf("the new release's row is %s, want the library's cover.jpg found", rows[i].state)
			}
		})
	}
}
