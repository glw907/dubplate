package pictures

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"testing"
)

// The release the Cover Art Archive fixtures answer for: Portishead's
// Dummy, from research's probe.
const caaRelease = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"

// TestCAA proves the Cover Art Archive adapter against a fake archive
// that answers as the 2026-12-09 probe did: a found cover through two
// redirects, a 404, a 503, an HTML body, and a redirect off its hosts.
func TestCAA(t *testing.T) {
	cover := solid(t, 1200, 1200, red)
	var mu sync.Mutex
	var paths, accepts, agents []string
	answer := "found"
	f, _ := fakeHosts(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.Host+r.URL.Path)
		accepts, agents = append(accepts, r.Header.Get("Accept")), append(agents, r.Header.Get("User-Agent"))
		state := answer
		mu.Unlock()
		switch {
		case r.Host == "coverartarchive.org" && state == "found":
			http.Redirect(w, r, "https://archive.org/download/mbid-"+caaRelease+"/mbid-"+caaRelease+"-829521842_thumb1200.jpg", http.StatusTemporaryRedirect)
		case r.Host == "archive.org":
			http.Redirect(w, r, "https://ia801604.us.archive.org/28/items/mbid-"+caaRelease+"/thumb1200.jpg", http.StatusFound)
		case r.Host == "ia801604.us.archive.org":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(cover)
		case state == "absent":
			http.NotFound(w, r)
		case state == "down":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case state == "html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><title>Cover Art Archive</title>"))
		case state == "offsite":
			http.Redirect(w, r, "https://images.example/cover.jpg", http.StatusTemporaryRedirect)
		default:
			http.Error(w, "unexpected", http.StatusTeapot)
		}
	}))
	src := newCAA(sourceDeps{fetch: f, log: slog.New(slog.DiscardHandler)})
	coverOf := target{kind: kindCover, releaseID: caaRelease}

	t.Run("the hosts are the archive's", func(t *testing.T) {
		if want := []string{"coverartarchive.org", "archive.org", ".archive.org"}; !slices.Equal(caaHosts, want) {
			t.Errorf("caaHosts = %q, want %q", caaHosts, want)
		}
	})
	t.Run("found", func(t *testing.T) {
		mu.Lock()
		answer, paths, accepts, agents = "found", nil, nil, nil
		mu.Unlock()
		got, err := src.find(t.Context(), coverOf, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		c := got[0]
		if !bytes.Equal(c.data, cover) || c.credit != "" || c.license != "" ||
			c.sourceURL != "https://musicbrainz.org/release/76df3287-6cda-33eb-8e9a-044b5e15ffdd/cover-art" {
			t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want the image, no credit, and the release's cover art page",
				len(c.data), c.credit, c.license, c.sourceURL)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(paths) == 0 || paths[0] != "coverartarchive.org/release/76df3287-6cda-33eb-8e9a-044b5e15ffdd/front-1200" {
			t.Errorf("first request = %q, want the release's front-1200", paths)
		}
		if len(paths) != 3 {
			t.Errorf("requests = %q, want the archive and its two redirects", paths)
		}
		for i := range accepts {
			if accepts[i] != "image/jpeg, image/png, image/webp" || agents[i] != "dubplate-server (https://github.com/glw907/dubplate)" {
				t.Errorf("request %d sent Accept %q and User-Agent %q", i, accepts[i], agents[i])
			}
		}
	})
	t.Run("a 404 is a clean nothing", func(t *testing.T) {
		mu.Lock()
		answer = "absent"
		mu.Unlock()
		if got, err := src.find(t.Context(), coverOf, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want nil, nil", got, err)
		}
	})
	for _, state := range []string{"down", "html"} {
		t.Run("a failure: "+state, func(t *testing.T) {
			mu.Lock()
			answer = state
			mu.Unlock()
			if got, err := src.find(t.Context(), coverOf, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
				t.Errorf("find = %v, %v; want errSourceFailed", got, err)
			}
		})
	}
	t.Run("a redirect off the archive's hosts is refused", func(t *testing.T) {
		mu.Lock()
		answer, paths = "offsite", nil
		mu.Unlock()
		if got, err := src.find(t.Context(), coverOf, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %v, %v; want errHostRefused", got, err)
		}
		mu.Lock()
		defer mu.Unlock()
		if slices.ContainsFunc(paths, func(p string) bool { return p == "images.example/cover.jpg" }) {
			t.Error("the off-site host was reached")
		}
	})
	t.Run("no request without a release id or for a photo", func(t *testing.T) {
		mu.Lock()
		paths = nil
		mu.Unlock()
		for _, tt := range []target{
			{kind: kindCover},
			{kind: kindCover, releaseID: "../../admin"},
			{kind: kindPhoto, releaseID: caaRelease},
		} {
			if got, err := src.find(t.Context(), tt, modeWalk); err != nil || got != nil {
				t.Errorf("find(%+v) = %v, %v; want a clean nothing", tt, got, err)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if len(paths) != 0 {
			t.Errorf("requests %q, want none", paths)
		}
	})
}
