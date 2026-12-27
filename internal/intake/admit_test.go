package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// meteredAlbum is two passing tracks of 20 blocks, 20,480 samples each,
// long enough for the meter's 400 ms gating block, so the gate records a
// loudness for each.
func meteredAlbum(t *testing.T) [][]byte {
	t.Helper()
	long := func(seed uint64, n int) []byte {
		s := cdTrack(seed, n)
		s.blocks = 20
		s.tags = append(s.tags, [2]string{"GENRE", "Trip Hop"})
		return s.encode(t)
	}
	return [][]byte{long(1, 1), long(2, 2)}
}

// admitFixture is an intake whose admitter writes into a library
// directory of its own.
type admitFixture struct {
	*intakeFixture
	library string
}

func newAdmitFixture(t *testing.T) *admitFixture {
	t.Helper()
	f := newIntakeFixture(t)
	library := t.TempDir()
	f.in.cfg.Library = library
	return &admitFixture{intakeFixture: f, library: library}
}

// enteredAlbum is a loose-files album bound for Unlisted music under
// the entered names Portishead, Dummy, and 1994, its tracks titled in
// order from titles, and each data the bytes of one file: a FLAC file
// is named NN.flac and anything else folder.jpg.
func enteredAlbum(titles []string, data ...[]byte) submissionRequest {
	n := albumOf(data...)
	year := 1994
	n.route = routeUnlisted
	n.entered = entered{artist: "Portishead", album: "Dummy", year: &year}
	n.storeURL = "https://shop.example.invalid/dummy"
	for i := range n.manifest.Files {
		if i >= len(titles) {
			n.manifest.Files[i].Path = "folder.jpg"
			n.files = append(n.files, fileNames{})
			continue
		}
		n.files = append(n.files, fileNames{artist: "Portishead", title: titles[i]})
	}
	return n
}

// acceptedUnlisted checks an unlisted album through the real gate and
// fails the test unless it lands accepted.
func (f *admitFixture) acceptedUnlisted(t *testing.T, m identity.UserID, titles []string, data ...[]byte) createdSubmission {
	t.Helper()
	return f.accepted(t, m, enteredAlbum(titles, data...), data...)
}

// accepted checks submission request n, whose files hold data, through
// the real gate and fails the test unless it lands accepted.
func (f *admitFixture) accepted(t *testing.T, m identity.UserID, n submissionRequest, data ...[]byte) createdSubmission {
	t.Helper()
	c := f.checkingWith(t, m, n, data...)
	f.in.check(deadline(t), c.id)
	if got := stateOf(t, f.h, c.id); got != "accepted" {
		t.Fatalf("fixture state %q (%s), want accepted", got, eventKinds(t, f.h, c.id))
	}
	// The next album reaches accepted a second later, so the admitter's
	// order is the fixtures' order and never the ids'.
	f.clock.advance(time.Second)
	return c
}

// admitAll runs the admitter until nothing waits, and returns how many
// submissions it took.
func (f *admitFixture) admitAll(t *testing.T) int {
	t.Helper()
	n := 0
	for {
		took, _, err := f.in.admitPass(deadline(t))
		if err != nil {
			t.Fatalf("admit: %v", err)
		}
		if took == 0 {
			return n
		}
		n += took
	}
}

// rootOf is the collection root of submission sub, under the library.
func (f *admitFixture) rootOf(t *testing.T, sub id.ID) string {
	t.Helper()
	var root []byte
	if err := f.h.QueryRow(deadline(t), `SELECT c.root_path FROM submissions s JOIN collections c ON c.id = s.collection_id
		WHERE s.id = ?`, sub).Scan(&root); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(f.library, string(root))
}

type albumRow struct {
	user                                             []byte
	unit, source, title, artist, titleKey, artistKey string
	relDir                                           []byte
	year, discTotal, admittedAt                      int64
	loudness, truePeak                               sql.NullFloat64
	albumKey                                         []byte
	storeURL                                         sql.NullString
}

