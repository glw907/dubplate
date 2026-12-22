package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// newTestShell builds a [Shell] over testPrefix (prefix_test.go) with no
// trusted-proxy configuration, which this file's order and
// extension-point assertions do not exercise.
func newTestShell(t *testing.T) *Shell {
	t.Helper()
	prefix, err := newPrefix(testPrefix)
	if err != nil {
		t.Fatalf("newPrefix(%q): %v", testPrefix, err)
	}
	return NewShell(prefix, TrustedProxyConfig{}, nil)
}

// callRecorder records whether a handler ran.
type callRecorder struct {
	called bool
}

func recordingHandlerWithStatus(status int, dst *callRecorder) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dst.called = true
		w.WriteHeader(status)
	})
}

// capturingHandler is a [slog.Handler] that keeps every record's
// attributes in memory, so a test can assert on the shell's own
// structured log record against the production root handler rather
// than against a fake.
type capturingHandler struct {
	mu      sync.Mutex
	records []map[string]any
}

func (h *capturingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *capturingHandler) Handle(_ context.Context, r slog.Record) error {
	attrs := make(map[string]any, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, attrs)
	return nil
}

func (h *capturingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *capturingHandler) WithGroup(string) slog.Handler      { return h }

func (h *capturingHandler) snapshot() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]map[string]any(nil), h.records...)
}

// TestOrderStripBeforeOwnedSubtree proves the strip runs before
// subtree dispatch: a request bearing every spelling in the strip set reaches a handler registered
// under the owned prefix with none of them.
func TestOrderStripBeforeOwnedSubtree(t *testing.T) {
	shell := newTestShell(t)
	var got recorder
	shell.Register("echo", recordingHandler(&got))

	r := httptest.NewRequest(http.MethodGet, testPrefix+"/echo", nil)
	for _, name := range expectedIdentitySpellings {
		r.Header.Set(name, "attacker")
	}

	shell.Handler().ServeHTTP(httptest.NewRecorder(), r)

	if got.header == nil {
		t.Fatal("the registered subtree was never invoked")
	}
	for _, name := range expectedIdentitySpellings {
		if v := got.header.Get(name); v != "" {
			t.Errorf("owned-prefix handler received %s = %q, want removed", name, v)
		}
	}
}

// TestOrderRawVsDecodedRefusedBeforeAnyHandler is the second order
// assertion: a request whose escaped and decoded paths disagree is
// refused with 400, and no registered handler is invoked. normalize
// wraps the whole routing decision, so both rows matter: a mismatch
// under the owned prefix, where the registered subtree would otherwise
// see it, and one outside it, where only the root 404 would answer. The
// 400 is a status that 404 cannot produce, so the outside row proves
// the refusal ran rather than the routing.
func TestOrderRawVsDecodedRefusedBeforeAnyHandler(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{"under the owned prefix", "GET " + testPrefix + "/echo/%2e%2e HTTP/1.1\r\nHost: example.test\r\n\r\n"},
		{"outside the owned prefix", "GET /outside%2e%2e HTTP/1.1\r\nHost: example.test\r\n\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := newTestShell(t)
			var owned recorder
			shell.Register("echo", recordingHandler(&owned))

			r := readRequest(t, tt.raw)

			rec := httptest.NewRecorder()
			shell.Handler().ServeHTTP(rec, r)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if owned.header != nil {
				t.Error("the owned-prefix handler was invoked on a refused request")
			}
		})
	}
}

// TestRefusalLogsIdentityAlreadyGone is the fourth order assertion, the
// one the route table cannot show: a request carrying both an identity
// header and a ".." segment is refused, and the identity header was
// already gone when the refusal happened. The mechanism is a
// structured log record on the refusal path, asserted through a test
// logger against the production root handler, never by reading the
// chain's construction.
func TestRefusalLogsIdentityAlreadyGone(t *testing.T) {
	handler := &capturingHandler{}
	prefix, err := newPrefix(testPrefix)
	if err != nil {
		t.Fatalf("newPrefix(%q): %v", testPrefix, err)
	}
	shell := NewShell(prefix, TrustedProxyConfig{}, slog.New(handler))

	var owned recorder
	shell.Register("echo", recordingHandler(&owned))

	r := httptest.NewRequest(http.MethodGet, testPrefix+"/../secret", nil)
	r.Header.Set("Remote-User", "attacker")

	rec := httptest.NewRecorder()
	shell.Handler().ServeHTTP(rec, r)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if owned.header != nil {
		t.Error("the owned-prefix handler was invoked on a refused request")
	}

	records := handler.snapshot()
	if len(records) != 1 {
		t.Fatalf("got %d log record(s), want 1: %v", len(records), records)
	}
	present, ok := records[0]["identity_spelling_present"].(bool)
	if !ok {
		t.Fatalf("log record carries no identity_spelling_present bool: %v", records[0])
	}
	if present {
		t.Error("identity_spelling_present = true, want false: the strip should have already removed Remote-User before normalization refused the request")
	}
}

