package subsonic

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// blueOneKeyDir is Blue Train's first track's copies directory under the
// state directory: the browse fixture gives it the audio key of sixteen
// 0x01 bytes, so its hex is "01" sixteen times, filed under its first
// two hex digits.
const blueOneKeyDir = "copies/01/01010101010101010101010101010101"

// copyShelf is the media fixture with a state directory beside it, for
// the lossy copies.
type copyShelf struct {
	*shelf
	stateDir string
}

func openCopyShelf(t *testing.T) *copyShelf {
	t.Helper()
	s := &copyShelf{shelf: openShelf(t), stateDir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(s.stateDir, "copies"), 0o700); err != nil {
		t.Fatal(err)
	}
	return s
}

// server is the music API over the shelf and its state directory,
// signed in as member.
func (s *copyShelf) server() *Server {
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

// writeCopy puts data at the rung file name under Blue Train's first
// track's copies directory.
func (s *copyShelf) writeCopy(t *testing.T, name string, data []byte) {
	t.Helper()
	dir := filepath.Join(s.stateDir, blueOneKeyDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// copyBytes are the distinct contents of each rung's fake copy, so a
// body names the rung it came from.
var copyBytes = map[string][]byte{
	"128.ogg": bytes.Repeat([]byte("OggS-128-"), 400),
	"96.ogg":  bytes.Repeat([]byte("OggS-96-"), 380),
	"64.ogg":  bytes.Repeat([]byte("OggS-64-"), 360),
	"256.mp3": bytes.Repeat([]byte("ID3-256-"), 500),
	"192.mp3": bytes.Repeat([]byte("ID3-192-"), 450),
	"128.mp3": bytes.Repeat([]byte("ID3-128-"), 420),
}

// TestStreamRungs proves stream answers each row of the playback spec's
// Streams table with its rung, under caps of none, 0, 64, 100, 200, and
// 320 kbps, each with its Content-Type, its Content-Length, and 206 on a
// range. Fixture state: populated, with every rung's copy of Blue
// Train's first track in the copies leaf; the Secret shelf's song is
// other's private one.
func TestStreamRungs(t *testing.T) {
	sh := openCopyShelf(t)
	for name, data := range copyBytes {
		sh.writeCopy(t, name, data)
	}
	s := sh.server()
	const original = "original"
	blue := sh.files["library/John Coltrane/Blue Train/01 Blue Train.flac"]

	// Each row's want lists the rung for the caps in caps order.
	caps := []string{"", "0", "64", "100", "200", "320"}
	for _, row := range []struct {
		name, format string
		want         [6]string
	}{
		{"no format", "", [6]string{original, original, "64.ogg", "96.ogg", "128.ogg", "128.ogg"}},
		{"format=raw", "raw", [6]string{original, original, original, original, original, original}},
		{"format=opus", "opus", [6]string{"128.ogg", "128.ogg", "64.ogg", "96.ogg", "128.ogg", "128.ogg"}},
		{"format=mp3", "mp3", [6]string{"256.mp3", "256.mp3", "128.mp3", "128.mp3", "192.mp3", "256.mp3"}},
		{"format=aac", "aac", [6]string{"256.mp3", "256.mp3", "128.mp3", "128.mp3", "192.mp3", "256.mp3"}},
		{"format=ogg", "ogg", [6]string{"256.mp3", "256.mp3", "128.mp3", "128.mp3", "192.mp3", "256.mp3"}},
	} {
		for i, cp := range caps {
			query := "stream?id=" + sh.blueOne.String()
			if row.format != "" {
				query += "&format=" + row.format
			}
			if cp != "" {
				query += "&maxBitRate=" + cp
			}
			want, wantType := blue, "audio/flac"
			switch name := row.want[i]; {
			case name == original:
			case filepath.Ext(name) == ".ogg":
				want, wantType = copyBytes[name], "audio/ogg"
			default:
				want, wantType = copyBytes[name], "audio/mpeg"
			}
			t.Run(row.name+" cap "+cp, func(t *testing.T) {
				rec := media(s, http.MethodGet, query)
				if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
					t.Fatalf("GET %s = %d with %d bytes %.12q, want 200 with %s's %d", query, rec.Code, rec.Body.Len(), rec.Body.Bytes(), row.want[i], len(want))
				}
				h := rec.Header()
				if got := h.Get("Content-Type"); got != wantType {
					t.Errorf("Content-Type = %q, want %q", got, wantType)
				}
				if got := h.Get("Content-Length"); got != strconv.Itoa(len(want)) {
					t.Errorf("Content-Length = %q, want %d", got, len(want))
				}
				if got := h.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
					t.Errorf("Content-Security-Policy = %q, want the sandbox", got)
				}

				ranged := media(s, http.MethodGet, query, "Range", "bytes=4-9")
				if ranged.Code != http.StatusPartialContent || !bytes.Equal(ranged.Body.Bytes(), want[4:10]) {
					t.Fatalf("Range bytes=4-9 = %d %q, want 206 %q", ranged.Code, ranged.Body, want[4:10])
				}
				if got, wantRange := ranged.Header().Get("Content-Range"), "bytes 4-9/"+strconv.Itoa(len(want)); got != wantRange {
					t.Errorf("Content-Range = %q, want %q", got, wantRange)
				}
				if got := ranged.Header().Get("Content-Type"); got != wantType {
					t.Errorf("ranged Content-Type = %q, want %q", got, wantType)
				}
			})
		}
	}

	t.Run("head", func(t *testing.T) {
		rec := media(s, http.MethodHead, "stream?format=mp3&id="+sh.blueOne.String())
		want := strconv.Itoa(len(copyBytes["256.mp3"]))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Length") != want || rec.Body.Len() != 0 {
			t.Errorf("HEAD = %d, Content-Length %q, %d body bytes; want 200, %s, none", rec.Code, rec.Header().Get("Content-Length"), rec.Body.Len(), want)
		}
	})

	t.Run("a malformed cap is no cap", func(t *testing.T) {
		for _, cp := range []string{"fast", "-64", "1e3"} {
			rec := media(s, http.MethodGet, "stream?format=opus&maxBitRate="+cp+"&id="+sh.blueOne.String())
			if !bytes.Equal(rec.Body.Bytes(), copyBytes["128.ogg"]) {
				t.Errorf("maxBitRate=%s = %d with %.12q, want 128.ogg", cp, rec.Code, rec.Body.Bytes())
			}
		}
	})

	t.Run("format is read in any case", func(t *testing.T) {
		rec := media(s, http.MethodGet, "stream?format=MP3&maxBitRate=200&id="+sh.blueOne.String())
		if !bytes.Equal(rec.Body.Bytes(), copyBytes["192.mp3"]) {
			t.Errorf("format=MP3 = %d with %.12q, want 192.mp3", rec.Code, rec.Body.Bytes())
		}
	})

	unknown := media(s, http.MethodGet, "stream?f=json&format=opus&id=00000000000000000000000000000000").Body.String()
	if unknown != notFoundJSON {
		t.Fatalf("an unknown id = %s, want %s", unknown, notFoundJSON)
	}
	t.Run("another member's private song answers as an unknown id", func(t *testing.T) {
		if got := media(s, http.MethodGet, "stream?f=json&format=opus&id="+sh.secretOne.String()).Body.String(); got != unknown {
			t.Errorf("got %s, want %s", got, unknown)
		}
	})

	t.Run("past the write timeout", func(t *testing.T) {
		body, err := overSlowServer(t, s, "stream?format=mp3&id="+sh.blueOne.String())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(body, copyBytes["256.mp3"]) {
			t.Errorf("read %d bytes, want 256.mp3's %d", len(body), len(copyBytes["256.mp3"]))
		}
	})
}

