package pictures

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
)

// caaHosts are the Cover Art Archive's hosts: its own, which redirects
// to the Internet Archive, which redirects again to one of its storage
// hosts.
var caaHosts = []string{"coverartarchive.org", "archive.org", ".archive.org"}

// mbidPattern is a MusicBrainz id. The release id is MusicBrainz's
// text, so it is checked before it joins a path.
var mbidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// acceptImages asks a host for the formats normalize reads.
var acceptImages = http.Header{"Accept": {"image/jpeg, image/png, image/webp"}}

// caa is the Cover Art Archive: the release's front image at 1,200 px,
// or its original when smaller. It credits no one, since the archive
// gives no credit to show, and links the release's cover art page.
type caa struct{ fetch *fetcher }

func newCAA(d sourceDeps) source { return caa{fetch: d.fetch} }

func (c caa) find(ctx context.Context, t target, _ mode) ([]candidate, error) {
	if t.kind != kindCover || !mbidPattern.MatchString(t.releaseID) {
		return nil, nil
	}
	r, err := c.fetch.get(ctx, caaHosts, "https://coverartarchive.org/release/"+t.releaseID+"/front-1200", acceptImages)
	switch {
	case err != nil:
		return nil, err
	case r.status == http.StatusNotFound:
		return nil, nil
	case r.status != http.StatusOK:
		return nil, fmt.Errorf("%w: cover art archive status %d", errSourceFailed, r.status)
	}
	if _, ok := codecs[http.DetectContentType(r.body)]; !ok {
		return nil, fmt.Errorf("%w: cover art archive answered no image", errSourceFailed)
	}
	return []candidate{{data: r.body, sourceURL: "https://musicbrainz.org/release/" + t.releaseID + "/cover-art"}}, nil
}
