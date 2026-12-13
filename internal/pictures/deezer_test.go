package pictures

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// A deezerRequest is one request the fake Deezer saw.
type deezerRequest struct {
	where  string
	accept string
	agent  string
}

// fakeDeezer is a fake API and image host. api maps a request's path
// and query to the body or the status it answers, and images maps an
// image's path to its bytes. A path in neither answers 418, so a test
// that reaches one it did not plan fails.
type fakeDeezer struct {
	mu     sync.Mutex
	api    map[string]string
	status map[string]int
	images map[string][]byte
	seen   []deezerRequest
	// unplanned records that a request reached a path the test did not
	// plan, so a failure case can't pass on the fake's own 418.
	unplanned bool
}

func (d *fakeDeezer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	where := r.Host + r.URL.RequestURI()
	d.seen = append(d.seen, deezerRequest{where: where, accept: r.Header.Get("Accept"), agent: r.Header.Get("User-Agent")})
	if code, ok := d.status[where]; ok {
		if code >= 300 && code < 400 {
			http.Redirect(w, r, "https://images.example/stolen.jpg", code)
			return
		}
		http.Error(w, "fake", code)
		return
	}
	if body, ok := d.api[where]; ok {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
		return
	}
	if img, ok := d.images[where]; ok {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(img)
		return
	}
	d.unplanned = true
	http.Error(w, "unexpected", http.StatusTeapot)
}

// reset clears what the fake answers and what it saw.
func (d *fakeDeezer) reset(api map[string]string, status map[string]int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.api, d.status, d.seen, d.unplanned = api, status, nil, false
}

func (d *fakeDeezer) requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, r := range d.seen {
		out = append(out, r.where)
	}
	return out
}

func deezerFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/deezer/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The fixtures' API requests and image paths, from research's probe of
// Portishead and Dummy. album.json carries an id the probe's trimmed
// body left out, so the cover's page can be built; nodata.json,
// quota.json, and nopicture.json are Deezer's error and empty-picture
// shapes, written for the test.
const (
	deezerArtistReq     = "api.deezer.com/artist/1069"
	deezerAlbumReq      = "api.deezer.com/album/upc:042282855329"
	deezerSearchReq     = "api.deezer.com/search/artist?limit=4&q=Portishead"
	deezerPortisheadImg = "cdn-images.dzcdn.net/images/artist/a78ec8e6fa844b473c4cea87b8ebfcf5/1000x1000-000000-80-0-0.jpg"
	deezerMassiveImg    = "cdn-images.dzcdn.net/images/artist/3bfbf74ea27b926ba5376ea381f51d0b/1000x1000-000000-80-0-0.jpg"
	deezerDummyImg      = "cdn-images.dzcdn.net/images/cover/5942b88996f33c82790023d5d99395d3/1000x1000-000000-80-0-0.jpg"
)

