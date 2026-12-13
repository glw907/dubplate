package tokens

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// goodToken is a Discogs-shaped token: 40 letters and digits.
const goodToken = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"

// A fakeService stands in for every host a check may reach. It answers
// each request by its URL's host and path from answer and records what
// it was sent, so a test reads which address and header a check used.
type fakeService struct {
	answer func(r *http.Request) (*http.Response, error)

	mu   sync.Mutex
	sent []*http.Request
}

func (f *fakeService) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.sent = append(f.sent, r)
	f.mu.Unlock()
	return f.answer(r)
}

func (f *fakeService) requests() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*http.Request(nil), f.sent...)
}

// respond is an answer with status and body.
func respond(r *http.Request, status int, header http.Header, body string) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: header,
		Body: io.NopCloser(strings.NewReader(body)), Request: r, ContentLength: int64(len(body)),
	}
}

// useService swaps [http.DefaultTransport], which a check sends
// through, for fake until t ends. No test in this package runs in
// parallel, which makes the swap safe.
func useService(t *testing.T, answer func(r *http.Request) (*http.Response, error)) *fakeService {
	t.Helper()
	fake := &fakeService{answer: answer}
	orig := http.DefaultTransport
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = orig })
	return fake
}

// discogsTakes answers Discogs' identity endpoint 200 for want and 401
// for any other token.
func discogsTakes(want string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.discogs.com/oauth/identity" {
			return respond(r, http.StatusNotFound, nil, ""), nil
		}
		if r.Header.Get("Authorization") == "Discogs token="+want {
			return respond(r, http.StatusOK, nil, `{"id":1,"username":"someone"}`), nil
		}
		return respond(r, http.StatusUnauthorized, nil, `{"message":"You must authenticate to access this resource."}`), nil
	}
}

// save checks values with the service and writes them on its yes, as
// the admin service does.
func save(t *testing.T, leaf Store, name string, values map[string]string) error {
	t.Helper()
	if err := leaf.Check(t.Context(), name, values); err != nil {
		return err
	}
	return leaf.Write(name, values)
}

// isSet reports whether name has a token file.
func isSet(leaf Store, name string) (bool, error) {
	_, set, err := leaf.Mode(name)
	return set, err
}

// fileMode returns path's permission bits.
func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestTokensSaveReplaceClear(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	path := filepath.Join(state, "tokens", "discogs")

	if set, err := isSet(leaf, "discogs"); err != nil || set {
		t.Fatalf("IsSet before a save = %v, %v; want false", set, err)
	}
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := fileMode(t, path); got != 0o600 {
		t.Errorf("the token file's mode = %o, want 600", got)
	}
	if got := fileMode(t, filepath.Join(state, "tokens")); got != 0o700 {
		t.Errorf("the leaf's mode = %o, want 700", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"token":"` + goodToken + `"}` + "\n"; string(data) != want {
		t.Errorf("the token file holds %q, want %q", data, want)
	}
	if set, err := isSet(leaf, "discogs"); err != nil || !set {
		t.Errorf("IsSet after a save = %v, %v; want true", set, err)
	}

	replacement := "ZYXWVUTSRQPONMLKJIHGFEDCBA9876543210zyxw"
	useService(t, discogsTakes(replacement))
	if err := save(t, leaf, "discogs", map[string]string{"token": replacement}); err != nil {
		t.Fatalf("Save the replacement: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"token":"` + replacement + `"}` + "\n"; string(data) != want {
		t.Errorf("after the replace the file holds %q, want %q", data, want)
	}

	if err := leaf.Clear("discogs"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after Clear the file's stat = %v, want not exist", err)
	}
	if set, err := isSet(leaf, "discogs"); err != nil || set {
		t.Errorf("IsSet after Clear = %v, %v; want false", set, err)
	}
	if err := leaf.Clear("discogs"); err != nil {
		t.Errorf("a second Clear = %v, want nil", err)
	}
}

func TestTokensRefuseTheWrongShape(t *testing.T) {
	fake := useService(t, discogsTakes(goodToken))
	leaf := Leaf(t.TempDir())
	tests := []struct {
		name   string
		source string
		values map[string]string
		want   error
	}{
		{"a source outside the closed set", "tidal", map[string]string{"token": goodToken}, ErrUnknownSource},
		{"a source no one names", "", map[string]string{"token": goodToken}, ErrUnknownSource},
		{"a value the source does not name", "discogs", map[string]string{"token": goodToken, "secret": "x"}, ErrInvalidValues},
		{"a value under another name", "discogs", map[string]string{"key": goodToken}, ErrInvalidValues},
		{"no values", "discogs", map[string]string{}, ErrInvalidValues},
		{"an empty token", "discogs", map[string]string{"token": ""}, ErrInvalidValues},
		{"a token one short", "discogs", map[string]string{"token": goodToken[:39]}, ErrInvalidValues},
		{"a token one long", "discogs", map[string]string{"token": goodToken + "a"}, ErrInvalidValues},
		{"a token with a dash", "discogs", map[string]string{"token": goodToken[:39] + "-"}, ErrInvalidValues},
		{"a token with a newline", "discogs", map[string]string{"token": goodToken[:39] + "\n"}, ErrInvalidValues},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := save(t, leaf, tt.source, tt.values)
			if !errors.Is(err, tt.want) {
				t.Errorf("Save = %v, want %v", err, tt.want)
			}
		})
	}
	if got := len(fake.requests()); got != 0 {
		t.Errorf("a refused shape reached the service %d times, want none", got)
	}
	if _, err := os.Stat(leaf.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused shape left the leaf behind: %v", err)
	}
	if err := leaf.Clear("tidal"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("Clear of an unknown source = %v, want ErrUnknownSource", err)
	}
	if _, err := isSet(leaf, "tidal"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("IsSet of an unknown source = %v, want ErrUnknownSource", err)
	}
}

