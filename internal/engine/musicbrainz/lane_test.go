package musicbrainz

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// laneStart is the fake clock's first instant in every lane test.
var laneStart = time.Date(2026, time.December, 10, 0, 0, 0, 0, time.UTC)

// errEnded ends a participant's call once the virtual clock passes the
// end of its run.
var errEnded = errors.New("the run's time is up")

// virtualTime is a fake clock that moves only when every participant
// of a lane test is asleep. It then jumps to the earliest wake-up and
// releases one sleeper due then, picked by a seeded random order, and
// waits for every participant to sleep again before the next. So a run
// depends only on its seed and the client's rules, and the seeds cover
// the orders in which callers due at one instant can wake.
type virtualTime struct {
	mu       sync.Mutex
	cond     *sync.Cond
	now      time.Time
	end      time.Time
	active   int
	sleepers []*sleeper
	order    *rand.Rand
}

type sleeper struct {
	until time.Time
	wake  chan struct{}
}

func newVirtualTime(active int, end time.Duration, seed uint64) *virtualTime {
	v := &virtualTime{now: laneStart, end: laneStart.Add(end), active: active, order: rand.New(rand.NewPCG(seed, seed))}
	v.cond = sync.NewCond(&v.mu)
	return v
}

func (v *virtualTime) Now() time.Time {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.now
}

// sleep is the client's wait under the virtual clock. Every wait at or
// past the run's end fails, so each participant's loop ends.
func (v *virtualTime) sleep(ctx context.Context, d time.Duration) error {
	v.mu.Lock()
	until := v.now.Add(d)
	if !until.Before(v.end) {
		v.mu.Unlock()
		return errEnded
	}
	s := &sleeper{until: until, wake: make(chan struct{})}
	v.sleepers = append(v.sleepers, s)
	v.cond.Broadcast()
	v.mu.Unlock()
	select {
	case <-s.wake:
		return nil
	case <-ctx.Done():
		v.mu.Lock()
		v.sleepers = slices.DeleteFunc(v.sleepers, func(o *sleeper) bool { return o == s })
		v.cond.Broadcast()
		v.mu.Unlock()
		return ctx.Err()
	}
}

// done marks one participant finished.
func (v *virtualTime) done() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.active--
	v.cond.Broadcast()
}

// run moves the clock until every participant has finished.
func (v *virtualTime) run() {
	v.mu.Lock()
	defer v.mu.Unlock()
	for {
		for v.active > 0 && len(v.sleepers) < v.active {
			v.cond.Wait()
		}
		if v.active == 0 {
			return
		}
		next := v.sleepers[0].until
		for _, s := range v.sleepers {
			if s.until.Before(next) {
				next = s.until
			}
		}
		var due []int
		for i, s := range v.sleepers {
			if s.until.Equal(next) {
				due = append(due, i)
			}
		}
		i := due[v.order.IntN(len(due))]
		v.now = next
		close(v.sleepers[i].wake)
		v.sleepers = slices.Delete(v.sleepers, i, i+1)
	}
}

// arrival is one request a lane test's server answered: its lane, read
// from its path, and the virtual instant it arrived.
type arrival struct {
	background bool
	at         time.Time
}

// laneServer answers an artist lookup with the fixture artist and any
// other request as an empty search, and records each arrival at now's
// instant.
func laneServer(t *testing.T, now func() time.Time) (*httptest.Server, func() []arrival) {
	t.Helper()
	var mu sync.Mutex
	var arrivals []arrival
	artist := readClientTestdataFile("artist_url_rels.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		background := strings.HasPrefix(r.URL.Path, "/ws/2/artist/")
		mu.Lock()
		arrivals = append(arrivals, arrival{background: background, at: now()})
		mu.Unlock()
		if background {
			w.Write(artist) //nolint:errcheck // best-effort write to a test stub
			return
		}
		w.Write([]byte(`{"releases": []}`)) //nolint:errcheck // best-effort write to a test stub
	}))
	t.Cleanup(srv.Close)
	return srv, func() []arrival {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(arrivals)
	}
}

func laneClient(t *testing.T, srv *httptest.Server, now func() time.Time) *Client {
	t.Helper()
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, UserAgent: "dubplate-test/0 ( test )", Now: now, Interval: time.Second})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

// holdKey marks the context of a foreground caller whose waits the test
// holds.
type holdKey struct{}

