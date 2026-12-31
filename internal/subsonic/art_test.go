package subsonic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/store"
)

// artLibrary is the browse fixture with pictures stored under a state
// directory: Blue Train and the Secret shelf's album carry a 600 x 400
// cover, and John Coltrane, the one artist with a MusicBrainz id, a
// 240 x 240 photo. Demo Tape carries no cover.
type artLibrary struct {
	*library
	stateDir     string
	cover, photo []byte
}

// testJPEG encodes a w x h JPEG whose pixels vary with seed, so two
// pictures never share bytes.
func testJPEG(t *testing.T, w, h int, seed uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x) + seed, G: uint8(y), B: seed, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// storePicture writes data where the pictures store keeps it, a file
// named by its SHA-256 under <state>/pictures/<first two hex>/, with its
// pictures row, and returns the hash and the row's id.
func (l *artLibrary) storePicture(t *testing.T, data []byte) ([]byte, id.ID) {
	t.Helper()
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:])
	dir := filepath.Join(l.stateDir, "pictures", name[:2])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".jpg"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	row := id.New()
	l.exec(t, `INSERT INTO pictures (id, hash, width, height, bytes, created_at) VALUES (?, ?, 1, 1, ?, 1)`, row, sum[:], len(data))
	return sum[:], row
}

