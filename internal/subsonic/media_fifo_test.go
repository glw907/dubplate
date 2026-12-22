package subsonic

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestServedFIFO proves a FIFO at a track's path answers a stream at
// once as a file the server cannot read. Fixture state: the shelf, with
// Blue Train's first track replaced by a FIFO no one writes to.
//
// Mutation: no-nonblock (the open waits for a writer).
func TestServedFIFO(t *testing.T) {
	sh := openShelf(t)
	fifo := filepath.Join(sh.root, "library/John Coltrane/Blue Train/01 Blue Train.flac")
	if err := os.Remove(fifo); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	s := sh.server()

	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- media(s, http.MethodGet, "stream?f=json&id="+sh.blueOne.String()) }()
	select {
	case got := <-answered:
		if got.Body.String() != unreadableJSON {
			t.Errorf("a FIFO at the track's path = %d %s, want %s", got.Code, got.Body, unreadableJSON)
		}
	case <-time.After(2 * time.Second):
		t.Error("a FIFO at the track's path held the stream past 2 seconds")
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
