package pictures

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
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
	// These states answer one fixture for whatever entity is asked.
	if name, ok := map[string]string{
		"noimages":    "noimages.json",
		"many":        "many.json",
		"offhost":     "offhost.json",
		"foreignpage": "foreignpage.json",
	}[state]; ok {
		fixture[r.URL.Path] = name
		state = "found"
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
	case "toimagehost":
		http.Redirect(w, r, "https://i.discogs.com/artist-2774-primary.jpg", http.StatusFound)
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
	for i := range 6 {
		d.images["/many-"+strconv.Itoa(i)+".jpg"] = solid(t, 500+i, 500, green)
	}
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
		// The API's list has no spare room, so growing it can never
		// write over the image host behind it.
		if cap(discogsAPIHost) != 1 {
			t.Errorf("cap(discogsAPIHost) = %d, want 1", cap(discogsAPIHost))
		}
	})

	found := []struct {
		name   string
		target target
		mode   mode
		images []string
		pages  []string
		want   []discogsRequest
	}{
		{
			name:   "an artist's photo, the primary image first",
			target: portishead,
			mode:   modeWalk,
			images: []string{"/artist-2774-primary.jpg", "/artist-2774-secondary.jpg"},
			pages:  []string{"https://www.discogs.com/artist/2774-Portishead", "https://www.discogs.com/artist/2774-Portishead"},
			want: []discogsRequest{
				{hostPath: "api.discogs.com/artists/2774", auth: wantAuth},
				{hostPath: "i.discogs.com/artist-2774-primary.jpg"},
				{hostPath: "i.discogs.com/artist-2774-secondary.jpg"},
			},
		},
		{
			name:   "a release's cover, the primary image first",
			target: dummy,
			mode:   modeWalk,
			images: []string{"/release-581216-front.jpg", "/release-581216-back.jpg"},
			pages:  []string{"https://www.discogs.com/release/581216-Portishead-Dummy", "https://www.discogs.com/release/581216-Portishead-Dummy"},
			want: []discogsRequest{
				{hostPath: "api.discogs.com/releases/581216", auth: wantAuth},
				{hostPath: "i.discogs.com/release-581216-front.jpg"},
				{hostPath: "i.discogs.com/release-581216-back.jpg"},
			},
		},
		{
			name:   "a search by name in picker mode",
			target: unlinked,
			mode:   modePicker,
			images: []string{"/search-2774.jpg", "/search-46183.jpg"},
			pages:  []string{"https://www.discogs.com/artist/2774", "https://www.discogs.com/artist/46183"},
			want: []discogsRequest{
				{hostPath: "api.discogs.com/database/search", query: "q=Portishead&type=artist", auth: wantAuth},
				{hostPath: "i.discogs.com/search-2774.jpg"},
				{hostPath: "i.discogs.com/search-46183.jpg"},
			},
		},
	}
	for _, tt := range found {
		t.Run(tt.name, func(t *testing.T) {
			d.set("found", "")
			got, err := src.find(t.Context(), tt.target, tt.mode)
			if err != nil || len(got) != len(tt.images) {
				t.Fatalf("find = %d candidates, %v; want %d", len(got), err, len(tt.images))
			}
			for i, c := range got {
				if !bytes.Equal(c.data, d.images[tt.images[i]]) || c.credit != "Data provided by Discogs" || c.license != "" || c.sourceURL != tt.pages[i] {
					t.Errorf("candidate %d: credit %q, license %q, page %q; want %s with Discogs's credit, no license, and page %s",
						i, c.credit, c.license, c.sourceURL, tt.images[i], tt.pages[i])
				}
			}
			if seen := d.requests(); !slices.Equal(seen, tt.want) {
				t.Errorf("requests = %+v, want %+v", seen, tt.want)
			}
		})
	}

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
			if err == nil || strings.Contains(err.Error(), discogsTestToken) {
				t.Errorf("%s: error %v; want one that does not quote the token", state, err)
			}
		}
	})
	t.Run("at most four images are fetched, the primary first", func(t *testing.T) {
		d.set("many", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if err != nil || len(got) != 4 {
			t.Fatalf("find = %d candidates, %v; want four", len(got), err)
		}
		want := []discogsRequest{
			{hostPath: "api.discogs.com/artists/2774", auth: wantAuth},
			{hostPath: "i.discogs.com/many-2.jpg"},
			{hostPath: "i.discogs.com/many-0.jpg"},
			{hostPath: "i.discogs.com/many-1.jpg"},
			{hostPath: "i.discogs.com/many-3.jpg"},
		}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("image addresses off the image host are passed over before the cap", func(t *testing.T) {
		d.set("offhost", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if err != nil || len(got) != 2 || !bytes.Equal(got[0].data, d.images["/artist-2774-secondary.jpg"]) || !bytes.Equal(got[1].data, d.images["/many-1.jpg"]) {
			t.Fatalf("find = %d candidates, %v; want the two images on i.discogs.com", len(got), err)
		}
		want := []discogsRequest{
			{hostPath: "api.discogs.com/artists/2774", auth: wantAuth},
			{hostPath: "i.discogs.com/artist-2774-secondary.jpg"},
			{hostPath: "i.discogs.com/many-1.jpg"},
		}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("a page off Discogs's site is dropped", func(t *testing.T) {
		d.set("foreignpage", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		if got[0].sourceURL != "" || got[0].credit != "Data provided by Discogs" {
			t.Errorf("candidate page %q, credit %q; want no page and Discogs's credit", got[0].sourceURL, got[0].credit)
		}
	})

	t.Run("the API's redirect to the image host is refused", func(t *testing.T) {
		d.set("toimagehost", "")
		got, err := src.find(t.Context(), portishead, modeWalk)
		if !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %d candidates, %v; want errHostRefused", len(got), err)
		}
		want := []discogsRequest{{hostPath: "api.discogs.com/artists/2774", auth: wantAuth}}
		if seen := d.requests(); !slices.Equal(seen, want) {
			t.Errorf("requests = %+v, want %+v", seen, want)
		}
	})

	t.Run("a token of the wrong shape sends nothing", func(t *testing.T) {
		for _, token := range []string{"", "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abc", "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789ab\r\n"} {
			d.set("found", "")
			bad := newDiscogs(sourceDeps{fetch: f, values: map[string]string{"token": token}, log: slog.New(slog.DiscardHandler)})
			got, err := bad.find(t.Context(), portishead, modePicker)
			if !errors.Is(err, errSourceFailed) || got != nil {
				t.Errorf("token %q: find = %d candidates, %v; want errSourceFailed", token, len(got), err)
			}
			if seen := d.requests(); len(seen) != 0 {
				t.Errorf("token %q: requests = %+v, want none", token, seen)
			}
		}
	})
}
