package conform

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

// repo is the module root, which corpus/ resolves against. TestMain sets
// it before any test runs, so the package-level sweeps can read it too.
var repo string

// TestMain resolves the module root, installs the pinned transliterator
// (see package unidecodetest), and fails the run when any test dials
// past loopback, so a replay can never reach live MusicBrainz.
func TestMain(m *testing.M) {
	root, err := harness.RepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	repo = root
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
