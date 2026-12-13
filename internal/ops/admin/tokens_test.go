package admin

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// discogsToken is a Discogs-shaped token: 40 letters and digits.
const discogsToken = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"

// A tokenService stands in for Discogs: it answers the identity
// endpoint by answer and counts what it was sent.
type tokenService struct {
	answer func(r *http.Request) (*http.Response, error)

	mu   sync.Mutex
	sent int
}

func (f *tokenService) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.sent++
	f.mu.Unlock()
	return f.answer(r)
}

func (f *tokenService) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sent
}

// answerWith is a response of status to r.
func answerWith(r *http.Request, status int, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("{}")), Request: r}
}

// takes answers 200 to the Discogs identity endpoint for want and 401
// for any other token.
func takes(want string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://api.discogs.com/oauth/identity" && r.Header.Get("Authorization") == "Discogs token="+want {
			return answerWith(r, http.StatusOK, nil), nil
		}
		return answerWith(r, http.StatusUnauthorized, nil), nil
	}
}

// serviceAnswers swaps [http.DefaultTransport] for a tokenService until
// t ends. No test in this package runs in parallel.
func serviceAnswers(t *testing.T, answer func(r *http.Request) (*http.Response, error)) *tokenService {
	t.Helper()
	fake := &tokenService{answer: answer}
	orig := http.DefaultTransport
	http.DefaultTransport = fake
	t.Cleanup(func() { http.DefaultTransport = orig })
	return fake
}

// tokenFixture is a fixture whose environment names a state directory,
// with the path Discogs' token file takes under it.
func tokenFixture(t *testing.T) (*fixture, string) {
	t.Helper()
	state := t.TempDir()
	f := newFixtureWith(t, fixtureOptions{env: []string{config.StateDirKey + "=" + state}})
	return f, filepath.Join(state, "tokens", "discogs")
}

// exists reports whether path is on disk.
func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// setDiscogs saves token for Discogs as a.
func setDiscogs(t *testing.T, f *fixture, a identity.Actor, token string) (ops.SetSourceTokenResponse, error) {
	t.Helper()
	return f.seam.SetSourceToken(writeCtx(t), a, ops.SetSourceTokenRequest{Source: "discogs", Values: map[string]string{"token": token}})
}

