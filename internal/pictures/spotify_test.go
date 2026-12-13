package pictures

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/tokens"
)

// Spotify-shaped credentials, 32 hexadecimal characters each, made up
// for the test.
var spotifyValues = map[string]string{
	"client_id":     "0123456789abcdef0123456789abcdef",
	"client_secret": "fedcba9876543210fedcba9876543210", // made up; secret-guard-allow gitleaks:allow
}

// The ids research's probe answered for: Radiohead's Spotify artist,
// a barcode Spotify holds, and one it does not.
const (
	spotifyArtist     = "4Z8W4fKeB5YxbusRsdQVPb"
	spotifyBarcode    = "191404156353"
	spotifyNoBarcode  = "042282855329"
	spotifyArtistLink = "https://open.spotify.com/artist/" + spotifyArtist
)

// spotifyFixture returns a saved answer of research's probe.
func spotifyFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "spotify", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fakeSpotify is the three Spotify hosts, answering as the probe did
// unless its state says otherwise. It records each request and counts
// the token grants.
type fakeSpotify struct {
	t     *testing.T
	image []byte

	mu sync.Mutex
	// tokenState is the token endpoint's answer: "", a grant; or
	// "refused", "down", "redirect", "long" (a grant stating a lifetime
	// of decades).
	tokenState string
	// apiState is the API's answer: "", the fixtures; or "down",
	// "throttled", "malformed", "offsite", "expired", "to-image" (a
	// redirect to the image host), "off-host-image" and "api-image" (an
	// artist whose image is on another host, or on the API's), "no-artist"
	// (an empty object).
	apiState string
	sent     []spotifyRequest
	grants   int
}

// A spotifyRequest is what fakeSpotify kept of one request.
type spotifyRequest struct {
	method, host, path, query string
	auth, accept, body        string
	basicID, basicSecret      string
}

func (f *fakeSpotify) set(token, api string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenState, f.apiState, f.sent, f.grants = token, api, nil, 0
}

func (f *fakeSpotify) requests() []spotifyRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

