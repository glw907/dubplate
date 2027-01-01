package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// testBackupBusy is every backup test store's busy timeout.
const testBackupBusy = 5 * time.Second

func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "rclone" {
		os.Exit(backupStandIn(os.Args[1:]))
	}
	if os.Getenv(backupVerbChildEnv) != "" {
		root := newRootCmd(os.Environ(), newProductionRegistry())
		root.SetArgs([]string{"backup"})
		os.Exit(run(root))
	}
	if raw := os.Getenv(restoreVerbChildEnv); raw != "" {
		os.Exit(runRestoreChild(raw))
	}
	refused := guardNetwork()
	code := m.Run()
	if refused.Load() {
		code = 1
	}
	os.Exit(code)
}

// guardNetwork replaces [http.DefaultTransport], which serve's
// MusicBrainz client sends through, with one that refuses every dial
// but a loopback address and reports whether it refused one, so a
// probe can never reach live MusicBrainz from a test.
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

// seedBackupStore creates a current store under dir, with no handle
// left open, so a later store.OpenWrite finds a leaf to open.
func seedBackupStore(t *testing.T, dir string) {
	t.Helper()
	h, err := store.OpenServe(context.Background(), dir, store.ServeOptions{
		BusyTimeout:   testBackupBusy,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close serve handle: %v", err)
	}
}

// updateStore runs fn in one write transaction on stateDir's store.
func updateStore(t *testing.T, stateDir string, fn func(context.Context, *store.Tx) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	h, err := store.OpenWrite(ctx, stateDir, testBackupBusy)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	defer func() { _ = h.Close() }()
	if err := h.Update(ctx, fn); err != nil {
		t.Fatalf("update the store: %v", err)
	}
}

// readDirNames returns dir's entry names in directory order.
func readDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}
