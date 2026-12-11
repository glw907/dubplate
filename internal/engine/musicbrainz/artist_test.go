package musicbrainz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const portisheadID = "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11"

// artistServer answers every request with status and body, and counts
// the requests and records the last one's path and query.
func artistServer(t *testing.T, status int, body string) (srv *httptest.Server, requests *atomic.Int32, last *atomic.Value) {
	t.Helper()
	requests, last = &atomic.Int32{}, &atomic.Value{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		last.Store(r.URL.Path + "?" + r.URL.RawQuery)
		w.WriteHeader(status)
		w.Write([]byte(body)) //nolint:errcheck // best-effort write to a test stub
	}))
	t.Cleanup(srv.Close)
	return srv, requests, last
}

// The fixture's every URL relation but the image one comes back, in
// the body's order, from one request at the artist's url-rels lookup.
//
// Mutation: ArtistLinks keeps the image relation.
func TestArtistLinks(t *testing.T) {
	srv, requests, last := artistServer(t, http.StatusOK, string(readClientTestdataFile("artist_url_rels.json")))
	c, _ := pacedClient(t, srv)
	stubSleep(t, noSleep)

	got, err := c.ArtistLinks(context.Background(), portisheadID)
	if err != nil {
		t.Fatalf("ArtistLinks: %v", err)
	}
	want := []ArtistLink{
		{Type: "discogs", URL: "https://www.discogs.com/artist/2774"},
		{Type: "free streaming", URL: "https://www.deezer.com/artist/1069"},
		{Type: "free streaming", URL: "https://open.spotify.com/artist/6liAMWkVf5LH7YR9yfFy1Y"},
		{Type: "purchase for download", URL: "https://music.apple.com/gb/artist/1229196"},
		{Type: "streaming", URL: "https://tidal.com/artist/3615"},
		{Type: "wikidata", URL: "https://www.wikidata.org/wiki/Q191352"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ArtistLinks =\n%q\nwant\n%q", got, want)
	}
	for _, l := range got {
		if l.Type == "image" || strings.Contains(l.URL, "commons.wikimedia.org") {
			t.Errorf("ArtistLinks kept the image relation %q", l)
		}
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
	if got, want := last.Load(), "/ws/2/artist/"+portisheadID+"?fmt=json&inc=url-rels"; got != want {
		t.Errorf("request = %q, want %q", got, want)
	}
}

// A relation MusicBrainz's text could make dangerous or unbounded is
// dropped rather than stored, and the rest of the body still answers.
//
// Mutation: linkOf accepts any scheme, so the javascript: address is
// kept.
// Mutation: linkOf accepts userinfo, so the address that names Discogs
// before its real host is kept.
func TestArtistLinksDropsWhatItCannotTrust(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("a", maxLinkBytes)
	body := `{"id":"` + portisheadID + `","relations":[
		{"type":"official homepage","target-type":"url","url":{"resource":"javascript:alert(1)"}},
		{"type":"official homepage","target-type":"url","url":{"resource":"javascript://example.com/%0aalert(1)"}},
		{"type":"official homepage","target-type":"url","url":{"resource":"/relative/path"}},
		{"type":"official homepage","target-type":"url","url":{"resource":"https://www.discogs.com@evil.example/artist/1"}},
		{"type":"official homepage","target-type":"url","url":{"resource":"https://"}},
		{"type":"official homepage","target-type":"url","url":{"resource":"` + long + `"}},
		{"type":"","target-type":"url","url":{"resource":"https://example.com/untyped"}},
		{"type":"member of band","target-type":"artist","artist":{"id":"x"}},
		{"type":"bandcamp","target-type":"url","url":{"resource":"https://portishead.bandcamp.com/"}},
		{"type":"blog","target-type":"url","url":{"resource":"http://example.com/old"}}
	]}`
	srv, _, _ := artistServer(t, http.StatusOK, body)
	c, _ := pacedClient(t, srv)
	stubSleep(t, noSleep)

	got, err := c.ArtistLinks(context.Background(), portisheadID)
	if err != nil {
		t.Fatalf("ArtistLinks: %v", err)
	}
	want := []ArtistLink{
		{Type: "bandcamp", URL: "https://portishead.bandcamp.com/"},
		{Type: "blog", URL: "http://example.com/old"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ArtistLinks =\n%q\nwant\n%q", got, want)
	}
}

// An id that is no MusicBrainz artist id costs no request, a 404 is
// ErrNotFound, and a body that is no artist is an error that is not.
func TestArtistLinksRefusals(t *testing.T) {
	t.Run("a malformed id", func(t *testing.T) {
		srv, requests, _ := artistServer(t, http.StatusOK, `{}`)
		c, _ := pacedClient(t, srv)
		stubSleep(t, noSleep)
		for _, bad := range []string{"", "8F6BD1E4-FBE1-4F50-AA9B-94C450EC0F11", "../release/" + portisheadID, portisheadID + "?inc=x"} {
			if _, err := c.ArtistLinks(context.Background(), bad); !errors.Is(err, ErrNotFound) {
				t.Errorf("ArtistLinks(%q) = %v, want ErrNotFound", bad, err)
			}
		}
		if n := requests.Load(); n != 0 {
			t.Errorf("requests = %d, want 0", n)
		}
	})
	t.Run("a 404", func(t *testing.T) {
		srv, _, _ := artistServer(t, http.StatusNotFound, `{"error":"Not Found"}`)
		c, _ := pacedClient(t, srv)
		stubSleep(t, noSleep)
		if _, err := c.ArtistLinks(context.Background(), portisheadID); !errors.Is(err, ErrNotFound) {
			t.Errorf("ArtistLinks = %v, want ErrNotFound", err)
		}
	})
	t.Run("a body that is no artist", func(t *testing.T) {
		srv, _, _ := artistServer(t, http.StatusOK, `<html>`)
		c, _ := pacedClient(t, srv)
		stubSleep(t, noSleep)
		_, err := c.ArtistLinks(context.Background(), portisheadID)
		if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnavailable) {
			t.Errorf("ArtistLinks = %v, want a decode error", err)
		}
	})
}

// A redirected lookup reaches its answer, and the hop after the redirect
// waits an interval for a turn of its own, since the lookup's one
// admitted turn is spent.
//
// Mutation: awaitTurn treats a spent turn as unspent, so the hop is
// sent at once, less than an interval after the first request.
func TestArtistLinksFollowsARedirect(t *testing.T) {
	body := readClientTestdataFile("artist_url_rels.json")
	var log paceLog
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add("request")
		if r.URL.Path == "/ws/2/artist/"+portisheadID {
			http.Redirect(w, r, "/ws/2/artist/moved?"+r.URL.RawQuery, http.StatusMovedPermanently)
			return
		}
		w.Write(body) //nolint:errcheck // best-effort write to a test stub
	}))
	t.Cleanup(srv.Close)
	c, clock := pacedClient(t, srv)
	logSleep(t, &log, clock)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	links, err := c.ArtistLinks(ctx, portisheadID)
	if err != nil {
		t.Fatalf("ArtistLinks through a redirect = %v, want success", err)
	}
	if len(links) != 6 {
		t.Errorf("ArtistLinks through a redirect = %d links, want the fixture's 6", len(links))
	}
	if got, want := log.all(), []string{"request", "wait 1s", "request"}; !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}