// TestRegisterDuplicateSubtreePanics: two registrations of the same
// subtree name panic at construction, naming the subtree.
func TestRegisterDuplicateSubtreePanics(t *testing.T) {
	shell := newTestShell(t)
	shell.Register("dup", http.NotFoundHandler())

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("Register did not panic on a duplicate subtree name")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "dup") {
			t.Errorf("panic value = %v, want a message naming %q", r, "dup")
		}
	}()
	shell.Register("dup", http.NotFoundHandler())
}

// TestUnroutedPathAnswers404: a path no registered subtree claims
// answers 404 and invokes no subtree, whether it lies outside the owned
// prefix or under it. The status alone does not tell the shell's 404
// from a registered subtree's own 404, so the recorder proves the
// subtree was never invoked.
func TestUnroutedPathAnswers404(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"outside the owned prefix", "/outside"},
		{"owned and unclaimed", testPrefix + "/unclaimed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := newTestShell(t)
			var owned recorder
			shell.Register("echo", recordingHandler(&owned))

			rec := httptest.NewRecorder()
			shell.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
			if owned.header != nil {
				t.Errorf("the registered subtree was invoked for %s, a path it does not claim", tt.path)
			}
		})
	}
}

// cookieNames returns the names got's Cookie header carries, decoded
// through the stdlib cookie parser rather than a substring check.
func cookieNames(got *recorder) []string {
	if got.header == nil {
		return nil
	}
	req := &http.Request{Header: got.header}
	var names []string
	for _, c := range req.Cookies() {
		names = append(names, c.Name)
	}
	return names
}

const testSessionCookie = "dubplate_session"

// TestSessionCookieReachesARegisteredSubtreeIntact: the session cookie
// arrives, byte for byte, at a handler registered under the owned
// prefix. The shell removes no cookie, and the handlers that
// authenticate a member read it from the request they are given.
func TestSessionCookieReachesARegisteredSubtreeIntact(t *testing.T) {
	shell := newTestShell(t)
	var owned recorder
	shell.Register("echo", recordingHandler(&owned))

	req := httptest.NewRequest(http.MethodGet, testPrefix+"/echo", nil)
	req.AddCookie(&http.Cookie{Name: testSessionCookie, Value: "abc"})
	shell.Handler().ServeHTTP(httptest.NewRecorder(), req)

	if owned.header == nil {
		t.Fatal("the registered subtree was never invoked")
	}
	if !slices.Contains(cookieNames(&owned), testSessionCookie) {
		t.Errorf("owned-prefix handler cookies = %v, want %q present", cookieNames(&owned), testSessionCookie)
	}
	if got, want := owned.header.Get("Cookie"), testSessionCookie+"=abc"; got != want {
		t.Errorf("Cookie header = %q, want %q", got, want)
	}
}

// TestTwoSubtreesEachReceiveOnlyOwnPaths admits the static surface's
// two-handler shape (C5, DL R4.5) without building it: two distinct
// subtrees registered at construction, each receiving only its own
// paths.
func TestTwoSubtreesEachReceiveOnlyOwnPaths(t *testing.T) {
	shell := newTestShell(t)
	var alpha, beta recorder
	shell.Register("alpha", recordingHandler(&alpha))
	shell.Register("beta", recordingHandler(&beta))
	root := shell.Handler()

	root.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testPrefix+"/alpha/x", nil))
	if alpha.header == nil {
		t.Error("alpha was not invoked for its own path")
	}
	if beta.header != nil {
		t.Error("beta was invoked for a path under alpha")
	}

	alpha.header = nil
	root.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testPrefix+"/beta/y", nil))
	if beta.header == nil {
		t.Error("beta was not invoked for its own path")
	}
	if alpha.header != nil {
		t.Error("alpha was invoked for a path under beta")
	}
}

