package pictures

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A fakeClock stands for the fetcher's clock: sleeping advances it, so a
// test reads how long the fetcher waited without waiting.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
	return ctx.Err()
}

// fakeTransport serves handler over TLS for every host name, through a
// transport that dials the one loopback server whatever host name a URL
// gives. The fetcher's host checks therefore see the real names, and no
// request leaves loopback.
func fakeTransport(t *testing.T, handler http.Handler) *http.Transport {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	base, ok := srv.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("the test server's client has no *http.Transport")
	}
	tr := base.Clone()
	// The test certificate names example.com, so every host verifies
	// against it.
	tr.TLSClientConfig = &tls.Config{RootCAs: base.TLSClientConfig.RootCAs, ServerName: "example.com"}
	addr := srv.Listener.Addr().String()
	var d net.Dialer
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, addr)
	}
	t.Cleanup(tr.CloseIdleConnections)
	return tr
}

// testNow is the instant the test clocks start at.
var testNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// fakeHosts returns a fetcher over fakeTransport, on a fake clock.
func fakeHosts(t *testing.T, handler http.Handler) (*fetcher, *fakeClock) {
	t.Helper()
	clk := &fakeClock{now: testNow}
	f := newFetcher(clk.Now)
	f.transport, f.sleep = fakeTransport(t, handler), clk.sleep
	return f, clk
}

// useFakeHosts makes the process's fetcher one over fakeHosts until t
// ends, so a fill the test runs reaches the fake hosts and waits on no
// real second. No test in this package runs in parallel, which makes
// the swap safe.
func useFakeHosts(t *testing.T, handler http.Handler) {
	t.Helper()
	f, _ := fakeHosts(t, handler)
	processFetchMu.Lock()
	orig := processFetch
	processFetch = f
	processFetchMu.Unlock()
	t.Cleanup(func() {
		processFetchMu.Lock()
		processFetch = orig
		processFetchMu.Unlock()
	})
}

// TestFetchRefusesAnUnlistedHost proves the fetcher reaches only the
// hosts a source lists, over HTTPS, within five redirect hops, a 10 MB
// body, and its deadline. Each refusal answers no body, and the server
// records that the refused host was never reached.
func TestFetchRefusesAnUnlistedHost(t *testing.T) {
	hosts := []string{"coverartarchive.org", "archive.org", ".archive.org"}
	var mu sync.Mutex
	var reached []string
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reached = append(reached, r.Host)
		mu.Unlock()
		switch {
		case r.URL.Path == "/elsewhere":
			http.Redirect(w, r, "https://evil.example/image.jpg", http.StatusTemporaryRedirect)
		case r.URL.Path == "/plain":
			http.Redirect(w, r, "http://archive.org/image.jpg", http.StatusTemporaryRedirect)
		case strings.HasPrefix(r.URL.Path, "/hops/"):
			var left int
			if _, err := fmt.Sscanf(r.URL.Path, "/hops/%d", &left); err != nil {
				http.Error(w, "bad path", http.StatusBadRequest)
				return
			}
			if left == 0 {
				_, _ = w.Write([]byte("image"))
				return
			}
			http.Redirect(w, r, fmt.Sprintf("https://ia800.us.archive.org/hops/%d", left-1), http.StatusFound)
		case r.URL.Path == "/drop":
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
		case r.URL.Path == "/large":
			_, _ = w.Write(make([]byte, 11_000_000))
		case r.URL.Path == "/slow":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("start"))
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			// The body ends cleanly only after 3 s, ten times the
			// fetcher's deadline, so a read that ends sooner was ended by
			// the deadline, and one that waits it out fails the case.
			select {
			case <-release:
			case <-time.After(3 * time.Second):
			}
		default:
			_, _ = w.Write([]byte("image"))
		}
	})
	f, _ := fakeHosts(t, mux)
	// Only the slow-body case runs on a short deadline; the rest get one
	// long enough for an 11 MB body under the race detector.
	const longDeadline = 30 * time.Second
	// Cleanup runs last in first out, so the slow handler is released
	// before the server closes.
	t.Cleanup(func() { close(release) })

	refusals := []struct {
		name, url string
		want      error
		never     string
		deadline  time.Duration
	}{
		{name: "a redirect to another host", url: "https://coverartarchive.org/elsewhere", want: errHostRefused, never: "evil.example"},
		{name: "an unlisted host at the start", url: "https://evil.example/image.jpg", want: errHostRefused, never: "evil.example"},
		{name: "an http URL", url: "http://coverartarchive.org/image.jpg", want: errHostRefused},
		{name: "a redirect to http", url: "https://coverartarchive.org/plain", want: errHostRefused},
		{name: "a port", url: "https://coverartarchive.org:8443/image.jpg", want: errHostRefused},
		{name: "a host that only ends in a listed name", url: "https://notarchive.org/image.jpg", want: errHostRefused},
		{name: "a host not in ASCII", url: "https://ia\u0131.archive.org/image.jpg", want: errHostRefused},
		{name: "a sixth hop", url: "https://coverartarchive.org/hops/6", want: errTooManyHops},
		{name: "an 11 MB body", url: "https://coverartarchive.org/large", want: errTooManyBytes},
		{name: "a slow body past the deadline", url: "https://coverartarchive.org/slow", want: context.DeadlineExceeded,
			deadline: 300 * time.Millisecond},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			mu.Lock()
			reached = nil
			mu.Unlock()
			f.timeout = cmp.Or(tt.deadline, longDeadline)
			got, err := f.get(t.Context(), hosts, tt.url, nil)
			if !errors.Is(err, tt.want) {
				t.Fatalf("get(%s) error = %v, want %v", tt.url, err, tt.want)
			}
			if got.body != nil {
				t.Errorf("get(%s) answered %d bytes with its refusal, want none", tt.url, len(got.body))
			}
			mu.Lock()
			defer mu.Unlock()
			for _, h := range reached {
				if tt.never != "" && h == tt.never {
					t.Errorf("the refused host %s was reached", h)
				}
			}
		})
	}

	f.timeout = longDeadline
	t.Run("a body that ends cleanly at the deadline", func(t *testing.T) {
		cut := newFetcher(func() time.Time { return testNow })
		cut.timeout = 100 * time.Millisecond
		cut.transport = cutShort{}
		got, err := cut.get(t.Context(), hosts, "https://coverartarchive.org/cut", nil)
		if !errors.Is(err, context.DeadlineExceeded) || got.body != nil {
			t.Errorf("get = %d bytes, %v; want the deadline and no body", len(got.body), err)
		}
	})
	t.Run("a failed request quotes no address", func(t *testing.T) {
		const secret = "token=SecretLookingValue"
		_, err := f.get(t.Context(), hosts, "https://coverartarchive.org/drop?"+secret, nil)
		if err == nil {
			t.Fatal("get over a dropped connection succeeded")
		}
		if strings.Contains(err.Error(), "SecretLookingValue") || strings.Contains(err.Error(), "/drop") {
			t.Errorf("error %q quotes the address", err)
		}
	})
	t.Run("five hops and a listed subdomain are followed", func(t *testing.T) {
		got, err := f.get(t.Context(), hosts, "https://coverartarchive.org/hops/5", nil)
		if err != nil || got.status != http.StatusOK || string(got.body) != "image" {
			t.Fatalf("get = %d %q, %v; want 200 and the body", got.status, got.body, err)
		}
	})
}

