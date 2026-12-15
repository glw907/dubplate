package musicbrainz

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Credits are what a release lookup names beyond the matcher's fields,
// which a picture source keys on. Each value is MusicBrainz's text, kept
// only in the shape its use needs.
type Credits struct {
	// Barcode is the release's barcode, empty unless it is all digits.
	Barcode string
	// Artists are the release's artists, then each track's, in order,
	// each once by id. An artist whose id is not a MusicBrainz id is
	// left out.
	Artists []CreditedArtist
	// DiscogsIDs are the ids of the release's Discogs release links, in
	// order, each once.
	DiscogsIDs []string
}

// A CreditedArtist is one artist a release credits.
type CreditedArtist struct {
	ID   string
	Name string
}

var (
	// mbidPattern is a MusicBrainz id as the web service spells it.
	mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// barcodePattern is a UPC or EAN, and any longer run of digits a
	// release carries.
	barcodePattern = regexp.MustCompile(`^[0-9]{1,32}$`)
	// discogsReleasePath is a Discogs release page's path, which may end
	// in the release's slug.
	discogsReleasePath = regexp.MustCompile(`^/release/([0-9]{1,20})(?:-[^/]*)?$`)
)

// creditsOf is rel's [Credits].
func creditsOf(rel *Release) Credits {
	c := Credits{}
	if rel.Barcode != nil && barcodePattern.MatchString(*rel.Barcode) {
		c.Barcode = *rel.Barcode
	}
	seen := make(map[string]bool)
	addArtists := func(parts []creditPart) {
		for _, p := range parts {
			id := p.Artist.ID
			if !mbidPattern.MatchString(id) || seen[id] {
				continue
			}
			seen[id] = true
			c.Artists = append(c.Artists, CreditedArtist{ID: id, Name: p.Artist.Name})
		}
	}
	addArtists(rel.ArtistCredit)
	for _, m := range rel.Media {
		for _, tr := range assembledTracks(m, true) {
			addArtists(resolvedTrackCredit(tr))
		}
	}
	for _, r := range rel.Relations {
		if r.Type != "discogs" || r.URL == nil {
			continue
		}
		if id, ok := discogsReleaseID(r.URL.Resource); ok && !slices.Contains(c.DiscogsIDs, id) {
			c.DiscogsIDs = append(c.DiscogsIDs, id)
		}
	}
	return c
}

// discogsReleaseID is the release id a Discogs release page's URL names.
func discogsReleaseID(resource string) (string, bool) {
	u, err := url.Parse(resource)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", false
	}
	if host := strings.ToLower(u.Host); host != "www.discogs.com" && host != "discogs.com" {
		return "", false
	}
	m := discogsReleasePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return m[1], true
}
