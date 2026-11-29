package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// defaultBaseURL is the live MusicBrainz host beets hard-codes for the
// musicbrainz.org branch (beetsplug/_utils/musicbrainz.py:598-599).
const defaultBaseURL = "https://musicbrainz.org"

// wsPathPrefix is the WS/2 root beets always appends to api_host
// (beetsplug/_utils/musicbrainz.py:609-610).
const wsPathPrefix = "/ws/2"

// releaseIncludes is beets' RELEASE_INCLUDES
// (beetsplug/_utils/musicbrainz.py:50-67), in its own order, joined with
// a literal "+" at request time (:634-635).
//
// internal/harness/cassette carries an independent copy on purpose: the
// recorded requests are built from that copy and checked against this
// one, so a shared definition would make the check self-derived. The
// same holds for wsPathPrefix.
var releaseIncludes = []string{
	"artists", "media", "recordings", "release-groups", "labels",
	"artist-credits", "aliases", "recording-level-rels", "work-rels",
	"work-level-rels", "artist-rels", "isrcs", "url-rels",
	"release-rels", "genres", "tags",
}

// defaultTimeout is 30s rather than beets' own 10s, because maximal-inc
// release lookups are large.
const defaultTimeout = 30 * time.Second

// maxBodyBytes caps a response body well above the largest maximal-inc
// lookup, still bounding what a misbehaving server can make the client
// hold.
const maxBodyBytes = 32 << 20

// errBodyTooLarge reports a response body over [maxBodyBytes]. It is
// never retried.
var errBodyTooLarge = fmt.Errorf("response body exceeds the %d MiB cap", maxBodyBytes>>20)

// releaseIDPattern is _extract_id's own pattern
// (beets/util/id_extractors.py:20), applied the same way beets applies
// it first, before any request (beets/metadata_plugins.py:272-278).
// Its \w is Unicode-aware in Python and Go's RE2 \w is ASCII-only: no
// committed mb_albumid is non-ASCII, so nothing moves today.
var releaseIDPattern = regexp.MustCompile(`\w{8}(?:-\w{4}){3}-\w{12}`)

// ErrNotFound reports a 404, on a release lookup or a search. beets'
// own flow branches on it: album_for_id catches HTTPNotFoundError and
// drops the candidate silently rather than failing the import
// (beetsplug/musicbrainz.py:777-781), so callers must be able to tell a
// deleted release from a real failure.
var ErrNotFound = errors.New("not found")

// errActualMissing replaces ErrNotFound on a pseudo-release's
// actual-release lookup, where a 404 must fail the album (see
// [Client.AlbumForID]).
var errActualMissing = errors.New("no such release")

// errUnavailable reports that every retry was spent on a retryable
// status or a transport error, 429 and 503 alike. It is the shape of
// beets' RetryError, which is not an HTTPError and so is never mapped
// to a beets exception (beetsplug/_utils/requests.py:78-89).
var errUnavailable = errors.New("unavailable")

// ClientConfig configures a [Client]. UserAgent is required: MusicBrainz
// rejects anonymous clients.
type ClientConfig struct {
	BaseURL   string // empty means defaultBaseURL
	UserAgent string // required
}

// Client is a MusicBrainz WS/2 client that retries as beets does.
type Client struct {
	baseURL   string
	userAgent string
	http      *http.Client
}

// NewClient validates cfg and returns a client. It fails rather than
// defaulting on a missing UserAgent, because MusicBrainz requires an
// identified client.
func NewClient(cfg ClientConfig) (*Client, error) {
	if cfg.UserAgent == "" {
		return nil, errors.New("ClientConfig.UserAgent is required")
	}

	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	return &Client{
		baseURL:   baseURL,
		userAgent: cfg.UserAgent,
		http:      &http.Client{Timeout: defaultTimeout},
	}, nil
}

// extractReleaseID mirrors _extract_id (beets/util/id_extractors.py:20):
// it finds the UUID substring anywhere in s, the same re.search beets
// itself runs, rather than requiring the whole string to be one.
func extractReleaseID(s string) (string, bool) {
	id := releaseIDPattern.FindString(s)
	if id == "" {
		return "", false
	}
	return id, true
}

// wsURL builds a WS/2 request URL. Encoding through url.Values makes
// the wire form match the committed corpus byte for byte with no
// adapter.
func (c *Client) wsURL(path string, v url.Values) string {
	return c.baseURL + wsPathPrefix + path + "?" + v.Encode()
}

// releaseRequestURL builds a lookup's URL, with the include set joined
// by a literal "+".
func (c *Client) releaseRequestURL(id string) string {
	return c.wsURL("/release/"+id, url.Values{
		"fmt": {"json"},
		"inc": {strings.Join(releaseIncludes, "+")},
	})
}

// searchRequestURL builds a search's URL, which carries no inc.
func (c *Client) searchRequestURL(s albumSearch) string {
	return c.wsURL("/release", url.Values{
		"fmt":   {"json"},
		"query": {s.query},
		"limit": {strconv.Itoa(s.limit)},
	})
}