// TestFetchPacesAHost proves two requests to one host arrive a second
// apart on the fetcher's clock, and a request to another host is not
// held behind them.
func TestFetchPacesAHost(t *testing.T) {
	var mu sync.Mutex
	arrived := map[string][]time.Time{}
	var clk *fakeClock
	f, clk := fakeHosts(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrived[r.Host] = append(arrived[r.Host], clk.Now())
		mu.Unlock()
		_, _ = w.Write([]byte("image"))
	}))
	start := clk.Now()
	hosts := []string{"coverartarchive.org", "archive.org"}
	for _, u := range []string{"https://coverartarchive.org/a", "https://coverartarchive.org/b", "https://archive.org/c"} {
		if _, err := f.get(t.Context(), hosts, u, nil); err != nil {
			t.Fatalf("get(%s): %v", u, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	caa := arrived["coverartarchive.org"]
	if len(caa) != 2 {
		t.Fatalf("coverartarchive.org saw %d requests, want 2", len(caa))
	}
	if !caa[0].Equal(start) || caa[1].Sub(caa[0]) != time.Second {
		t.Errorf("requests to one host arrived at +%v and +%v, want +0s and +1s", caa[0].Sub(start), caa[1].Sub(start))
	}
	if got := arrived["archive.org"]; len(got) != 1 || !got[0].Equal(caa[1]) {
		t.Errorf("another host's request arrived at %v, want it unheld at %v", got, caa[1])
	}
}

// cutShort answers every request with a body that reports a clean end
// the moment the request's context ends, as a connection closed at the
// deadline can.
type cutShort struct{}

func (cutShort) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r,
		Body: io.NopCloser(&endsAtDeadline{ctx: r.Context()})}, nil
}

type endsAtDeadline struct{ ctx context.Context }

func (e *endsAtDeadline) Read([]byte) (int, error) {
	// It ends after 2 s at the latest, so a fetcher with no deadline
	// fails the case rather than hanging it.
	select {
	case <-e.ctx.Done():
	case <-time.After(2 * time.Second):
	}
	return 0, io.EOF
}