func readAlbum(t *testing.T, f *admitFixture, sub id.ID) albumRow {
	t.Helper()
	var a albumRow
	err := f.h.QueryRow(deadline(t), `SELECT user_id, unit, source, title, artist, title_sort_key, artist_sort_key,
		rel_dir, year, disc_total, admitted_at, loudness, true_peak, album_key, store_url
		FROM albums WHERE submission_id = ?`, sub).Scan(
		&a.user, &a.unit, &a.source, &a.title, &a.artist, &a.titleKey, &a.artistKey,
		&a.relDir, &a.year, &a.discTotal, &a.admittedAt, &a.loudness, &a.truePeak, &a.albumKey, &a.storeURL)
	if err != nil {
		t.Fatalf("read album of %s: %v", sub, err)
	}
	return a
}

type trackRow struct {
	relPath                                    []byte
	disc, track, rate, bits, channels, samples int64
	size                                       int64
	title, artist, titleKey                    string
	audioKey, fileHash                         []byte
	loudness, truePeak                         sql.NullFloat64
	genre                                      sql.NullString
}

func readTracks(t *testing.T, f *admitFixture, sub id.ID) []trackRow {
	t.Helper()
	rows, err := f.h.Query(deadline(t), `SELECT t.rel_path, t.disc, t.track, t.sample_rate, t.bits_per_sample, t.channels,
		t.samples, t.size, t.title, t.artist, t.title_sort_key, t.audio_key, t.file_hash, t.loudness,
		t.true_peak, t.genre
		FROM tracks t JOIN albums a ON a.id = t.album_id WHERE a.submission_id = ? ORDER BY t.rel_path`, sub)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []trackRow
	for rows.Next() {
		var r trackRow
		if err := rows.Scan(&r.relPath, &r.disc, &r.track, &r.rate, &r.bits, &r.channels, &r.samples, &r.size,
			&r.title, &r.artist, &r.titleKey, &r.audioKey, &r.fileHash, &r.loudness, &r.truePeak, &r.genre); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// journal counts sub's admission_moves rows in each state.
func journal(t *testing.T, f *admitFixture, sub id.ID) map[string]int {
	t.Helper()
	rows, err := f.h.Query(deadline(t), `SELECT state, count(*) FROM admission_moves WHERE submission_id = ? GROUP BY state`, sub)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			t.Fatal(err)
		}
		got[st] = n
	}
	return got
}

// gateAudioKey is the audio key the gate recorded for sub's file at rel.
func gateAudioKey(t *testing.T, f *admitFixture, sub id.ID, rel string) []byte {
	t.Helper()
	var key []byte
	if err := f.h.QueryRow(deadline(t), `SELECT audio_key FROM submission_files WHERE submission_id = ? AND rel_path = ?`,
		sub, []byte(rel)).Scan(&key); err != nil {
		t.Fatal(err)
	}
	return key
}