// flushingHandler calls http.NewResponseController(w).Flush() and
// records the error it returns, so a test can prove the writer a
// handler receives is not opaque to [http.ResponseController]: logRefusal
// wraps the whole chain, so a writer that answers "feature not
// supported" here would defeat every streaming handler.
func flushingHandler(dst *error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*dst = http.NewResponseController(w).Flush()
		w.WriteHeader(http.StatusOK)
	})
}

// TestResponseControllerFlushReachesRealWriter: logRefusal's status
// capture stays transparent to http.ResponseController at a registered
// subtree, proving the root handler never hands a streaming handler an
// opaque writer. The error starts as a sentinel the handler overwrites,
// so a handler that never ran fails the test rather than passing on a
// nil it never set.
func TestResponseControllerFlushReachesRealWriter(t *testing.T) {
	errNeverRan := errors.New("the handler never ran")
	shell := newTestShell(t)
	ownedErr := errNeverRan
	shell.Register("echo", flushingHandler(&ownedErr))

	shell.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testPrefix+"/echo", nil))

	if errors.Is(ownedErr, errNeverRan) {
		t.Fatal("the registered subtree was never invoked")
	}
	if ownedErr != nil {
		t.Errorf("Flush() at the owned prefix = %v, want nil", ownedErr)
	}
}

// TestRegisterAfterHandlerPanics: registration belongs to
// construction. A registration after the root chain is composed lands
// on a mux an already-serving binary is reading, so it panics naming
// the subtree rather than racing.
func TestRegisterAfterHandlerPanics(t *testing.T) {
	shell := newTestShell(t)
	shell.Handler()

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("Register did not panic after Handler")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "late") {
			t.Errorf("panic value = %v, want a message naming %q", r, "late")
		}
	}()
	shell.Register("late", http.NotFoundHandler())
}

// TestRefusalRecordOnlyForTheShellsOwnRefusals: a registered subtree
// answering 400 to its own bad input is not an ingress refusal and
// emits no record, while the shell's own normalization refusal on the
// same subtree does. Keying the record on the response status alone
// would report an ingress refusal every time a handler rejected a
// malformed request of its own.
func TestRefusalRecordOnlyForTheShellsOwnRefusals(t *testing.T) {
	newShellWithLog := func(t *testing.T) (*Shell, *capturingHandler) {
		t.Helper()
		prefix, err := newPrefix(testPrefix)
		if err != nil {
			t.Fatalf("newPrefix(%q): %v", testPrefix, err)
		}
		log := &capturingHandler{}
		return NewShell(prefix, TrustedProxyConfig{}, slog.New(log)), log
	}

	t.Run("a subtree's own 400 emits no record", func(t *testing.T) {
		shell, log := newShellWithLog(t)
		shell.Register("echo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "bad form", http.StatusBadRequest)
		}))

		req := httptest.NewRequest(http.MethodPost, testPrefix+"/echo", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		shell.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
		if records := log.snapshot(); len(records) != 0 {
			t.Errorf("got %d log record(s) for a handler's own 400, want none: %v", len(records), records)
		}
	})

	t.Run("the shell's own refusal on the same subtree emits one", func(t *testing.T) {
		shell, log := newShellWithLog(t)
		shell.Register("echo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "bad form", http.StatusBadRequest)
		}))

		rec := httptest.NewRecorder()
		shell.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, testPrefix+"/echo/../secret", nil))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
		if records := log.snapshot(); len(records) != 1 {
			t.Fatalf("got %d log record(s) for the shell's own refusal, want 1: %v", len(records), records)
		}
	})
}

// readerFromRecorder is an http.ResponseWriter that implements
// [io.ReaderFrom], standing in for net/http's own response writer,
// which implements it to reach sendfile(2).
type readerFromRecorder struct {
	*httptest.ResponseRecorder
	used bool
}

func (w *readerFromRecorder) ReadFrom(src io.Reader) (int64, error) {
	w.used = true
	return io.Copy(w.Body, src)
}

