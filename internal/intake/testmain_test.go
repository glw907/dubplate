package intake

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"

	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

// testTransliterate is the pinned Unidecode table's lookup, which
// TestMain loads before any test runs.
var testTransliterate func(rune) (string, bool)

// TestMain installs the pinned transliterator (see package
// unidecodetest) and fails the run when any test dials past loopback,
// so a live MusicBrainz call can never pass as the fake's answer.
func TestMain(m *testing.M) {
	table, err := unidecodetest.TableFromCachedWheel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testTransliterate = table.Lookup
	refused := guardNetwork()
	code := m.Run()
	if refused.Load() {
		code = 1
	}
	os.Exit(code)
}

// guardNetwork replaces [http.DefaultTransport], which a MusicBrainz
// client sends through, with one that refuses every dial but a loopback
// address and reports whether it refused one.
func guardNetwork() *atomic.Bool {
	var refused atomic.Bool
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		panic("http.DefaultTransport is not an *http.Transport")
	}
	tr := base.Clone()
	tr.Proxy = nil
	var dialer net.Dialer
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		ip, perr := netip.ParseAddr(host)
		if err != nil || perr != nil || !ip.IsLoopback() {
			refused.Store(true)
			fmt.Fprintf(os.Stderr, "a test dialed %s %s, past loopback\n", network, addr)
			return nil, fmt.Errorf("dial %s: tests reach only loopback", addr)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	http.DefaultTransport = tr
	return &refused
}
