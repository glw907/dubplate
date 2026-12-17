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
	"sync"
	"time"

	"golang.org/x/time/rate"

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
// internal/harness/corpus/cassette carries an independent copy on purpose: the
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

// ErrNotFound reports a 404, on a release lookup or a search, so a
// caller can tell a deleted release from a real failure.
var ErrNotFound = errors.New("not found")

// ErrUnavailable reports that every retry was spent on a retryable
// status or a transport error, 429 and 503 alike. It is the shape of
// beets' RetryError, which is not an HTTPError and so is never mapped
// to a beets exception (beetsplug/_utils/requests.py:78-89).
var ErrUnavailable = errors.New("unavailable")

// ClientConfig configures a [Client]. Every field but BaseURL is
// required: MusicBrainz rejects anonymous clients and answers 503 past
// about one request a second from one address.
type ClientConfig struct {
	BaseURL   string // empty means defaultBaseURL
	UserAgent string
	// Now is the clock the pace reads.
	Now func() time.Time
	// Interval is the least time between two requests the client sends,
	// retries included.
	Interval time.Duration
	// Options shape every candidate the client builds. Nil means
	// [DefaultOptions], beets' shipped values.
	Options *Options
}

// Client is a MusicBrainz WS/2 client that paces and retries as beets
// does. A Client is safe for concurrent use, and its callers share one
// pace.
type Client struct {
	baseURL   string
	userAgent string
	http      *http.Client
	now       func() time.Time
	pace      *rate.Limiter
	interval  time.Duration
	opts      Options
	// lane is the two lanes' bookkeeping, under clock.
	lane lane
	// clock holds each read of now together with the pace calls that
	// use it. A Limiter given an instant before its last one counts no
	// time as passed but schedules from the earlier instant, so two
	// callers that read the clock in one order and reserve in the other
	// would be scheduled less than the interval apart.
	clock sync.Mutex
}

// NewClient validates cfg and returns a client. It fails rather than
// defaulting on a missing field, because MusicBrainz requires an
// identified, paced client.
func NewClient(cfg ClientConfig) (*Client, error) {
	switch {
	case cfg.UserAgent == "":
		return nil, errors.New("ClientConfig.UserAgent is required")
	case cfg.Now == nil:
		return nil, errors.New("ClientConfig.Now is required")
	case cfg.Interval <= 0:
		return nil, fmt.Errorf("ClientConfig.Interval %v: want a positive interval", cfg.Interval)
	}

	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	c := &Client{
		baseURL:   baseURL,
		userAgent: cfg.UserAgent,
		now:       cfg.Now,
		pace:      rate.NewLimiter(rate.Every(cfg.Interval), 1),
		interval:  cfg.Interval,
		opts:      DefaultOptions(),
	}
	if cfg.Options != nil {
		c.opts = *cfg.Options
	}
	// defaultTimeout bounds the wait for a turn as well as the request:
	// at one request a second, a turn waits a second for each caller
	// ahead of it.
	c.http = &http.Client{Timeout: defaultTimeout, Transport: pacedTransport{c: c}}
	return c, nil
}

// pacedTransport sends each request, retries included, through
// [http.DefaultTransport] once the client's pace admits it. Taking the
// turn here rather than before [http.Client.Do] leaves one call between
// the turn and the request leaving, where Do's own work, slower and
// uneven under load, would let two requests leave less than the
// interval apart.
type pacedTransport struct {
	c *Client
}

func (t pacedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.c.awaitTurn(req.Context()); err != nil {
		return nil, err
	}
	return http.DefaultTransport.RoundTrip(req)
}