// TestAdmitUnlisted admits one unlisted album whole. Fixture state: a
// two-track album with a scan, accepted on the unlisted route under
// entered names, its staged files in tus/, and an empty library.
func TestAdmitUnlisted(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	tracks := meteredAlbum(t)
	scan := []byte("\xff\xd8\xff\xe0 a scan")
	c := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, tracks[0], tracks[1], scan)

	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}

	if got := stateOf(t, f.h, c.id); got != "admitted" {
		t.Fatalf("state = %q (%s), want admitted", got, eventKinds(t, f.h, c.id))
	}
	a := readAlbum(t, f, c.id)
	if !bytes.Equal(a.user, m[:]) || a.unit != "album" || a.source != "bought" {
		t.Errorf("album added by %x, unit %q, source %q; want the member, album, bought", a.user, a.unit, a.source)
	}
	if a.title != "Dummy" || a.artist != "Portishead" || a.titleKey != "dummy" || a.artistKey != "portishead" {
		t.Errorf("album names %q by %q, keys %q and %q; want Dummy by Portishead, dummy and portishead",
			a.title, a.artist, a.titleKey, a.artistKey)
	}
	if string(a.relDir) != "Portishead/Dummy" || a.year != 1994 || a.discTotal != 1 || a.admittedAt != 1700000001000000 {
		t.Errorf("album at %q, year %d, %d discs, admitted %d; want Portishead/Dummy, 1994, 1, 1700000001000000",
			a.relDir, a.year, a.discTotal, a.admittedAt)
	}

	gateAlbum := gateLevels(t, f, `SELECT album_key, loudness, true_peak FROM submissions WHERE id = ?`, c.id)
	if !bytes.Equal(a.albumKey, gateAlbum.key) || len(a.albumKey) != 32 {
		t.Errorf("album key %x, want the gate's %x", a.albumKey, gateAlbum.key)
	}
	if !gateAlbum.loudness.Valid || a.loudness != gateAlbum.loudness || a.truePeak != gateAlbum.truePeak {
		t.Errorf("album level %v %v, want the gate's measured %v %v", a.loudness, a.truePeak, gateAlbum.loudness, gateAlbum.truePeak)
	}
	if a.storeURL.String != "https://shop.example.invalid/dummy" {
		t.Errorf("store link %v, want https://shop.example.invalid/dummy", a.storeURL)
	}

	got := readTracks(t, f, c.id)
	want := []struct{ rel, title string }{
		{"Portishead/Dummy/01 Mysterons.flac", "Mysterons"},
		{"Portishead/Dummy/02 Sour Times.flac", "Sour Times"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d track rows, want %d", len(got), len(want))
	}
	root := f.rootOf(t, c.id)
	lib, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	for i, w := range want {
		r := got[i]
		if string(r.relPath) != w.rel || r.title != w.title || r.artist != "Portishead" || r.disc != 1 || r.track != int64(i+1) {
			t.Errorf("track %d = %q %q by %q, disc %d track %d; want %q %q by Portishead, disc 1 track %d",
				i, r.relPath, r.title, r.artist, r.disc, r.track, w.rel, w.title, i+1)
		}
		if r.rate != 44100 || r.bits != 16 || r.channels != 2 || r.samples != 20480 {
			t.Errorf("track %d stream %d Hz, %d bits, %d channels, %d samples; want 44100, 16, 2, 20480",
				i, r.rate, r.bits, r.channels, r.samples)
		}
		data, err := os.ReadFile(filepath.Join(root, w.rel))
		if err != nil {
			t.Fatalf("track %d's file is not at its rel_path: %v", i, err)
		}
		if sum := sha256.Sum256(data); !bytes.Equal(sum[:], r.fileHash) || int64(len(data)) != r.size {
			t.Errorf("track %d's file hashes to %x (%d bytes), row says %x (%d)", i, sum, len(data), r.fileHash, r.size)
		}
		check, err := gate.CheckFile(deadline(t), gate.StagedFile{Root: lib, Name: w.rel, Path: w.rel}, testLimits().policy, gate.UnitAlbum)
		if err != nil {
			t.Fatalf("decode track %d: %v", i, err)
		}
		recorded := gateAudioKey(t, f, c.id, []string{"01.flac", "02.flac"}[i])
		if !bytes.Equal(check.AudioKey, r.audioKey) || !bytes.Equal(r.audioKey, recorded) {
			t.Errorf("track %d decodes to %x, row holds %x, the gate recorded %x", i, check.AudioKey, r.audioKey, recorded)
		}
		tags := mustTags(t, filepath.Join(root, w.rel))
		if text(tags.Album) != "Dummy" || text(tags.AlbumArtist) != "Portishead" || text(tags.Title) != w.title {
			t.Errorf("track %d tags album %q, album artist %q, title %q", i, text(tags.Album), text(tags.AlbumArtist), text(tags.Title))
		}
		gateTrack := gateLevels(t, f, `SELECT audio_key, loudness, true_peak FROM submission_files
			WHERE submission_id = ? AND rel_path = CAST(? AS BLOB)`, c.id, []string{"01.flac", "02.flac"}[i])
		if !gateTrack.loudness.Valid || r.loudness != gateTrack.loudness || r.truePeak != gateTrack.truePeak {
			t.Errorf("track %d level %v %v, want the gate's measured %v %v", i, r.loudness, r.truePeak, gateTrack.loudness, gateTrack.truePeak)
		}
		if r.genre.String != "Trip Hop" || len(tags.Genres) != 1 || tags.Genres[0] != "Trip Hop" {
			t.Errorf("track %d genre row %v, tag %q; want Trip Hop in both", i, r.genre, tags.Genres)
		}
		if tags.RGTrackGain == nil || math.Abs(*tags.RGTrackGain-(-18-gateTrack.loudness.Float64)) > 0.005 {
			t.Errorf("track %d gain tag %v, want -18 less the gate's loudness %v", i, tags.RGTrackGain, gateTrack.loudness)
		}
		if tags.RGTrackPeak == nil || math.Abs(*tags.RGTrackPeak-math.Pow(10, gateTrack.truePeak.Float64/20)) > 1e-6 {
			t.Errorf("track %d peak tag %v, want the gate's true peak %v as an amplitude", i, tags.RGTrackPeak, gateTrack.truePeak)
		}
		if tags.RGAlbumGain == nil || math.Abs(*tags.RGAlbumGain-(-18-gateAlbum.loudness.Float64)) > 0.005 {
			t.Errorf("track %d album gain tag %v, want -18 less the album's loudness %v", i, tags.RGAlbumGain, gateAlbum.loudness)
		}
		if tags.RGAlbumPeak == nil || math.Abs(*tags.RGAlbumPeak-math.Pow(10, gateAlbum.truePeak.Float64/20)) > 1e-6 {
			t.Errorf("track %d album peak tag %v, want the album's true peak %v as an amplitude", i, tags.RGAlbumPeak, gateAlbum.truePeak)
		}
	}
	if scanGot, err := os.ReadFile(filepath.Join(root, "Portishead/Dummy/Artwork/folder.jpg")); err != nil || !bytes.Equal(scanGot, scan) {
		t.Errorf("the scan in the library = %q (%v), want its bytes", scanGot, err)
	}

	for _, file := range c.files {
		if f.exists(t, tusOf(file.id)) {
			t.Errorf("%s: the staged original is still in staging", file.path)
		}
	}
	if f.exists(t, buildDir(c.id)) {
		t.Error("the build directory is still in staging")
	}
	if got := reservedBytes(t, f.h, c.id); got != 0 {
		t.Errorf("reservation = %d, want 0", got)
	}
	if got := journal(t, f, c.id); len(got) != 1 || got["done"] != 1 {
		t.Errorf("journal rows = %v, want one done", got)
	}
	assertStatesMatchEvents(t, f.h)
}

