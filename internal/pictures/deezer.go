package pictures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// deezerHosts are Deezer's API and its image host.
var deezerHosts = []string{"api.deezer.com", "cdn-images.dzcdn.net"}

// deezerNoData is the code of the error Deezer answers, with a 200, for
// an id or a barcode it holds nothing for. Every other error it answers
// that way, a spent quota among them, is a failure.
const deezerNoData = 800

var (
	// deezerArtistPath is an artist page's path, with the optional
	// locale Deezer's own links carry.
	deezerArtistPath = regexp.MustCompile(`^/(?:[a-z]{2}(?:-[a-z]{2})?/)?artist/([0-9]{1,20})/?$`)
	// deezerBarcode is a UPC or an EAN. The barcode is MusicBrainz's
	// text, so it is checked before it joins a path.
	deezerBarcode = regexp.MustCompile(`^[0-9]{8,14}$`)
)

// deezer is the Deezer cover and photo source. It needs no account: a
// cover is the album its barcode names, and a photo the artist
// MusicBrainz linked. In picker mode an artist with no linked id is
// searched for by name. It credits no one, since Deezer asks for no
// credit, and links the album's or the artist's page.
type deezer struct {
	fetch *fetcher
	log   *slog.Logger
}

func newDeezer(d sourceDeps) source { return deezer{fetch: d.fetch, log: d.log} }

// deezerError is the error object Deezer answers in place of an entity.
type deezerError struct {
	Code int `json:"code"`
}

// deezerEntity is an artist or an album as the API answers it, or one
// entry of a search. Only one of the two image fields is set.
type deezerEntity struct {
	ID        int64        `json:"id"`
	PictureXL string       `json:"picture_xl"`
	CoverXL   string       `json:"cover_xl"`
	Error     *deezerError `json:"error"`
}

// deezerSearch is an artist search's answer.
type deezerSearch struct {
	Data  []deezerEntity `json:"data"`
	Error *deezerError   `json:"error"`
}

// A deezerImage is one image to fetch and the page its candidate links.
type deezerImage struct {
	uri  string
	page string
}

func (s deezer) find(ctx context.Context, t target, m mode) ([]candidate, error) {
	var images []deezerImage
	var err error
	switch {
	case t.kind == kindCover && deezerBarcode.MatchString(t.barcode):
		images, err = s.entity(ctx, "album/upc:"+t.barcode, "album")
	case t.kind == kindPhoto:
		if id, ok := deezerArtist(t); ok {
			images, err = s.entity(ctx, "artist/"+id, "artist")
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
			cands = append(cands, candidate{data: data, sourceURL: img.page})
		}
	}
	return cands, nil
}

// deezerArtist returns the artist id of the first of t's links that is
// an artist page on Deezer's own site. The links are MusicBrainz's text,
// so the host is matched exactly.
func deezerArtist(t target) (string, bool) {
	for _, l := range t.links {
		u, err := url.Parse(l.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		if host := strings.ToLower(u.Host); host != "www.deezer.com" && host != "deezer.com" {
			continue
		}
		if m := deezerArtistPath.FindStringSubmatch(u.Path); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// entity answers the image of the artist or album at path, linking its
// page under section. Deezer's "no data" is a clean nothing.
func (s deezer) entity(ctx context.Context, path, section string) ([]deezerImage, error) {
	var e deezerEntity
	if found, err := s.api(ctx, "https://api.deezer.com/"+path, &e); !found {
		return nil, err
	}
	if found, err := deezerAnswered(e.Error); !found {
		return nil, err
	}
	return deezerImages(section, e), nil
}

// search answers the picture of each artist a name search finds, at
// most maxCandidates, each linking that artist's page.
func (s deezer) search(ctx context.Context, name string) ([]deezerImage, error) {
	var r deezerSearch
	q := url.Values{"q": {name}, "limit": {strconv.Itoa(maxCandidates)}}
	if found, err := s.api(ctx, "https://api.deezer.com/search/artist?"+q.Encode(), &r); !found {
		return nil, err
	}
	if found, err := deezerAnswered(r.Error); !found {
		return nil, err
	}
	var images []deezerImage
	for _, e := range r.Data {
		images = append(images, deezerImages("artist", e)...)
	}
	return images, nil
}

// deezerAnswered reports whether an answer carries data. Deezer's "no
// data" answers false and no error; any other error object is a
// failure.
func deezerAnswered(e *deezerError) (bool, error) {
	switch {
	case e == nil:
		return true, nil
	case e.Code == deezerNoData:
		return false, nil
	default:
		return false, fmt.Errorf("%w: deezer answered error code %d", errSourceFailed, e.Code)
	}
}

// deezerImages answers e's image, or none when it has none. Deezer names
// a missing picture by an address with an empty image id, so a path with
// an empty segment is no picture.
func deezerImages(section string, e deezerEntity) []deezerImage {
	uri := e.PictureXL
	if section == "album" {
		uri = e.CoverXL
	}
	if u, err := url.Parse(uri); uri == "" || (err == nil && strings.Contains(u.Path, "//")) {
		return nil
	}
	var page string
	if e.ID > 0 {
		page = "https://www.deezer.com/" + section + "/" + strconv.FormatInt(e.ID, 10)
	}
	return []deezerImage{{uri: uri, page: page}}
}

// api sends GET rawURL and decodes the answer into v. It reports false
// for a 404. Any other status but 200, and a body that does not decode,
// is a failure.
func (s deezer) api(ctx context.Context, rawURL string, v any) (bool, error) {
	r, err := s.fetch.get(ctx, deezerHosts, rawURL, http.Header{"Accept": {"application/json"}})
	switch {
	case err != nil:
		return false, err
	case r.status == http.StatusNotFound:
		return false, nil
	case r.status != http.StatusOK:
		return false, fmt.Errorf("%w: deezer status %d", errSourceFailed, r.status)
	}
	if err := json.Unmarshal(r.body, v); err != nil {
		return false, fmt.Errorf("%w: deezer answered a malformed body: %v", errSourceFailed, err)
	}
	return true, nil
}

// image fetches one image. It reports false for a 404, and for an
// address off Deezer's hosts, which it logs, so one missing image passes
// over to the next.
func (s deezer) image(ctx context.Context, rawURL string) ([]byte, bool, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !allowed(deezerHosts, u) {
		s.log.Warn("deezer named an image off its hosts")
		return nil, false, nil
	}
	r, err := s.fetch.get(ctx, deezerHosts, rawURL, acceptImages)
	switch {
	case err != nil:
		return nil, false, err
	case r.status == http.StatusNotFound:
		return nil, false, nil
	case r.status != http.StatusOK:
		return nil, false, fmt.Errorf("%w: deezer image status %d", errSourceFailed, r.status)
	}
	if _, ok := codecs[http.DetectContentType(r.body)]; !ok {
		return nil, false, fmt.Errorf("%w: deezer answered no image", errSourceFailed)
	}
	return r.body, true, nil
}
