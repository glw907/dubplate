package musicbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// maxLinkBytes bounds one stored link's address, and maxLinkType its
// relation type. MusicBrainz's longest URLs are well under the first.
const (
	maxLinkBytes = 2048
	maxLinkType  = 64
)

// maxLinks bounds the links one artist or release answers, so a hostile
// body can't grow the row that stores them without limit.
const maxLinks = 100

// An ArtistLink is one URL relation of an artist or a release: its
// MusicBrainz type, such as "discogs" or "free streaming", and its
// address. Both are MusicBrainz's text: a reader parses the address for
// the one id it wants and trusts nothing else in it.
type ArtistLink struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// ArtistLinks returns the URL relations of the MusicBrainz artist id,
// in the order MusicBrainz lists them, from one url-rels lookup in the
// client's background lane. An image relation is never read. A
// relation whose address is not an absolute http or https URL, carries
// userinfo, or is past maxLinkBytes is dropped, as is any past the
// first maxLinks. A reader still matches the parsed host exactly and
// trusts no Type as a claim about the address.
//
// An id that is no MusicBrainz artist id costs no request and wraps
// [ErrNotFound], as a 404 does. The lookup waits for its turn as
// record 0079 sets: while a foreground caller waits and fewer than four
// foreground turns have passed since the last background one, bounded
// only by ctx.
func (c *Client) ArtistLinks(ctx context.Context, artistID string) ([]ArtistLink, error) {
	if !mbidPattern.MatchString(artistID) {
		return nil, fmt.Errorf("musicbrainz: %q is no artist id: %w", artistID, ErrNotFound)
	}
	body, err := c.doWithRetry(WithBackground(ctx), c.wsURL("/artist/"+artistID, url.Values{
		"fmt": {"json"},
		"inc": {"url-rels"},
	}))
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Relations []relation `json:"relations"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("musicbrainz: decoding artist %s: %w: %w", artistID, err, errMalformed)
	}
	return links(decoded.Relations, false), nil
}

// links are the first maxLinks of rels that linkOf keeps, in the order
// MusicBrainz lists them.
func links(rels []relation, httpsOnly bool) []ArtistLink {
	var out []ArtistLink
	for _, r := range rels {
		if len(out) == maxLinks {
			break
		}
		if l, ok := linkOf(r, httpsOnly); ok {
			out = append(out, l)
		}
	}
	return out
}

// linkOf is r as a link, or false for an image relation, one whose type
// or address can't be stored, or, when httpsOnly is set, an http one.
func linkOf(r relation, httpsOnly bool) (ArtistLink, bool) {
	if r.URL == nil || r.Type == "" || r.Type == "image" || len(r.Type) > maxLinkType || len(r.URL.Resource) > maxLinkBytes {
		return ArtistLink{}, false
	}
	u, err := url.Parse(r.URL.Resource)
	if err != nil || u.Host == "" || u.User != nil {
		return ArtistLink{}, false
	}
	if u.Scheme != "https" && (httpsOnly || u.Scheme != "http") {
		return ArtistLink{}, false
	}
	return ArtistLink{Type: r.Type, URL: r.URL.Resource}, true
}
