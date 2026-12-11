package main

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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// seedAcceptedAlbum writes an accepted, unlisted album submission by
// the member at address, with one extra, cover.jpg, staged as a tus
// upload under staging, and returns the submission's id.
func seedAcceptedAlbum(t *testing.T, h *store.Handle, staging, address string, cover []byte) id.ID {
	t.Helper()
	sub, collection, file := id.New(), id.New(), id.New()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var member id.ID
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE address = ?`, address).Scan(&member); err != nil {
			return err
		}
		for _, q := range []struct {
			query string
			args  []any
		}{
			{`INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES (?, 'Library', ?, ?, 'group', 'server')`,
				[]any{collection, []byte("library"), member}},
			{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
				declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'accepted', 'own_recording', 1, 1, 1, 1)`,
				[]any{sub, member, collection}},
			{`INSERT INTO submission_events (id, submission_id, seq, at, kind) VALUES (?, ?, 1, 1, 'accepted')`,
				[]any{id.New(), sub}},
			{`INSERT INTO submission_files (id, submission_id, rel_path, size, role) VALUES (?, ?, ?, ?, 'extra')`,
				[]any{file, sub, []byte("cover.jpg"), len(cover)}},
		} {
			if _, err := tx.Exec(ctx, q.query, q.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed an accepted album: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(staging, "tus"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "tus", file.String()), cover, 0o644); err != nil {
		t.Fatal(err)
	}
	return sub
}

// waitForCover waits for the fill to write sub's cover row and returns
// its picture's hash in hex.
func waitForCover(t *testing.T, h *store.Handle, sub id.ID) string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var hash []byte
		err := h.QueryRow(t.Context(), `SELECT p.hash FROM covers c JOIN pictures p ON p.id = c.picture_id
			WHERE c.submission_id = ? AND c.state = 'found'`, sub).Scan(&hash)
		if err == nil {
			return hex.EncodeToString(hash)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("read the cover row: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the fill wrote no cover row within 20 seconds")
	return ""
}

// TestPictureRouteAnswers is the walking skeleton: an accepted album's
// own cover.jpg is filled by the running server and reaches a member
// through the route, with each header the wire names, while a visitor
// with no session and an unknown hash meet the one 404.
func TestPictureRouteAnswers(t *testing.T) {
	environ := rosterAPIEnviron(t)
	srv, prefix, _, err := startServeShell(t, t.Context(), environ)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("close the serve build: %v", err)
		}
	})
	img := image.NewRGBA(image.Rect(0, 0, 800, 800))
	for y := range 800 {
		for x := range 800 {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var cover bytes.Buffer
	if err := jpeg.Encode(&cover, img, nil); err != nil {
		t.Fatal(err)
	}
	sub := seedAcceptedAlbum(t, srv.store, environValue(environ, "DUBPLATE_STAGING_DIR"), rosterMemberAddress, cover.Bytes())
	name := waitForCover(t, srv.store, sub)

	handler := srv.shell.Handler()
	member := mintServeSession(t, environ, rosterMemberAddress, time.Now())
	send := func(method, path, session string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		// The shell refuses a cross-site write before any route, so the
		// request comes from the page's own origin.
		handler.ServeHTTP(rec, sessionRequest(method, prefix.String()+path, session, "same-origin", ""))
		return rec
	}
	path := "/pictures/" + name + ".jpg"

	t.Run("a member", func(t *testing.T) {
		rec := send(http.MethodGet, path, member)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET = %d %.80q, want 200", rec.Code, rec.Body)
		}
		if sum := sha256.Sum256(rec.Body.Bytes()); hex.EncodeToString(sum[:]) != name {
			t.Errorf("body hashes to %x, want %s", sum, name)
		}
		if cfg, err := jpeg.DecodeConfig(bytes.NewReader(rec.Body.Bytes())); err != nil || cfg.Width != 800 || cfg.Height != 800 {
			t.Errorf("body is %v, %d x %d; want the 800 x 800 cover re-encoded", err, cfg.Width, cfg.Height)
		}
		if bytes.Equal(rec.Body.Bytes(), cover.Bytes()) {
			t.Error("the route served the uploaded bytes as received")
		}
		for k, v := range map[string]string{
			"Content-Type":                 "image/jpeg",
			"Cache-Control":                "private, max-age=31536000, immutable",
			"ETag":                         `"` + name + `"`,
			"Content-Security-Policy":      "default-src 'none'; sandbox",
			"Cross-Origin-Resource-Policy": "same-origin",
		} {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
	})
	t.Run("a signed-out request", func(t *testing.T) {
		if rec := send(http.MethodGet, path, ""); rec.Code != http.StatusNotFound || rec.Body.String() != wantNotFoundBody {
			t.Errorf("GET = %d %.60q, want the shell's 404", rec.Code, rec.Body)
		}
	})
	t.Run("an unknown hash", func(t *testing.T) {
		rec := send(http.MethodGet, "/pictures/"+strings.Repeat("0", 64)+".jpg", member)
		if rec.Code != http.StatusNotFound || rec.Body.String() != wantNotFoundBody {
			t.Errorf("GET = %d %.60q, want the shell's 404", rec.Code, rec.Body)
		}
	})
	t.Run("a POST", func(t *testing.T) {
		rec := send(http.MethodPost, path, member)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST = %d, want 405", rec.Code)
		}
		if signedOut := send(http.MethodPost, path, ""); signedOut.Code != http.StatusNotFound {
			t.Errorf("a signed-out POST = %d, want the 404 before the method check", signedOut.Code)
		}
	})
	t.Run("a path holding ..", func(t *testing.T) {
		rec := send(http.MethodGet, "/pictures/.."+name[2:]+".jpg", member)
		if rec.Code != http.StatusNotFound || rec.Body.String() != wantNotFoundBody {
			t.Errorf("GET = %d %.60q, want the shell's 404", rec.Code, rec.Body)
		}
		// A whole ".." segment never reaches the route: the shell
		// refuses it as a path it will not clean.
		if seg := send(http.MethodGet, "/pictures/../store/db/dubplate.db", member); seg.Code != http.StatusBadRequest {
			t.Errorf("GET of a .. segment = %d, want the shell's 400", seg.Code)
		}
	})
}

// TestServeRefusesAMissingPicturesLeaf: serve over a state directory
// with no pictures leaf that it may not write refuses, naming the leaf.
// That is the deployed case: the serve unit's sandbox makes the state
// directory read-only and grants only the leaves deploy.sh created.
// Over a writable state directory serve creates the leaf, as auth.Open
// creates its own. Fixture: the auth and store leaves exist, the
// pictures leaf does not, and the state directory is then made
// read-only.
func TestServeRefusesAMissingPicturesLeaf(t *testing.T) {
	environ := serveAuthEnviron(t)
	stateDir := environValue(environ, "DUBPLATE_STATE_DIR")
	requireServeStarts(t, environ)
	if info, err := os.Stat(filepath.Join(stateDir, "pictures")); err != nil || !info.IsDir() {
		t.Fatalf("serve over a writable state directory left no pictures leaf: %v", err)
	}

	// Root writes through a 0500 directory, so the refusal can't be
	// staged for it.
	if os.Geteuid() == 0 {
		t.Skip("root ignores the read-only state directory")
	}
	environ = serveAuthEnviron(t)
	stateDir = environValue(environ, "DUBPLATE_STATE_DIR")
	for _, leaf := range []string{"auth", "store"} {
		if err := os.Mkdir(filepath.Join(stateDir, leaf), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(stateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o700) })
	requireServeRefuses(t, environ, filepath.Join(stateDir, "pictures"), "does not exist")
}