// levels are a key and a measured level the gate recorded.
type levels struct {
	key                []byte
	loudness, truePeak sql.NullFloat64
}

// gateLevels reads one row of what the gate recorded.
func gateLevels(t *testing.T, f *admitFixture, query string, args ...any) levels {
	t.Helper()
	var l levels
	if err := f.h.QueryRow(deadline(t), query, args...).Scan(&l.key, &l.loudness, &l.truePeak); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestAdmitterIsNotWokenByItsOwnWrites: reaching accepted pokes the
// admitter, and its own plan and admit writes leave no poke waiting, so
// an album whose admission fails is tried again at the next sweep or
// acceptance, never in a loop. Fixture state: one accepted unlisted
// album.
func TestAdmitterIsNotWokenByItsOwnWrites(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...)
	select {
	case <-f.s.admitWake:
	default:
		t.Fatal("reaching accepted left no poke for the admitter")
	}
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d, want 1", n)
	}
	select {
	case <-f.s.admitWake:
		t.Error("the admitter's own writes left a poke waiting")
	default:
	}
}

func mustTags(t *testing.T, path string) tagio.TagSet {
	t.Helper()
	c, err := tagio.Parse(path)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return c.Tags()
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// TestAdmitTwins: of two accepted uploads of one audio, the admitter
// takes the first and the album-key index refuses the second. Fixture
// state: two uploads of the same two tracks both accepted, as two
// commits racing past accept's read would leave them (the first is held
// out of accepted while the second commits), and a third with the same
// typed names and other audio.
func TestAdmitTwins(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	tracks := meteredAlbum(t)
	titles := []string{"Mysterons", "Sour Times"}
	first := f.acceptedUnlisted(t, m, titles, tracks...)
	f.hold(t, first.id, func() { f.acceptedUnlisted(t, m, titles, tracks...) })
	var second id.ID
	if err := f.h.QueryRow(deadline(t), `SELECT id FROM submissions WHERE state = 'accepted' AND id != ?`, first.id).Scan(&second); err != nil {
		t.Fatalf("find the second twin: %v", err)
	}
	other := f.acceptedUnlisted(t, m, titles, cdTrack(91, 1).encode(t), cdTrack(92, 2).encode(t))

	if n := f.admitAll(t); n != 3 {
		t.Fatalf("admitter took %d submissions, want 3", n)
	}

	if got := stateOf(t, f.h, first.id); got != "admitted" {
		t.Errorf("first twin = %q, want admitted", got)
	}
	if got := stateOf(t, f.h, second); got != "rejected" {
		t.Errorf("second twin = %q, want rejected", got)
	}
	if kind, reason := lastEvent(t, f.h, second); kind != "rejected" || reason != "already_in_library" {
		t.Errorf("second twin's last event = %s %q, want rejected already_in_library", kind, reason)
	}
	// Only the admit transaction's album-key index writes a refused
	// journal row: accept's read never saw the second twin's sibling.
	if got := journal(t, f, second); len(got) != 1 || got["refused"] != 1 {
		t.Errorf("second twin's journal = %v, want one refused row, the index's refusal", got)
	}
	var albums int
	if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM albums WHERE submission_id = ?`, second).Scan(&albums); err != nil {
		t.Fatal(err)
	}
	if albums != 0 {
		t.Errorf("%d album rows for the refused twin, want 0", albums)
	}
	if f.exists(t, buildDir(second)) {
		t.Error("the refused twin's build directory is still in staging")
	}
	if got := reservedBytes(t, f.h, second); got != 0 {
		t.Errorf("refused twin's reservation = %d, want 0", got)
	}

	if got := stateOf(t, f.h, other.id); got != "admitted" {
		t.Fatalf("other audio under the same names = %q, want admitted", got)
	}
	a := readAlbum(t, f, other.id)
	otherAlbum := albumIDOf(t, f, other.id)
	if want := "Portishead/Dummy [" + hex.EncodeToString(otherAlbum[:4]) + "]"; string(a.relDir) != want {
		t.Errorf("other album at %q, want %q", a.relDir, want)
	}
	if _, err := os.Stat(filepath.Join(f.rootOf(t, other.id), string(a.relDir), "01 Mysterons.flac")); err != nil {
		t.Errorf("other album's first track: %v", err)
	}
	assertStatesMatchEvents(t, f.h)
}

// hold runs fn with sub moved out of accepted, so accept's twin read
// passes over it, and puts it back after.
func (f *admitFixture) hold(t *testing.T, sub id.ID, fn func()) {
	t.Helper()
	set := func(st string) {
		err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE submissions SET state = ? WHERE id = ?`, st, sub)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	set("matching")
	fn()
	set("accepted")
}