// plainReader hides the io.WriterTo a strings.Reader carries. io.Copy
// consults the source for io.WriterTo before the destination for
// io.ReaderFrom, so a bare strings.Reader would take its own fast path
// and the test would prove nothing about the destination.
type plainReader struct{ io.Reader }

// TestReadFromReachesRealWriter: the status capture forwards
// [io.ReaderFrom] to the writer beneath it, so a handler copying a
// stream through io.Copy keeps the underlying writer's fast path.
// Without the forward, io.Copy would find no ReaderFrom on the capture
// and silently fall back to a userspace copy for every file
// [http.ServeContent] serves. The handler is registered under the
// prefix, and the body assertion fails if it never ran.
func TestReadFromReachesRealWriter(t *testing.T) {
	shell := newTestShell(t)
	shell.Register("stream", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(w, plainReader{strings.NewReader("payload")}); err != nil {
			t.Errorf("io.Copy: %v", err)
		}
	}))

	w := &readerFromRecorder{ResponseRecorder: httptest.NewRecorder()}
	shell.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, testPrefix+"/stream", nil))

	if !w.used {
		t.Error("io.Copy did not reach the underlying writer's ReadFrom, want the capture to forward it")
	}
	if got := w.Body.String(); got != "payload" {
		t.Errorf("body = %q, want %q", got, "payload")
	}
}

// TestIdentitySpellingPresentReadsKeyPresence: the refusal record says
// whether an identity header arrived, not whether it arrived carrying
// something. A header sent with an empty value is one the client sent,
// and a value test would report it as absent.
func TestIdentitySpellingPresentReadsKeyPresence(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		want   bool
	}{
		{
			name:   "an empty-valued identity header is present",
			header: http.Header{"Remote-User": []string{""}},
			want:   true,
		},
		{
			name:   "a valued identity header is present",
			header: http.Header{"Remote-User": []string{"attacker"}},
			want:   true,
		},
		{
			name:   "a mixed-separator identity spelling is present",
			header: http.Header{"X-Forwarded_user": []string{"attacker"}},
			want:   true,
		},
		{
			name:   "an unrelated header is not",
			header: http.Header{"X-App-Debug-Trace": []string{"trace-id"}},
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Header = tt.header
			if got := identitySpellingPresent(r); got != tt.want {
				t.Errorf("identitySpellingPresent() = %t, want %t", got, tt.want)
			}
		})
	}
}

// TestRefusalLogBoundsThePath proves the refusal record carries a
// bounded path prefix rather than the whole request path. The path an
// oversized-path refusal logs is bounded by nothing but
// http.Server.MaxHeaderBytes, so an unbounded record writes a megabyte
// to the logger for every megabyte-long path an attacker sends, and the
// cheapest refusal in the shell becomes its most expensive log line.
func TestRefusalLogBoundsThePath(t *testing.T) {
	capture := &capturingHandler{}
	prefix, err := newPrefix(testPrefix)
	if err != nil {
		t.Fatalf("newPrefix(%q): %v", testPrefix, err)
	}
	shell := NewShell(prefix, TrustedProxyConfig{}, slog.New(capture))

	const pathBytes = 1 << 20
	long := "/" + strings.Repeat("a", pathBytes-1)
	r := httptest.NewRequest(http.MethodGet, long, nil)
	w := httptest.NewRecorder()

	shell.Handler().ServeHTTP(w, r)

	if w.Code != http.StatusRequestURITooLong {
		t.Fatalf("status = %d, want %d (the length rule's own refusal is what arms the record)", w.Code, http.StatusRequestURITooLong)
	}
	records := capture.snapshot()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	got, ok := records[0]["path"].(string)
	if !ok {
		t.Fatalf("record path attribute = %#v, want a string", records[0]["path"])
	}

	// 320 is the bound plus generous room for the marker, and far below
	// the megabyte the unbounded record would have written.
	if len(got) > 320 {
		t.Errorf("logged path is %d bytes, want at most 320 (the record must not echo the whole path)", len(got))
	}
	// 64 is the bound on the one segment a path outside every subtree
	// keeps, written out rather than read from the constant.
	if !strings.HasPrefix(got, "/"+strings.Repeat("a", 64)+"...") {
		t.Errorf("logged path = %q, want it to open with the request path's first 64 segment bytes", got)
	}
	if !strings.Contains(got, "1048576") {
		t.Errorf("logged path = %q, want it to name the full length %d that the truncation dropped", got, pathBytes)
	}
}

