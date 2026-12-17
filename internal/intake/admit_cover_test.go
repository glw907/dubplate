package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// coverShelf stands in for the pictures reader the binary hands intake:
// what the library holds of each submission's cover. A submission it
// has no entry for is one whose first walk has not ended.
type coverShelf struct {
	mu     sync.Mutex
	covers map[id.ID]Cover
	asked  map[id.ID]int
}

func newCoverShelf() *coverShelf {
	return &coverShelf{covers: map[id.ID]Cover{}, asked: map[id.ID]int{}}
}

func (s *coverShelf) set(sub id.ID, c Cover) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.covers[sub] = c
}

func (s *coverShelf) read(_ context.Context, sub id.ID, _ string) (Cover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked[sub]++
	return s.covers[sub], nil
}

// keptPicture writes a small JPEG, as the pictures store keeps one, to
// a file of its own and returns the cover that names it, with the
// SHA-256 of its bytes worked out here.
func keptPicture(t *testing.T, shade uint8) (Cover, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		for y := range 8 {
			img.Set(x, y, color.RGBA{R: shade, G: uint8(x * 30), B: uint8(y * 30), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	path := filepath.Join(t.TempDir(), "kept.jpg")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return Cover{Walked: true, Path: path, Hash: sha(data)}, data
}

// pictureAlbum is two passing tracks, the first carrying a front cover
// of its own, as a member's rip often does. seed tells one album's
// audio from another's.
func pictureAlbum(t *testing.T, seed uint64) [][]byte {
	t.Helper()
	first := cdTrack(seed, 1)
	first.picture = 64
	return [][]byte{first.encode(t), cdTrack(seed+1, 2).encode(t)}
}

// acceptedNamed checks an unlisted album whose last file, an image,
// arrives under name, and fails the test unless it lands accepted.
func (f *admitFixture) acceptedNamed(t *testing.T, m identity.UserID, name string, data ...[]byte) createdSubmission {
	t.Helper()
	n := enteredAlbum([]string{"Mysterons", "Sour Times"}, data...)
	n.manifest.Files[len(n.manifest.Files)-1].Path = name
	c := f.checkingWith(t, m, n, data...)
	f.in.check(deadline(t), c.id)
	if got := stateOf(t, f.h, c.id); got != "accepted" {
		t.Fatalf("fixture state %q (%s), want accepted", got, eventKinds(t, f.h, c.id))
	}
	f.clock.advance(time.Second)
	return c
}

// albumDir is the directory admitted submission sub's album landed in.
func (f *admitFixture) albumDir(t *testing.T, sub id.ID) string {
	t.Helper()
	return filepath.Join(f.rootOf(t, sub), string(readAlbum(t, f, sub).relDir))
}

// coverHash reads the cover_hash of submission sub's album row.
func coverHash(t *testing.T, h *store.Handle, sub id.ID) []byte {
	t.Helper()
	var hash []byte
	if err := h.QueryRow(deadline(t), `SELECT cover_hash FROM albums WHERE submission_id = ?`, sub).Scan(&hash); err != nil {
		t.Fatalf("read the cover hash of %s: %v", sub, err)
	}
	return hash
}

// filePictures reads every picture the FLAC file at path carries.
func filePictures(t *testing.T, path string) []tagio.Picture {
	t.Helper()
	c, err := tagio.Parse(path)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return c.Pictures
}

func sha(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

// assertCover checks admitted submission sub's album against want, the
// SHA-256 of its kept picture: the row's cover_hash, cover.jpg, and the
// one front cover of each of its two tracks.
func (f *admitFixture) assertCover(t *testing.T, sub id.ID, want []byte) {
	t.Helper()
	if got := coverHash(t, f.h, sub); !bytes.Equal(got, want) {
		t.Errorf("albums.cover_hash = %x, want the kept picture's %x", got, want)
	}
	dir := f.albumDir(t, sub)
	jpg, err := os.ReadFile(filepath.Join(dir, "cover.jpg"))
	if err != nil {
		t.Errorf("cover.jpg: %v", err)
	} else if !bytes.Equal(sha(jpg), want) {
		t.Errorf("cover.jpg hashes to %x, want %x", sha(jpg), want)
	}
	for _, name := range []string{"01 Mysterons.flac", "02 Sour Times.flac"} {
		pics := filePictures(t, filepath.Join(dir, name))
		if len(pics) != 1 {
			t.Errorf("%s carries %d pictures, want the one front cover", name, len(pics))
			continue
		}
		if pics[0].Type != frontCover || !bytes.Equal(sha(pics[0].Data), want) {
			t.Errorf("%s carries a type %d picture hashing to %x, want a front cover hashing to %x",
				name, pics[0].Type, sha(pics[0].Data), want)
		}
	}
}

// TestAdmitEmbedsTheCover: admission embeds the library's kept picture
// as each file's one front cover, writes it as cover.jpg beside the
// tracks, and stores its hash on the album row; an album with no kept
// cover gets neither, and a picture that does not hash to what the
// reader named is refused. Fixture states: an unlisted album of two
// tracks, the first carrying a member's own front cover, with a scan
// named folder.jpg, whose walk kept a picture; the same shape with its
// scan named cover.jpg and a walk that kept none; and the first shape
// whose kept picture's file no longer hashes to its record.
//
// Mutation: build writes no cover.jpg.
// Mutation: tracks keep the member's embedded picture when the album has
// no kept cover.
// Mutation: the album row's cover hash is left NULL.
// Mutation: the picture's bytes are not checked against its hash.
// Mutation: a member's extra may take the name cover.jpg.
func TestAdmitEmbedsTheCover(t *testing.T) {
	t.Run("a kept cover", func(t *testing.T) {
		f := newAdmitFixture(t)
		shelf := newCoverShelf()
		f.in.cfg.Cover = shelf.read
		m := member(t, f.h)
		scan := []byte("\xff\xd8\xff\xe0 the member's scan")
		c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 11), scan)...)
		cover, data := keptPicture(t, 200)
		shelf.set(c.id, cover)
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d, want 1", n)
		}
		if got := stateOf(t, f.h, c.id); got != "admitted" {
			t.Fatalf("state %q, want admitted", got)
		}
		f.assertCover(t, c.id, sha(data))
		if got, err := os.ReadFile(filepath.Join(f.albumDir(t, c.id), "folder.jpg")); err != nil || !bytes.Equal(got, scan) {
			t.Errorf("folder.jpg = %q, %v, want the member's scan beside the cover", got, err)
		}
	})

	t.Run("no kept cover", func(t *testing.T) {
		f := newAdmitFixture(t)
		shelf := newCoverShelf()
		f.in.cfg.Cover = shelf.read
		m := member(t, f.h)
		scan := []byte("\xff\xd8\xff\xe0 the member's own cover.jpg")
		c := f.acceptedNamed(t, m, "cover.jpg", append(pictureAlbum(t, 21), scan)...)
		shelf.set(c.id, Cover{Walked: true})
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d, want 1", n)
		}
		if got := coverHash(t, f.h, c.id); got != nil {
			t.Errorf("albums.cover_hash = %x, want NULL", got)
		}
		dir := f.albumDir(t, c.id)
		if _, err := os.Stat(filepath.Join(dir, "cover.jpg")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("cover.jpg: %v, want none, since the library kept no cover", err)
		}
		if got, err := os.ReadFile(filepath.Join(dir, "cover (2).jpg")); err != nil || !bytes.Equal(got, scan) {
			t.Errorf("cover (2).jpg = %q, %v, want the member's file under a numbered name", got, err)
		}
		for _, name := range []string{"01 Mysterons.flac", "02 Sour Times.flac"} {
			if pics := filePictures(t, filepath.Join(dir, name)); len(pics) != 0 {
				t.Errorf("%s carries %d pictures, want none", name, len(pics))
			}
		}
	})

	t.Run("a picture that differs from its hash", func(t *testing.T) {
		f := newAdmitFixture(t)
		shelf := newCoverShelf()
		f.in.cfg.Cover = shelf.read
		m := member(t, f.h)
		c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 31), []byte("\xff\xd8\xff\xe0 scan"))...)
		cover, _ := keptPicture(t, 90)
		other, _ := keptPicture(t, 10)
		cover.Path = other.Path
		shelf.set(c.id, cover)
		if _, _, err := f.in.admitPass(deadline(t)); err == nil {
			t.Fatal("admitPass admitted an album whose picture differs from its hash")
		}
		if got := stateOf(t, f.h, c.id); got != "accepted" {
			t.Errorf("state %q, want accepted for the next pass", got)
		}
		var albums int
		if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM albums`).Scan(&albums); err != nil {
			t.Fatal(err)
		}
		if albums != 0 {
			t.Errorf("%d album rows, want none", albums)
		}
		if f.exists(t, buildDir(c.id)) {
			t.Error("the build directory is still in staging")
		}
	})
}

// TestAdmitterPassesOverAnUnwalkedAlbum: the one admitter never waits on
// a cover walk. It passes over an accepted album whose first walk has
// not ended and admits the next one ready; it takes the first once its
// walk ends, and an album accepted 2 minutes ago whatever its walk
// says. Fixture state: three unlisted albums of distinct audio,
// accepted a second apart on the test's clock; the first's walk ends
// after the second is admitted, keeping a picture, and the third's
// never ends.
//
// Mutation: the admitter admits an album whose walk has not ended.
// Mutation: the admitter waits past 2 minutes for a walk.
// Mutation: a passed-over album stops the pass.
func TestAdmitterPassesOverAnUnwalkedAlbum(t *testing.T) {
	f := newAdmitFixture(t)
	shelf := newCoverShelf()
	f.in.cfg.Cover = shelf.read
	m := member(t, f.h)
	first := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 41), []byte("\xff\xd8\xff\xe0 one"))...)
	second := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 51), []byte("\xff\xd8\xff\xe0 two"))...)
	shelf.set(second.id, Cover{Walked: true})

	pass := func(want int) {
		t.Helper()
		took, _, err := f.in.admitPass(deadline(t))
		if err != nil {
			t.Fatalf("admitPass: %v", err)
		}
		if took != want {
			t.Fatalf("admitPass took %d, want %d", took, want)
		}
	}
	pass(1)
	if got := stateOf(t, f.h, second.id); got != "admitted" {
		t.Fatalf("the second album is %q, want admitted while the first's walk runs", got)
	}
	if got := stateOf(t, f.h, first.id); got != "accepted" {
		t.Fatalf("the first album is %q, want accepted while its walk runs", got)
	}
	pass(0)

	cover, data := keptPicture(t, 120)
	shelf.set(first.id, cover)
	pass(1)
	if got := stateOf(t, f.h, first.id); got != "admitted" {
		t.Fatalf("the first album is %q, want admitted once its walk ended", got)
	}
	f.assertCover(t, first.id, sha(data))

	third := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 61), []byte("\xff\xd8\xff\xe0 three"))...)
	// acceptedNamed moved the clock a second past the third's acceptance.
	f.clock.advance(2*time.Minute - 2*time.Second)
	pass(0)
	if got := stateOf(t, f.h, third.id); got != "accepted" {
		t.Fatalf("the third album is %q at 1m59s, want accepted while its walk runs", got)
	}
	f.clock.advance(time.Second)
	pass(1)
	if got := stateOf(t, f.h, third.id); got != "admitted" {
		t.Fatalf("the third album is %q at 2m, want admitted without its walk", got)
	}
	if got := coverHash(t, f.h, third.id); got != nil {
		t.Errorf("the third album's cover_hash = %x, want NULL", got)
	}
}

// TestAdmitterChecksAgainWhileAWalkRuns: with an album passed over, the
// running admitter looks again on its own, so the album is admitted once
// its walk ends with no poke from any write. Fixture state: one accepted
// unlisted album whose walk ends after the admitter has passed over it.
//
// Mutation: the admitter waits only for a poke.
func TestAdmitterChecksAgainWhileAWalkRuns(t *testing.T) {
	f := newAdmitFixture(t)
	shelf := newCoverShelf()
	f.in.cfg.Cover = shelf.read
	m := member(t, f.h)
	c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 71), []byte("\xff\xd8\xff\xe0 scan"))...)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.in.admitEvery(ctx)
	}()
	t.Cleanup(func() { cancel(); <-done })

	asked := func() int {
		shelf.mu.Lock()
		defer shelf.mu.Unlock()
		return shelf.asked[c.id]
	}
	wait := time.Now().Add(10 * time.Second)
	for asked() == 0 {
		if time.Now().After(wait) {
			t.Fatal("the admitter never read the album's cover")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := stateOf(t, f.h, c.id); got != "accepted" {
		t.Fatalf("the album is %q before its walk ended, want accepted", got)
	}
	shelf.set(c.id, Cover{Walked: true})
	wait = time.Now().Add(3 * coverRecheck)
	for stateOf(t, f.h, c.id) != "admitted" {
		if time.Now().After(wait) {
			t.Fatalf("the album is still %q %s after its walk ended", stateOf(t, f.h, c.id), 3*coverRecheck)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestAdmissionInterruptedKeepsTheCover stops a covered album's
// admission at each of the design's four points and resumes it, once
// with a fresh Intake and once with the same Intake's next pass: the
// album ends admitted with its cover in each file, as cover.jpg, and on
// its row, though no plan records cover.jpg. Fixture state: an accepted
// unlisted album of two tracks whose walk kept a picture.
//
// Mutation: recovery works out no cover, so the build's cover.jpg fails
// its check.
func TestAdmissionInterruptedKeepsTheCover(t *testing.T) {
	for _, stop := range interruptions {
		for _, resume := range []string{"restarted", "next pass"} {
			t.Run(stop.name+", "+resume, func(t *testing.T) {
				f := newAdmitFixture(t)
				shelf := newCoverShelf()
				f.in.cfg.Cover = shelf.read
				m := member(t, f.h)
				c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 81), []byte("\xff\xd8\xff\xe0 scan"))...)
				cover, data := keptPicture(t, 160)
				shelf.set(c.id, cover)

				stop.stop(t, f, c.id)
				if resume == "restarted" {
					f.restartAdmit(t)
					f.in.cfg.Cover = shelf.read
					if err := f.in.startup(deadline(t)); err != nil {
						t.Fatalf("startup: %v", err)
					}
				}
				f.admitAll(t)

				if got := stateOf(t, f.h, c.id); got != "admitted" {
					t.Fatalf("the album is %q (%s), want admitted", got, eventKinds(t, f.h, c.id))
				}
				f.assertCover(t, c.id, sha(data))
				if got := openEntries(t, f); got != 0 {
					t.Errorf("%d journal entries open, want none", got)
				}
			})
		}
	}
}

// TestRecoveryRefusesAChangedCover: after a rename whose commit was
// lost, a cover.jpg that no longer matches the cover its tracks carry
// stops recovery, so no row commits over files that differ from the
// build. Fixture state: a covered album stopped after the rename with
// its commit lost, whose cover.jpg in the library is then overwritten.
//
// Mutation: recovery checks cover.jpg's presence and not its bytes.
func TestRecoveryRefusesAChangedCover(t *testing.T) {
	f := newAdmitFixture(t)
	shelf := newCoverShelf()
	f.in.cfg.Cover = shelf.read
	m := member(t, f.h)
	c := f.acceptedNamed(t, m, "folder.jpg", append(pictureAlbum(t, 91), []byte("\xff\xd8\xff\xe0 scan"))...)
	cover, _ := keptPicture(t, 30)
	shelf.set(c.id, cover)
	for _, stop := range interruptions {
		if stop.name == "after the rename with the commit lost" {
			stop.stop(t, f, c.id)
		}
	}
	var dir []byte
	if err := f.h.QueryRow(deadline(t), `SELECT final_dir FROM admission_moves WHERE submission_id = ? AND state = 'open'`,
		c.id).Scan(&dir); err != nil {
		t.Fatalf("read the open entry: %v", err)
	}
	other, _ := keptPicture(t, 250)
	data, err := os.ReadFile(other.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.rootOf(t, c.id), string(dir), "cover.jpg"), data, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.in.admitPass(deadline(t)); err == nil {
		t.Fatal("recovery committed rows over a changed cover.jpg")
	}
	if got := stateOf(t, f.h, c.id); got != "accepted" {
		t.Errorf("the album is %q, want accepted with its entry open", got)
	}
	if got := openEntries(t, f); got != 1 {
		t.Errorf("%d journal entries open, want 1", got)
	}
}
