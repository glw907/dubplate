package pictures

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Commons' hosts: Wikidata, which names an artist's image, Commons,
// which describes the file, and the host Commons serves it from. Each
// request may reach only the one it needs.
var (
	wikidataHosts      = []string{"www.wikidata.org"}
	commonsAPIHosts    = []string{"commons.wikimedia.org"}
	commonsUploadHosts = []string{"upload.wikimedia.org"}
)

// wikidataNoEntity is the code of the error Wikidata answers, with a
// 200, for an item it does not hold. Every other error it answers that
// way is a failure.
const wikidataNoEntity = "no-such-entity"

var (
	// wikidataItemPath is an item page's path. The id is MusicBrainz's
	// text, so it is checked before it joins a query, and held to ten
	// digits, past which Wikidata refuses it as malformed.
	wikidataItemPath = regexp.MustCompile(`^/wiki/(Q[1-9][0-9]{0,9})$`)
	// tagPattern is one HTML tag, which the Artist field carries.
	tagPattern = regexp.MustCompile(`<[^>]*>`)
)

// commonsTitleChars are characters MediaWiki allows in no title. A file
// name that holds one would ask Commons for some other page, or several.
const commonsTitleChars = "#<>[]|{}"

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
	data, found, err := s.image(ctx, info.thumbURL)
	if !found {
		return nil, err
	}
	credit := "Photo: " + info.license
	if info.artist != "" {
		credit = "Photo: " + info.artist + ", " + info.license
	}
	return []candidate{{data: data, credit: credit, license: info.license, sourceURL: info.page}}, nil
}

// wikidataItem returns the item id of the first of t's links that is an
// item page on Wikidata. The links are MusicBrainz's text, so the host
// is matched exactly.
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
		Claims struct {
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
	if found, err := s.api(ctx, wikidataHosts, "https://www.wikidata.org/w/api.php?"+q.Encode(), &r); !found {
		return "", err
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

// commonsPageInfo is one page of Commons' answer to imageinfo.
type commonsPageInfo struct {
	Title     string  `json:"title"`
	Missing   *string `json:"missing"`
	ImageInfo []struct {
		ThumbURL    string `json:"thumburl"`
		ExtMetadata struct {
			LicenseShortName *commonsField `json:"LicenseShortName"`
			Artist           *commonsField `json:"Artist"`
		} `json:"extmetadata"`
	} `json:"imageinfo"`
}

// commonsField is one field of a file's extmetadata.
type commonsField struct {
	Value string `json:"value"`
}

// imageInfo describes the file name. It reports false with no error for
// a file Commons does not hold, and for one with no license, which
// cannot be credited as its license asks.
func (s commons) imageInfo(ctx context.Context, name string) (commonsFile, bool, error) {
	var r struct {
		Query struct {
			Pages map[string]commonsPageInfo `json:"pages"`
		} `json:"query"`
	}
	q := url.Values{
		"action":     {"query"},
		"titles":     {"File:" + name},
		"prop":       {"imageinfo"},
		"iiprop":     {"extmetadata|size|url|mime"},
		"iiurlwidth": {"1200"},
		"format":     {"json"},
	}
	if found, err := s.api(ctx, commonsAPIHosts, "https://commons.wikimedia.org/w/api.php?"+q.Encode(), &r); !found {
		return commonsFile{}, false, err
	}
	if len(r.Query.Pages) != 1 {
		return commonsFile{}, false, fmt.Errorf("%w: commons answered %d pages for one file", errSourceFailed, len(r.Query.Pages))
	}
	p := slices.Collect(maps.Values(r.Query.Pages))[0]
	if p.Missing != nil {
		return commonsFile{}, false, nil
	}
	if len(p.ImageInfo) == 0 || p.ImageInfo[0].ThumbURL == "" || !strings.HasPrefix(p.Title, "File:") {
		return commonsFile{}, false, fmt.Errorf("%w: commons answered no image for the file", errSourceFailed)
	}
	ii := p.ImageInfo[0]
	f := commonsFile{thumbURL: ii.ThumbURL, page: commonsPage(p.Title)}
	if m := ii.ExtMetadata.LicenseShortName; m != nil {
		f.license = plainHTML(m.Value)
	}
	if m := ii.ExtMetadata.Artist; m != nil {
		f.artist = plainHTML(m.Value)
	}
	return f, f.license != "", nil
}

// commonsPage returns the page of the file title, spelled as Commons
// links it, each space written as "_".
func commonsPage(title string) string {
	u := url.URL{Scheme: "https", Host: "commons.wikimedia.org", Path: "/wiki/" + strings.ReplaceAll(title, " ", "_")}
	return u.String()
}

// plainHTML returns the text of an HTML fragment: its tags removed, its
// entities decoded, and each run of white space one space, so a credit
// keeps no line break the walk would refuse.
func plainHTML(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagPattern.ReplaceAllString(s, " "))), " ")
}

// api sends GET rawURL to one of hosts and decodes the answer into v.
// It reports false with no error for Wikidata's "no such entity", which
// Wikidata answers with a 200 and an error object. Any status but 200,
// any other error object, Commons' included, and a body that does not
// decode, are failures.
func (s commons) api(ctx context.Context, hosts []string, rawURL string, v any) (bool, error) {
	r, err := s.fetch.get(ctx, hosts, rawURL, http.Header{"Accept": {"application/json"}})
	switch {
	case err != nil:
		return false, err
	case r.status != http.StatusOK:
		return false, fmt.Errorf("%w: %s status %d", errSourceFailed, hosts[0], r.status)
	}
	var answer struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.body, &answer); err != nil {
		return false, fmt.Errorf("%w: %s answered a malformed body: %v", errSourceFailed, hosts[0], err)
	}
	switch {
	case answer.Error == nil:
	case answer.Error.Code == wikidataNoEntity && hosts[0] == wikidataHosts[0]:
		return false, nil
	default:
		return false, fmt.Errorf("%w: %s answered error code %q", errSourceFailed, hosts[0], answer.Error.Code)
	}
	if err := json.Unmarshal(r.body, v); err != nil {
		return false, fmt.Errorf("%w: %s answered an unexpected body: %v", errSourceFailed, hosts[0], err)
	}
	return true, nil
}

// image fetches the file's image. It reports false for a 404, a file
// removed since Commons described it. An address off the upload host is
// a failure, so a walk tries again if Commons moves its images.
func (s commons) image(ctx context.Context, rawURL string) ([]byte, bool, error) {
	r, err := s.fetch.get(ctx, commonsUploadHosts, rawURL, acceptImages)
	switch {
	case err != nil:
		return nil, false, err
	case r.status == http.StatusNotFound:
		return nil, false, nil
	case r.status != http.StatusOK:
		return nil, false, fmt.Errorf("%w: commons image status %d", errSourceFailed, r.status)
	}
	if _, ok := codecs[http.DetectContentType(r.body)]; !ok {
		return nil, false, fmt.Errorf("%w: commons answered no image", errSourceFailed)
	}
	return r.body, true, nil
}
