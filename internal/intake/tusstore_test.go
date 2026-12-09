package intake

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
	expslog "golang.org/x/exp/slog"
)

// TestTusStoreFaultNamesNoPath drives tusd's own handler over a
// filestore whose directory is gone, replaced by a plain file so tusd
// cannot recreate it. tusd answers a store error that is not a
// [handler.Error] with its text, which names the staging path; through
// the wrapper the 500 names none, and the log keeps the fault.
func TestTusStoreFaultNamesNoPath(t *testing.T) {
	staging := t.TempDir()
	dir := filepath.Join(staging, "tus")
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	composer := handler.NewStoreComposer()
	composer.UseCore(newTusStore(filestore.New(dir), slog.New(slog.NewJSONHandler(&logs, nil))))
	tusd, err := handler.NewHandler(handler.Config{
		StoreComposer: composer,
		BasePath:      "/files/",
		Logger:        expslog.New(expslog.NewJSONHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.StripPrefix("/files", tusd))
	defer srv.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/files/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Tus-Resumable", "1.0.0")
	req.Header.Set("Upload-Length", "10")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", resp.StatusCode)
	}
	if strings.Contains(string(body), staging) {
		t.Errorf("the 500's body %q names the staging path %q", body, staging)
	}
	if !strings.Contains(logs.String(), "tus store failed") || !strings.Contains(logs.String(), dir) {
		t.Errorf("log %q does not keep the store's fault", logs.String())
	}
}

// overlapStore is a fake tus store whose NewUpload waits at a barrier
// until a second create arrives or a short wait runs out, so two
// unserialized creates of one id are certain to overlap. It records the
// most creates it saw in flight at once and how many reached it.
type overlapStore struct {
	mu       sync.Mutex
	inFlight int
	most     int
	calls    int
	created  map[string]bool
	second   chan struct{}
}

func newOverlapStore() *overlapStore {
	return &overlapStore{created: map[string]bool{}, second: make(chan struct{})}
}

func (s *overlapStore) NewUpload(_ context.Context, info handler.FileInfo) (handler.Upload, error) {
	s.mu.Lock()
	s.inFlight++
	s.calls++
	s.most = max(s.most, s.inFlight)
	if s.calls == 2 {
		close(s.second)
	}
	s.mu.Unlock()

	select {
	case <-s.second:
	case <-time.After(300 * time.Millisecond):
	}

	s.mu.Lock()
	s.inFlight--
	s.created[info.ID] = true
	s.mu.Unlock()
	return fakeUpload{info: info}, nil
}

func (s *overlapStore) GetUpload(_ context.Context, upload string) (handler.Upload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.created[upload] {
		return nil, handler.ErrNotFound
	}
	return fakeUpload{info: handler.FileInfo{ID: upload}}, nil
}

type fakeUpload struct{ info handler.FileInfo }

func (u fakeUpload) WriteChunk(context.Context, int64, io.Reader) (int64, error) { return 0, nil }
func (u fakeUpload) GetInfo(context.Context) (handler.FileInfo, error)           { return u.info, nil }
func (u fakeUpload) GetReader(context.Context) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (u fakeUpload) FinishUpload(context.Context) error { return nil }

// TestTusStoreConcurrentCreates proves two creates of one file never
// reach the store together: one creates the upload, and the other is
// refused as a file that already has one.
func TestTusStoreConcurrentCreates(t *testing.T) {
	inner := newOverlapStore()
	s := newTusStore(inner, slog.New(slog.DiscardHandler))
	const upload = "0123456789abcdef0123456789abcdef"

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			_, err := s.NewUpload(t.Context(), handler.FileInfo{ID: upload, Size: 10})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)

	var created, refused int
	for err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, errTusUploadExists):
			refused++
		default:
			t.Errorf("create error = %v, want nil or errTusUploadExists", err)
		}
	}
	if created != 1 || refused != 1 {
		t.Errorf("created %d and refused %d, want one of each", created, refused)
	}
	if inner.most != 1 || inner.calls != 1 {
		t.Errorf("the store saw %d creates, %d at once, want 1 and 1", inner.calls, inner.most)
	}
}

// TestTusStoreMountedFaultNamesNoPath proves the mount composes the
// wrapper. A created upload's .info is pointed at a path under its own
// binary file, so the filestore's stat fails with an error that names
// the staging path, and the PATCH's 500 must answer internal instead.
func TestTusStoreMountedFaultNamesNoPath(t *testing.T) {
	f := newTusFixture(t)
	m := member(t, f.h)
	c := mustCreate(t, f.s, m, album(4), testLimits())
	mustStatus(t, "create", f.do(t, createRequest(m, c, 0, 4, nil)), http.StatusCreated)

	name := filepath.Join(f.s.staging, "tus", hex.EncodeToString(c.files[0].id[:]))
	raw, err := os.ReadFile(name + ".info")
	if err != nil {
		t.Fatal(err)
	}
	var info map[string]any
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	storage, ok := info["Storage"].(map[string]any)
	if !ok {
		t.Fatalf(".info %s carries no Storage object", raw)
	}
	storage["Path"] = filepath.Join(name, "under-a-file")
	if raw, err = json.Marshal(info); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name+".info", raw, 0o600); err != nil {
		t.Fatal(err)
	}

	reply := f.do(t, patchRequest(m, c.files[0].id, 0, []byte("abcd")))

	assertRefusal(t, "the faulted PATCH", reply, http.StatusInternalServerError, "internal")
	if strings.Contains(reply.body, f.s.staging) {
		t.Errorf("the 500's body %q names the staging path", reply.body)
	}
}