func TestTokensCheckWithTheService(t *testing.T) {
	tests := []struct {
		name   string
		answer func(r *http.Request) (*http.Response, error)
		want   error
	}{
		{"the service takes it", discogsTakes(goodToken), nil},
		{"the service answers 401", discogsTakes("someone else's"), ErrRefused},
		{"the service answers 403", func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusForbidden, nil, ""), nil
		}, ErrRefused},
		{"the service answers 503", func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusServiceUnavailable, nil, ""), nil
		}, ErrUnavailable},
		{"the service answers 429", func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusTooManyRequests, nil, ""), nil
		}, ErrUnavailable},
		{"the service does not answer", func(*http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: connection refused")
		}, ErrUnavailable},
		{"the service redirects", func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "api.discogs.com" {
				return respond(r, http.StatusOK, nil, `{"id":1}`), nil
			}
			return respond(r, http.StatusFound, http.Header{"Location": {"https://elsewhere.example/oauth/identity"}}, ""), nil
		}, ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := useService(t, tt.answer)
			state := t.TempDir()
			leaf := Leaf(state)
			err := save(t, leaf, "discogs", map[string]string{"token": goodToken})
			if !errors.Is(err, tt.want) {
				t.Fatalf("Save = %v, want %v", err, tt.want)
			}
			sent := fake.requests()
			if len(sent) != 1 {
				t.Fatalf("the check sent %d requests, want exactly one (no redirect followed)", len(sent))
			}
			r := sent[0]
			if r.Method != http.MethodGet || r.URL.String() != "https://api.discogs.com/oauth/identity" {
				t.Errorf("the check sent %s %s, want GET https://api.discogs.com/oauth/identity", r.Method, r.URL)
			}
			if got := r.Header.Get("Authorization"); got != "Discogs token="+goodToken {
				t.Errorf("Authorization = %q, want the Discogs token header", got)
			}
			if r.Header.Get("User-Agent") == "" {
				t.Error("the check sent no User-Agent, which Discogs requires")
			}
			_, statErr := os.Stat(filepath.Join(state, "tokens", "discogs"))
			if written := statErr == nil; written != (tt.want == nil) {
				t.Errorf("file written = %v, want %v", written, tt.want == nil)
			}
		})
	}
}

