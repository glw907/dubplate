package pictures

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Commons' hosts: Wikidata, which names an artist's image, Commons,
// which describes the file, and the host Commons serves it from. Each
// request may reach only the one it needs.
var (
	wikidataHosts      = []string{"www.wikidata.org"}
	commonsAPIHosts    = []string{"commons.wikimedia.org"}
	commonsUploadHosts = []string{"upload.wikimedia.org"}
)

// wikidataNoEntity is the code of the error Wikidata answers for an
// item it does not hold. Every other error code is a failure.
const wikidataNoEntity = "no-such-entity"

var (
	// wikidataItemPath is an item page's path. The id is MusicBrainz's
	// text, so it is checked before it joins a query, and held to ten
	// digits, past which Wikidata refuses it as malformed.
	wikidataItemPath = regexp.MustCompile(`^/wiki/(Q[1-9][0-9]{0,9})$`)
	// tagPattern is one HTML tag, which the Artist field carries, read
	// past a ">" inside a quoted attribute.
	tagPattern = regexp.MustCompile(`<(?:[^>"']|"[^"]*"|'[^']*')*>`)
)

// commonsTitleChars are characters MediaWiki allows in no title. A file
// name that holds one would ask Commons for some other page, or several.
const commonsTitleChars = "#<>[]|{}"

// commonsThumbHost is the host Commons now names a scaled image on. The
// upload host serves the same path, so the adapter fetches it there.
const commonsThumbHost = "thumb.wikimedia.org"

// commons is the Wikimedia Commons photo source. It needs no account:
// the artist's Wikidata item names its image (property P18), and
// Commons describes the file and scales it. It credits the file's
// author and license, as the license asks, and links the file's page.
// It has no search, so a picker's search finds no more than a walk.
type commons struct{ fetch *fetcher }

func newCommons(d sourceDeps) source { return commons{fetch: d.fetch} }

func (s commons) find(ctx context.Context, t target, _ mode) ([]candidate, error) {
	if t.kind != kindPhoto {
		return nil, nil
	}
	item, ok := wikidataItem(t)
	if !ok {
		return nil, nil
	}
	name, err := s.imageName(ctx, item)
	if name == "" || err != nil {
		return nil, err
	}
	info, found, err := s.imageInfo(ctx, name)
	if !found {
		return nil, err
	}
	credit, ok := commonsCredit(info.artist, info.license)
	if !ok {
		return nil, nil
	}
	data, err := s.image(ctx, info.thumbURL)
	if err != nil {
		return nil, err
	}
	return []candidate{{data: data, credit: credit, license: info.license, sourceURL: info.page}}, nil
}

// commonsCredit returns "Photo: <artist>, <license>", or "Photo:
// <license>" for a file that names no author, within the walk's
// maxTextBytes, past which the walk would store the photo with no
// credit at all. An artist too long to fit is cut on a character and
// marked with an ellipsis. It reports false when even the license does
// not fit.
func commonsCredit(artist, license string) (string, bool) {
	base := "Photo: " + license
	if len(base) > maxTextBytes {
		return "", false
	}
	full := "Photo: " + artist + ", " + license
	switch {
	case artist == "":
		return base, true
	case len(full) <= maxTextBytes:
		return full, true
	}
	const ellipsis = "…"
	n := maxTextBytes - len(full) + len(artist) - len(ellipsis)
	if n <= 0 {
		return base, true
	}
	for !utf8.RuneStart(artist[n]) {
		n--
	}
	return "Photo: " + artist[:n] + ellipsis + ", " + license, true
}