// TestRegisterRefusesNamesThatWidenTheMount pins the four shapes that
// mount more than one subtree, or nothing at all. Each is a wiring
// mistake with no request-time symptom: an empty name mounts the whole
// owned prefix, "{x}" is a Go 1.22 mux wildcard matching any segment,
// and a name carrying "/" mounts a path the caller did not write.
func TestRegisterRefusesNamesThatWidenTheMount(t *testing.T) {
	tests := []struct {
		name       string
		subtree    string
		wantReason string
	}{
		{"empty", "", "must not be empty"},
		{"a separator", "a/b", "must carry no separator"},
		{"a trailing separator", "echo/", "must carry no separator"},
		{"a single-segment wildcard", "{x}", "must carry no brace"},
		{"a multi-segment wildcard", "{x...}", "must carry no brace"},
		{"a space", "ec ho", "must carry no whitespace"},
		{"a tab", "ec\tho", "must carry no whitespace"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := newTestShell(t)
			defer func() {
				got := recover()
				if got == nil {
					t.Fatalf("Register(%q, ...) did not panic, want a panic naming the reason", tt.subtree)
				}
				msg, ok := got.(string)
				if !ok {
					t.Fatalf("recover() = %#v, want a string", got)
				}
				if !strings.Contains(msg, tt.wantReason) {
					t.Errorf("panic = %q, want it to carry %q", msg, tt.wantReason)
				}
				if !strings.Contains(msg, "serve: subtree") {
					t.Errorf("panic = %q, want it to name the subtree", msg)
				}
			}()
			shell.Register(tt.subtree, http.NotFoundHandler())
		})
	}
}

// TestRegisterAdmitsAnOrdinaryName is the negative control for the
// refusal above: a plain segment still registers and still serves, so
// the validation cannot pass by refusing everything.
func TestRegisterAdmitsAnOrdinaryName(t *testing.T) {
	shell := newTestShell(t)
	var got recorder
	shell.Register("echo", recordingHandler(&got))

	shell.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testPrefix+"/echo", nil))

	if got.header == nil {
		t.Fatal("the registered subtree was never invoked")
	}
}

// TestEchoMethodsRefusedBeforeRouting proves TRACE and TRACK reach no
// registered subtree, whatever the path. TRACE echoes the request back
// by definition, which hands whatever an intermediary
// added, cookies included, to whoever can make a browser send it; TRACK
// is the same behavior under IIS's name, and refusing one alone refuses
// nothing.
func TestEchoMethodsRefusedBeforeRouting(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantCalled bool
	}{
		{"TRACE under the owned prefix", http.MethodTrace, testPrefix + "/echo", http.StatusMethodNotAllowed, false},
		{"TRACE outside the prefix", http.MethodTrace, "/outside", http.StatusMethodNotAllowed, false},
		{"TRACK under the owned prefix", "TRACK", testPrefix + "/echo", http.StatusMethodNotAllowed, false},
		{"TRACK outside the prefix", "TRACK", "/outside", http.StatusMethodNotAllowed, false},
		{"GET still reaches the subtree", http.MethodGet, testPrefix + "/echo", http.StatusOK, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			capture := &capturingHandler{}
			prefix, err := newPrefix(testPrefix)
			if err != nil {
				t.Fatalf("newPrefix(%q): %v", testPrefix, err)
			}
			shell := NewShell(prefix, TrustedProxyConfig{}, slog.New(capture))

			var owned recorder
			shell.Register("echo", recordingHandler(&owned))

			w := httptest.NewRecorder()
			shell.Handler().ServeHTTP(w, httptest.NewRequest(tt.method, tt.target, nil))

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if called := owned.header != nil; called != tt.wantCalled {
				t.Errorf("the subtree was reached = %v, want %v", called, tt.wantCalled)
			}
			if tt.wantCalled {
				return
			}
			records := capture.snapshot()
			if len(records) != 1 {
				t.Fatalf("records = %d, want 1: the refusal is the shell's own and must be recorded", len(records))
			}
			if got, ok := records[0]["status"].(int64); !ok || int(got) != tt.wantStatus {
				t.Errorf("record status = %#v, want %d", records[0]["status"], tt.wantStatus)
			}
		})
	}
}

