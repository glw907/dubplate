package musicbrainz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// paceLog records, in order, each request a pace test's server answers
// and each wait the client asks for.
type paceLog struct {
	mu     sync.Mutex
	events []string
}

func (l *paceLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *paceLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}

// pacedServer answers a search with no releases, after answering the
// first failFirst requests 503 with Retry-After: 0, and logs each
// request it answers.
func pacedServer(t *testing.T, log *paceLog, failFirst int) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		log.add("request")
		mu.Lock()
		fail := failFirst > 0
		failFirst--
		mu.Unlock()
		if fail {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"releases": []}`)) //nolint:errcheck // best-effort write to a test stub
	}))
	t.Cleanup(srv.Close)
	return srv
}

// paceClock is a fake clock that moves only when a stubbed wait moves
// it.
type paceClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *paceClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *paceClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// pacedClient builds a client against srv with a one-second interval,
// on a fake clock.
func pacedClient(t *testing.T, srv *httptest.Server) (*Client, *paceClock) {
	t.Helper()
	clock := &paceClock{now: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)}
	c, err := NewClient(ClientConfig{
		BaseURL:   srv.URL,
		UserAgent: "dubplate-test/0 ( test )",
		Now:       clock.Now,
		Interval:  time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c, clock
}

// errTooManyWaits ends a call whose waits never let it go.
var errTooManyWaits = errors.New("ten waits and no request")

// logSleep swaps the wait for one that logs its duration and moves clock
// past it at once. The eleventh wait of a test fails its call, so a pace
// that never admits a request ends the test.
func logSleep(t *testing.T, log *paceLog, clock *paceClock) {
	var waits int
	stubSleep(t, func(_ context.Context, d time.Duration) error {
		if waits++; waits > 10 {
			return errTooManyWaits
		}
		log.add("wait " + d.String())
		clock.advance(d)
		return nil
	})
}

func search(ctx context.Context, c *Client) error {
	_, err := c.searchReleaseIDs(ctx, albumSearch{query: "x", limit: 5})
	return err
}

// Each request after the first waits out the interval since the last
// one went.
//
// Mutation: doWithRetry skips awaitTurn, so no wait is logged.
func TestClientPacesEveryAttempt(t *testing.T) {
	var log paceLog
	c, clock := pacedClient(t, pacedServer(t, &log, 0))
	logSleep(t, &log, clock)

	for range 3 {
		if err := search(context.Background(), c); err != nil {
			t.Fatalf("search: %v", err)
		}
	}
	want := []string{"request", "wait 1s", "request", "wait 1s", "request"}
	if got := log.all(); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A retry takes its turn like a first attempt: the zero backoff a
// Retry-After of 0 asks for is followed by the pace's interval.
//
// Mutation: awaitTurn runs once per call rather than per attempt.
func TestClientPacesRetries(t *testing.T) {
	var log paceLog
	c, clock := pacedClient(t, pacedServer(t, &log, 1))
	logSleep(t, &log, clock)

	if err := search(context.Background(), c); err != nil {
		t.Fatalf("search: %v", err)
	}
	want := []string{"request", "wait 0s", "wait 1s", "request"}
	if got := log.all(); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A wait the caller cancels returns the context's error and holds no
// turn, so the next caller waits no longer than the cancelled one did.
//
// Mutation: awaitTurn keeps the turn through its wait, never calling
// CancelAt, so the next caller waits 2s.
func TestClientPaceWaitCancels(t *testing.T) {
	var log paceLog
	c, clock := pacedClient(t, pacedServer(t, &log, 0))
	logSleep(t, &log, clock)
	if err := search(context.Background(), c); err != nil {
		t.Fatalf("first search: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var cancelled time.Duration
	stubSleep(t, func(ctx context.Context, d time.Duration) error {
		if cancelled == 0 { // the first wait is the turn; a backoff wait may follow
			cancelled = d
		}
		cancel()
		return ctx.Err()
	})
	if err := search(ctx, c); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search = %v, want context.Canceled", err)
	}
	if cancelled != time.Second {
		t.Fatalf("cancelled wait = %v, want 1s", cancelled)
	}

	logSleep(t, &log, clock)
	if err := search(context.Background(), c); err != nil {
		t.Fatalf("third search: %v", err)
	}
	want := []string{"request", "wait 1s", "request"}
	if got := log.all(); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q: the cancelled wait held its turn", got, want)
	}
}

// NewClient refuses a config with no clock or no interval, as it
// refuses one with no User-Agent.
func TestNewClientRequiresAPace(t *testing.T) {
	now := func() time.Time { return time.Time{} }
	for name, cfg := range map[string]ClientConfig{
		"no clock":        {UserAgent: "a", Interval: time.Second},
		"no interval":     {UserAgent: "a", Now: now},
		"a negative pace": {UserAgent: "a", Now: now, Interval: -time.Second},
		"no user agent":   {Now: now, Interval: time.Second},
	} {
		if _, err := NewClient(cfg); err == nil {
			t.Errorf("%s: NewClient = nil error, want one", name)
		}
	}
}