// TestDeezer proves the Deezer adapter against a fake API and image
// host that serve research's probe bodies and generated images.
func TestDeezer(t *testing.T) {
	portishead, massive, dummy := solid(t, 1000, 1000, red), solid(t, 1000, 1000, blue), solid(t, 1000, 1000, green)
	fake := &fakeDeezer{images: map[string][]byte{
		deezerPortisheadImg: portishead,
		deezerMassiveImg:    massive,
		deezerDummyImg:      dummy,
	}}
	f, _ := fakeHosts(t, fake)
	src := newDeezer(sourceDeps{fetch: f, log: slog.New(slog.DiscardHandler)})

	linked := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{
		{Type: "discogs", URL: "https://www.discogs.com/artist/2774"},
		{Type: "free streaming", URL: "https://www.deezer.com/artist/1069"},
	}}
	unlinked := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{
		{Type: "discogs", URL: "https://www.discogs.com/artist/2774"},
	}}
	cover := target{kind: kindCover, releaseID: caaRelease, barcode: "042282855329"}

	t.Run("the hosts are the wire's", func(t *testing.T) {
		if got, want := slices.Concat(deezerAPIHosts, deezerImageHosts), []string{"api.deezer.com", "cdn-images.dzcdn.net"}; !slices.Equal(got, want) {
			t.Errorf("the API and image hosts = %q, want %q", got, want)
		}
	})

	t.Run("a linked artist's photo", func(t *testing.T) {
		fake.reset(map[string]string{deezerArtistReq: deezerFixture(t, "artist.json")}, nil)
		got, err := src.find(t.Context(), linked, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		c := got[0]
		if !bytes.Equal(c.data, portishead) || c.credit != "" || c.license != "" || c.sourceURL != "https://www.deezer.com/artist/1069" {
			t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want Portishead's picture, no credit, and the artist page",
				len(c.data), c.credit, c.license, c.sourceURL)
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		want := []deezerRequest{
			{where: deezerArtistReq, accept: "application/json", agent: "dubplate-server (https://github.com/glw907/dubplate)"},
			{where: deezerPortisheadImg, accept: "image/jpeg, image/png, image/webp", agent: "dubplate-server (https://github.com/glw907/dubplate)"},
		}
		if !slices.Equal(fake.seen, want) {
			t.Errorf("requests = %+v, want %+v", fake.seen, want)
		}
	})

	t.Run("an album's cover by its barcode", func(t *testing.T) {
		fake.reset(map[string]string{deezerAlbumReq: deezerFixture(t, "album.json")}, nil)
		got, err := src.find(t.Context(), cover, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		c := got[0]
		if !bytes.Equal(c.data, dummy) || c.credit != "" || c.license != "" || c.sourceURL != "https://www.deezer.com/album/302127" {
			t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want Dummy's cover, no credit, and the album page",
				len(c.data), c.credit, c.license, c.sourceURL)
		}
		if want := []string{deezerAlbumReq, deezerDummyImg}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("walk mode sends no search", func(t *testing.T) {
		fake.reset(map[string]string{deezerSearchReq: deezerFixture(t, "search.json")}, nil)
		if got, err := src.find(t.Context(), unlinked, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want a clean nothing", got, err)
		}
		if got := fake.requests(); len(got) != 0 {
			t.Errorf("requests = %q, want none", got)
		}
	})

	t.Run("picker mode searches an unlinked artist by name", func(t *testing.T) {
		fake.reset(map[string]string{deezerSearchReq: deezerFixture(t, "search.json")}, nil)
		got, err := src.find(t.Context(), unlinked, modePicker)
		if err != nil || len(got) != 2 {
			t.Fatalf("find = %d candidates, %v; want two", len(got), err)
		}
		if !bytes.Equal(got[0].data, portishead) || got[0].sourceURL != "https://www.deezer.com/artist/1069" ||
			!bytes.Equal(got[1].data, massive) || got[1].sourceURL != "https://www.deezer.com/artist/612" {
			t.Errorf("candidates link %q and %q; want Portishead then Massive Attack", got[0].sourceURL, got[1].sourceURL)
		}
		if want := []string{deezerSearchReq, deezerPortisheadImg, deezerMassiveImg}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("picker mode takes at most four", func(t *testing.T) {
		var data []string
		for i := range 6 {
			data = append(data, fmt.Sprintf(`{"id":%d,"picture_xl":"https://%s"}`, 1069+i, deezerPortisheadImg))
		}
		fake.reset(map[string]string{deezerSearchReq: `{"data":[` + strings.Join(data, ",") + `]}`}, nil)
		got, err := src.find(t.Context(), unlinked, modePicker)
		if err != nil || len(got) != 4 {
			t.Fatalf("find = %d candidates, %v; want four", len(got), err)
		}
		if n := len(fake.requests()); n != 5 {
			t.Errorf("requests = %d, want the search and four images", n)
		}
	})

	t.Run("picker mode follows a linked id before the name", func(t *testing.T) {
		fake.reset(map[string]string{deezerArtistReq: deezerFixture(t, "artist.json"), deezerSearchReq: deezerFixture(t, "search.json")}, nil)
		if got, err := src.find(t.Context(), linked, modePicker); err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		if want := []string{deezerArtistReq, deezerPortisheadImg}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	for _, tt := range []struct {
		name string
		t    target
		req  string
		body string
	}{
		{"no data for the artist", linked, deezerArtistReq, "nodata.json"},
		{"no data for the barcode", cover, deezerAlbumReq, "nodata.json"},
		{"an artist with no picture", linked, deezerArtistReq, "nopicture.json"},
		{"an artist with no picture on the older image host", linked, deezerArtistReq, "nopicture-old-host.json"},
		{"a 404", linked, deezerArtistReq, ""},
	} {
		t.Run("a clean nothing: "+tt.name, func(t *testing.T) {
			if tt.body == "" {
				fake.reset(nil, map[string]int{tt.req: http.StatusNotFound})
			} else {
				fake.reset(map[string]string{tt.req: deezerFixture(t, tt.body)}, nil)
			}
			if got, err := src.find(t.Context(), tt.t, modeWalk); err != nil || got != nil {
				t.Errorf("find = %v, %v; want nil, nil", got, err)
			}
			if want := []string{tt.req}; !slices.Equal(fake.requests(), want) {
				t.Errorf("requests = %q, want the API alone", fake.requests())
			}
		})
	}

	for _, tt := range []struct {
		name   string
		t      target
		api    map[string]string
		status map[string]int
	}{
		{"a 503", linked, nil, map[string]int{deezerArtistReq: http.StatusServiceUnavailable}},
		{"a 429", cover, nil, map[string]int{deezerAlbumReq: http.StatusTooManyRequests}},
		{"a malformed body", linked, map[string]string{deezerArtistReq: `{"id":1069,"picture_xl":`}, nil},
		{"a spent quota", cover, map[string]string{deezerAlbumReq: deezerFixture(t, "quota.json")}, nil},
		{"a malformed search", unlinked, map[string]string{deezerSearchReq: `<!doctype html>`}, nil},
		{"a search of another shape", unlinked, map[string]string{deezerSearchReq: `{"data":"Portishead"}`}, nil},
		{"an empty artist", linked, map[string]string{deezerArtistReq: `{}`}, nil},
		{"an artist with a picture and no id", linked, map[string]string{deezerArtistReq: `{"picture_xl":"https://` + deezerPortisheadImg + `"}`}, nil},
		{"an artist with no picture field", linked, map[string]string{deezerArtistReq: `{"id":1069}`}, nil},
		{"an album whose cover is null", cover, map[string]string{deezerAlbumReq: `{"id":302127,"cover_xl":null}`}, nil},
		{"a search entry with no picture field", unlinked, map[string]string{deezerSearchReq: `{"data":[{"id":1069}]}`}, nil},
		{"a null album", cover, map[string]string{deezerAlbumReq: `null`}, nil},
		{"an image that answers 503", linked, map[string]string{deezerArtistReq: deezerFixture(t, "artist.json")},
			map[string]int{deezerPortisheadImg: http.StatusServiceUnavailable}},
		{"an image that is no image", cover, map[string]string{deezerAlbumReq: deezerFixture(t, "album.json"), deezerDummyImg: "<!doctype html>"},
			map[string]int{}},
	} {
		t.Run("a failure: "+tt.name, func(t *testing.T) {
			fake.reset(tt.api, tt.status)
			if got, err := src.find(t.Context(), tt.t, modePicker); !errors.Is(err, errSourceFailed) || got != nil {
				t.Errorf("find = %v, %v; want errSourceFailed", got, err)
			}
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if fake.unplanned {
				t.Errorf("requests %+v reached a path the case did not plan", fake.seen)
			}
		})
	}

	t.Run("a spent quota fails on its error code", func(t *testing.T) {
		fake.reset(map[string]string{deezerAlbumReq: deezerFixture(t, "quota.json")}, nil)
		_, err := src.find(t.Context(), cover, modeWalk)
		if err == nil || err.Error() != "the source did not answer cleanly: deezer answered error code 4" {
			t.Errorf("find error = %v, want the quota's code named", err)
		}
	})

	t.Run("an image that answers 404 is a clean nothing", func(t *testing.T) {
		fake.reset(map[string]string{deezerArtistReq: deezerFixture(t, "artist.json")},
			map[string]int{deezerPortisheadImg: http.StatusNotFound})
		if got, err := src.find(t.Context(), linked, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want a clean nothing", got, err)
		}
		if want := []string{deezerArtistReq, deezerPortisheadImg}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("a redirect off Deezer's hosts is refused", func(t *testing.T) {
		fake.reset(map[string]string{deezerArtistReq: deezerFixture(t, "artist.json")},
			map[string]int{deezerPortisheadImg: http.StatusFound})
		if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %v, %v; want errHostRefused", got, err)
		}
		if slices.ContainsFunc(fake.requests(), func(p string) bool { return strings.HasPrefix(p, "images.example") }) {
			t.Error("the off-site host was reached")
		}
	})

	for _, addr := range []string{"https://images.example/stolen.jpg", "https://api.deezer.com/user/me"} {
		t.Run("an image named off the image host is refused: "+addr, func(t *testing.T) {
			fake.reset(map[string]string{deezerArtistReq: `{"id":1069,"picture_xl":"` + addr + `"}`}, nil)
			if got, err := src.find(t.Context(), linked, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
				t.Errorf("find = %v, %v; want errHostRefused", got, err)
			}
			if want := []string{deezerArtistReq}; !slices.Equal(fake.requests(), want) {
				t.Errorf("requests = %q, want the API alone", fake.requests())
			}
		})
	}

	t.Run("a name stays inside the query", func(t *testing.T) {
		const req = "api.deezer.com/search/artist?limit=4&q=AC%2FDC+%26+Co%3F%23x"
		fake.reset(map[string]string{req: `{"data":[]}`}, nil)
		odd := target{kind: kindPhoto, name: "AC/DC & Co?#x", links: unlinked.links}
		if got, err := src.find(t.Context(), odd, modePicker); err != nil || got != nil {
			t.Errorf("find = %v, %v; want a clean nothing", got, err)
		}
		if want := []string{req}; !slices.Equal(fake.requests(), want) {
			t.Errorf("requests = %q, want %q", fake.requests(), want)
		}
	})

	t.Run("no request without a usable id", func(t *testing.T) {
		fake.reset(nil, nil)
		for _, tt := range []target{
			{kind: kindCover, releaseID: caaRelease},
			{kind: kindCover, barcode: "../../user/me"},
			{kind: kindCover, barcode: "0422828"},
			{kind: kindCover, barcode: "042282855329/../../user/me"},
			{kind: kindPhoto, barcode: "042282855329"},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.deezer.com.example/artist/1069"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.deezer.com/artist/1069/../../user"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "ftp://www.deezer.com/artist/1069"}}},
		} {
			if got, err := src.find(t.Context(), tt, modeWalk); err != nil || got != nil {
				t.Errorf("find(%+v) = %v, %v; want a clean nothing", tt, got, err)
			}
		}
		if got := fake.requests(); len(got) != 0 {
			t.Errorf("requests = %q, want none", got)
		}
	})

	t.Run("a linked id with a locale", func(t *testing.T) {
		fake.reset(map[string]string{deezerArtistReq: deezerFixture(t, "artist.json")}, nil)
		localized := target{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://www.deezer.com/en/artist/1069"}}}
		if got, err := src.find(t.Context(), localized, modeWalk); err != nil || len(got) != 1 {
			t.Errorf("find = %d candidates, %v; want one", len(got), err)
		}
	})
}
