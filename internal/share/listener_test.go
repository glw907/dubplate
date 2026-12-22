package share

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestCookielessListenerCountsOnce proves requests with no well-formed
// listener cookie count as one listener for each address key, and a
// request carrying the cookie the route set counts as its own. Fixture
// state: bo's share of one song whose copies are ready, with no
// listener yet.
func TestCookielessListenerCountsOnce(t *testing.T) {
	f := newRouteFixture(t)
	page := "/dubplate/share/" + f.share.Token
	get := func(path, addr string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.RemoteAddr = addr
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s from %s = %d, want 200", path, addr, w.Code)
		}
		return w
	}
	var set *http.Cookie
	for _, c := range get(page, "192.0.2.7:1", nil).Result().Cookies() {
		if c.Name == "dubplate_listener" {
			set = c
		}
	}
	if set == nil {
		t.Fatal("the metadata answer set no listener cookie")
	}

	steps := []struct {
		name, addr string
		cookie     *http.Cookie
		want       int
	}{
		{"the first cookieless request", "192.0.2.7:1", nil, 1},
		{"the second from its address", "192.0.2.7:2", nil, 1},
		{"the third from its address", "192.0.2.7:3", nil, 1},
		{"a malformed cookie from its address", "192.0.2.7:4", &http.Cookie{Name: "dubplate_listener", Value: "made-up"}, 1},
		{"another IPv4 address", "198.51.100.9:1", nil, 2},
		{"an IPv6 address", "[2001:db8::1]:1", nil, 3},
		{"another address in its /64", "[2001:db8::2]:1", nil, 3},
		{"the cookie the metadata answer set", "192.0.2.7:5", set, 4},
	}
	for _, s := range steps {
		get(page+"/audio/"+f.track.String(), s.addr, s.cookie)
		if n, _ := f.listeners(t); n != s.want {
			t.Errorf("%s: %d listeners, want %d", s.name, n, s.want)
		}
	}
}

// TestShareCapsListenerRowHidesTheAddress proves a cookieless listener's
// row cannot be matched to an address from the store alone: the same
// address counts under a different key on each share. Fixture state: two
// of bo's shares of one song whose copies are ready.
func TestShareCapsListenerRowHidesTheAddress(t *testing.T) {
	f := newRouteFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	second, err := f.svc.Create(ctx, "bo", []string{f.track.String()}, "", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	row := func(sh Share) []byte {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/dubplate/share/"+sh.Token+"/audio/"+f.track.String(), nil)
		r.RemoteAddr = "192.0.2.7:1"
		f.handler.ServeHTTP(httptest.NewRecorder(), r)
		var key []byte
		if err := f.h.QueryRow(ctx, `SELECT listener FROM share_listeners WHERE share_id = ?`, sh.ID).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	if a, b := row(f.share), row(second); bytes.Equal(a, b) {
		t.Errorf("192.0.2.7 is %x on both shares, want a key only each share's token yields", a)
	}
}

// TestShareRouteFIFO proves a FIFO at a copy's path answers at once, as
// a directory there does. Fixture state: bo's share of one song, with
// its MP3 copy replaced by a directory and its Opus copy by a FIFO no
// one writes to.
func TestShareRouteFIFO(t *testing.T) {
	f := newRouteFixture(t)
	leaf, err := filepath.Glob(filepath.Join(f.dir, "copies", "*", "*"))
	if err != nil || len(leaf) != 1 {
		t.Fatalf("copies = %v, %v; want the one song's", leaf, err)
	}
	dir, fifo := filepath.Join(leaf[0], "128.mp3"), filepath.Join(leaf[0], "128.ogg")
	for _, name := range []string{dir, fifo} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token+"/audio/"+f.track.String()+query, nil))
		return w
	}
	want := get("?f=mp3")
	if want.Code != http.StatusNotFound {
		t.Fatalf("a directory at the copy's path = %d, want 404", want.Code)
	}

	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- get("") }()
	select {
	case got := <-answered:
		if got.Code != want.Code || got.Body.String() != want.Body.String() {
			t.Errorf("a FIFO at the copy's path = %d %s, want the directory's %d %s", got.Code, got.Body, want.Code, want.Body)
		}
	case <-time.After(2 * time.Second):
		t.Error("a FIFO at the copy's path held the route past 2 seconds")
		// Opening the write end ends the held open, so the request
		// finishes before the store closes.
		w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		<-answered
		_ = w.Close()
	}
}
