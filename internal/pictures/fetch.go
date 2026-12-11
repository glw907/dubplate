package pictures

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The fetcher's limits.
const (
	fetchTimeout = 15 * time.Second
	maxHops      = 5
	hostInterval = time.Second
)

// fetchUserAgent names the server to every source, as the Cover Art
// Archive and Wikimedia ask of a client.
const fetchUserAgent = "dubplate-server (https://github.com/glw907/dubplate)"

var (
	errHostRefused = errors.New("the address is not https on one of the source's hosts")
	errTooManyHops = errors.New("more than five redirects")
)

// A fetcher sends every request a picture source makes (record 0068).
// It reaches only the hosts the source names, over HTTPS, before the
// first request and on each redirect; follows at most five redirects;
// keeps no cookies; reads at most 10 MB; gives up at its deadline; and
// sends each host at most one request a second, across every source and
// walk that shares it. It is safe for concurrent use.
type fetcher struct {
	transport http.RoundTripper
	timeout   time.Duration
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration) error

	mu sync.Mutex
	// next holds, for each host, the earliest instant its next request
	// may start.
	next map[string]time.Time
}

// newFetcher returns a fetcher that paces hosts by now and sends
// through http.DefaultTransport as it stands now.
func newFetcher(now func() time.Time) *fetcher {
	return &fetcher{transport: http.DefaultTransport, timeout: fetchTimeout, now: now, sleep: sleepCtx, next: map[string]time.Time{}}
}

// sleepCtx waits d, or until ctx ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// fetched is one answer: its status and its whole body.
type fetched struct {
	status int
	body   []byte
}

// get sends GET rawURL with header and returns the answer, whatever its
// status, once its body is read. Every refusal, a host or scheme off
// hosts, a sixth redirect, a body past 10 MB, or the deadline, answers
// no body. hosts lists exact names, and an entry with a leading dot
// stands for every name below it.
func (f *fetcher) get(ctx context.Context, hosts []string, rawURL string, header http.Header) (fetched, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fetched{}, errHostRefused
	}
	if !allowed(hosts, u) {
		return fetched{}, fmt.Errorf("%w: %s", errHostRefused, u.Host)
	}
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fetched{}, fmt.Errorf("build a picture request: %w", err)
	}
	maps.Copy(req.Header, header)
	req.Header.Set("User-Agent", fetchUserAgent)
	client := &http.Client{
		Transport: pacer{f},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) > maxHops {
				return errTooManyHops
			}
			if !allowed(hosts, next.URL) {
				return fmt.Errorf("%w: %s", errHostRefused, next.URL.Host)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		// The client's error quotes the URL, query and all, so only its
		// cause is kept, and no token an address carries reaches a log.
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		return fetched{}, fmt.Errorf("fetch a picture from %s: %w", u.Hostname(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err == nil {
		// A body cut short at the deadline can read as complete, so the
		// deadline is checked again once the read ends.
		err = ctx.Err()
	}
	switch {
	case err != nil:
		return fetched{}, fmt.Errorf("read a picture answer: %w", err)
	case len(body) > maxBytes:
		return fetched{}, errTooManyBytes
	}
	return fetched{status: resp.StatusCode, body: body}, nil
}

// allowed reports whether u is an https URL with no port and no
// userinfo, on one of hosts, named in ASCII.
func allowed(hosts []string, u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := u.Hostname()
	// A host of other than ASCII is refused, so no case folding can make
	// the name checked here differ from the one the transport dials.
	for i := range len(host) {
		if host[i] >= utf8.RuneSelf {
			return false
		}
	}
	host = strings.ToLower(host)
	for _, h := range hosts {
		if host == h || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// pace waits until host may take another request, and books the slot
// after it, so two callers never share one second.
func (f *fetcher) pace(ctx context.Context, host string) error {
	f.mu.Lock()
	now := f.now()
	at := now
	if next, ok := f.next[host]; ok && next.After(now) {
		at = next
	}
	for h, next := range f.next {
		if !next.After(now) {
			delete(f.next, h)
		}
	}
	f.next[host] = at.Add(hostInterval)
	f.mu.Unlock()
	if wait := at.Sub(now); wait > 0 {
		return f.sleep(ctx, wait)
	}
	return nil
}

// pacer paces each request, every redirect hop included, before it
// leaves.
type pacer struct{ f *fetcher }

func (p pacer) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := p.f.pace(req.Context(), strings.ToLower(req.URL.Hostname())); err != nil {
		return nil, err
	}
	return p.f.transport.RoundTrip(req)
}