// TestTokensFailedWriteKeepsTheOldToken stops a replacement after its
// bytes reach atomicfile's temp file and before the rename, as a crash
// there would, and reads the old token whole. The rename itself is
// atomicfile's, so the failure is forced at the last step this package
// hands it.
func TestTokensFailedWriteKeepsTheOldToken(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(state, "tokens", "discogs")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	replacement := "ZYXWVUTSRQPONMLKJIHGFEDCBA9876543210zyxw"
	useService(t, discogsTakes(replacement))
	crash := errors.New("crash before the rename")
	var filled bool
	leaf.write = func(path string, perm os.FileMode, fill func(io.Writer) error) error {
		return atomicfile.WriteStream(path, perm, func(w io.Writer) error {
			if err := fill(w); err != nil {
				return err
			}
			filled = true
			return crash
		})
	}
	if err := save(t, leaf, "discogs", map[string]string{"token": replacement}); !errors.Is(err, crash) {
		t.Fatalf("Save over a crash = %v, want the crash", err)
	}
	if !filled {
		t.Fatal("the replacement never reached the temp file, so nothing was interrupted")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("after the failed write the file holds %q, want the old %q", after, before)
	}
	entries, err := os.ReadDir(filepath.Join(state, "tokens"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("the leaf holds %v after the failed write, want only discogs", names)
	}
}

func TestTokensMode(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	if _, ok, err := leaf.Mode("discogs"); err != nil || ok {
		t.Fatalf("Mode before a save = %v, %v; want not set", ok, err)
	}
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(state, "tokens", "discogs"), 0o644); err != nil {
		t.Fatal(err)
	}
	mode, ok, err := leaf.Mode("discogs")
	if err != nil || !ok || mode != 0o644 {
		t.Errorf("Mode = %o, %v, %v; want 644, true", mode, ok, err)
	}
}

func TestTokensNeedALeaf(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	t.Chdir(t.TempDir())
	leaf := Leaf("")
	if err := leaf.Write("discogs", map[string]string{"token": goodToken}); !errors.Is(err, errNoLeaf) {
		t.Errorf("Write = %v, want errNoLeaf", err)
	}
	if err := leaf.Clear("discogs"); !errors.Is(err, errNoLeaf) {
		t.Errorf("Clear = %v, want errNoLeaf", err)
	}
	if _, err := isSet(leaf, "discogs"); !errors.Is(err, errNoLeaf) {
		t.Errorf("IsSet = %v, want errNoLeaf", err)
	}
	if _, err := os.Stat("tokens"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a store with no state directory made ./tokens: %v", err)
	}
}