func (f *fakeSpotify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	id, secret, _ := r.BasicAuth()
	f.mu.Lock()
	f.sent = append(f.sent, spotifyRequest{
		method: r.Method, host: r.Host, path: r.URL.Path, query: r.URL.RawQuery,
		auth: r.Header.Get("Authorization"), accept: r.Header.Get("Accept"), body: string(body),
		basicID: id, basicSecret: secret,
	})
	tokenState, apiState := f.tokenState, f.apiState
	f.mu.Unlock()

	switch r.Host {
	case "accounts.spotify.com":
		switch {
		case tokenState == "down":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case tokenState == "redirect":
			http.Redirect(w, r, "https://accounts.spotify.com/elsewhere", http.StatusFound)
		case tokenState == "refused" || id != spotifyValues["client_id"] || secret != spotifyValues["client_secret"]:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		case tokenState == "long":
			f.mu.Lock()
			f.grants++
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"access_token":"fixture-token","token_type":"Bearer","expires_in":999999999999}`))
		default:
			f.mu.Lock()
			f.grants++
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(spotifyFixture(f.t, "token"))
		}
	case "api.spotify.com":
		switch {
		case apiState == "down":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case apiState == "throttled":
			w.Header().Set("Retry-After", "30")
			http.Error(w, "slow down", http.StatusTooManyRequests)
		case apiState == "expired" || r.Header.Get("Authorization") != "Bearer fixture-token":
			http.Error(w, `{"error":{"status":401,"message":"The access token expired"}}`, http.StatusUnauthorized)
		case apiState == "malformed":
			_, _ = w.Write([]byte(`{"images":[{"url":`))
		case apiState == "offsite":
			http.Redirect(w, r, "https://images.example/artist.json", http.StatusFound)
		case apiState == "to-image":
			http.Redirect(w, r, "https://i.scdn.co/image/640px", http.StatusFound)
		case apiState == "off-host-image":
			_, _ = w.Write([]byte(`{"id":"` + spotifyArtist + `","external_urls":{"spotify":"` + spotifyArtistLink + `"},"images":[{"url":"https://images.example/x.jpg","width":640,"height":640}]}`))
		case apiState == "api-image":
			_, _ = w.Write([]byte(`{"id":"` + spotifyArtist + `","external_urls":{"spotify":"` + spotifyArtistLink + `"},"images":[{"url":"https://api.spotify.com/v1/me","width":640,"height":640}]}`))
		case apiState == "no-artist":
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/v1/artists/"+spotifyArtist:
			_, _ = w.Write(spotifyFixture(f.t, "artist"))
		case r.URL.Path == "/v1/search" && r.URL.Query().Get("q") == "upc:"+spotifyBarcode:
			_, _ = w.Write(spotifyFixture(f.t, "search-found"))
		case r.URL.Path == "/v1/search" && r.URL.Query().Get("q") == "upc:"+spotifyNoBarcode:
			_, _ = w.Write(spotifyFixture(f.t, "search-absent"))
		default:
			http.Error(w, `{"error":{"status":404,"message":"Resource not found"}}`, http.StatusNotFound)
		}
	case "i.scdn.co":
		if r.URL.Path != "/image/640px" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(f.image)
	default:
		http.Error(w, "unexpected host", http.StatusTeapot)
	}
}

// advance moves clk on by d.
func advance(clk *fakeClock, d time.Duration) {
	clk.mu.Lock()
	clk.now = clk.now.Add(d)
	clk.mu.Unlock()
}

// freshSpotifyGrants gives the test an empty token cache, so no grant
// one test kept serves another.
func freshSpotifyGrants(t *testing.T) {
	t.Helper()
	orig := spotifyGrants
	spotifyGrants = &grantCache{}
	t.Cleanup(func() { spotifyGrants = orig })
}

// TestSpotify proves the Spotify adapter against a fake of its three
// hosts serving research's probe answers: a photo by the artist's linked
// id, a cover by barcode and a barcode Spotify lacks, a token kept until
// it expires, and the failures (a refused token, a 503, a 429, a
// malformed body, an expired token) that are never a clean nothing.
func TestSpotify(t *testing.T) {
	freshSpotifyGrants(t)
	fake := &fakeSpotify{t: t, image: solid(t, 640, 640, red)}
	f, clk := fakeHosts(t, fake)
	src := newSpotify(sourceDeps{fetch: f, values: spotifyValues, log: slog.New(slog.DiscardHandler)})
	photo := target{kind: kindPhoto, name: "Radiohead", links: []musicbrainz.ArtistLink{
		{Type: "free streaming", URL: "https://www.deezer.com/artist/399"},
		{Type: "free streaming", URL: spotifyArtistLink},
	}}
	cover := target{kind: kindCover, releaseID: caaRelease, barcode: spotifyBarcode}

	t.Run("the hosts are the table's", func(t *testing.T) {
		if want := []string{"accounts.spotify.com", "api.spotify.com", "i.scdn.co"}; !slices.Equal(spotifyHosts, want) {
			t.Errorf("spotifyHosts = %q, want %q", spotifyHosts, want)
		}
	})

	t.Run("a photo by the linked id", func(t *testing.T) {
		fake.set("", "")
		got, err := src.find(t.Context(), photo, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		c := got[0]
		if !bytes.Equal(c.data, fake.image) || c.credit != "Spotify" || c.license != "" ||
			c.sourceURL != "https://open.spotify.com/artist/4Z8W4fKeB5YxbusRsdQVPb" {
			t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want the 640 px image credited to Spotify with the artist's page",
				len(c.data), c.credit, c.license, c.sourceURL)
		}
		sent := fake.requests()
		if len(sent) != 3 {
			t.Fatalf("requests = %+v, want the token, the artist, and the image", sent)
		}
		tok, artist, img := sent[0], sent[1], sent[2]
		if tok.method != http.MethodPost || tok.host != "accounts.spotify.com" || tok.path != "/api/token" ||
			tok.body != "grant_type=client_credentials" ||
			tok.basicID != "0123456789abcdef0123456789abcdef" || tok.basicSecret != "fedcba9876543210fedcba9876543210" {
			t.Errorf("token request = %+v, want a client-credentials POST with the saved pair", tok)
		}
		if artist.method != http.MethodGet || artist.host != "api.spotify.com" || artist.path != "/v1/artists/4Z8W4fKeB5YxbusRsdQVPb" ||
			artist.auth != "Bearer fixture-token" {
			t.Errorf("artist request = %+v, want GET /v1/artists/<id> with the bearer token", artist)
		}
		if img.host != "i.scdn.co" || img.path != "/image/640px" || img.auth != "" || img.accept != "image/jpeg, image/png, image/webp" {
			t.Errorf("image request = %+v, want the first image with no token", img)
		}
	})

	t.Run("a cover by barcode", func(t *testing.T) {
		fake.set("", "")
		got, err := src.find(t.Context(), cover, modeWalk)
		if err != nil || len(got) != 1 {
			t.Fatalf("find = %d candidates, %v; want one", len(got), err)
		}
		c := got[0]
		if !bytes.Equal(c.data, fake.image) || c.credit != "Spotify" || c.license != "" ||
			c.sourceURL != "https://open.spotify.com/album/5BLrEOEDKoDDg5T8PzdIHN" {
			t.Errorf("candidate = %d bytes, credit %q, license %q, page %q; want the first album's first image and its page",
				len(c.data), c.credit, c.license, c.sourceURL)
		}
		sent := fake.requests()
		if len(sent) != 2 {
			t.Fatalf("requests = %+v, want the search and the image, with the kept token", sent)
		}
		if s := sent[0]; s.path != "/v1/search" || s.query != "q=upc%3A191404156353&type=album&limit=1" || s.auth != "Bearer fixture-token" {
			t.Errorf("search request = %+v, want the barcode search for one album", s)
		}
	})

	t.Run("a barcode Spotify lacks is a clean nothing", func(t *testing.T) {
		fake.set("", "")
		absent := target{kind: kindCover, barcode: spotifyNoBarcode}
		if got, err := src.find(t.Context(), absent, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want nil, nil", got, err)
		}
	})

	t.Run("an artist Spotify lacks is a clean nothing", func(t *testing.T) {
		fake.set("", "")
		gone := target{kind: kindPhoto, links: []musicbrainz.ArtistLink{{Type: "free streaming", URL: "https://open.spotify.com/artist/0000000000000000000000"}}}
		if got, err := src.find(t.Context(), gone, modeWalk); err != nil || got != nil {
			t.Errorf("find = %v, %v; want nil, nil", got, err)
		}
	})

	t.Run("no request without a linked id or a barcode", func(t *testing.T) {
		fake.set("", "")
		for _, tt := range []target{
			{kind: kindPhoto, name: "Radiohead"},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://open.spotify.com.evil.example/artist/" + spotifyArtist}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://open.spotify.com/artist/../../v1/me"}}},
			{kind: kindPhoto, links: []musicbrainz.ArtistLink{{URL: "https://open.spotify.com/album/" + spotifyArtist}}},
			{kind: kindCover, releaseID: caaRelease},
			{kind: kindCover, barcode: "1914 OR 1"},
		} {
			if got, err := src.find(t.Context(), tt, modePicker); err != nil || got != nil {
				t.Errorf("find(%+v) = %v, %v; want a clean nothing", tt, got, err)
			}
		}
		if sent := fake.requests(); len(sent) != 0 {
			t.Errorf("requests = %+v, want none", sent)
		}
	})

	t.Run("the token is kept until it expires", func(t *testing.T) {
		freshSpotifyGrants(t)
		fake.set("", "")
		for range 2 {
			if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
				t.Fatal(err)
			}
		}
		if fake.grants != 1 {
			t.Errorf("grants after two finds = %d, want one", fake.grants)
		}
		// The grant states an hour and is dropped a minute early: still
		// kept at 58 minutes, asked for again at 59 and a half.
		advance(clk, 58*time.Minute)
		if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
			t.Fatal(err)
		}
		if fake.grants != 1 {
			t.Errorf("grants at 58 minutes = %d, want one", fake.grants)
		}
		advance(clk, 90*time.Second)
		if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
			t.Fatal(err)
		}
		if fake.grants != 2 {
			t.Errorf("grants at 59 and a half minutes = %d, want two", fake.grants)
		}
	})

	t.Run("a stated lifetime past an hour is capped", func(t *testing.T) {
		freshSpotifyGrants(t)
		fake.set("long", "")
		if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
			t.Fatal(err)
		}
		advance(clk, time.Hour)
		if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
			t.Fatal(err)
		}
		if fake.grants != 2 {
			t.Errorf("grants after an hour of a grant stating decades = %d, want two", fake.grants)
		}
	})

	t.Run("a changed secret is asked for its own grant", func(t *testing.T) {
		freshSpotifyGrants(t)
		fake.set("", "")
		if _, err := src.find(t.Context(), photo, modeWalk); err != nil {
			t.Fatal(err)
		}
		other := newSpotify(sourceDeps{fetch: f, values: map[string]string{
			"client_id": spotifyValues["client_id"], "client_secret": "00000000000000000000000000000000",
		}, log: slog.New(slog.DiscardHandler)})
		fake.set("", "")
		if _, err := other.find(t.Context(), photo, modeWalk); !errors.Is(err, errSourceFailed) {
			t.Errorf("find with a secret Spotify refuses = %v, want errSourceFailed", err)
		}
		sent := fake.requests()
		if len(sent) != 1 || sent[0].host != "accounts.spotify.com" || sent[0].basicSecret != "00000000000000000000000000000000" {
			t.Errorf("requests = %+v, want one grant request with the new secret and the kept grant unused", sent)
		}
	})

	failures := []struct {
		name, token, api string
	}{
		{"a 401 on the token", "refused", ""},
		{"a 503 on the token", "down", ""},
		{"a 503", "", "down"},
		{"a 429", "", "throttled"},
		{"a malformed body", "", "malformed"},
		{"an expired token", "", "expired"},
		{"a redirected grant", "redirect", ""},
		{"a body with no artist", "", "no-artist"},
	}
	for _, tt := range failures {
		t.Run("a failure: "+tt.name, func(t *testing.T) {
			freshSpotifyGrants(t)
			fake.set(tt.token, tt.api)
			for _, tgt := range []target{photo, cover} {
				if got, err := src.find(t.Context(), tgt, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
					t.Errorf("find(kind %d) = %v, %v; want errSourceFailed", tgt.kind, got, err)
				}
			}
			// A grant that failed sends nothing on to the API.
			if tt.token != "" {
				for _, s := range fake.requests() {
					if s.host != "accounts.spotify.com" {
						t.Errorf("request to %s%s after a failed grant", s.host, s.path)
					}
				}
			}
		})
	}

	t.Run("an expired token is asked for again", func(t *testing.T) {
		freshSpotifyGrants(t)
		fake.set("", "expired")
		_, _ = src.find(t.Context(), photo, modeWalk)
		fake.set("", "")
		if got, err := src.find(t.Context(), photo, modeWalk); err != nil || len(got) != 1 {
			t.Fatalf("find after the 401 = %d candidates, %v; want one", len(got), err)
		}
		if sent := fake.requests(); len(sent) == 0 || sent[0].host != "accounts.spotify.com" {
			t.Errorf("requests after the 401 = %+v, want a new grant first", sent)
		}
	})

	t.Run("a redirect off its hosts is refused", func(t *testing.T) {
		freshSpotifyGrants(t)
		fake.set("", "offsite")
		if got, err := src.find(t.Context(), photo, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
			t.Errorf("find = %v, %v; want errHostRefused", got, err)
		}
		for _, s := range fake.requests() {
			if s.host == "images.example" {
				t.Error("the off-site host was reached")
			}
		}
	})

	for _, state := range []string{"to-image", "off-host-image", "api-image"} {
		t.Run("the bearer's request and the image's each keep to their host: "+state, func(t *testing.T) {
			fake.set("", state)
			if got, err := src.find(t.Context(), photo, modeWalk); !errors.Is(err, errHostRefused) || got != nil {
				t.Errorf("find = %v, %v; want errHostRefused", got, err)
			}
			for _, s := range fake.requests() {
				if s.host == "i.scdn.co" || s.host == "images.example" || s.path == "/v1/me" {
					t.Errorf("request to %s%s, want none past the API", s.host, s.path)
				}
			}
		})
	}

	t.Run("no saved pair is a failure", func(t *testing.T) {
		fake.set("", "")
		bare := newSpotify(sourceDeps{fetch: f, log: slog.New(slog.DiscardHandler)})
		if got, err := bare.find(t.Context(), photo, modeWalk); !errors.Is(err, errSourceFailed) || got != nil {
			t.Errorf("find = %v, %v; want errSourceFailed", got, err)
		}
		if sent := fake.requests(); len(sent) != 0 {
			t.Errorf("requests = %+v, want none", sent)
		}
	})
}

// TestSpotifyStartsOff proves Spotify is in both closed sets and both
// default orders, after Deezer, and stays out of both switch lists by
// default even with a pair saved, so only an admin turns it on. Fixture
// states: a pair saved and the defaults; then Spotify switched on.
func TestSpotifyStartsOff(t *testing.T) {
	if got := coverOrderSetting.Default; got != "cover_art_archive,files,discogs,deezer,spotify" {
		t.Errorf("cover order default = %q", got)
	}
	if got := photoOrderSetting.Default; got != "wikimedia_commons,discogs,deezer,spotify" {
		t.Errorf("photo order default = %q", got)
	}
	if got := coverSourcesSetting.Default; got != "cover_art_archive,files" {
		t.Errorf("cover switches default = %q", got)
	}
	if got := photoSourcesSetting.Default; got != "wikimedia_commons" {
		t.Errorf("photo switches default = %q", got)
	}
	for _, s := range []struct {
		key    string
		values []string
		want   []string
	}{
		{coverOrderSetting.Key, coverOrderSetting.Values, []string{"cover_art_archive", "files", "discogs", "deezer", "spotify"}},
		{coverSourcesSetting.Key, coverSourcesSetting.Values, []string{"cover_art_archive", "files", "discogs", "deezer", "spotify"}},
		{photoOrderSetting.Key, photoOrderSetting.Values, []string{"wikimedia_commons", "discogs", "deezer", "spotify"}},
		{photoSourcesSetting.Key, photoSourcesSetting.Values, []string{"wikimedia_commons", "discogs", "deezer", "spotify"}},
	} {
		if !slices.Equal(s.values, s.want) {
			t.Errorf("%s closed set = %q, want %q", s.key, s.values, s.want)
		}
	}
	if _, ok := adapters["spotify"]; !ok {
		t.Error("no adapter builds spotify")
	}

	_, h, stateDir := openTestPictures(t)
	leaf := tokens.Leaf(stateDir)
	if err := leaf.Write("spotify", spotifyValues); err != nil {
		t.Fatal(err)
	}
	p := newPlanner(h, leaf)
	names := func(k kind) []string {
		t.Helper()
		plan, err := p.sources(t.Context(), k)
		if err != nil {
			t.Fatalf("sources: %v", err)
		}
		var n []string
		for _, s := range plan {
			n = append(n, s.name)
		}
		return n
	}
	if got := names(kindCover); !slices.Equal(got, []string{"cover_art_archive", "files"}) {
		t.Errorf("default cover plan with a pair saved = %q, want Spotify off", got)
	}
	if got := names(kindPhoto); !slices.Equal(got, []string{"wikimedia_commons"}) {
		t.Errorf("default photo plan with a pair saved = %q, want Spotify off", got)
	}

	setList(t, h, coverSourcesSetting.Key, "cover_art_archive,files,spotify")
	setList(t, h, photoSourcesSetting.Key, "wikimedia_commons,spotify")
	if got := names(kindCover); !slices.Equal(got, []string{"cover_art_archive", "files", "spotify"}) {
		t.Errorf("cover plan with Spotify on = %q, want it last by the default order", got)
	}
	plan, err := p.sources(t.Context(), kindPhoto)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[1].name != "spotify" || plan[1].values["client_id"] != "0123456789abcdef0123456789abcdef" {
		t.Errorf("photo plan with Spotify on = %+v, want Spotify after Commons with its saved pair", plan)
	}
}