func albumIDOf(t *testing.T, f *admitFixture, sub id.ID) id.ID {
	t.Helper()
	var a id.ID
	if err := f.h.QueryRow(deadline(t), `SELECT id FROM albums WHERE submission_id = ?`, sub).Scan(&a); err != nil {
		t.Fatal(err)
	}
	return a
}

// TestAcceptedReadersSeeAdmitted: the cover fill's and the picker's two
// readers return an admitted album as they return an accepted one, with
// its files' paths in the library. Fixture state: one unlisted album with
// a scan, admitted.
func TestAcceptedReadersSeeAdmitted(t *testing.T) {
	f := newAdmitFixture(t)
	m := member(t, f.h)
	tracks := meteredAlbum(t)
	c := f.acceptedUnlisted(t, m, []string{"Mysterons", "Sour Times"}, tracks[0], tracks[1], []byte("\xff\xd8\xff\xe0 scan"))
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d, want 1", n)
	}
	dir := filepath.Join(f.rootOf(t, c.id), "Portishead", "Dummy")

	albums, err := AcceptedAlbums(deadline(t), f.h, f.staging, func(id.ID, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) != 1 || albums[0].Submission != c.id {
		t.Fatalf("AcceptedAlbums = %+v, want the admitted album", albums)
	}
	a := albums[0]
	if a.Audio != filepath.Join(dir, "01 Mysterons.flac") {
		t.Errorf("audio = %q, want the first track in the library", a.Audio)
	}
	if len(a.Extras) != 1 || a.Extras[0].Name != "folder.jpg" || a.Extras[0].Path != filepath.Join(dir, "Artwork", "folder.jpg") {
		t.Errorf("extras = %+v, want folder.jpg in the library", a.Extras)
	}
	for _, p := range append([]string{a.Audio}, a.Extras[0].Path) {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}

	subs, err := AcceptedSubmissions(deadline(t), f.h, func(id.ID) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Submission != c.id || len(subs[0].Entered) != 1 || subs[0].Entered[0] != "Portishead" {
		t.Errorf("AcceptedSubmissions = %+v, want the admitted album entered by Portishead", subs)
	}
	if _, err := os.Stat(f.path(buildDir(c.id))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("build directory: %v, want it gone", err)
	}
}