// TestOriginCheckCoversSubtreeAndPathsOutsideThePrefix runs the origin
// check through the composed root handler rather than the wrapper
// alone, so what it proves is placement: a registered subtree and a
// path outside the prefix both refuse a cookie-carrying POST that carries neither
// Sec-Fetch-Site nor Origin, without any mount installing the check
// itself. Each same-origin row is the control that the refusal came
// from the check rather than from the destination.
func TestOriginCheckCoversSubtreeAndPathsOutsideThePrefix(t *testing.T) {
	tests := []struct {
		name        string
		target      string
		sameOrigin  bool
		want        int
		wantReached bool
	}{
		{
			name:   "registered subtree, POST carrying neither header, is refused",
			target: testPrefix + "/echo",
			want:   http.StatusForbidden,
		},
		{
			name:        "registered subtree, same-origin POST, reaches the subtree",
			target:      testPrefix + "/echo",
			sameOrigin:  true,
			want:        http.StatusOK,
			wantReached: true,
		},
		{
			// A path outside the prefix answers 404 on its own, so a
			// 403 here can only be the check's.
			name:   "outside the prefix, POST carrying neither header, is refused",
			target: "/outside",
			want:   http.StatusForbidden,
		},
		{
			name:       "outside the prefix, same-origin POST, reaches the 404",
			target:     "/outside",
			sameOrigin: true,
			want:       http.StatusNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := newTestShell(t)
			var owned callRecorder
			shell.Register("echo", recordingHandlerWithStatus(http.StatusOK, &owned))

			req := httptest.NewRequest(http.MethodPost, tt.target, nil)
			req.AddCookie(&http.Cookie{Name: testSessionCookie, Value: "a-session-value"})
			if tt.sameOrigin {
				req.Header.Set("Sec-Fetch-Site", "same-origin")
			}
			rec := httptest.NewRecorder()
			shell.Handler().ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if owned.called != tt.wantReached {
				t.Errorf("subtree reached = %t, want %t", owned.called, tt.wantReached)
			}
		})
	}
}

// TestOriginCheckRunsAfterNormalize proves the check's position below
// normalization by behavior. The check's deny handler is replaced with
// one that records its call, and every request here is a POST carrying
// neither Sec-Fetch-Site nor Origin, which the check refuses whenever
// it sees one. A path with a ".." segment must be refused by
// normalization with no call recorded; the clean path is the control
// that the recorder does fire when the check runs.
func TestOriginCheckRunsAfterNormalize(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		want       int
		wantDenied bool
	}{
		{
			name:   "a dot-dot path is refused before the check sees it",
			target: testPrefix + "/echo/../secret",
			want:   http.StatusBadRequest,
		},
		{
			name:       "a clean path reaches the check",
			target:     testPrefix + "/echo",
			want:       http.StatusForbidden,
			wantDenied: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shell := newTestShell(t)
			shell.Register("echo", http.NotFoundHandler())
			var denied bool
			shell.origin.deny = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				denied = true
				w.WriteHeader(http.StatusForbidden)
			})

			rec := httptest.NewRecorder()
			shell.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tt.target, nil))

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if denied != tt.wantDenied {
				t.Errorf("origin check denied = %t, want %t", denied, tt.wantDenied)
			}
		})
	}
}

// TestOriginRefusalEmitsTheRefusalRecord: the check's refusal is the
// shell's own, so it writes the one structured record the shell keeps
// for every ingress refusal, and names the path it refused.
func TestOriginRefusalEmitsTheRefusalRecord(t *testing.T) {
	prefix, err := newPrefix(testPrefix)
	if err != nil {
		t.Fatalf("newPrefix(%q): %v", testPrefix, err)
	}
	log := &capturingHandler{}
	shell := NewShell(prefix, TrustedProxyConfig{}, slog.New(log))

	rec := httptest.NewRecorder()
	shell.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/outside", nil))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	records := log.snapshot()
	if len(records) != 1 {
		t.Fatalf("got %d log record(s), want 1: %v", len(records), records)
	}
	if got := records[0]["path"]; got != "/outside...[8 bytes]" {
		t.Errorf("record path = %v, want %q", got, "/outside...[8 bytes]")
	}
}

