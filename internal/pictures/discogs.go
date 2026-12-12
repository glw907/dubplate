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

// discogsHosts are Discogs's API and its image host.
var discogsHosts = []string{"api.discogs.com", "i.discogs.com"}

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

// A discogsImageRef is one image as the API lists it.
type discogsImageRef struct {
	Type string `json:"type"`
	URI  string `json:"uri"`
}

// discogsEntity is an artist or a release as the API answers it.
type discogsEntity struct {
	URI    string            `json:"uri"`
	Images []discogsImageRef `json:"images"`
}

// discogsSearch is a database search's answer.
type discogsSearch struct {
	Results []struct {
		ID         int64  `json:"id"`
		Type       string `json:"type"`
		CoverImage string `json:"cover_image"`
	} `json:"results"`
}

// A discogsImage is one image to fetch and the page its candidate
// links.
type discogsImage struct {
	uri  string
	page string
}

func (s discogs) find(ctx context.Context, t target, m mode) ([]candidate, error) {
	if !discogsSavedShape.MatchString(s.token) {
		return nil, fmt.Errorf("%w: discogs has no usable token", errSourceFailed)
	}
	var images []discogsImage
	var err error
	switch {
	case t.kind == kindCover && len(t.discogsIDs) > 0 && discogsID.MatchString(t.discogsIDs[0]):
		images, err = s.entity(ctx, "releases/"+t.discogsIDs[0])
	case t.kind == kindPhoto:
		if id, ok := discogsArtist(t); ok {
			images, err = s.entity(ctx, "artists/"+id)
		} else if m == modePicker && t.name != "" {
			images, err = s.search(ctx, t.name)
		}
	}
	if err != nil {
		return nil, err
	}
	var cands []candidate
	for _, img := range images[:min(len(images), maxCandidates)] {
		data, ok, err := s.image(ctx, img.uri)
		switch {
		case err != nil:
			return nil, err
		case ok:
			cands = append(cands, candidate{data: data, credit: discogsCredit, sourceURL: img.page})
		}
	}
	return cands, nil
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
	slices.SortStableFunc(e.Images, func(a, b discogsImageRef) int {
		return cmp.Compare(rankPrimary(a.Type), rankPrimary(b.Type))
	})
	images := make([]discogsImage, 0, len(e.Images))
	for _, img := range e.Images {
		images = append(images, discogsImage{uri: img.URI, page: e.URI})
	}
	return images, nil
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
		images = append(images, discogsImage{uri: res.CoverImage, page: "https://www.discogs.com/artist/" + strconv.FormatInt(res.ID, 10)})
	}
	return images, nil
}

// api sends GET rawURL with the token and decodes the answer into v. It
// reports false for a 404. Any other status but 200, and a body that
// does not decode, is a failure.
func (s discogs) api(ctx context.Context, rawURL string, v any) (bool, error) {
	header := http.Header{"Authorization": {"Discogs token=" + s.token}, "Accept": {"application/json"}}
	r, err := s.fetch.get(ctx, discogsHosts, rawURL, header)
	switch {
	case err != nil:
		return false, err
	case r.status == http.StatusNotFound:
		return false, nil
	case r.status != http.StatusOK:
		return false, fmt.Errorf("%w: discogs status %d", errSourceFailed, r.status)
	}
	if err := json.Unmarshal(r.body, v); err != nil {
		return false, fmt.Errorf("%w: discogs answered a malformed body: %v", errSourceFailed, err)
	}
	return true, nil
}

// image fetches one image without the token, which the image host does
// not need. It reports false for a 404 or an address off Discogs's
// hosts, so one missing image passes over to the next.
func (s discogs) image(ctx context.Context, rawURL string) ([]byte, bool, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !allowed(discogsHosts, u) {
		return nil, false, nil
	}
	r, err := s.fetch.get(ctx, discogsHosts, rawURL, acceptImages)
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
