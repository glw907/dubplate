package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// storedPicture fills one album whose cover is a red JPEG and returns
// the stored picture's hash in hex and its bytes.
func storedPicture(t *testing.T, f *fillFixture) (string, []byte) {
	t.Helper()
	f.album(t, id.ID{0x01}, f.a, "accepted", "", 10, file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
	if err := f.s.fillOnce(t.Context(), f.staging, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	rows := f.covers(t)
	if len(rows) != 1 || rows[0].hash == nil {
		t.Fatalf("covers = %v, want one found row", rows)
	}
	name := hex.EncodeToString(rows[0].hash)
	return name, readStored(t, f, name)
}

func readStored(t *testing.T, f *fillFixture, name string) []byte {
	t.Helper()
	c := f.storedColor(t, mustHex(t, name))
	if !near(c, color.RGBA{R: 220, A: 255}) {
		t.Fatalf("stored picture is %v, want the red cover", c)
	}
	data, err := os.ReadFile(filepath.Join(f.stateDir, "pictures", name[:2], name+".jpg"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPictureRouteHandler(t *testing.T) {
	f := newFillFixture(t)
	name, body := storedPicture(t, f)
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != name {
		t.Fatalf("the route's body hashes to %x, want %s", sum, name)
	}
	h := f.s.Handler("/dubplate")
	send := func(method, path string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	path := "/dubplate/pictures/" + name + ".jpg"

	t.Run("a stored picture", func(t *testing.T) {
		rec := send(http.MethodGet, path)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
			t.Fatalf("GET = %d with %d bytes, want 200 and the stored file", rec.Code, rec.Body.Len())
		}
		want := map[string]string{
			"Content-Type":                 "image/jpeg",
			"Cache-Control":                "private, max-age=31536000, immutable",
			"ETag":                         `"` + name + `"`,
			"Content-Security-Policy":      "default-src 'none'; sandbox",
			"Cross-Origin-Resource-Policy": "same-origin",
		}
		for k, v := range want {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
	})
	t.Run("HEAD", func(t *testing.T) {
		if rec := send(http.MethodHead, path); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("HEAD = %d with %d bytes, want 200 and no body", rec.Code, rec.Body.Len())
		}
	})
	t.Run("a matching ETag", func(t *testing.T) {
		if rec := send(http.MethodGet, path, "If-None-Match", `"`+name+`"`); rec.Code != http.StatusNotModified {
			t.Errorf("GET with the ETag = %d, want 304", rec.Code)
		}
	})
	t.Run("a POST", func(t *testing.T) {
		rec := send(http.MethodPost, path)
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("POST = %d Allow %q, want 405 and GET, HEAD", rec.Code, rec.Header().Get("Allow"))
		}
	})

	unknown := strings.Repeat("ab", 32)
	for _, p := range []string{
		"/dubplate/pictures/" + unknown + ".jpg",
		"/dubplate/pictures/" + strings.ToUpper(name) + ".jpg",
		"/dubplate/pictures/" + name,
		"/dubplate/pictures/" + name + ".jpg/",
		"/dubplate/pictures/" + name[:2] + "/" + name + ".jpg",
		"/dubplate/pictures/../store/db/dubplate.db",
		"/dubplate/pictures/.." + name[2:] + ".jpg",
		"/dubplate/pictures/",
		"/other/pictures/" + name + ".jpg",
	} {
		t.Run("404 for "+p, func(t *testing.T) {
			if rec := send(http.MethodGet, p); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", p, rec.Code)
			}
		})
	}

	// A file with no row is not a stored picture: the route answers
	// only what the table names.
	t.Run("a file with no row", func(t *testing.T) {
		exec(t, f.h, `DELETE FROM covers`)
		exec(t, f.h, `DELETE FROM pictures`)
		if rec := send(http.MethodGet, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET of a file with no row = %d, want 404", rec.Code)
		}
	})
}

// TestCandidateRouteRechecksTheRight proves the candidates route asks
// canChange at each request: a candidate an admin found for another
// member's photo is refused once the viewer is no longer an admin, and
// a request with no viewer is refused. Fixture: the ops fixture,
// populated, whose Portishead photo is memberA's, and an admin search
// by memberB through a fake Wikimedia Commons.
func TestCandidateRouteRechecksTheRight(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "wikimedia_commons", searchSource{calls: &calls, cands: []candidate{{data: solid(t, 900, 900, yellow)}}})
	row := f.artistID(t, portishead, "")
	got, err := f.v.SearchPictures(t.Context(), actor(t, memberB), ops.PrivilegeAdmin,
		ops.SearchPicturesRequest{Kind: "photo", ArtistID: &row, Source: "wikimedia_commons"})
	if err != nil || len(got.Candidates) == 0 {
		t.Fatalf("SearchPictures() = %+v, %v", got, err)
	}
	path := "/dubplate/pictures/candidates/" + got.Candidates[0].CandidateID + ".jpg"
	viewer := Viewer{UserID: identity.UserID(mustID(t, memberB)), Admin: true}
	send := func(ctx context.Context) int {
		rec := httptest.NewRecorder()
		f.s.Handler("/dubplate").ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		return rec.Code
	}
	if code := send(WithViewer(t.Context(), viewer)); code != http.StatusOK {
		t.Fatalf("the admin's GET = %d, want 200", code)
	}
	viewer.Admin = false
	if code := send(WithViewer(t.Context(), viewer)); code != http.StatusNotFound {
		t.Errorf("the demoted searcher's GET = %d, want 404", code)
	}
	if code := send(t.Context()); code != http.StatusNotFound {
		t.Errorf("a GET with no viewer = %d, want 404", code)
	}
}

// TestCandidateRouteIsTheSearchersOwn proves the candidates route
// answers a candidate to the member whose search found it, with no
// caching and each header the wire names, and the one 404 to another
// member, to an admin who did not search, to a request with no viewer,
// and for an unknown id.
// TestCandidateRouteIsTheSearchersOwn in the command proves the same
// through a running server's sessions. Fixture: the ops fixture,
// populated, and memberA's search of their own unlisted cover through a
// fake files source.
func TestCandidateRouteIsTheSearchersOwn(t *testing.T) {
	f := newOpsFixture(t)
	useFreshCandidates(t, f)
	var calls []searchCall
	useSearchSource(t, "files", searchSource{calls: &calls, cands: []candidate{{data: solid(t, 900, 900, yellow)}}})
	got, err := f.v.SearchPictures(t.Context(), actor(t, memberA), ops.PrivilegeMember,
		ops.SearchPicturesRequest{Kind: "cover", SubmissionID: coverOf(t, subUnlistA), Source: "files"})
	if err != nil || len(got.Candidates) != 1 {
		t.Fatalf("SearchPictures() = %+v, %v", got, err)
	}
	cid := got.Candidates[0].CandidateID
	send := func(ctx context.Context, name string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f.s.Handler("/dubplate").ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/dubplate/pictures/candidates/"+name, nil))
		return rec
	}
	owner := WithViewer(t.Context(), Viewer{UserID: identity.UserID(mustID(t, memberA))})
	rec := send(owner, cid+".jpg")
	if rec.Code != http.StatusOK {
		t.Fatalf("the searcher's GET = %d, want 200", rec.Code)
	}
	want, err := normalize(t.Context(), solid(t, 900, 900, yellow))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sha256Of(rec.Body.Bytes()), want.hash[:]) {
		t.Errorf("body hashes to %x, want the re-encoded candidate %x", sha256Of(rec.Body.Bytes()), want.hash)
	}
	for k, v := range map[string]string{
		"Content-Type": "image/jpeg", "Cache-Control": "no-store", "ETag": `"` + cid + `"`,
		"Content-Security-Policy": "default-src 'none'; sandbox", "Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	other := WithViewer(t.Context(), Viewer{UserID: identity.UserID(mustID(t, memberB))})
	for name, tt := range map[string]struct {
		ctx  context.Context
		name string
	}{
		"another member":              {other, cid + ".jpg"},
		"an admin who did not search": {WithViewer(t.Context(), Viewer{UserID: identity.UserID(mustID(t, memberB)), Admin: true}), cid + ".jpg"},
		"no viewer":                   {t.Context(), cid + ".jpg"},
		"an unknown id":               {owner, strings.Repeat("A", 26) + ".jpg"},
		"no .jpg on the id":           {owner, cid},
	} {
		if code := send(tt.ctx, tt.name).Code; code != http.StatusNotFound {
			t.Errorf("%s: GET = %d, want 404", name, code)
		}
	}
}

// sha256Of is data's SHA-256.
func sha256Of(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