func TestSourceTokens_AFreshAdminSavesListsAndClears(t *testing.T) {
	serviceAnswers(t, takes(discogsToken))
	f, path := tokenFixture(t)
	ann := actor(alice, fresh)

	list, err := f.seam.ListSourceTokens(writeCtx(t), ann, ops.ListSourceTokensRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !list.Fresh || len(list.Tokens) != 2 || list.Tokens[0] != (ops.SourceToken{Source: "discogs", Set: false}) ||
		list.Tokens[1] != (ops.SourceToken{Source: "spotify", Set: false}) {
		t.Fatalf("list before a save = %+v, want fresh and discogs and spotify unset", list)
	}

	before := snapshot(t, f.h)
	resp, err := setDiscogs(t, f, ann, discogsToken)
	if err != nil {
		t.Fatalf("SetSourceToken = %v", err)
	}
	if resp != (ops.SetSourceTokenResponse{Source: "discogs", Set: true}) {
		t.Errorf("answer = %+v, want discogs set", resp)
	}
	if !exists(t, path) {
		t.Fatal("no token file after a save")
	}
	if after := snapshot(t, f.h); after != before {
		t.Errorf("a token save wrote to the store:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	logs := f.logs.String()
	if !strings.Contains(logs, `msg="source token saved" source=discogs actor=`) {
		t.Errorf("the log has no save record naming the source and actor:\n%s", logs)
	}

	list, err = f.seam.ListSourceTokens(writeCtx(t), ann, ops.ListSourceTokensRequest{})
	if err != nil || !list.Fresh || list.Tokens[0] != (ops.SourceToken{Source: "discogs", Set: true}) {
		t.Errorf("list after a save = %+v, %v; want discogs set", list, err)
	}

	cleared, err := f.seam.ClearSourceToken(writeCtx(t), ann, ops.ClearSourceTokenRequest{Source: "discogs"})
	if err != nil || cleared != (ops.ClearSourceTokenResponse{Source: "discogs", Set: false}) {
		t.Errorf("ClearSourceToken = %+v, %v; want discogs unset", cleared, err)
	}
	if exists(t, path) {
		t.Error("the token file is still there after a clear")
	}
	if !strings.Contains(f.logs.String(), `msg="source token cleared" source=discogs actor=`) {
		t.Errorf("the log has no clear record:\n%s", f.logs)
	}
}

// TestSourceTokens_TheGateHoldsEveryWrite proves a stale session and a
// command-line actor are refused a save and a clear, and that list
// answers fresh false to both rather than failing.
func TestSourceTokens_TheGateHoldsEveryWrite(t *testing.T) {
	for _, tt := range []struct {
		name  string
		actor identity.Actor
		code  ops.Code
	}{
		{"a stale session", actor(alice, stale), ops.CodeReauthenticationRequired},
		{"a command-line actor", identity.LocalActor("glw907"), ops.CodeForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := serviceAnswers(t, takes(discogsToken))
			f, path := tokenFixture(t)
			_, err := setDiscogs(t, f, tt.actor, discogsToken)
			wantCode(t, err, tt.code, "")
			if exists(t, path) {
				t.Error("a refused save wrote the file")
			}
			if service.count() != 0 {
				t.Errorf("a refused save asked the service %d times", service.count())
			}

			if _, err := setDiscogs(t, f, actor(alice, fresh), discogsToken); err != nil {
				t.Fatal(err)
			}
			_, err = f.seam.ClearSourceToken(writeCtx(t), tt.actor, ops.ClearSourceTokenRequest{Source: "discogs"})
			wantCode(t, err, tt.code, "")
			if !exists(t, path) {
				t.Error("a refused clear removed the file")
			}

			list, err := f.seam.ListSourceTokens(writeCtx(t), tt.actor, ops.ListSourceTokensRequest{})
			if err != nil || list.Fresh {
				t.Errorf("list = %+v, %v; want fresh false and no error", list, err)
			}
		})
	}
}

// TestSourceTokens_OnlyALiveAdminWrites proves the in-write admin check:
// a fresh session whose member is no admin, or was removed, is refused
// after the service said yes, and nothing is written.
func TestSourceTokens_OnlyALiveAdminWrites(t *testing.T) {
	for _, m := range []fixtureMember{carol, dave} {
		t.Run(m.username, func(t *testing.T) {
			serviceAnswers(t, takes(discogsToken))
			f, path := tokenFixture(t)
			_, err := setDiscogs(t, f, actor(m, fresh), discogsToken)
			wantCode(t, err, ops.CodeForbidden, "")
			if exists(t, path) {
				t.Error("a save by someone no longer an admin wrote the file")
			}
		})
	}
}

// TestSourceTokens_TheServiceDecides proves a save writes only on the
// service's yes, and how each other answer reaches the wire.
func TestSourceTokens_TheServiceDecides(t *testing.T) {
	tests := []struct {
		name   string
		source string
		token  string
		answer func(r *http.Request) (*http.Response, error)
		code   ops.Code
		asked  int
	}{
		{"the service refuses", "discogs", discogsToken, takes("someone else's"), ops.CodeInvalidRequest, 1},
		{"the service answers 503", "discogs", discogsToken, func(r *http.Request) (*http.Response, error) {
			return answerWith(r, http.StatusServiceUnavailable, nil), nil
		}, ops.CodeUnavailable, 1},
		{"the service does not answer", "discogs", discogsToken, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection reset")
		}, ops.CodeUnavailable, 1},
		{"the service redirects", "discogs", discogsToken, func(r *http.Request) (*http.Response, error) {
			return answerWith(r, http.StatusFound, http.Header{"Location": {"https://elsewhere.example/"}}), nil
		}, ops.CodeUnavailable, 1},
		{"a token of the wrong shape", "discogs", "short", takes("short"), ops.CodeInvalidRequest, 0},
		{"a source that takes no token", "files", discogsToken, takes(discogsToken), ops.CodeInvalidRequest, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := serviceAnswers(t, tt.answer)
			f, path := tokenFixture(t)
			_, err := f.seam.SetSourceToken(writeCtx(t), actor(alice, fresh),
				ops.SetSourceTokenRequest{Source: tt.source, Values: map[string]string{"token": tt.token}})
			wantCode(t, err, tt.code, "")
			if exists(t, path) {
				t.Error("a refused save wrote the file")
			}
			if got := service.count(); got != tt.asked {
				t.Errorf("the service was asked %d times, want %d", got, tt.asked)
			}
		})
	}
}

// TestTokenIsNeverShown proves a saved token reaches no answer, no
// refusal, and no log record, and that the store holds none of it.
func TestTokenIsNeverShown(t *testing.T) {
	const marker = "MarkerToken0123456789MarkerToken01234567"
	serviceAnswers(t, takes(marker))
	f, path := tokenFixture(t)
	ann := actor(alice, fresh)
	var texts []string
	record := func(resp any, err error) {
		texts = append(texts, strings.TrimSpace(strings.ReplaceAll(fmtAny(resp), "\n", " ")))
		if err != nil {
			texts = append(texts, err.Error())
		}
	}

	record(setDiscogs(t, f, ann, marker))
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), marker) {
		t.Fatalf("the file holds %q (%v), want the marker: the test proves nothing without it", data, err)
	}
	record(f.seam.ListSourceTokens(writeCtx(t), ann, ops.ListSourceTokensRequest{}))
	record(setDiscogs(t, f, ann, marker+"x"))
	record(setDiscogs(t, f, actor(alice, stale), marker))
	serviceAnswers(t, takes("another"))
	record(setDiscogs(t, f, ann, marker))
	record(f.seam.SetSourceToken(writeCtx(t), ann, ops.SetSourceTokenRequest{Source: marker, Values: map[string]string{marker: marker}}))
	record(f.seam.ClearSourceToken(writeCtx(t), ann, ops.ClearSourceTokenRequest{Source: "discogs"}))

	for _, text := range append(texts, f.logs.String(), snapshot(t, f.h)) {
		if strings.Contains(text, marker) {
			t.Errorf("the token shows in %q", text)
		}
	}
}

// fmtAny renders v as %+v does.
func fmtAny(v any) string { return fmt.Sprintf("%+v", v) }
