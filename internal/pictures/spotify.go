package pictures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/tokens"
)

// spotifyHosts are Spotify's account service, its Web API, and its
// image host. Each request reaches only its own one, so the bearer the
// API takes never follows a redirect to another.
var spotifyHosts = []string{"accounts.spotify.com", "api.spotify.com", "i.scdn.co"}

var (
	spotifyAPIHost   = spotifyHosts[1:2]
	spotifyImageHost = spotifyHosts[2:3]
)

var (
	// spotifyArtistPath is the path of an artist's open.spotify.com page,
	// whose last segment is the base-62 id the Web API takes.
	spotifyArtistPath = regexp.MustCompile(`^/artist/([0-9A-Za-z]{22})$`)
	// barcodePattern is a UPC or EAN. The barcode is MusicBrainz's text,
	// so it is checked before it joins a query.
	barcodePattern = regexp.MustCompile(`^[0-9]{8,14}$`)
	// grantShape bounds what Spotify grants, which goes back out in a
	// header.
	grantShape = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{1,1000}$`)
)

// grantEarly is how long before its stated expiry a kept grant is
// dropped, so no request leaves with one that lapses on the way.
const grantEarly = time.Minute

// grantMaxLife caps the lifetime a grant states, which is outside input.
// Spotify grants an hour.
const grantMaxLife = time.Hour

// spotify is the Spotify cover and photo source. It signs in with the
// saved client id and secret for a client-credentials token, which it
// keeps until it expires; finds a photo by the artist's linked Spotify
// id and a cover by the release's barcode; and takes the first image of
// each. It credits Spotify and links the entity's Spotify page, as
// Spotify's terms ask. It searches by name in no mode.
type spotify struct {
	fetch  *fetcher
	values map[string]string
}

func newSpotify(d sourceDeps) source { return spotify{fetch: d.fetch, values: d.values} }

// A spotifyEntity is the part of an artist or an album the adapter
// reads. Spotify lists images largest first.
type spotifyEntity struct {
	ID           string `json:"id"`
	ExternalURLs struct {
		Spotify string `json:"spotify"`
	} `json:"external_urls"`
	Images []struct {
		URL string `json:"url"`
	} `json:"images"`
}

func (s spotify) find(ctx context.Context, t target, _ mode) ([]candidate, error) {
	var path string
	switch t.kind {
	case kindPhoto:
		id := spotifyArtistID(t)
		if id == "" {
			return nil, nil
		}
		path = "/v1/artists/" + id
	case kindCover:
		if !barcodePattern.MatchString(t.barcode) {
			return nil, nil
		}
		path = "/v1/search?q=" + url.QueryEscape("upc:"+t.barcode) + "&type=album&limit=1"
	default:
		return nil, nil
	}
	if s.values["client_id"] == "" || s.values["client_secret"] == "" {
		return nil, fmt.Errorf("%w: spotify has no saved client id and secret", errSourceFailed)
	}
	bearer, err := spotifyGrants.get(ctx, s.fetch, s.values)
	if err != nil {
		return nil, err
	}
	r, err := s.fetch.get(ctx, spotifyAPIHost, "https://api.spotify.com"+path,
		http.Header{"Authorization": {"Bearer " + bearer}, "Accept": {"application/json"}})
	switch {
	case err != nil:
		return nil, err
	case r.status == http.StatusNotFound:
		return nil, nil
	case r.status == http.StatusUnauthorized:
		// A grant Spotify no longer takes is dropped, so the next try
		// asks for a new one.
		spotifyGrants.drop(bearer)
		return nil, fmt.Errorf("%w: spotify refused its grant", errSourceFailed)
	case r.status != http.StatusOK:
		return nil, fmt.Errorf("%w: spotify status %d", errSourceFailed, r.status)
	}
	entity, err := spotifyAnswer(t.kind, r.body)
	if err != nil || len(entity.Images) == 0 {
		return nil, err
	}
	img, err := s.fetch.get(ctx, spotifyImageHost, entity.Images[0].URL, acceptImages)
	switch {
	case err != nil:
		return nil, err
	case img.status != http.StatusOK:
		return nil, fmt.Errorf("%w: spotify image status %d", errSourceFailed, img.status)
	}
	if _, ok := codecs[http.DetectContentType(img.body)]; !ok {
		return nil, fmt.Errorf("%w: spotify answered no image", errSourceFailed)
	}
	return []candidate{{data: img.body, credit: "Spotify", sourceURL: spotifyPage(entity.ExternalURLs.Spotify)}}, nil
}

// spotifyAnswer reads an artist, or a search's first album, from body.
// A search with no album answers an entity with no images, a clean
// nothing; a body that is not the answer's shape is a failure.
func spotifyAnswer(k kind, body []byte) (spotifyEntity, error) {
	if k == kindPhoto {
		var artist spotifyEntity
		if err := json.Unmarshal(body, &artist); err != nil {
			return spotifyEntity{}, fmt.Errorf("%w: spotify artist: %v", errSourceFailed, err)
		}
		// An artist with no images is a clean nothing; a body with no id
		// is no artist at all.
		if artist.ID == "" {
			return spotifyEntity{}, fmt.Errorf("%w: spotify answered no artist", errSourceFailed)
		}
		return artist, nil
	}
	var search struct {
		Albums *struct {
			Items []spotifyEntity `json:"items"`
		} `json:"albums"`
	}
	if err := json.Unmarshal(body, &search); err != nil {
		return spotifyEntity{}, fmt.Errorf("%w: spotify search: %v", errSourceFailed, err)
	}
	if search.Albums == nil {
		return spotifyEntity{}, fmt.Errorf("%w: spotify search answered no albums", errSourceFailed)
	}
	if len(search.Albums.Items) == 0 {
		return spotifyEntity{}, nil
	}
	return search.Albums.Items[0], nil
}

// spotifyArtistID returns the Spotify id of the first of t's links whose
// host is exactly open.spotify.com and whose path is an artist's, or
// empty when none is.
func spotifyArtistID(t target) string {
	for _, l := range t.links {
		u, err := url.Parse(l.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host != "open.spotify.com" {
			continue
		}
		if m := spotifyArtistPath.FindStringSubmatch(u.Path); m != nil {
			return m[1]
		}
	}
	return ""
}

// spotifyPage returns raw when it is an https page on open.spotify.com,
// and empty otherwise, since the stored picture links only an https
// address.
func spotifyPage(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "open.spotify.com" || u.User != nil {
		return ""
	}
	return raw
}

// A grantCache keeps the one client-credentials grant the saved pair was
// given, until it expires or the pair changes; a zero expires means none
// is kept. It is safe for concurrent use, and a caller that finds it
// empty while another asks waits for that grant rather than asking
// twice.
type grantCache struct {
	mu      sync.Mutex
	pair    string
	bearer  string
	expires time.Time
}

// spotifyGrants is the process's one Spotify grant, shared by every walk
// and search.
var spotifyGrants = &grantCache{}

// get returns the kept grant for values while f's clock says it is
// unexpired, and asks Spotify for a new one otherwise.
func (c *grantCache) get(ctx context.Context, f *fetcher, values map[string]string) (string, error) {
	pair := values["client_id"] + "\x00" + values["client_secret"]
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pair == pair && f.now().Before(c.expires) {
		return c.bearer, nil
	}
	c.expires = time.Time{}
	bearer, life, err := askSpotifyGrant(ctx, f, values["client_id"], values["client_secret"])
	if err != nil {
		return "", err
	}
	c.pair, c.bearer, c.expires = pair, bearer, f.now().Add(life-grantEarly)
	return bearer, nil
}

// drop forgets bearer when it is the one kept.
func (c *grantCache) drop(bearer string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bearer == bearer {
		c.expires = time.Time{}
	}
}

// askSpotifyGrant asks Spotify's account service for a client-credentials
// grant and returns it with its lifetime. The request goes through f's
// pacing and transport to the one fixed address and follows no redirect.
// Any answer but a grant is a failure, a 401 included, and no error
// carries the pair or the grant.
func askSpotifyGrant(ctx context.Context, f *fetcher, id, secret string) (string, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	req, err := tokens.SpotifyGrant(ctx, id, secret)
	if err != nil {
		return "", 0, fmt.Errorf("build the spotify grant request: %w", err)
	}
	req.Header.Set("User-Agent", fetchUserAgent)
	client := &http.Client{
		Transport:     pacer{f},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		// The client's error quotes the request; only its cause is kept.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return "", 0, fmt.Errorf("ask spotify for a grant: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err == nil {
		// A body cut short at the deadline can read as complete.
		err = ctx.Err()
	}
	if err != nil {
		return "", 0, fmt.Errorf("read the spotify grant: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("%w: spotify grant status %d", errSourceFailed, resp.StatusCode)
	}
	var grant struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}
	err = json.Unmarshal(body, &grant)
	life := grantMaxLife
	if grant.ExpiresIn < int(grantMaxLife/time.Second) {
		life = time.Duration(grant.ExpiresIn) * time.Second
	}
	if err != nil || !strings.EqualFold(grant.TokenType, "bearer") || !grantShape.MatchString(grant.AccessToken) || life <= grantEarly {
		return "", 0, fmt.Errorf("%w: spotify gave no usable grant", errSourceFailed)
	}
	return grant.AccessToken, life, nil
}
