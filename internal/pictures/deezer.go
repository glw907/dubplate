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

// deezerEntity is an artist or an album as the API answers it, or one
// entry of a search. Only one of the two image fields is set.
type deezerEntity struct {
	ID        int64  `json:"id"`
	PictureXL string `json:"picture_xl"`
	CoverXL   string `json:"cover_xl"`
}

// A deezerImage is one image to fetch and the page its candidate links.
type deezerImage struct {
	uri  string
	page string
}

func (s deezer) find(ctx context.Context, t target, m mode) ([]candidate, error) {
	var images []deezerImage
	switch {
	case t.kind == kindCover && deezerBarcode.MatchString(t.barcode):
		var e deezerEntity
		if found, err := s.api(ctx, "https://api.deezer.com/album/upc:"+t.barcode, &e); !found {
			return nil, err
		}
		images = deezerImages(images, e.CoverXL, "album", e.ID)
	case t.kind == kindPhoto:
		if id, ok := deezerArtist(t); ok {
			var e deezerEntity
			if found, err := s.api(ctx, "https://api.deezer.com/artist/"+id, &e); !found {
				return nil, err
			}
			images = deezerImages(images, e.PictureXL, "artist", e.ID)
		} else if m == modePicker && t.name != "" {
			var r struct {
				Data []deezerEntity `json:"data"`
			}
			q := url.Values{"q": {t.name}, "limit": {strconv.Itoa(maxCandidates)}}
			if found, err := s.api(ctx, "https://api.deezer.com/search/artist?"+q.Encode(), &r); !found {
				return nil, err
			}
			for _, e := range r.Data {
				images = deezerImages(images, e.PictureXL, "artist", e.ID)
			}
		}
	}
	// The search asks for at most maxCandidates, and this holds Deezer
	// to it.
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

// deezerImages appends the image at uri, linking the entity's page under
// section, unless uri names none. Deezer names a missing picture by an
// address with an empty image id, so a path with an empty segment is no
// picture.
func deezerImages(images []deezerImage, uri, section string, id int64) []deezerImage {
	if u, err := url.Parse(uri); uri == "" || (err == nil && strings.Contains(u.Path, "//")) {
		return images
	}
	var page string
	if id > 0 {
		page = "https://www.deezer.com/" + section + "/" + strconv.FormatInt(id, 10)
	}
	return append(images, deezerImage{uri: uri, page: page})
}

// api sends GET rawURL and decodes the answer into v. It reports false
// with no error for a 404 and for Deezer's "no data", which it answers
// with a 200 and an error object. Any other status but 200, any other
// error object, and a body that does not decode, are failures.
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
	var answer struct {
		Error *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.body, &answer); err != nil {
		return false, fmt.Errorf("%w: deezer answered a malformed body: %v", errSourceFailed, err)
	}
	switch {
	case answer.Error == nil:
	case answer.Error.Code == deezerNoData:
		return false, nil
	default:
		return false, fmt.Errorf("%w: deezer answered error code %d", errSourceFailed, answer.Error.Code)
	}
	if err := json.Unmarshal(r.body, v); err != nil {
		return false, fmt.Errorf("%w: deezer answered an unexpected body: %v", errSourceFailed, err)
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
