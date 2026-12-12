package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// seedAlbums writes one accepted, unlisted album submission for each
// member address, in one collection, each with one extra, cover.jpg,
// staged as a tus upload under staging, and returns their ids in order.
func seedAlbums(t *testing.T, h *store.Handle, staging string, cover []byte, addresses ...string) []id.ID {
	t.Helper()
	collection := id.New()
	subs := make([]id.ID, len(addresses))
	files := make([]id.ID, len(addresses))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'Library', ?, (SELECT id FROM users WHERE address = ?), 'group', 'server')`,
			collection, []byte("library"), addresses[0]); err != nil {
			return err
		}
		for i, address := range addresses {
			subs[i], files[i] = id.New(), id.New()
			for _, q := range []struct {
				query string
				args  []any
			}{
				{`INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
					declared_bytes, reserved_bytes, created_at, updated_at)
					VALUES (?, (SELECT id FROM users WHERE address = ?), ?, 'album', 'files', 'accepted', 'own_recording', 1, 1, 1, 1)`,
					[]any{subs[i], address, collection}},
				{`INSERT INTO submission_events (id, submission_id, seq, at, kind) VALUES (?, ?, 1, ?, 'accepted')`,
					[]any{id.New(), subs[i], i + 1}},
				{`INSERT INTO submission_files (id, submission_id, rel_path, size, role) VALUES (?, ?, ?, ?, 'extra')`,
					[]any{files[i], subs[i], []byte("cover.jpg"), len(cover)}},
			} {
				if _, err := tx.Exec(ctx, q.query, q.args...); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed accepted albums: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(staging, "tus"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(staging, "tus", file.String()), cover, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return subs
}

// seedArtist writes an artist photo row first carried by sub, by the
// member at address, keyed by mbid or, when mbid is empty, by sub and
// name, and returns its id. A matched row carries its links already, an
// empty list, so the running server's fill never looks it up on
// MusicBrainz.
func seedArtist(t *testing.T, h *store.Handle, sub id.ID, address, mbid, name string) id.ID {
	t.Helper()
	row := id.New()
	var key, links, linksAt any
	if mbid != "" {
		key, links, linksAt = mbid, "[]", 1
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, links, links_at, updated_at)
			VALUES (?, ?, ?, ?, (SELECT id FROM users WHERE address = ?), 'none', ?, ?, 1)`, row, key, name, sub, address, links, linksAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO artist_carriers (id, submission_id, artist_photo_id) VALUES (?, ?, ?)`, id.New(), sub, row)
		return err
	})
	if err != nil {
		t.Fatalf("seed an artist: %v", err)
	}
	return row
}

// pictureBody is an upload_picture body for a 600 x 600 PNG, naming
// target, with extra appended inside the object.
func pictureBody(t *testing.T, target, extra string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 600, 600))
	for y := range 600 {
		for x := range 600 {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return `{` + target + `,"image":"` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"` + extra + `}`
}

// TestUploadPictureRefusesWithoutTheRight proves, through the running
// server, record 0066's check where a main first reaches it: a member
// changes only a picture their own upload brought in, an admin any, and
// the right comes from the session alone. Each refusal changes nothing.
func TestUploadPictureRefusesWithoutTheRight(t *testing.T) {
	a := newSubmissionHarness(t)
	staging := environValue(a.environ, "DUBPLATE_STAGING_DIR")
	subs := seedAlbums(t, a.h, staging, coverImage(t), "member@example.com", "bo@example.com")
	memberSub, boSub := subs[0], subs[1]
	waitForCover(t, a.h, memberSub)
	boCover := waitForCover(t, a.h, boSub)
	memberArtist := seedArtist(t, a.h, memberSub, "member@example.com", "", "Linton Kwesi Johnson")
	boSameName := seedArtist(t, a.h, boSub, "bo@example.com", "", "Linton Kwesi Johnson")
	boMatched := seedArtist(t, a.h, boSub, "bo@example.com", "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", "Portishead")

	member := a.session("member@example.com", time.Now())
	admin := a.session("admin@example.com", time.Now())
	cover := func(sub id.ID) string { return `"kind":"cover","submission_id":"` + sub.String() + `"` }
	photo := func(row id.ID) string { return `"kind":"photo","artist_id":"` + row.String() + `"` }

	for _, tt := range []struct {
		name   string
		body   string
		status int
		code   string
	}{
		{"another member's submission", pictureBody(t, cover(boSub), ""), http.StatusNotFound, "not_found"},
		{"an artist another member brought", pictureBody(t, photo(boMatched), ""), http.StatusForbidden, "forbidden"},
		{"another member's unlisted artist of the same name", pictureBody(t, photo(boSameName), ""), http.StatusForbidden, "forbidden"},
		{"a body naming the right member", pictureBody(t, photo(boSameName), `,"user_id":"`+apiBoID+`","actor":"member:`+apiBoID+`"`),
			http.StatusForbidden, "forbidden"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.call("upload_picture", member, tt.body)
			if rec.Code != tt.status || errorCode(t, rec) != tt.code {
				t.Fatalf("upload_picture = %d %.200s, want %d %s", rec.Code, rec.Body, tt.status, tt.code)
			}
		})
	}
	if got := coverHash(t, a.h, boSub); got != boCover {
		t.Errorf("bo's cover = %s after the refusals, want %s unchanged", got, boCover)
	}
	for _, row := range []id.ID{boSameName, boMatched} {
		if source := photoSource(t, a.h, row); source != "" {
			t.Errorf("artist %s has source %q after the refusals, want none", row, source)
		}
	}

	t.Run("the member's own artist", func(t *testing.T) {
		if rec := a.call("upload_picture", member, pictureBody(t, photo(memberArtist), "")); rec.Code != http.StatusOK {
			t.Fatalf("upload_picture = %d %.200s, want 200", rec.Code, rec.Body)
		}
		rec := a.call("get_submission_pictures", member, `{"submission_id":"`+memberSub.String()+`"}`)
		var got ops.GetSubmissionPicturesResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("get_submission_pictures = %d %.200s (%v)", rec.Code, rec.Body, err)
		}
		if len(got.Artists) != 1 || got.Artists[0].State != "found" || *got.Artists[0].Source != "upload" ||
			!got.Artists[0].CanChange || !got.Cover.CanChange {
			t.Errorf("the member's pictures = %+v, want their artist found from the upload, and both changeable", got)
		}
	})
	t.Run("an admin", func(t *testing.T) {
		for _, body := range []string{pictureBody(t, cover(boSub), ""), pictureBody(t, photo(boSameName), ""), pictureBody(t, photo(boMatched), "")} {
			if rec := a.call("upload_picture", admin, body); rec.Code != http.StatusOK {
				t.Errorf("an admin's upload_picture = %d %.200s, want 200", rec.Code, rec.Body)
			}
		}
		if got := coverHash(t, a.h, boSub); got == boCover {
			t.Error("bo's cover is unchanged after an admin's upload")
		}
		rec := a.call("get_submission_pictures", admin, `{"submission_id":"`+boSub.String()+`"}`)
		if rec.Code != http.StatusOK {
			t.Errorf("an admin's get_submission_pictures of bo's album = %d %.200s, want 200", rec.Code, rec.Body)
		}
	})
	// The fill runs every five seconds. Outlasting one more round shows it
	// never looks the matched artist up, since TestMain fails the run on
	// any dial past loopback.
	time.Sleep(6 * time.Second)
}

// coverImage is an 800 x 800 PNG cover.
func coverImage(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 800, 800))
	for y := range 800 {
		for x := range 800 {
			img.Set(x, y, color.NRGBA{R: 30, G: uint8(x), B: uint8(y), A: 255})
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// coverHash reads the hex hash of the picture sub's cover row names.
func coverHash(t *testing.T, h *store.Handle, sub id.ID) string {
	t.Helper()
	var hash []byte
	if err := h.QueryRow(t.Context(), `SELECT p.hash FROM covers c JOIN pictures p ON p.id = c.picture_id
		WHERE c.unlisted_submission_id = ?`, sub).Scan(&hash); err != nil {
		t.Fatalf("read the cover of %s: %v", sub, err)
	}
	return hex.EncodeToString(hash)
}

// photoSource reads an artist row's source, empty when it has none.
func photoSource(t *testing.T, h *store.Handle, row id.ID) string {
	t.Helper()
	var source *string
	if err := h.QueryRow(t.Context(), `SELECT source FROM artist_photos WHERE id = ?`, row).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if source == nil {
		return ""
	}
	return *source
}