// awaitTurn waits until the pace admits one request, and returns the
// context's error when ctx ends first. A background request took its
// turn when its attempt was admitted and waits no more; a foreground
// one yields to a queued lookup that has yielded its share (record
// 0079).
//
// A turn is kept only when it is due at once. One that is not is given
// back before the wait and reserved again after it, so each kept turn
// is counted from when its request really went: a timer fires late by
// a varying amount, and turns counted from the instants they were due
// would let two requests go less than the interval apart.
func (c *Client) awaitTurn(ctx context.Context) error {
	c.clock.Lock()
	if bg, _ := ctx.Value(turnKey{}).(*backgroundTurn); bg != nil && !bg.spent {
		bg.spent = true
		c.clock.Unlock()
		return nil
	}
	c.lane.waiting++
	c.clock.Unlock()
	for {
		c.clock.Lock()
		now := c.now()
		turn := c.pace.ReserveN(now, 1)
		delay := turn.DelayFrom(now)
		if delay <= 0 && c.lane.foregroundMayGo() {
			c.lane.waiting--
			c.lane.sinceBackground++
			c.clock.Unlock()
			return nil
		}
		turn.CancelAt(now)
		if delay <= 0 {
			delay = c.interval
		}
		c.clock.Unlock()
		if err := sleep(ctx, delay); err != nil {
			c.clock.Lock()
			c.lane.waiting--
			c.clock.Unlock()
			return err
		}
	}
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

// release fetches and decodes one release at beets' maximal inc= set,
// mirroring get_release (beetsplug/_utils/musicbrainz.py:687-690). A
// malformed mbid costs no request and wraps [ErrNotFound], since
// album_for_id's invalid-MBID branch returns None for it as for a 404.
func (c *Client) release(ctx context.Context, mbid string) (*Release, error) {
	id, ok := extractReleaseID(mbid)
	if !ok {
		return nil, fmt.Errorf("musicbrainz: %q does not contain a release id beets' own extraction would recognize: %w",
			mbid, ErrNotFound)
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
// an empty result: this client returns the failure. A caller that wants
// beets' shape maps any error to an empty candidate list.
func (c *Client) SearchAlbum(ctx context.Context, items []matcher.ItemFields) ([]string, error) {
	return c.searchReleaseIDs(ctx, newAlbumSearch(items, c.opts))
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
// and merge.
//
// A 404 on either lookup returns an error wrapping ErrNotFound, which
// the caller maps to "no candidate". On the first lookup that is
// album_for_id's return None. beets' second get_release sits outside
// the try (beetsplug/musicbrainz.py:792), so its HTTPNotFoundError
// escapes the plugin, and maybe_handle_plugin_error logs it and yields
// nothing (beets/metadata_plugins.py:62-76): the ID lookup adds no
// candidate and the search still runs.
//
// Beside the info it returns a [Lookup] from the same requests. A
// pseudo-release's credits are its actual release's, which carries the
// barcode and the Discogs links a pseudo-release lacks.
//
// countries is the matcher's Tunables.Preferred.Countries, as
// [TranslateAlbum] takes it.
func (c *Client) AlbumForID(ctx context.Context, mbid string, countries []string) (*matcher.AlbumInfo, Lookup, error) {
	rel, info, err := c.albumInfo(ctx, mbid, countries)
	if err != nil {
		return nil, Lookup{}, err
	}

	// An absent status decodes to "" and reads as a non-pseudo release,
	// where beets' direct index (beetsplug/musicbrainz.py:785) raises
	// KeyError and drops the plugin's whole candidate list.
	targetID, ok := PseudoReleaseTarget(rel)
	if !ok {
		return info, Lookup{Credits: creditsOf(rel), Applied: c.appliedOf(rel, nil, countries)}, nil
	}

	actual, actualInfo, err := c.albumInfo(ctx, targetID, countries)
	if err != nil {
		return nil, Lookup{}, fmt.Errorf("musicbrainz: fetching pseudo-release %s's actual release %s: %w", rel.ID, targetID, err)
	}
	return MergePseudoRelease(info, actualInfo), Lookup{Credits: creditsOf(actual), Applied: c.appliedOf(rel, actual, countries)}, nil
}

// A Lookup is what one release lookup returns beyond the matcher's
// [matcher.AlbumInfo].
type Lookup struct {
	// Credits are what a picture source keys on.
	Credits Credits
	// Applied is the release as the library's tags write it, nil for one
	// whose credits are too large to store.
	Applied *AppliedRelease
}

// appliedOf is rel's applied form under the library's settings, or nil.
// albumInfo has already validated both releases, so the credit bound is
// the one refusal left, and the lookup keeps its candidate either way:
// an oversized release must not change what the matcher answers.
func (c *Client) appliedOf(rel, actual *Release, countries []string) *AppliedRelease {
	applied, err := ApplyRelease(rel, actual, c.opts, countries, libraryApply)
	if err != nil {
		return nil
	}
	return applied
}

// albumInfo fetches one release and translates it.
func (c *Client) albumInfo(ctx context.Context, mbid string, countries []string) (*Release, *matcher.AlbumInfo, error) {
	rel, err := c.release(ctx, mbid)
	if err != nil {
		return nil, nil, err
	}
	info, err := TranslateAlbum(rel, c.opts, countries)
	if err != nil {
		return nil, nil, err
	}
	return rel, info, nil
}

// doWithRetry issues one GET at requestURL, retrying as beets' own
// policy does, each attempt waiting its turn in pacedTransport. It returns
// the response body on a 200, ErrNotFound on a 404, an error wrapping
// ErrUnavailable when the retries are spent, and a generic error for
// any other status. A context that ends before or between attempts
// returns the context's own error, never ErrUnavailable.
func (c *Client) doWithRetry(ctx context.Context, requestURL string) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		reqCtx := ctx
		if isBackground(ctx) {
			t, err := c.admitBackground(ctx)
			if err != nil {
				return nil, err
			}
			reqCtx = context.WithValue(ctx, turnKey{}, t)
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, requestURL, nil)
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
	return nil, fmt.Errorf("musicbrainz: %w: %w", ErrUnavailable, lastErr)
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