// release fetches one release at beets' own maximal inc= set, mirroring
// get_release (beetsplug/_utils/musicbrainz.py:687-690). It returns
// ErrNotFound on a 404, an error wrapping errUnavailable when the
// retries are spent, and an error wrapping errMalformed when the
// body does not decode. A malformed mbid costs no request, as in beets.
// It decodes only: TranslateAlbum validates.
func (c *Client) release(ctx context.Context, mbid string) (*Release, error) {
	id, ok := extractReleaseID(mbid)
	if !ok {
		return nil, fmt.Errorf("musicbrainz: %q does not contain a release id beets' own extraction would recognize", mbid)
	}

	body, err := c.doWithRetry(ctx, c.releaseRequestURL(id))
	if err != nil {
		return nil, err
	}

	var rel Release
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, fmt.Errorf("musicbrainz: decoding release %s: %w: %w", id, err, errMalformed)
	}
	return &rel, nil
}

// SearchAlbum issues the one album search tag_album issues for items and
// returns the release ids in response order, mirroring search
// (beetsplug/_utils/musicbrainz.py:665-685). It returns ids rather than
// releases: the per-id fan-out and the candidate ordering belong to the
// caller.
//
// Its errors do not mirror beets, which swallows a search failure into
// an empty result; this client returns the failure, because swallowing
// it would hide a search that never happened from the request grading.
// A 404 returns ErrNotFound. A caller that wants beets' shape maps any
// error to an empty candidate list.
func (c *Client) SearchAlbum(ctx context.Context, items []matcher.ItemFields, tun matcher.Tunables) ([]string, error) {
	return c.searchReleaseIDs(ctx, newAlbumSearch(items, tun))
}

// searchReleaseIDs issues s. A search body is an object whose hits live
// under "releases".
func (c *Client) searchReleaseIDs(ctx context.Context, s albumSearch) ([]string, error) {
	body, err := c.doWithRetry(ctx, c.searchRequestURL(s))
	if err != nil {
		return nil, err
	}

	var decoded struct {
		Releases []struct {
			ID string `json:"id"`
		} `json:"releases"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("musicbrainz: decoding search response: %w: %w", err, errMalformed)
	}

	ids := make([]string, len(decoded.Releases))
	for i, r := range decoded.Releases {
		ids[i] = r.ID
	}
	return ids, nil
}

// AlbumForID is album_for_id's whole body (beetsplug/musicbrainz.py:
// 765-800): fetch, translate, and, when the release is a pseudo-release
// with a backward transl-tracklisting relation, fetch the linked release
// and merge. Validation is TranslateAlbum's, called once there, never
// again here.
//
// A 404 on the first lookup returns ErrNotFound, which the caller maps
// to "no candidate", as album_for_id returns None. A failure of the
// second, actual-release lookup never matches ErrNotFound, so the caller
// fails the album: beets' second get_release sits outside the try, and
// its HTTPNotFoundError drops the plugin's whole candidate list. Any
// other error from that lookup, a cancelled context among them, stays in
// the returned chain.
func (c *Client) AlbumForID(ctx context.Context, mbid string, tun matcher.Tunables) (*matcher.AlbumInfo, error) {
	rel, info, err := c.albumInfo(ctx, mbid, tun)
	if err != nil {
		return nil, err
	}

	// An absent status decodes to "" and reads as a non-pseudo release,
	// where beets' direct index (beetsplug/musicbrainz.py:785) raises
	// KeyError and drops the plugin's whole candidate list.
	targetID, ok := PseudoReleaseTarget(rel)
	if !ok {
		return info, nil
	}

	_, actualInfo, err := c.albumInfo(ctx, targetID, tun)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			err = errActualMissing
		}
		return nil, fmt.Errorf("musicbrainz: fetching pseudo-release %s's actual release %s: %w", rel.ID, targetID, err)
	}
	return MergePseudoRelease(info, actualInfo), nil
}

// albumInfo fetches one release and translates it.
func (c *Client) albumInfo(ctx context.Context, mbid string, tun matcher.Tunables) (*Release, *matcher.AlbumInfo, error) {
	rel, err := c.release(ctx, mbid)
	if err != nil {
		return nil, nil, err
	}
	info, err := TranslateAlbum(rel, tun)
	if err != nil {
		return nil, nil, err
	}
	return rel, info, nil
}

// doWithRetry issues one GET at requestURL, retrying as beets' own
// policy does. It returns the response body on a 200, ErrNotFound on a
// 404, an error wrapping errUnavailable when the retries are spent, and
// a generic error for any other status. A context that ends before or
// between attempts returns the context's own error, never
// errUnavailable.
func (c *Client) doWithRetry(ctx context.Context, requestURL string) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err != nil {
			return nil, fmt.Errorf("musicbrainz: building request: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)

		var wait time.Duration
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			wait = backoff(attempt)
		} else {
			body, err := readBody(resp)
			if err != nil {
				return nil, err
			}
			switch {
			case resp.StatusCode == http.StatusOK:
				return body, nil
			case resp.StatusCode == http.StatusNotFound:
				return nil, ErrNotFound
			case retryableStatuses[resp.StatusCode]:
				lastErr = fmt.Errorf("status %d", resp.StatusCode)
			default:
				return nil, fmt.Errorf("musicbrainz: unexpected status %d", resp.StatusCode)
			}
			wait = retryWait(resp.Header.Get("Retry-After"), attempt)
		}

		if attempt == maxAttempts {
			break
		}
		if err := sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("musicbrainz: %w: %w", errUnavailable, lastErr)
}

// readBody reads and closes resp's body, failing on one over
// maxBodyBytes rather than truncating it.
func readBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("musicbrainz: reading response body: %w", err)
	}
	if len(body) > maxBodyBytes {
		return nil, errBodyTooLarge
	}
	return body, nil
}