// wikidataItem returns the item id of the first of t's links that is an
// item page on Wikidata, on its own host or the bare name that redirects
// there. The links are MusicBrainz's text, so the host is matched
// exactly. The id alone is kept, and every request goes to
// wikidataHosts.
func wikidataItem(t target) (string, bool) {
	for _, l := range t.links {
		u, err := url.Parse(l.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		if host := strings.ToLower(u.Host); host != "www.wikidata.org" && host != "wikidata.org" {
			continue
		}
		if m := wikidataItemPath.FindStringSubmatch(u.Path); m != nil {
			return m[1], true
		}
	}
	return "", false
}

// imageName returns the file name of item's image, or empty when the
// item has none or Wikidata holds no such item. It takes the first
// statement of the best rank: a preferred one, or else a normal one,
// and never a deprecated one.
func (s commons) imageName(ctx context.Context, item string) (string, error) {
	var r struct {
		Error  *mediaWikiError `json:"error"`
		Claims *struct {
			P18 []struct {
				Rank     string `json:"rank"`
				MainSnak struct {
					DataValue *struct {
						Type  string `json:"type"`
						Value any    `json:"value"`
					} `json:"datavalue"`
				} `json:"mainsnak"`
			} `json:"P18"`
		} `json:"claims"`
	}
	q := url.Values{"action": {"wbgetclaims"}, "entity": {item}, "property": {"P18"}, "format": {"json"}}
	if err := s.api(ctx, wikidataHosts, "https://www.wikidata.org/w/api.php?"+q.Encode(), &r); err != nil {
		return "", err
	}
	if r.Error != nil {
		if r.Error.Code == wikidataNoEntity {
			return "", nil
		}
		return "", r.Error.failure("wikidata")
	}
	if r.Claims == nil {
		return "", fmt.Errorf("%w: wikidata answered no claims", errSourceFailed)
	}
	var normal string
	for _, c := range r.Claims.P18 {
		// A statement of no value or an unknown one carries no datavalue.
		v := c.MainSnak.DataValue
		if v == nil || c.Rank == "deprecated" {
			continue
		}
		name, ok := v.Value.(string)
		if v.Type != "string" || !ok {
			return "", fmt.Errorf("%w: wikidata answered an image of type %q", errSourceFailed, v.Type)
		}
		if name == "" || strings.ContainsAny(name, commonsTitleChars) || !plainText(name) {
			continue
		}
		if c.Rank == "preferred" {
			return name, nil
		}
		if normal == "" {
			normal = name
		}
	}
	return normal, nil
}

// A commonsFile is what Commons says of one file: the address of its
// image scaled to 1,200 px wide, or its original when smaller, its
// author and license as plain text, and its page.
type commonsFile struct {
	thumbURL string
	artist   string
	license  string
	page     string
}

// imageInfo describes the file name. It reports false with no error for
// a file Commons does not hold or a name it refuses as a title, and for
// one with no license, which cannot be credited as its license asks. It asks for the two metadata
// fields it reads, since a file's full metadata runs to kilobytes.
func (s commons) imageInfo(ctx context.Context, name string) (commonsFile, bool, error) {
	type field struct {
		Value string `json:"value"`
	}
	var r struct {
		Error *mediaWikiError `json:"error"`
		Query struct {
			Pages map[string]struct {
				Title     string  `json:"title"`
				Missing   *string `json:"missing"`
				Invalid   *string `json:"invalid"`
				ImageInfo []struct {
					ThumbURL    string `json:"thumburl"`
					ExtMetadata struct {
						LicenseShortName field `json:"LicenseShortName"`
						Artist           field `json:"Artist"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	q := url.Values{
		"action":              {"query"},
		"titles":              {"File:" + name},
		"prop":                {"imageinfo"},
		"iiprop":              {"extmetadata|url"},
		"iiextmetadatafilter": {"LicenseShortName|Artist"},
		"iiurlwidth":          {"1200"},
		"format":              {"json"},
	}
	if err := s.api(ctx, commonsAPIHosts, "https://commons.wikimedia.org/w/api.php?"+q.Encode(), &r); err != nil {
		return commonsFile{}, false, err
	}
	if r.Error != nil {
		return commonsFile{}, false, r.Error.failure("commons")
	}
	if len(r.Query.Pages) != 1 {
		return commonsFile{}, false, fmt.Errorf("%w: commons answered %d pages for one file", errSourceFailed, len(r.Query.Pages))
	}
	for _, p := range r.Query.Pages {
		if p.Missing != nil || p.Invalid != nil {
			return commonsFile{}, false, nil
		}
		if len(p.ImageInfo) == 0 || p.ImageInfo[0].ThumbURL == "" || !strings.HasPrefix(p.Title, "File:") {
			return commonsFile{}, false, fmt.Errorf("%w: commons answered no image for the file", errSourceFailed)
		}
		ii := p.ImageInfo[0]
		thumb, err := url.Parse(ii.ThumbURL)
		if err != nil {
			return commonsFile{}, false, fmt.Errorf("%w: commons answered an unreadable image address", errSourceFailed)
		}
		if strings.EqualFold(thumb.Host, commonsThumbHost) {
			thumb.Host = commonsUploadHosts[0]
		}
		f := commonsFile{
			thumbURL: thumb.String(),
			artist:   plainHTML(ii.ExtMetadata.Artist.Value),
			license:  plainHTML(ii.ExtMetadata.LicenseShortName.Value),
			page:     commonsPage(p.Title),
		}
		return f, f.license != "", nil
	}
	return commonsFile{}, false, nil // unreachable: the map holds one page
}

// commonsPage returns the page of the file title, spelled as Commons
// links it, each space written as "_".
func commonsPage(title string) string {
	u := url.URL{Scheme: "https", Host: "commons.wikimedia.org", Path: "/wiki/" + strings.ReplaceAll(title, " ", "_")}
	return u.String()
}

// plainHTML returns the text of an HTML fragment: its tags removed, its
// entities decoded, each run of white space one space, and every other
// control character and bidi control dropped, so the credit holds
// nothing the walk's plainText refuses.
func plainHTML(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsSpace(r) && (unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, html.UnescapeString(tagPattern.ReplaceAllString(s, " ")))
	return strings.Join(strings.Fields(s), " ")
}

// A mediaWikiError is the error object Wikidata and Commons answer, with
// a 200, in place of a result.
type mediaWikiError struct {
	Code string `json:"code"`
}

func (e *mediaWikiError) failure(host string) error {
	return fmt.Errorf("%w: %s answered error code %q", errSourceFailed, host, e.Code)
}

// api sends GET rawURL to one of hosts and decodes the answer into v,
// whose error field the caller reads. Any status but 200, and a body
// that does not decode, are failures.
func (s commons) api(ctx context.Context, hosts []string, rawURL string, v any) error {
	r, err := s.fetch.get(ctx, hosts, rawURL, http.Header{"Accept": {"application/json"}})
	switch {
	case err != nil:
		return err
	case r.status != http.StatusOK:
		return fmt.Errorf("%w: %s status %d", errSourceFailed, hosts[0], r.status)
	}
	if err := json.Unmarshal(r.body, v); err != nil {
		return fmt.Errorf("%w: %s answered a body of another shape: %v", errSourceFailed, hosts[0], err)
	}
	return nil
}

// image fetches the file's image. Any status but 200 is a failure, a
// 404 among them: Commons described the file a moment before, so a
// missing image is more likely a thumbnail not yet rendered than a file
// removed. An address off the upload host is a failure too, so a walk
// tries again if Commons moves its images.
func (s commons) image(ctx context.Context, rawURL string) ([]byte, error) {
	r, err := s.fetch.get(ctx, commonsUploadHosts, rawURL, acceptImages)
	switch {
	case err != nil:
		return nil, err
	case r.status != http.StatusOK:
		return nil, fmt.Errorf("%w: commons image status %d", errSourceFailed, r.status)
	}
	if _, ok := codecs[http.DetectContentType(r.body)]; !ok {
		return nil, fmt.Errorf("%w: commons answered no image", errSourceFailed)
	}
	return r.body, nil
}