// TestDirectModeWarnsOnceOnForwardedFromLocalPeer covers the same-host
// front left in direct mode: every client it relays arrives from its
// own loopback or private address, so the whole group shares one rate
// limit key. The request carrying a forwarded-address header from such
// a peer is the one signal the shell has, and it logs one warning for
// the shell, however many requests carry it. Each row sends its
// request twice, so a warning logged per request reads as two lines.
// A public peer is a browser the shell already keys correctly, and a
// configured trusted proxy is the remedy, so neither warns.
func TestDirectModeWarnsOnceOnForwardedFromLocalPeer(t *testing.T) {
	const warning = "a loopback or private peer sent a forwarded-address header in direct mode"
	loopbackProxy := newTrustedProxyConfig(addrs("127.0.0.1"), "X-Forwarded-For")
	remoteProxy := newTrustedProxyConfig(addrs("203.0.113.10"), "X-Forwarded-For")

	tests := []struct {
		name       string
		proxy      TrustedProxyConfig
		remoteAddr string
		header     string
		want       int
	}{
		{"IPv4 loopback with X-Forwarded-For", TrustedProxyConfig{}, "127.0.0.1:40000", "X-Forwarded-For", 1},
		{"IPv6 loopback with X-Real-Ip", TrustedProxyConfig{}, "[::1]:40000", "X-Real-Ip", 1},
		{"mapped loopback", TrustedProxyConfig{}, "[::ffff:127.0.0.1]:40000", "X-Forwarded-For", 1},
		{"a private IPv4 peer with Cf-Connecting-Ip", TrustedProxyConfig{}, "10.0.0.5:40000", "Cf-Connecting-Ip", 1},
		{"a private IPv6 peer", TrustedProxyConfig{}, "[fd00::5]:40000", "X-Forwarded-For", 1},
		{"a public peer", TrustedProxyConfig{}, "198.51.100.7:40000", "X-Forwarded-For", 0},
		{"loopback with no forwarded header", TrustedProxyConfig{}, "127.0.0.1:40000", "", 0},
		{"loopback configured as the trusted proxy", loopbackProxy, "127.0.0.1:40000", "X-Forwarded-For", 0},
		{"a private peer while another proxy is trusted", remoteProxy, "10.0.0.5:40000", "X-Forwarded-For", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefix, err := newPrefix(testPrefix)
			if err != nil {
				t.Fatalf("newPrefix(%q): %v", testPrefix, err)
			}
			var buf strings.Builder
			shell := NewShell(prefix, tt.proxy, slog.New(slog.NewTextHandler(&buf, nil)))
			handler := shell.Handler()

			for range 2 {
				r := httptest.NewRequest(http.MethodGet, "/", nil)
				r.RemoteAddr = tt.remoteAddr
				if tt.header != "" {
					r.Header.Set(tt.header, "198.51.100.9")
				}
				handler.ServeHTTP(httptest.NewRecorder(), r)
			}

			got := 0
			for line := range strings.Lines(buf.String()) {
				if strings.Contains(line, "level=WARN") && strings.Contains(line, warning) {
					got++
				}
			}
			if got != tt.want {
				t.Errorf("logged %d warning(s), want %d; log:\n%s", got, tt.want, buf.String())
			}
		})
	}
}