// TestBackgroundYields holds record 0079's lane: a background lookup
// waits while a foreground caller does and fewer than four foreground
// turns have passed since the last background one, it takes one turn in
// five under steady foreground load, and its wait runs before its
// request starts, outside the client's 30-second timeout.
func TestBackgroundYields(t *testing.T) {
	// Mutation: admitBackground ignores the waiting foreground caller,
	// so the lookup's request arrives during the hold.
	// Mutation: admitBackground runs inside pacedTransport.RoundTrip,
	// so its waits carry the client's deadline.
	t.Run("a waiting foreground caller holds it for 90 seconds, outside the timeout", func(t *testing.T) {
		clock := &paceClock{now: laneStart}
		srv, arrivals := laneServer(t, clock.Now)
		c := laneClient(t, srv, clock.Now)
		if c.http.Timeout != 30*time.Second {
			t.Fatalf("client timeout = %v, want the real 30s", c.http.Timeout)
		}

		// One search takes the first turn, so the held caller must wait
		// for the next.
		stubSleep(t, noSleep)
		if err := search(context.Background(), c); err != nil {
			t.Fatalf("first search: %v", err)
		}

		release := make(chan struct{})
		endHold := sync.OnceFunc(func() { close(release) })
		// held has room for the signal, so the held caller never drops it
		// before the test is ready to receive.
		held := make(chan struct{}, 1)
		var mu sync.Mutex
		var waited time.Duration
		var deadlines int
		stubSleep(t, func(ctx context.Context, d time.Duration) error {
			if ctx.Value(holdKey{}) != nil {
				select {
				case held <- struct{}{}:
				default:
				}
				<-release
				clock.advance(d)
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			// Once the hold ends, an admitted lookup may wait out one
			// pace interval inside its request, as any request does.
			if _, ok := ctx.Deadline(); ok && waited < 90*time.Second {
				deadlines++
			}
			clock.advance(d)
			if waited += d; waited >= 90*time.Second {
				endHold()
			}
			return nil
		})

		fg := make(chan error, 1)
		go func() { fg <- search(context.WithValue(context.Background(), holdKey{}, true), c) }()
		<-held

		links, err := c.ArtistLinks(context.Background(), portisheadID)
		endHold()
		if err != nil {
			t.Fatalf("ArtistLinks after the hold = %v, want success", err)
		}
		if len(links) == 0 {
			t.Errorf("ArtistLinks = no links, want the fixture's")
		}
		if err := <-fg; err != nil {
			t.Fatalf("held search: %v", err)
		}
		if deadlines != 0 {
			t.Errorf("%d of the lookup's waits carried a deadline, want none: the wait ran inside the client's timeout", deadlines)
		}
		var bg []time.Time
		for _, a := range arrivals() {
			if a.background {
				bg = append(bg, a.at)
			}
		}
		if len(bg) != 1 {
			t.Fatalf("background requests = %d, want 1", len(bg))
		}
		if held := bg[0].Sub(laneStart); held < 90*time.Second {
			t.Errorf("the lookup's request arrived %v in, want 90s or later: it went ahead of a waiting foreground caller", held)
		}
	})

	// Mutation: awaitTurn keeps no pace for a background turn, so the
	// lookups arrive at one instant.
	t.Run("alone, lookups arrive an interval apart", func(t *testing.T) {
		var log paceLog
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			log.add("request")
			w.Write([]byte(`{"id":"` + portisheadID + `","relations":[]}`)) //nolint:errcheck // best-effort write to a test stub
		}))
		t.Cleanup(srv.Close)
		c, clock := pacedClient(t, srv)
		logSleep(t, &log, clock)
		for range 3 {
			if _, err := c.ArtistLinks(context.Background(), portisheadID); err != nil {
				t.Fatalf("ArtistLinks: %v", err)
			}
		}
		want := []string{"request", "wait 1s", "request", "wait 1s", "request"}
		if got := log.all(); !slices.Equal(got, want) {
			t.Errorf("events = %q, want %q", got, want)
		}
	})

	// Mutation: backgroundShare is 5, so a lookup waits six intervals.
	// Mutation: a foreground caller takes a due turn while a lookup has
	// waited out its share.
	for seed := range uint64(8) {
		t.Run(fmt.Sprintf("one turn in five under foreground callers that never stop, order %d", seed), func(t *testing.T) {
			oneInFive(t, seed)
		})
	}

	// Mutation: admitBackground admits an attempt when no foreground
	// caller waits and claims the next turn, so it takes the turn a
	// lone caller's next request, still being prepared, comes for.
	for seed := range uint64(4) {
		t.Run(fmt.Sprintf("one turn in five beside one caller that pauses between requests, order %d", seed), func(t *testing.T) {
			oneCallerPausing(t, seed)
		})
	}
}

// oneCallerPausing runs one foreground caller that pauses three tenths
// of an interval after each request, as a probe does while it reads a
// response, beside one background caller, for 100 intervals. The
// background lane still takes one turn in five, never more.
func oneCallerPausing(t *testing.T, seed uint64) {
	const intervals = 100
	v := newVirtualTime(2, intervals*time.Second, seed)
	stubSleep(t, v.sleep)
	srv, arrivals := laneServer(t, v.Now)
	c := laneClient(t, srv, v.Now)

	go func() {
		defer v.done()
		for search(context.Background(), c) == nil {
			if v.sleep(context.Background(), 300*time.Millisecond) != nil {
				return
			}
		}
	}()
	go func() {
		defer v.done()
		for {
			if _, err := c.ArtistLinks(context.Background(), portisheadID); err != nil {
				return
			}
		}
	}()
	v.run()

	var background, foreground int
	for _, a := range arrivals() {
		if !a.at.Before(v.end) {
			continue
		}
		if a.background {
			background++
		} else {
			foreground++
		}
	}
	if background > intervals/5 {
		t.Errorf("background requests = %d beside %d foreground, want at most %d: the lane took a lone caller's turns",
			background, foreground, intervals/5)
	}
	if background == 0 {
		t.Errorf("background requests = 0, want its share")
	}
}

