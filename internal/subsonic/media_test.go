package subsonic

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// shelf is the browse fixture with its files on disk under a library
// root: every track's original, and three extras beside Blue Train's
// tracks, one in a subfolder. Each file's bytes are distinct, so a body
// names the file it came from. outside is a file beside the library
// root, under no collection's root.
type shelf struct {
	*library
	root    string
	files   map[string][]byte
	outside string
	// stateDir is the state directory the server reads copies from. A
	// test that streams copies sets it.
	stateDir string
}

// outsideBytes are the contents of the file under no collection's root.
// No answer may carry them.
var outsideBytes = []byte("outside every collection: never served")

func openShelf(t *testing.T) *shelf {
	t.Helper()
	base := t.TempDir()
	s := &shelf{library: openLibrary(t), root: filepath.Join(base, "music"), files: map[string][]byte{},
		outside: filepath.Join(base, "outside.flac")}
	for i, rel := range []string{
		"library/John Coltrane/Blue Train/01 Blue Train.flac",
		"library/John Coltrane/Blue Train/02 Moment's Notice.flac",
		"library/John Coltrane/Blue Train/cover.jpg",
		"library/John Coltrane/Blue Train/booklet.pdf",
		"library/John Coltrane/Blue Train/Scans/Back Cover.jpg",
		"demo/Night Owls/Demo Tape/01 Hoot.flac",
		"secret/Hidden Band/Secret Sessions/01 Whisper.flac",
	} {
		data := append([]byte("fLaC"), bytes.Repeat([]byte{byte('a' + i)}, 3000+i)...)
		s.write(t, rel, data)
	}
	if err := os.WriteFile(s.outside, outsideBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	return s
}

// write puts data at rel under the library root and remembers it.
func (s *shelf) write(t *testing.T, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(s.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	s.files[rel] = data
}

// update runs fn in one write to the shelf's store.
func (s *shelf) update(t *testing.T, fn func(context.Context, *store.Tx) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := s.h.Update(ctx, fn); err != nil {
		t.Fatal(err)
	}
}

// server is the music API over the shelf, signed in as member.
func (s *shelf) server() *Server {
	return New(Config{
		Prefix:        "/dubplate",
		Version:       "test",
		Store:         s.h,
		LibraryRoot:   s.root,
		StateDir:      s.stateDir,
		Now:           time.Now,
		Authenticator: memberAuth{},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})
}

func media(s *Server, method, query string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/dubplate/rest/"+query+"&"+signedIn, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// The error answers the media methods give, in JSON.
var (
	notFoundJSON    = jsonFailed("70", "The requested data was not found.")
	songOrAlbumJSON = jsonFailed("50", "dubplate downloads one song or one album at a time.")
	unreadableJSON  = jsonFailed("0", "The server could not read the file.")
)

// TestStreamOriginal proves stream serves a track's original as a
// complete file: whole, by range, and under each spelling of the
// original's format, typed audio/flac, past the server's write timeout,
// and only for a song the member can see. Fixture state: populated, with
// every track's file on disk; the Secret shelf's song is other's private
// one.
func TestStreamOriginal(t *testing.T) {
	sh := openShelf(t)
	s := sh.server()
	blue := sh.files["library/John Coltrane/Blue Train/01 Blue Train.flac"]
	hoot := sh.files["demo/Night Owls/Demo Tape/01 Hoot.flac"]

	for _, tt := range []struct {
		name, query string
		want        []byte
	}{
		{"no format", "stream?id=" + sh.blueOne.String(), blue},
		{"format=raw", "stream.view?format=raw&id=" + sh.blueOne.String(), blue},
		{"the member's private song", "stream?id=" + sh.demoOne.String(), hoot},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := media(s, http.MethodGet, tt.query)
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), tt.want) {
				t.Fatalf("GET %s = %d with %d bytes, want 200 with the original's %d", tt.query, rec.Code, rec.Body.Len(), len(tt.want))
			}
			h := rec.Header()
			if got := h.Get("Content-Length"); got != strconv.Itoa(len(tt.want)) {
				t.Errorf("Content-Length = %q, want %d", got, len(tt.want))
			}
			if got := h.Get("Content-Type"); got != "audio/flac" {
				t.Errorf("Content-Type = %q, want audio/flac", got)
			}
			if got := h.Get("Accept-Ranges"); got != "bytes" {
				t.Errorf("Accept-Ranges = %q, want bytes", got)
			}
			if got := h.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
				t.Errorf("Content-Security-Policy = %q, want the sandbox", got)
			}
		})
	}

	t.Run("a range", func(t *testing.T) {
		rec := media(s, http.MethodGet, "stream?id="+sh.blueOne.String(), "Range", "bytes=0-1")
		if rec.Code != http.StatusPartialContent || rec.Body.String() != "fL" {
			t.Fatalf("Range bytes=0-1 = %d %q, want 206 \"fL\"", rec.Code, rec.Body)
		}
		if got, want := rec.Header().Get("Content-Range"), "bytes 0-1/"+strconv.Itoa(len(blue)); got != want {
			t.Errorf("Content-Range = %q, want %q", got, want)
		}
		if got := rec.Header().Get("Content-Type"); got != "audio/flac" {
			t.Errorf("Content-Type = %q, want audio/flac", got)
		}
	})

	t.Run("a later range", func(t *testing.T) {
		rec := media(s, http.MethodGet, "stream?id="+sh.blueOne.String(), "Range", "bytes=3000-")
		if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), blue[3000:]) {
			t.Fatalf("Range bytes=3000- = %d with %d bytes, want 206 with %d", rec.Code, rec.Body.Len(), len(blue)-3000)
		}
	})

	t.Run("head", func(t *testing.T) {
		rec := media(s, http.MethodHead, "stream?id="+sh.blueOne.String())
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Length") != strconv.Itoa(len(blue)) || rec.Body.Len() != 0 {
			t.Errorf("HEAD = %d, Content-Length %q, %d body bytes; want 200, %d, none", rec.Code, rec.Header().Get("Content-Length"), rec.Body.Len(), len(blue))
		}
	})

	unknown := media(s, http.MethodGet, "stream?f=json&id="+id.New().String()).Body.String()
	if unknown != notFoundJSON {
		t.Fatalf("an unknown id = %s, want %s", unknown, notFoundJSON)
	}
	for _, tt := range []struct{ name, query, want string }{
		{"another member's private song answers as an unknown id", "stream?f=json&id=" + sh.secretOne.String(), unknown},
		{"no id", "stream?f=json", jsonFailed("10", "Required parameter is missing: id.")},
		{"a malformed id", "stream?f=json&id=../../etc/passwd", unknown},
		{"an album", "stream?f=json&id=" + sh.blueTrain.String(), jsonFailed("50", "dubplate streams one song at a time.")},
		{"an artist", "stream?f=json&id=" + sh.coltrane.String(), jsonFailed("50", "dubplate streams one song at a time.")},
		{"a music folder", "stream?f=json&id=2", jsonFailed("50", "dubplate streams one song at a time.")},
		{"another member's private music folder", "stream?f=json&id=3", unknown},
		{"another member's private album", "stream?f=json&id=" + sh.secret.String(), unknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := media(s, http.MethodGet, tt.query)
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("GET %s\n got %s\nwant %s", tt.query, got, tt.want)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want the envelope's", ct)
			}
		})
	}

	t.Run("a file gone from the disk", func(t *testing.T) {
		if err := os.Remove(filepath.Join(sh.root, "library/John Coltrane/Blue Train/02 Moment's Notice.flac")); err != nil {
			t.Fatal(err)
		}
		if got := media(s, http.MethodGet, "stream?f=json&id="+sh.blueTwo.String()).Body.String(); got != unreadableJSON {
			t.Errorf("got %s, want %s", got, unreadableJSON)
		}
	})

	// The serve shell cuts every response at its write timeout unless
	// the handler moves its own deadline. A timeout of 1ns has passed
	// before any handler writes, so only a moved deadline delivers.
	t.Run("past the write timeout", func(t *testing.T) {
		for _, tt := range []struct {
			query string
			least int
		}{
			{"stream?id=" + sh.blueOne.String(), len(blue)},
			{"download?id=" + sh.demoTape.String(), len(hoot)},
		} {
			body, err := overSlowServer(t, s, tt.query)
			if err != nil {
				t.Fatalf("GET %s: %v", tt.query, err)
			}
			if len(body) < tt.least {
				t.Errorf("GET %s read %d bytes, want at least %d", tt.query, len(body), tt.least)
			}
		}
	})
}