// TestShell_SetNotFound proves an unclaimed path under the prefix and a
// path outside it both reach the not-found handler, and a claimed path
// does not.
func TestShell_SetNotFound(t *testing.T) {
	prefix, err := newPrefix("/p")
	if err != nil {
		t.Fatalf("newPrefix: %v", err)
	}
	s := NewShell(prefix, TrustedProxyConfig{}, nil)
	s.Register("page", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	s.SetNotFound(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("styled"))
	}))
	h := s.Handler()
	for target, want := range map[string]string{"/p/nowhere": "styled", "/elsewhere": "styled", "/p": "styled"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound || rec.Body.String() != want {
			t.Errorf("%s = %d %q, want 404 %q", target, rec.Code, rec.Body, want)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/p/page", nil))
	if rec.Code != http.StatusTeapot {
		t.Errorf("/p/page = %d, want the subtree's 418", rec.Code)
	}
}

// TestShell_RedirectRoot proves a GET or HEAD of the prefix root, with
// or without its separator, answers 303 to the named subtree, and any
// other method there answers as an unclaimed path does.
func TestShell_RedirectRoot(t *testing.T) {
	prefix, err := newPrefix("/p")
	if err != nil {
		t.Fatalf("newPrefix: %v", err)
	}
	s := NewShell(prefix, TrustedProxyConfig{}, nil)
	s.RedirectRoot("upload")
	h := s.Handler()
	for _, target := range []string{"/p", "/p/"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/p/upload" {
				t.Errorf("%s %s = %d to %q, want 303 to /p/upload", method, target, rec.Code, rec.Header().Get("Location"))
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s %s: Cache-Control = %q, want no-store", method, target, got)
			}
		}
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/p", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusNotFound {
		t.Errorf("POST /p = %d, want 404", rec.Code)
	}
}

// TestShell_RedirectRootRefusals proves a target Register would refuse,
// a second call, and a call after Handler each panic.
func TestShell_RedirectRootRefusals(t *testing.T) {
	prefix, err := newPrefix("/p")
	if err != nil {
		t.Fatalf("newPrefix: %v", err)
	}
	for name, call := range map[string]func(s *Shell){
		"a separator": func(s *Shell) { s.RedirectRoot("a/b") },
		"twice":       func(s *Shell) { s.RedirectRoot("a"); s.RedirectRoot("b") },
		"after Handler": func(s *Shell) {
			s.Handler()
			s.RedirectRoot("a")
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			call(NewShell(prefix, TrustedProxyConfig{}, nil))
		})
	}
}

// TestRefusalLogKeepsNoSecret proves a refused path's record never
// carries what follows a subtree's name, where a share token travels. A
// path under the exact prefix and a registered subtree keeps those two
// segments; every other path keeps only its first segment. Each case is
// a different refusal, so the bound holds whichever layer refused.
func TestRefusalLogKeepsNoSecret(t *testing.T) {
	// linkFragment has the shape of a share link's token: 16 bytes in
	// unpadded base64url.
	const linkFragment = "MXYJwGcsf4uIb5pPGlvdMA"

	tests := []struct {
		name   string
		method string
		target string
		// want is the whole logged path, written out with the request
		// path's byte count.
		want       string
		wantStatus int
	}{
		{
			name:       "a registered subtree keeps two segments",
			method:     http.MethodTrace,
			target:     "/anchor/share/" + linkFragment + "/audio/00112233445566778899aabbccddeeff",
			want:       "/anchor/share/...[75 bytes]",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "a prefix matching only without case keeps one",
			method:     http.MethodGet,
			target:     "/ANCHOR/share/" + linkFragment,
			want:       "/ANCHOR...[36 bytes]",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "a semicolon in the prefix segment keeps one",
			method:     http.MethodGet,
			target:     "/anchor;x/share/" + linkFragment,
			want:       "/anchor;x...[38 bytes]",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "a semicolon in the subtree segment keeps one",
			method:     http.MethodGet,
			target:     "/anchor/share;" + linkFragment,
			want:       "/anchor...[36 bytes]",
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			capture := &capturingHandler{}
			prefix, err := newPrefix(testPrefix)
			if err != nil {
				t.Fatalf("newPrefix(%q): %v", testPrefix, err)
			}
			shell := NewShell(prefix, TrustedProxyConfig{}, slog.New(capture))
			shell.Register("share", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))

			rec := httptest.NewRecorder()
			shell.Handler().ServeHTTP(rec, httptest.NewRequest(tt.method, tt.target, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			records := capture.snapshot()
			if len(records) != 1 {
				t.Fatalf("got %d log record(s), want 1: %v", len(records), records)
			}
			if got := records[0]["path"]; got != tt.want {
				t.Errorf("logged path = %#v, want %q", got, tt.want)
			}
			if all := fmt.Sprint(records); strings.Contains(all, linkFragment) {
				t.Errorf("the refusal record holds the share token: %s", all)
			}
		})
	}
}