// TestStreamBeforeCopies proves a stream that asks for a lossy copy the
// encoder has not made yet plays the original, typed audio/flac, and
// never waits. Fixture states: an empty copies leaf; a track whose
// directory holds every rung but the one asked for; a copies leaf
// missing from the state directory; a rung that is a directory; and a
// rung that is a symlink out of the leaf.
func TestStreamBeforeCopies(t *testing.T) {
	queries := []string{"format=opus", "format=mp3", "format=aac", "maxBitRate=64", "format=opus&maxBitRate=100"}
	check := func(t *testing.T, s *Server, blue []byte, id string) {
		t.Helper()
		for _, q := range queries {
			rec := media(s, http.MethodGet, "stream?"+q+"&id="+id)
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), blue) {
				t.Errorf("GET %s = %d with %d bytes %.12q, want the original's %d", q, rec.Code, rec.Body.Len(), rec.Body.Bytes(), len(blue))
				continue
			}
			if got := rec.Header().Get("Content-Type"); got != "audio/flac" {
				t.Errorf("GET %s Content-Type = %q, want audio/flac", q, got)
			}
		}
	}
	const blueRel = "library/John Coltrane/Blue Train/01 Blue Train.flac"

	t.Run("an empty leaf", func(t *testing.T) {
		sh := openCopyShelf(t)
		check(t, sh.server(), sh.files[blueRel], sh.blueOne.String())
	})

	t.Run("every rung but the one asked for", func(t *testing.T) {
		sh := openCopyShelf(t)
		sh.writeCopy(t, "128.ogg", copyBytes["128.ogg"])
		sh.writeCopy(t, "256.mp3", copyBytes["256.mp3"])
		s := sh.server()
		blue := sh.files[blueRel]
		for _, q := range []string{"format=opus&maxBitRate=100", "format=mp3&maxBitRate=200", "maxBitRate=64"} {
			rec := media(s, http.MethodGet, "stream?"+q+"&id="+sh.blueOne.String())
			if !bytes.Equal(rec.Body.Bytes(), blue) || rec.Header().Get("Content-Type") != "audio/flac" {
				t.Errorf("GET %s = %d %q with %.12q, want the original", q, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Bytes())
			}
		}
	})

	t.Run("no copies leaf", func(t *testing.T) {
		sh := openCopyShelf(t)
		if err := os.Remove(filepath.Join(sh.stateDir, "copies")); err != nil {
			t.Fatal(err)
		}
		check(t, sh.server(), sh.files[blueRel], sh.blueOne.String())
	})

	t.Run("a rung that is a directory", func(t *testing.T) {
		sh := openCopyShelf(t)
		if err := os.MkdirAll(filepath.Join(sh.stateDir, blueOneKeyDir, "128.ogg"), 0o700); err != nil {
			t.Fatal(err)
		}
		rec := media(sh.server(), http.MethodGet, "stream?format=opus&id="+sh.blueOne.String())
		if !bytes.Equal(rec.Body.Bytes(), sh.files[blueRel]) {
			t.Errorf("got %d with %.12q, want the original", rec.Code, rec.Body.Bytes())
		}
	})

	t.Run("a rung that links out of the leaf", func(t *testing.T) {
		sh := openCopyShelf(t)
		dir := filepath.Join(sh.stateDir, blueOneKeyDir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(sh.outside, filepath.Join(dir, "128.ogg")); err != nil {
			t.Fatal(err)
		}
		rec := media(sh.server(), http.MethodGet, "stream?format=opus&id="+sh.blueOne.String())
		if bytes.Contains(rec.Body.Bytes(), outsideBytes) {
			t.Fatalf("a symlinked rung served the file outside the leaf")
		}
		if !bytes.Equal(rec.Body.Bytes(), sh.files[blueRel]) {
			t.Errorf("got %d with %.12q, want the original", rec.Code, rec.Body.Bytes())
		}
	})
}