// overSlowServer GETs query from s served over loopback by a server whose
// write timeout is 1ns, and returns the whole body.
func overSlowServer(t *testing.T, s *Server, query string) ([]byte, error) {
	t.Helper()
	srv := httptest.NewUnstartedServer(s)
	srv.Config.WriteTimeout = time.Nanosecond
	srv.Start()
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL + "/dubplate/rest/" + query + "&" + signedIn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(resp.Body)
}

// TestDownload proves download answers a song as its file and an album
// as a zip in the library's layout, extras kept by name, and refuses
// every other kind of id with error 50, while an id the member cannot
// see stays unknown. Fixture state: populated, with Blue Train's three
// extras on disk, one in a subfolder.
func TestDownload(t *testing.T) {
	sh := openShelf(t)
	s := sh.server()

	t.Run("a song", func(t *testing.T) {
		want := sh.files["library/John Coltrane/Blue Train/02 Moment's Notice.flac"]
		rec := media(s, http.MethodGet, "download?id="+sh.blueTwo.String())
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Fatalf("= %d with %d bytes, want 200 with %d", rec.Code, rec.Body.Len(), len(want))
		}
		h := rec.Header()
		if got := h.Get("Content-Type"); got != "audio/flac" {
			t.Errorf("Content-Type = %q, want audio/flac", got)
		}
		if got, want := h.Get("Content-Disposition"), `attachment; filename="02 Moment's Notice.flac"`; got != want {
			t.Errorf("Content-Disposition = %q, want %q", got, want)
		}
		if got := h.Get("Content-Length"); got != strconv.Itoa(len(want)) {
			t.Errorf("Content-Length = %q, want %d", got, len(want))
		}
	})

	t.Run("an album", func(t *testing.T) {
		// An extra executable on disk is a plain file in the zip.
		if err := os.Chmod(filepath.Join(sh.root, "library/John Coltrane/Blue Train/booklet.pdf"), 0o755); err != nil {
			t.Fatal(err)
		}
		rec := media(s, http.MethodGet, "download.view?id="+sh.blueTrain.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("= %d %s, want 200", rec.Code, rec.Body)
		}
		h := rec.Header()
		if got := h.Get("Content-Type"); got != "application/zip" {
			t.Errorf("Content-Type = %q, want application/zip", got)
		}
		if got, want := h.Get("Content-Disposition"), `attachment; filename="Blue Train.zip"`; got != want {
			t.Errorf("Content-Disposition = %q, want %q", got, want)
		}
		if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := h.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
			t.Errorf("Content-Security-Policy = %q, want the sandbox", got)
		}
		checkZip(t, rec.Body.Bytes(), sh.files, []string{
			"library/John Coltrane/Blue Train/01 Blue Train.flac",
			"library/John Coltrane/Blue Train/02 Moment's Notice.flac",
			"library/John Coltrane/Blue Train/Scans/Back Cover.jpg",
			"library/John Coltrane/Blue Train/booklet.pdf",
			"library/John Coltrane/Blue Train/cover.jpg",
		})
	})

	// The one-track albums of a separate-tracks upload share a
	// directory, so an album there is its tracks and nothing beside them.
	t.Run("an album in a shared directory", func(t *testing.T) {
		sh.update(t, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE albums SET unit = 'track' WHERE id = ?`, sh.demoTape)
			return err
		})
		sh.write(t, "demo/Night Owls/Demo Tape/01 Someone Else.flac", []byte("fLaC another album's track"))
		rec := media(s, http.MethodGet, "download?id="+sh.demoTape.String())
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
			t.Fatalf("= %d %q, want 200 application/zip", rec.Code, rec.Header().Get("Content-Type"))
		}
		checkZip(t, rec.Body.Bytes(), sh.files, []string{"demo/Night Owls/Demo Tape/01 Hoot.flac"})
	})

	unknown := media(s, http.MethodGet, "download?f=json&id="+id.New().String()).Body.String()
	if unknown != notFoundJSON {
		t.Fatalf("an unknown id = %s, want %s", unknown, notFoundJSON)
	}
	for _, tt := range []struct{ name, query, want string }{
		{"an artist", "download?f=json&id=" + sh.coltrane.String(), songOrAlbumJSON},
		{"an artist only a track credits", "download?f=json&id=" + sh.chambers.String(), songOrAlbumJSON},
		{"an artist, xml", "download?id=" + sh.coltrane.String(),
			xmlFailed("50", "dubplate downloads one song or one album at a time.")},
		{"an artist only hidden music credits", "download?f=json&id=" + sh.hiddenBand.String(), unknown},
		{"another member's private album", "download?f=json&id=" + sh.secret.String(), unknown},
		{"another member's private song", "download?f=json&id=" + sh.secretOne.String(), unknown},
		{"a music folder", "download?f=json&id=1", songOrAlbumJSON},
		{"another member's private music folder", "download?f=json&id=3", unknown},
		{"a number that names no music folder", "download?f=json&id=99", unknown},
		{"no id", "download?f=json", jsonFailed("10", "Required parameter is missing: id.")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := media(s, http.MethodGet, tt.query).Body.String(); got != tt.want {
				t.Errorf("GET %s\n got %s\nwant %s", tt.query, got, tt.want)
			}
		})
	}
}

// checkZip reads body as a zip and checks that it holds exactly the
// entries names, in that order, each stored whole as a plain 0644 file
// with the bytes files holds for it, named by its path under its
// collection's root.
func checkZip(t *testing.T, body []byte, files map[string][]byte, names []string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("read the zip: %v", err)
	}
	var got []string
	for _, f := range zr.File {
		got = append(got, f.Name)
	}
	var want []string
	for _, n := range names {
		_, under, _ := strings.Cut(n, "/")
		want = append(want, under)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("entries\n got %q\nwant %q", got, want)
	}
	for i, f := range zr.File {
		if f.Method != zip.Store {
			t.Errorf("%s: method %d, want stored", f.Name, f.Method)
		}
		if f.Mode() != 0o644 {
			t.Errorf("%s: mode %v, want -rw-r--r--", f.Name, f.Mode())
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if !bytes.Equal(data, files[names[i]]) {
			t.Errorf("%s: %d bytes that differ from the file's %d", f.Name, len(data), len(files[names[i]]))
		}
	}
}

// TestStreamPathEscape proves no row reaches a file outside its
// collection's root: a track that is a symlink out of the root, a row
// whose path climbs out with "..", and an absolute row each answer as
// unreadable; an album whose tracks are not all regular files under its
// root is refused whole; and an extra that is a symlink out is left out
// of the album's zip. Fixture state: populated, then each row or file renamed
// to point outside, with the outside file's bytes known.
func TestStreamPathEscape(t *testing.T) {
	sh := openShelf(t)
	s := sh.server()

	blueFile := filepath.Join(sh.root, "library/John Coltrane/Blue Train/01 Blue Train.flac")
	if err := os.Remove(blueFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sh.outside, blueFile); err != nil {
		t.Fatal(err)
	}
	// A track whose row climbs into another collection, and one whose
	// row is absolute. The store's CHECK refuses both, so the rows are
	// written with checks off, as a corrupt or hand-edited store holds
	// them.
	sh.update(t, func(ctx context.Context, tx *store.Tx) error {
		for _, q := range []string{
			`PRAGMA ignore_check_constraints = ON`,
			`UPDATE tracks SET rel_path = CAST('../secret/Hidden Band/Secret Sessions/01 Whisper.flac' AS BLOB) WHERE id = ?`,
			`UPDATE tracks SET rel_path = CAST(? AS BLOB) WHERE id = ?`,
			`PRAGMA ignore_check_constraints = OFF`,
		} {
			var args []any
			switch {
			case strings.Contains(q, "'../"):
				args = []any{sh.blueTwo}
			case strings.Contains(q, "CAST(?"):
				args = []any{sh.outside, sh.demoOne}
			}
			if _, err := tx.Exec(ctx, q, args...); err != nil {
				return err
			}
		}
		return nil
	})
	whisper := sh.files["secret/Hidden Band/Secret Sessions/01 Whisper.flac"]

	for _, tt := range []struct{ name, query string }{
		{"a symlink, stream", "stream?f=json&id=" + sh.blueOne.String()},
		{"a symlink, download", "download?f=json&id=" + sh.blueOne.String()},
		{"a .. row, stream", "stream?f=json&id=" + sh.blueTwo.String()},
		{"a .. row, download", "download?f=json&id=" + sh.blueTwo.String()},
		{"an absolute row", "stream?f=json&id=" + sh.demoOne.String()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := media(s, http.MethodGet, tt.query).Body.Bytes()
			if bytes.Contains(got, outsideBytes) || bytes.Contains(got, whisper) {
				t.Fatalf("GET %s served a file outside its root", tt.query)
			}
			if string(got) != unreadableJSON {
				t.Errorf("GET %s\n got %s\nwant %s", tt.query, got, unreadableJSON)
			}
		})
	}

	// Blue Train's directory no longer holds two of the tracks the store
	// records for it as regular files under its root: one is a symlink
	// out, and the other's row climbs out. The album is refused whole,
	// never sent as a zip short of them.
	t.Run("an album's zip", func(t *testing.T) {
		got := media(s, http.MethodGet, "download?f=json&id="+sh.blueTrain.String()).Body.Bytes()
		if bytes.Contains(got, outsideBytes) || bytes.Contains(got, whisper) {
			t.Fatal("the answer carries a file outside its root")
		}
		if string(got) != unreadableJSON {
			t.Errorf("got %s, want %s", got, unreadableJSON)
		}
	})

	// On a fresh shelf, an extra that is a symlink out is passed over,
	// and the rest of the album zips.
	t.Run("an album's zip with a symlinked extra", func(t *testing.T) {
		fresh := openShelf(t)
		extra := filepath.Join(fresh.root, "library/John Coltrane/Blue Train/cover.jpg")
		if err := os.Remove(extra); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(fresh.outside, extra); err != nil {
			t.Fatal(err)
		}
		rec := media(fresh.server(), http.MethodGet, "download?id="+fresh.blueTrain.String())
		if bytes.Contains(rec.Body.Bytes(), outsideBytes) {
			t.Fatal("the zip carries a file outside its root")
		}
		checkZip(t, rec.Body.Bytes(), fresh.files, []string{
			"library/John Coltrane/Blue Train/01 Blue Train.flac",
			"library/John Coltrane/Blue Train/02 Moment's Notice.flac",
			"library/John Coltrane/Blue Train/Scans/Back Cover.jpg",
			"library/John Coltrane/Blue Train/booklet.pdf",
		})
	})
}
