package share

import (
	"bytes"
	"crypto/sha256"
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
// row is hashed with the share's token, which the store does not hold,
// so the store alone cannot match the row to an address. Fixture state:
// bo's share of one song whose copies are ready, with no listener yet.
func TestShareCapsListenerRowHidesTheAddress(t *testing.T) {
	f := newRouteFixture(t)
	r := httptest.NewRequest(http.MethodGet, "/dubplate/share/"+f.share.Token+"/audio/"+f.track.String(), nil)
	r.RemoteAddr = "192.0.2.7:1"
	f.handler.ServeHTTP(httptest.NewRecorder(), r)

	var got []byte
	if err := f.h.QueryRow(t.Context(), `SELECT listener FROM share_listeners WHERE share_id = ?`, f.share.ID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256([]byte(f.share.Token + "\n192.0.2.7\n")); !bytes.Equal(got, want[:]) {
		t.Errorf("listener = %x, want the SHA-256 of the token, the address, and no cookie, %x", got, want)
	}
}

// TestShareCapsTokenHasOneSpelling proves a token with a line break in
// it, which a base64 decoder skips, names no share, so one listener
// cannot count again under each spelling. Fixture state: bo's share.
func TestShareCapsTokenHasOneSpelling(t *testing.T) {
	f := newRouteFixture(t)
	for _, tt := range []struct {
		token string
		want  int
	}{
		{f.share.Token, http.StatusOK},
		{f.share.Token + "%0A", http.StatusNotFound},
		{f.share.Token[:4] + "%0D" + f.share.Token[4:], http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/dubplate/share/"+tt.token, nil))
		if w.Code != tt.want {
			t.Errorf("GET share/%s = %d, want %d", tt.token, w.Code, tt.want)
		}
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
