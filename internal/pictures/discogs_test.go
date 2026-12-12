package pictures

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// discogsTestToken stands for a saved token: 40 letters and digits, and
// no real one.
const discogsTestToken = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"

// A discogsRequest is one request the fake Discogs saw.
type discogsRequest struct {
	hostPath string
	query    string
	auth     string
}

// fakeDiscogs answers as the 2026-12-09 probe did, from testdata/discogs:
// the API on api.discogs.com, generated images on i.discogs.com. state
// picks the API's answer, and imageState the image host's.
type fakeDiscogs struct {
	mu         sync.Mutex
	seen       []discogsRequest
	state      string
	imageState string
	images     map[string][]byte
}

func (d *fakeDiscogs) set(state, imageState string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state, d.imageState, d.seen = state, imageState, nil
}

func (d *fakeDiscogs) requests() []discogsRequest {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.seen)
}

func (d *fakeDiscogs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	d.seen = append(d.seen, discogsRequest{hostPath: r.Host + r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization")})
	state, imageState := d.state, d.imageState
	d.mu.Unlock()
	if r.Host == "i.discogs.com" {
		switch img, ok := d.images[r.URL.Path]; {
		case imageState == "down":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case imageState == "gone" || !ok:
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(img)
		}
		return
	}
	fixture := map[string]string{
		"/artists/2774":    "artist.json",
		"/releases/581216": "release.json",
		"/database/search": "search.json",
	}
	switch state {
	case "found":
		name, ok := fixture[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile("testdata/discogs/" + name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	case "noimages":
		body, err := os.ReadFile("testdata/discogs/noimages.json")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	case "absent":
		http.NotFound(w, r)
	case "down":
		http.Error(w, "down", http.StatusServiceUnavailable)
	case "throttled":
		w.Header().Set("Retry-After", "60")
		http.Error(w, "slow down", http.StatusTooManyRequests)
	case "refused":
		http.Error(w, `{"message": "You must authenticate to access this resource."}`, http.StatusUnauthorized)
	case "malformed":
		_, _ = w.Write([]byte(`{"id":2774,"images":[{"type":"primary"`))
	case "offsite":
		http.Redirect(w, r, "https://images.example/portishead.jpg", http.StatusFound)
	default:
		http.Error(w, "unexpected", http.StatusTeapot)
	}
}

// TestDiscogs proves the Discogs adapter against a fake Discogs serving
// research's bodies: an artist's photo and a release's cover, the
// primary image first; a name search in picker mode alone; a 404 and an
// entity with no images as a clean nothing; and a 503, a 429, a 401, a
// malformed body, and a redirect off its hosts as failures.
func TestDiscogs(t *testing.T) {
	d := &fakeDiscogs{images: map[string][]byte{
		"/artist-2774-primary.jpg":   solid(t, 600, 337, red),
		"/artist-2774-secondary.jpg": solid(t, 500, 501, blue),
		"/release-581216-front.jpg":  solid(t, 1200, 1200, green),
		"/release-581216-back.jpg":   solid(t, 600, 600, yellow),
		"/search-2774.jpg":           solid(t, 400, 400, red),
		"/search-46183.jpg":          solid(t, 300, 300, blue),
	}}
	f, _ := fakeHosts(t, d)
	src := newDiscogs(sourceDeps{fetch: f, values: map[string]string{"token": discogsTestToken}, log: slog.New(slog.DiscardHandler)})
	const wantAuth = "Discogs token=AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"

	// The artist's links are research's MusicBrainz artist body.
	portishead := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{
		{Type: "discogs", URL: "https://www.discogs.com/artist/2774"},
		{Type: "free streaming", URL: "https://www.deezer.com/artist/1069"},
		{Type: "wikidata", URL: "https://www.wikidata.org/wiki/Q191352"},
	}}
	dummy := target{kind: kindCover, releaseID: caaRelease, barcode: "042282855329", discogsIDs: []string{"581216", "6654135"}}
	unlinked := target{kind: kindPhoto, name: "Portishead"}

	t.Run("the hosts are the table's", func(t *testing.T) {
		if want := []string{"api.discogs.com", "i.discogs.com"}; !slices.Equal(discogsHosts, want) {
			t.Errorf("discogsHosts = %q, want %q", discogsHosts, want)
		}
	})

	t.Run("an artist's photo, the primary image first", func(t *testing.T) {
		d.set("found", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if err != nil || len(got) != 2 {
			t.Fatalf("find = %d candidates, %v; want two", len(got), err)
		}
		if !bytes.Equal(got[0].data, d.images["/artist-2774-primary.jpg"]) || !bytes.Equal(got[1].data, d.images["/artist-2774-secondary.jpg"]) {
			t.Error("candidates are not the primary image, then the secondary")
		}
		for _, c := range got {
			if c.credit != "Data provided by Discogs" || c.license != "" || c.sourceURL != "https://www.discogs.com/artist/2774-Portishead" {
				t.Errorf("candidate credit %q, license %q, page %q; want Discogs's credit, no license, and the artist's uri", c.credit, c.license, c.sourceURL)
			}
		}
		want := []discogsRequest{
			{hostPath: "api.discogs.com/artists/2774", auth: wantAuth},
			{hostPath: "i.discogs.com/artist-2774-primary.jpg"},
			{hostPath: "i.discogs.com/artist-2774-secondary.jpg"},
		}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("a release's cover, the primary image first", func(t *testing.T) {
		d.set("found", "")
		got, err := src.find(t.Context(), dummy, modeWalk)
		if err != nil || len(got) != 2 {
			t.Fatalf("find = %d candidates, %v; want two", len(got), err)
		}
		if !bytes.Equal(got[0].data, d.images["/release-581216-front.jpg"]) || !bytes.Equal(got[1].data, d.images["/release-581216-back.jpg"]) {
			t.Error("candidates are not the primary image, then the secondary")
		}
		for _, c := range got {
			if c.credit != "Data provided by Discogs" || c.license != "" || c.sourceURL != "https://www.discogs.com/release/581216-Portishead-Dummy" {
				t.Errorf("candidate credit %q, license %q, page %q; want Discogs's credit, no license, and the release's uri", c.credit, c.license, c.sourceURL)
			}
		}
		want := []discogsRequest{
			{hostPath: "api.discogs.com/releases/581216", auth: wantAuth},
			{hostPath: "i.discogs.com/release-581216-front.jpg"},
			{hostPath: "i.discogs.com/release-581216-back.jpg"},
		}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("a search by name in picker mode", func(t *testing.T) {
		d.set("found", "")
		got, err := src.find(t.Context(), unlinked, modePicker)
		if err != nil || len(got) != 2 {
			t.Fatalf("find = %d candidates, %v; want two", len(got), err)
		}
		pages := []string{"https://www.discogs.com/artist/2774", "https://www.discogs.com/artist/46183"}
		images := []string{"/search-2774.jpg", "/search-46183.jpg"}
		for i, c := range got {
			if !bytes.Equal(c.data, d.images[images[i]]) || c.credit != "Data provided by Discogs" || c.license != "" || c.sourceURL != pages[i] {
				t.Errorf("candidate %d: credit %q, license %q, page %q; want %s with Discogs's credit and page %s", i, c.credit, c.license, c.sourceURL, images[i], pages[i])
			}
		}
		want := []discogsRequest{
			{hostPath: "api.discogs.com/database/search", query: "q=Portishead&type=artist", auth: wantAuth},
			{hostPath: "i.discogs.com/search-2774.jpg"},
			{hostPath: "i.discogs.com/search-46183.jpg"},
		}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("picker mode with a linked id looks it up and searches nothing", func(t *testing.T) {
		d.set("found", "")
		if got, err := src.find(t.Context(), portishead, modePicker); err != nil || len(got) != 2 {
			t.Fatalf("find = %d candidates, %v; want two", len(got), err)
		}
		if seen := d.requests(); len(seen) == 0 || seen[0].hostPath != "api.discogs.com/artists/2774" {
			t.Errorf("requests = %+v, want the linked artist first", seen)
		}
	})

	t.Run("walk mode sends no search", func(t *testing.T) {
		d.set("found", "")
		got, err := src.find(t.Context(), unlinked, modeWalk)
		if err != nil || got != nil {
			t.Errorf("find = %d candidates, %v; want a clean nothing", len(got), err)
		}
		if seen := d.requests(); len(seen) != 0 {
			t.Errorf("requests = %+v, want none", seen)
		}
	})

	t.Run("a link off Discogs's own site is not followed", func(t *testing.T) {
		d.set("found", "")
		lookalikes := target{kind: kindPhoto, name: "Portishead", links: []musicbrainz.ArtistLink{
			{Type: "discogs", URL: "https://www.discogs.com.example/artist/2774"},
			{Type: "discogs", URL: "https://www.discogs.com/release/581216"},
			{Type: "discogs", URL: "https://www.discogs.com/artist/2774/../../x"},
		}}
		got, err := src.find(t.Context(), lookalikes, modeWalk)
		if err != nil || got != nil {
			t.Errorf("find = %d candidates, %v; want a clean nothing", len(got), err)
		}
		if seen := d.requests(); len(seen) != 0 {
			t.Errorf("requests = %+v, want none", seen)
		}
	})

	t.Run("an absent entity and one with no images are a clean nothing", func(t *testing.T) {
		for _, state := range []string{"absent", "noimages"} {
			d.set(state, "")
			if got, err := src.find(t.Context(), portishead, modeWalk); err != nil || got != nil {
				t.Errorf("%s: find = %d candidates, %v; want a clean nothing", state, len(got), err)
			}
		}
	})

	t.Run("an image gone from the image host is passed over", func(t *testing.T) {
		d.set("found", "gone")
		if got, err := src.find(t.Context(), portishead, modeWalk); err != nil || got != nil {
			t.Errorf("find = %d candidates, %v; want a clean nothing", len(got), err)
		}
	})

	t.Run("a failure is never a clean nothing", func(t *testing.T) {
		for _, state := range []string{"down", "throttled", "refused", "malformed"} {
			d.set(state, "")
			got, err := src.find(t.Context(), portishead, modeWalk)
			if !errors.Is(err, errSourceFailed) || got != nil {
				t.Errorf("%s: find = %d candidates, %v; want errSourceFailed", state, len(got), err)
			}
		}
		d.set("found", "down")
		if got, err := src.find(t.Context(), dummy, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
			t.Errorf("image host down: find = %d candidates, %v; want errSourceFailed", len(got), err)
		}
	})

	t.Run("a redirect off its hosts is refused", func(t *testing.T) {
		d.set("offsite", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %d candidates, %v; want errHostRefused", len(got), err)
		}
		for _, r := range d.requests() {
			if r.hostPath == "images.example/portishead.jpg" {
				t.Errorf("the redirect off its hosts was followed: %+v", r)
			}
		}
	})

	t.Run("no error carries the token", func(t *testing.T) {
		for _, state := range []string{"down", "refused", "malformed", "offsite"} {
			d.set(state, "")
			_, err := src.find(t.Context(), portishead, modePicker)
			if err == nil || bytes.Contains([]byte(err.Error()), []byte(discogsTestToken)) {
				t.Errorf("%s: error %v; want one that does not quote the token", state, err)
			}
		}
	})
}
