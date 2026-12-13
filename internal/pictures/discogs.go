package pictures

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// discogsHosts are Discogs's API and its image host. Each request is
// held to the one it needs, so a redirect never carries the token off
// the API host and an image address never reaches the API.
var (
	discogsHosts     = []string{"api.discogs.com", "i.discogs.com"}
	discogsAPIHost   = discogsHosts[:1:1]
	discogsImageHost = discogsHosts[1:]
)

// discogsPageHost is where an entity's page lives. A page Discogs
// answers on any other host is dropped rather than shown as the
// picture's source.
var discogsPageHost = []string{"www.discogs.com"}

// discogsCredit is the attribution Discogs's API terms ask for beside
// its data.
const discogsCredit = "Data provided by Discogs"

var (
	// discogsSavedShape is a saved token's shape. The value is checked
	// again here, since it goes into a request header.
	discogsSavedShape = regexp.MustCompile(`^[A-Za-z0-9]{40}$`)
	// discogsID is a Discogs id as the probe stores it.
	discogsID = regexp.MustCompile(`^[0-9]{1,20}$`)
	// discogsArtistPath is an artist page's path: its id, then an
	// optional slug.
	discogsArtistPath = regexp.MustCompile(`^/artist/([0-9]{1,20})(?:-[^/]*)?/?$`)
)

// discogs is the Discogs cover and photo source. It asks the API, with
// the saved token, for the artist or release MusicBrainz linked, and
// answers its images, the primary one first. In picker mode an artist
// with no linked id is searched for by name.
type discogs struct {
	fetch *fetcher
	token string
}

func newDiscogs(d sourceDeps) source { return discogs{fetch: d.fetch, token: d.values["token"]} }

// A discogsImage is one image as the API lists it, and the page its
// candidate links.
type discogsImage struct {
	Type string `json:"type"`
	URI  string `json:"uri"`
	page string
}

// discogsEntity is an artist or a release as the API answers it.
type discogsEntity struct {
	URI    string         `json:"uri"`
	Images []discogsImage `json:"images"`
}

// discogsSearch is a database search's answer.
type discogsSearch struct {
	Results []struct {
		ID         int64  `json:"id"`
		Type       string `json:"type"`
		CoverImage string `json:"cover_image"`
	} `json:"results"`
}

func (s discogs) find(ctx context.Context, t target, m mode) ([]candidate, error) {
	if !discogsSavedShape.MatchString(s.token) {
		return nil, fmt.Errorf("%w: discogs has no usable token", errSourceFailed)
	}
	images, err := s.lookup(ctx, t, m)
	if err != nil {
		return nil, err
	}
	// An address off the image host is passed over before the cap, so
	// such addresses cannot crowd out the real images. The walk takes at
	// most maxCandidates too, but only once they are fetched, and each
	// image waits its paced turn on the image host.
	images = slices.DeleteFunc(images, func(img discogsImage) bool {
		u, err := url.Parse(img.URI)
		return err != nil || !allowed(discogsImageHost, u)
	})
	var cands []candidate
	for _, img := range images[:min(len(images), maxCandidates)] {
		data, ok, err := s.image(ctx, img.URI)
		if err != nil {
			return nil, err
		}
		if ok {
			cands = append(cands, candidate{data: data, credit: discogsCredit, sourceURL: img.page})
		}
	}
	return cands, nil
}

// lookup answers the images t's linked release or artist holds, or, in
// picker mode, those of the artists a search by t's name finds.
func (s discogs) lookup(ctx context.Context, t target, m mode) ([]discogsImage, error) {
	switch t.kind {
	case kindCover:
		if len(t.discogsIDs) > 0 && discogsID.MatchString(t.discogsIDs[0]) {
			return s.entity(ctx, "releases/"+t.discogsIDs[0])
		}
	case kindPhoto:
		if id, ok := discogsArtist(t); ok {
			return s.entity(ctx, "artists/"+id)
		}
		if m == modePicker && t.name != "" {
			return s.search(ctx, t.name)
		}
	}
	return nil, nil
}

// discogsArtist returns the artist id of the first of t's links that is
// an artist page on Discogs's own site. The links are MusicBrainz's
// text, so the host is matched exactly.
func discogsArtist(t target) (string, bool) {
	for _, l := range t.links {
		u, err := url.Parse(l.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		if host := strings.ToLower(u.Host); host != "www.discogs.com" && host != "discogs.com" {
			continue
		}
		if m := discogsArtistPath.FindStringSubmatch(u.Path); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// entity answers the images of the artist or release at path, the
// primary one first, each linking the entity's page. A 404 is a clean
// nothing.
func (s discogs) entity(ctx context.Context, path string) ([]discogsImage, error) {
	var e discogsEntity
	found, err := s.api(ctx, "https://api.discogs.com/"+path, &e)
	if err != nil || !found {
		return nil, err
	}
	// The stable sort keeps Discogs's order among the rest.
	slices.SortStableFunc(e.Images, func(a, b discogsImage) int {
		return cmp.Compare(rankPrimary(a.Type), rankPrimary(b.Type))
	})
	page := ""
	if u, err := url.Parse(e.URI); err == nil && allowed(discogsPageHost, u) {
		page = e.URI
	}
	for i := range e.Images {
		e.Images[i].page = page
	}
	return e.Images, nil
}

func rankPrimary(imageType string) int {
	if imageType == "primary" {
		return 0
	}
	return 1
}

// search answers the cover image of each artist a name search finds,
// each linking that artist's page by its id.
func (s discogs) search(ctx context.Context, name string) ([]discogsImage, error) {
	var r discogsSearch
	q := url.Values{"type": {"artist"}, "q": {name}}
	found, err := s.api(ctx, "https://api.discogs.com/database/search?"+q.Encode(), &r)
	if err != nil || !found {
		return nil, err
	}
	var images []discogsImage
	for _, res := range r.Results {
		if res.Type != "artist" || res.CoverImage == "" {
			continue
		}
		images = append(images, discogsImage{URI: res.CoverImage, page: "https://www.discogs.com/artist/" + strconv.FormatInt(res.ID, 10)})
	}
	return images, nil
}

// api sends GET rawURL with the token and decodes the answer into v. It
// reports false for a 404. Any other status but 200, and a body that
// does not decode, is a failure.
func (s discogs) api(ctx context.Context, rawURL string, v any) (bool, error) {
	header := http.Header{"Authorization": {"Discogs token=" + s.token}, "Accept": {"application/json"}}
	r, err := s.fetch.get(ctx, discogsAPIHost, rawURL, header)
	switch {
	case err != nil:
		return false, err
	case r.status == http.StatusNotFound:
		return false, nil
	case r.status != http.StatusOK:
		return false, fmt.Errorf("%w: discogs status %d", errSourceFailed, r.status)
	}
	// The decoder's error quotes the body, which is outside input, so
	// none of it reaches the log.
	if json.Unmarshal(r.body, v) != nil {
		return false, fmt.Errorf("%w: discogs answered a malformed body", errSourceFailed)
	}
	return true, nil
}

// image fetches one image without the token, which the image host does
// not need. It reports false for a 404, so one missing image passes
// over to the next.
func (s discogs) image(ctx context.Context, rawURL string) ([]byte, bool, error) {
	r, err := s.fetch.get(ctx, discogsImageHost, rawURL, acceptImages)
	switch {
	case err != nil:
		return nil, false, err
	case r.status == http.StatusNotFound:
		return nil, false, nil
	case r.status != http.StatusOK:
		return nil, false, fmt.Errorf("%w: discogs image status %d", errSourceFailed, r.status)
	}
	return r.body, true, nil
}