func (l *artLibrary) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := l.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func openArtLibrary(t *testing.T) *artLibrary {
	t.Helper()
	l := &artLibrary{library: openLibrary(t), stateDir: t.TempDir()}
	l.cover = testJPEG(t, 600, 400, 1)
	l.photo = testJPEG(t, 240, 240, 2)
	coverHash, _ := l.storePicture(t, l.cover)
	l.exec(t, `UPDATE albums SET cover_hash = ? WHERE id IN (?, ?)`, coverHash, l.blueTrain, l.secret)
	_, photoRow := l.storePicture(t, l.photo)
	sub := l.readID(t, `SELECT submission_id FROM albums WHERE id = ?`, l.blueTrain)
	l.exec(t, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, picture_id, state, updated_at)
		VALUES (?, ?, 'John Coltrane', ?, ?, 'found', 1)`, id.New(), coltraneMBID, sub, photoRow)
	return l
}

// server is the music API over l, signed in as member, reading pictures
// through the real store over l's state directory.
func (l *artLibrary) server(t *testing.T) *Server {
	t.Helper()
	pics, err := pictures.Open(l.stateDir, l.h, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         l.h,
		Pictures:      pics,
		StateDir:      l.stateDir,
		Authenticator: memberAuth{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
}

func coverArt(s *Server, query string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/dubplate/rest/getCoverArt.view?"+query+"&"+signedIn, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// picture checks rec is a JPEG answer under a cover's one-year cache
// and returns its size in pixels.
func picture(t *testing.T, rec *httptest.ResponseRecorder) image.Point {
	t.Helper()
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=31536000" {
		t.Errorf("Cache-Control %q, want private, max-age=31536000", cc)
	}
	return anyPicture(t, rec)
}

// placeholderAnswer checks rec is a JPEG answer a client revalidates on
// each use, so a cover the library gains later shows at once.
func placeholderAnswer(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("Cache-Control %q, want private, no-cache", cc)
	}
	anyPicture(t, rec)
}

// anyPicture checks rec is a JPEG answer, a cover or the placeholder,
// and returns its size in pixels.
func anyPicture(t *testing.T, rec *httptest.ResponseRecorder) image.Point {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type %q, want image/jpeg", ct)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Errorf("Content-Security-Policy %q, want default-src 'none'; sandbox", csp)
	}
	if rec.Header().Get("ETag") == "" {
		t.Error("no ETag")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("the body is no JPEG: %v", err)
	}
	return image.Pt(cfg.Width, cfg.Height)
}

// TestCoverArt proves getCoverArt answers a cover sized by size, the
// stored picture with no size, a song's album cover, an artist's photo,
// 304 on its ETag, a placeholder of at least 2,000 bytes for an id with
// no picture, and error 10 for no id. Fixture state: populated, Blue
// Train and the Secret shelf's album with a stored cover, Coltrane with
// a photo, Demo Tape with none; the Secret shelf is other's private
// collection, so its album, song, and artists answer as an unknown id.
func TestCoverArt(t *testing.T) {
	l := openArtLibrary(t)
	s := l.server(t)

	t.Run("a 300 px cover", func(t *testing.T) {
		rec := coverArt(s, "id="+l.blueTrain.String()+"&size=300")
		if got := picture(t, rec); got != image.Pt(300, 200) {
			t.Errorf("size %v, want (300,200)", got)
		}
	})
	t.Run("the stored cover with no size", func(t *testing.T) {
		rec := coverArt(s, "id="+l.blueTrain.String())
		picture(t, rec)
		if !bytes.Equal(rec.Body.Bytes(), l.cover) {
			t.Errorf("the body is %d bytes, not the stored %d", rec.Body.Len(), len(l.cover))
		}
	})
	t.Run("a size past the stored one", func(t *testing.T) {
		rec := coverArt(s, "id="+l.blueTrain.String()+"&size=4000")
		picture(t, rec)
		if !bytes.Equal(rec.Body.Bytes(), l.cover) {
			t.Errorf("the body is %d bytes, not the stored %d", rec.Body.Len(), len(l.cover))
		}
	})
	t.Run("a song's album cover", func(t *testing.T) {
		album := coverArt(s, "id="+l.blueTrain.String()+"&size=120")
		song := coverArt(s, "id="+l.blueOne.String()+"&size=120")
		if got := picture(t, song); got != image.Pt(120, 80) {
			t.Errorf("size %v, want (120,80)", got)
		}
		if !bytes.Equal(song.Body.Bytes(), album.Body.Bytes()) {
			t.Error("the song's cover differs from its album's")
		}
	})
	t.Run("an artist's photo", func(t *testing.T) {
		rec := coverArt(s, "id="+l.coltrane.String())
		picture(t, rec)
		if !bytes.Equal(rec.Body.Bytes(), l.photo) {
			t.Errorf("the body is %d bytes, not the photo's %d", rec.Body.Len(), len(l.photo))
		}
	})
	t.Run("304 on its ETag", func(t *testing.T) {
		first := coverArt(s, "id="+l.blueTrain.String()+"&size=300")
		tag := first.Header().Get("ETag")
		again := coverArt(s, "id="+l.blueTrain.String()+"&size=300", "If-None-Match", tag)
		if again.Code != http.StatusNotModified {
			t.Errorf("status %d with If-None-Match %s, want 304", again.Code, tag)
		}
		if again.Body.Len() != 0 {
			t.Errorf("a 304 carries %d bytes", again.Body.Len())
		}
		other := coverArt(s, "id="+l.blueTrain.String()+"&size=120")
		if other.Header().Get("ETag") == tag {
			t.Errorf("sizes 300 and 120 share ETag %s", tag)
		}
	})

	var placeholder []byte
	for _, tt := range []struct{ name, query string }{
		{"an album with no cover", "id=" + l.demoTape.String()},
		{"an album with no cover, sized small", "id=" + l.demoTape.String() + "&size=30"},
		{"a song with no cover", "id=" + l.demoOne.String()},
		{"an artist with no MusicBrainz id", "id=" + l.nightOwls.String()},
	} {
		t.Run("placeholder for "+tt.name, func(t *testing.T) {
			rec := coverArt(s, tt.query)
			placeholderAnswer(t, rec)
			if rec.Body.Len() < 2000 {
				t.Errorf("the placeholder is %d bytes, want at least 2,000", rec.Body.Len())
			}
			if placeholder == nil {
				placeholder = rec.Body.Bytes()
			} else if !bytes.Equal(rec.Body.Bytes(), placeholder) {
				t.Error("placeholders differ")
			}
		})
	}
	t.Run("placeholder for a cover whose file is gone", func(t *testing.T) {
		gone := sha256.Sum256([]byte("no such picture"))
		l.exec(t, `UPDATE albums SET cover_hash = ? WHERE id = ?`, gone[:], l.demoTape)
		defer l.exec(t, `UPDATE albums SET cover_hash = NULL WHERE id = ?`, l.demoTape)
		rec := coverArt(s, "id="+l.demoTape.String())
		placeholderAnswer(t, rec)
		if !bytes.Equal(rec.Body.Bytes(), placeholder) {
			t.Errorf("the body is %d bytes, not the placeholder's %d", rec.Body.Len(), len(placeholder))
		}
	})

	t.Run("error 0, never cached, for a damaged picture", func(t *testing.T) {
		damaged, _ := l.storePicture(t, []byte("\xff\xd8 not a JPEG"))
		l.exec(t, `UPDATE albums SET cover_hash = ? WHERE id = ?`, damaged, l.demoTape)
		defer l.exec(t, `UPDATE albums SET cover_hash = NULL WHERE id = ?`, l.demoTape)
		for _, size := range []string{"", "&size=30"} {
			rec := coverArt(s, "f=json&id="+l.demoTape.String()+size)
			if want := jsonFailed("0", "The server could not read the picture."); rec.Body.String() != want {
				t.Errorf("got  %s\nwant %s", rec.Body.String(), want)
			}
			for _, h := range []string{"ETag", "Cache-Control", "Content-Security-Policy"} {
				if v := rec.Header().Get(h); v != "" {
					t.Errorf("an error answer carries %s: %s", h, v)
				}
			}
		}
	})

	for _, tt := range []struct{ name, query, want string }{
		{"error 10 for no id", "f=json", jsonFailed("10", "Required parameter is missing: id.")},
		{"error 10 for no id, XML", "", xmlFailed("10", "Required parameter is missing: id.")},
		{"error 0 for a negative size", "f=json&size=-1&id=" + l.blueTrain.String(), jsonFailed("0", "Invalid value for parameter: size.")},
		{"error 70 for a malformed id", "f=json&id=al-1", jsonFailed("70", notFoundMessage)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := coverArt(s, tt.query)
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}

	unknown := id.New().String()
	for _, tt := range []struct{ name, private string }{
		{"album", l.secret.String()},
		{"song", l.secretOne.String()},
		{"artist", l.hiddenBand.String()},
		{"artist on a hidden track", l.ghost.String()},
	} {
		for _, f := range []string{"json", "xml"} {
			t.Run("another member's private "+tt.name+" "+f, func(t *testing.T) {
				priv := coverArt(s, "f="+f+"&id="+tt.private).Body.String()
				unk := coverArt(s, "f="+f+"&id="+unknown).Body.String()
				if priv != unk {
					t.Errorf("the private id answers\n%s\nbut an unknown one\n%s", priv, unk)
				}
				if !strings.Contains(priv, `"code":70`) && !strings.Contains(priv, `code="70"`) {
					t.Errorf("the private id answers %s, want error 70", priv)
				}
			})
		}
	}
}

// busyPictures is a picture store whose sizing queue is full.
type busyPictures struct{ Pictures }

func (busyPictures) Sized(context.Context, []byte, int) ([]byte, error) {
	return nil, fmt.Errorf("%w: too many covers to size at once", ErrPicturesBusy)
}

// TestCoverArtAnswersAFullQueue proves getCoverArt answers a full sizing
// queue as error 0 that no client caches, never as the placeholder, and
// logs no error.
// Fixture state: populated, Blue Train with a stored cover.
func TestCoverArtAnswersAFullQueue(t *testing.T) {
	l := openArtLibrary(t)
	s := l.server(t)
	s.cfg.Pictures = busyPictures{s.cfg.Pictures}
	var logs bytes.Buffer
	s.cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	rec := coverArt(s, "f=json&size=300&id="+l.blueTrain.String())
	if want := jsonFailed("0", "The server could not read the picture."); rec.Body.String() != want {
		t.Errorf("got  %s\nwant %s", rec.Body.String(), want)
	}
	for _, h := range []string{"ETag", "Cache-Control"} {
		if v := rec.Header().Get(h); v != "" {
			t.Errorf("a busy answer carries %s: %s", h, v)
		}
	}
	if strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("a busy answer logs an error:\n%s", logs.String())
	}
}