// oneInFive runs three foreground callers that never stop and one
// background caller for 100 intervals, waking callers due at one
// instant in seed's order.
func oneInFive(t *testing.T, seed uint64) {
	const foreground = 3
	const intervals = 100
	v := newVirtualTime(foreground+1, intervals*time.Second, seed)
	stubSleep(t, v.sleep)
	srv, arrivals := laneServer(t, v.Now)
	c := laneClient(t, srv, v.Now)

	for range foreground {
		go func() {
			defer v.done()
			for search(context.Background(), c) == nil {
			}
		}()
	}
	var waits []time.Duration
	var lookupErr error
	go func() {
		defer v.done()
		for {
			start := v.Now()
			_, err := c.ArtistLinks(context.Background(), portisheadID)
			if err != nil {
				if !errors.Is(err, errEnded) {
					lookupErr = err
				}
				return
			}
			var last time.Time
			for _, a := range arrivals() {
				if a.background {
					last = a.at
				}
			}
			waits = append(waits, last.Sub(start))
		}
	}()
	v.run()

	if lookupErr != nil {
		t.Fatalf("ArtistLinks under load = %v, want success until the run ends", lookupErr)
	}
	var got []arrival
	for _, a := range arrivals() {
		if a.at.Before(v.end) {
			got = append(got, a)
		}
	}
	if len(got) != intervals {
		t.Fatalf("requests in %d intervals = %d, want one an interval", intervals, len(got))
	}
	var positions []int
	for i, a := range got {
		if i > 0 && a.at.Sub(got[i-1].at) != time.Second {
			t.Errorf("request %d arrived %v after the one before, want 1s", i, a.at.Sub(got[i-1].at))
		}
		if a.background {
			positions = append(positions, i)
		}
	}
	if len(positions) != intervals/5 {
		t.Errorf("background requests = %d of %d, want exactly one in five (at %v)", len(positions), intervals, positions)
	}
	for i := 1; i < len(positions); i++ {
		if gap := positions[i] - positions[i-1]; gap != 5 {
			t.Errorf("background requests at %d and %d are %d apart, want 5", positions[i-1], positions[i], gap)
		}
	}
	for i, w := range waits {
		if w > 5*time.Second {
			t.Errorf("lookup %d waited %v, want at most five intervals", i, w)
		}
	}
}

// turnSpy records, for each request the client sends, whether its
// context carries a background turn where pacedTransport takes it.
type turnSpy struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen []bool
}

func (s *turnSpy) RoundTrip(req *http.Request) (*http.Response, error) {
	bg, _ := req.Context().Value(turnKey{}).(*backgroundTurn)
	s.mu.Lock()
	s.seen = append(s.seen, bg != nil)
	s.mu.Unlock()
	return s.next.RoundTrip(req)
}

// TestBackgroundMarksAContext holds WithBackground, the mark a
// folder-admit run's probe puts on its context (record 0079). Through
// the two calls a probe makes, a search and a release lookup, every
// request under a marked context reaches the transport with a
// background turn, and every request under an unmarked one with none.
// Fixture state: a stand-in that answers every search with no release
// and every lookup with 404, so each call sends exactly one request.
//
// Mutation: WithBackground returns ctx unmarked.
func TestBackgroundMarksAContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/release" {
			w.Write([]byte(`{"releases": []}`)) //nolint:errcheck // best-effort write to a test stub
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	c := laneClient(t, srv, steppingClock())
	spy := &turnSpy{next: c.http.Transport}
	c.http.Transport = spy
	stubSleep(t, noSleep)

	items := []matcher.ItemFields{{Artist: "Portishead", Album: "Dummy"}}
	tun := matcher.DefaultTunables()
	calls := func(ctx context.Context) {
		if _, err := c.SearchAlbum(ctx, items, tun); err != nil {
			t.Fatalf("SearchAlbum: %v", err)
		}
		if _, _, err := c.AlbumForID(ctx, portisheadID, tun); !errors.Is(err, ErrNotFound) {
			t.Fatalf("AlbumForID = %v, want ErrNotFound from the stand-in's 404", err)
		}
	}

	calls(WithBackground(context.Background()))
	calls(context.Background())
	want := []bool{true, true, false, false}
	if !slices.Equal(spy.seen, want) {
		t.Errorf("background turn at the transport, by request = %v, want %v: the marked search and lookup, then the unmarked pair", spy.seen, want)
	}
}