// TestTokensClearRemovesAStrandedCopy plants the temp file a crash
// before the rename would leave, holding an older token, and proves a
// clear removes it with the token file.
func TestTokensClearRemovesAStrandedCopy(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(state, "tokens")
	stranded := filepath.Join(dir, "discogs.tmp-123456")
	if err := os.WriteFile(stranded, []byte(`{"token":"`+goodToken+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "discogsx")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := leaf.Clear("discogs"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 1 || names[0] != "discogsx" {
		t.Errorf("after Clear the leaf holds %v, want only discogsx", names)
	}
}

// TestTokensReplaceRemovesAStrandedCopy proves a save sweeps a temp
// file an earlier crash left, so rotating a token by saving a new one
// leaves no copy of the old.
func TestTokensReplaceRemovesAStrandedCopy(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	dir := filepath.Join(state, "tokens")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	stranded := filepath.Join(dir, "discogs.tmp-654321")
	if err := os.WriteFile(stranded, []byte(`{"token":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stranded); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stranded copy survived a save: %v", err)
	}
}

// TestTokensClearRemovesTheTokenWhenAStrayStays plants a stray that
// can't be removed, a non-empty directory under the temp name, and
// proves the live token is gone though Clear reports the stray.
func TestTokensClearRemovesTheTokenWhenAStrayStays(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := t.TempDir()
	leaf := Leaf(state)
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(state, "tokens", "discogs.tmp-stuck")
	if err := os.MkdirAll(filepath.Join(stuck, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := leaf.Clear("discogs"); err == nil {
		t.Error("Clear = nil, want the stray's error")
	}
	if set, err := isSet(leaf, "discogs"); err != nil || set {
		t.Errorf("after Clear the token is set = %v, %v; want gone", set, err)
	}
}

// TestTokensSweepReadsNoPatternInTheStateDirectory puts a glob
// metacharacter in the state directory's name and proves a clear still
// removes the stray.
func TestTokensSweepReadsNoPatternInTheStateDirectory(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	state := filepath.Join(t.TempDir(), "dub[1")
	leaf := Leaf(state)
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(state, "tokens")
	stranded := filepath.Join(dir, "discogs.tmp-1")
	if err := os.WriteFile(stranded, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := leaf.Clear("discogs"); err != nil {
		t.Fatalf("Clear under a state directory named with [ = %v", err)
	}
	if _, err := os.Stat(stranded); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stray survived: %v", err)
	}
}

// TestTokensModeRefusesALink plants a symbolic link at the token path,
// pointing at a 0600 file, and proves Mode refuses it rather than
// reporting the target's mode.
func TestTokensModeRefusesALink(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(state, "tokens")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(state, "elsewhere")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "discogs")); err != nil {
		t.Fatal(err)
	}
	if _, set, err := Leaf(state).Mode("discogs"); !errors.Is(err, errNotRegular) || set {
		t.Errorf("Mode over a link = %v, %v; want errNotRegular", set, err)
	}
}

func TestTokensSources(t *testing.T) {
	if got := Sources(); !slices.Equal(got, []string{"discogs", "spotify"}) {
		t.Errorf("Sources = %v, want [discogs spotify]", got)
	}
}

// TestTokenIsNeverShown proves no error a save, a clear, or a status
// read returns carries the token, over every refusal a token can meet.
func TestTokenIsNeverShown(t *testing.T) {
	const marker = "MarkerToken0123456789MarkerToken01234567"
	answers := map[string]func(r *http.Request) (*http.Response, error){
		"refused": discogsTakes(goodToken),
		"unavailable": func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp " + r.Header.Get("Authorization"))
		},
		"redirected": func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusFound, http.Header{"Location": {"https://x.example/" + marker}}, marker), nil
		},
		"echoed": func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusUnauthorized, nil, r.Header.Get("Authorization")), nil
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			useService(t, answer)
			leaf := Leaf(t.TempDir())
			for _, values := range []map[string]string{
				{"token": marker},
				{"token": marker + "x"},
				{"token": marker, marker: marker},
			} {
				err := save(t, leaf, "discogs", values)
				if err == nil {
					t.Fatalf("Save of %d values succeeded, want a refusal", len(values))
				}
				if strings.Contains(err.Error(), marker) {
					t.Errorf("the refusal %q carries the token", err)
				}
			}
			if err := save(t, leaf, marker, map[string]string{"token": marker}); err == nil || strings.Contains(err.Error(), marker) {
				t.Errorf("an unknown source's refusal = %v, want one that names no value", err)
			}
		})
	}
}

// TestTokensValues proves a saved token reads back as its values, an
// unsaved one reads as absent, and a file that is no token, of the wrong
// shape, or a link is refused with an error that quotes none of it.
// Fixture states: saved, absent, malformed, wrong shape, linked.
func TestTokensValues(t *testing.T) {
	useService(t, discogsTakes(goodToken))
	leaf := Leaf(t.TempDir())

	if values, set, err := leaf.Values("discogs"); err != nil || set || values != nil {
		t.Fatalf("Values before a save = %v, %v, %v; want nil, false, nil", values, set, err)
	}
	if err := save(t, leaf, "discogs", map[string]string{"token": goodToken}); err != nil {
		t.Fatal(err)
	}
	values, set, err := leaf.Values("discogs")
	if err != nil || !set || len(values) != 1 || values["token"] != goodToken {
		t.Fatalf("Values after a save = %v, %v, %v; want the saved token", values, set, err)
	}
	if _, _, err := leaf.Values("tidal"); !errors.Is(err, ErrUnknownSource) {
		t.Errorf("Values of a source outside the set = %v, want ErrUnknownSource", err)
	}

	const secret = "zzSecretLookingTextThatMustNeverBeQuoted"
	path := filepath.Join(leaf.dir, "discogs")
	for name, body := range map[string]string{
		"not JSON":        secret + "\n",
		"the wrong shape": `{"token":"` + secret + `!"}` + "\n",
		"an extra value":  `{"token":"` + goodToken + `","other":"` + secret + `"}` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(body), FileMode); err != nil {
				t.Fatal(err)
			}
			values, set, err := leaf.Values("discogs")
			if err == nil || values != nil {
				t.Fatalf("Values = %v, %v, %v; want a refusal", values, set, err)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), goodToken) {
				t.Errorf("the refusal %q quotes the file", err)
			}
		})
	}
	t.Run("a link", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.WriteFile(target, []byte(`{"token":"`+goodToken+`"}`), FileMode); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		if values, _, err := leaf.Values("discogs"); !errors.Is(err, errNotRegular) || values != nil {
			t.Errorf("Values through a link = %v, %v; want errNotRegular", values, err)
		}
	})
}
