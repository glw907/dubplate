package opshttp

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/serve"
)

// TestMount_OtherAPIPathsAnswerJSONNotFound proves every path under
// <prefix>/api that names no v1 operation answers 404 not_found in the
// JSON error shape, before the session is verified (AC4).
func TestMount_OtherAPIPathsAnswerJSONNotFound(t *testing.T) {
	for _, path := range []string{
		mountPrefix + "/api",
		mountPrefix + "/api/",
		mountPrefix + "/api/v1",
		mountPrefix + "/api/v2/list_members",
		mountPrefix + "/api/v10/list_members",
		mountPrefix + "/api/list_members",
		mountPrefix + "/apix",
	} {
		t.Run(path, func(t *testing.T) {
			f := newFixture(t, admitAnn())
			rec := f.send(http.MethodPost, path, `{}`)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
			if code, _, _ := errorAnswer(t, rec); code != ops.CodeNotFound {
				t.Errorf("code = %q, want not_found", code)
			}
			if f.verified != 0 {
				t.Errorf("verifier ran %d times before routing, want 0", f.verified)
			}
		})
	}
}

// TestMount_NoSessionAnswers401 proves a verifier refusal wrapping
// ops.CodeUnauthenticated answers 401 unauthenticated and reaches no operation,
// on every operation and on an unknown name under v1.
func TestMount_NoSessionAnswers401(t *testing.T) {
	refuse := func(http.ResponseWriter, *http.Request) (identity.Actor, ops.Privilege, error) {
		return identity.Actor{}, 0, fmt.Errorf("verify: %w", ops.CodeUnauthenticated)
	}
	paths := []string{"list_submissions", "list_members", "add_member", "set_setting", "served_volume", "no_such_operation"}
	for _, name := range paths {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, refuse)
			rec := f.send(http.MethodPost, mountPrefix+"/api/v1/"+name, `{}`)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if code, _, _ := errorAnswer(t, rec); code != ops.CodeUnauthenticated {
				t.Errorf("code = %q, want unauthenticated", code)
			}
			if operationCalls(f) != 0 {
				t.Errorf("a refused request reached a seam: %v %v", f.admin.calls, f.subs.calls)
			}
		})
	}
}

// TestMount_VerifierFailureAnswers500 proves any other verifier error
// is the server failing: 500 internal with no reason on the wire and
// none of the error's text, which may quote an address, in the log.
func TestMount_VerifierFailureAnswers500(t *testing.T) {
	f := newFixture(t, func(http.ResponseWriter, *http.Request) (identity.Actor, ops.Privilege, error) {
		return identity.Actor{}, 0, errors.New("roster lookup failed for ann@example.com")
	})

	rec := f.send(http.MethodPost, mountPrefix+"/api/v1/list_submissions", `{}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	code, reason, hasReason := errorAnswer(t, rec)
	if code != ops.CodeInternal || hasReason && reason != "" {
		t.Errorf("answer = %q %q, want internal and no reason", code, reason)
	}
	if strings.Contains(rec.Body.String(), "ann@example.com") || strings.Contains(f.log.String(), "ann@example.com") {
		t.Errorf("the verifier's error text leaked: body %q log %q", rec.Body.String(), f.log.String())
	}
	if !strings.Contains(f.log.String(), "level=ERROR") {
		t.Errorf("log %q has no Error record", f.log.String())
	}
	if operationCalls(f) != 0 {
		t.Errorf("a failed verification reached a seam")
	}
}

// TestMount_VerifiedCallerReachesTheOperation proves an admitted caller
// reaches the operation as the verifier's actor, whatever the body
// names, and that an admin operation reaches the admin seam and a
// submission operation the submission seam.
func TestMount_VerifiedCallerReachesTheOperation(t *testing.T) {
	f := newFixture(t, admitAnn())
	rec := f.send(http.MethodPost, mountPrefix+"/api/v1/list_submissions", `{"actor":"member:ffffffffffffffffffffffffffffffff"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("list_submissions status = %d, body %s", rec.Code, rec.Body)
	}
	if len(f.subs.calls) != 1 || f.subs.calls[0].actor.String() != annWire {
		t.Fatalf("submission seam calls = %v, want one as %s", f.subs.calls, annWire)
	}
	rec = f.send(http.MethodPost, mountPrefix+"/api/v1/set_setting", `{"key":"DUBPLATE_REAUTH_WINDOW","value":"3h","actor":"member:ffffffffffffffffffffffffffffffff"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("set_setting status = %d, body %s", rec.Code, rec.Body)
	}
	if len(f.admin.calls) != 1 || f.admin.calls[0].actor.String() != annWire {
		t.Fatalf("admin seam calls = %v, want one as %s", f.admin.calls, annWire)
	}
	if f.verified != 2 {
		t.Errorf("verifier ran %d times, want once per request", f.verified)
	}
}

// TestMount_MemberReachesOnlyTheSubmissions proves a member session
// meets the submission operations and is refused every admin operation
// with forbidden, with no admin seam call (AC5).
func TestMount_MemberReachesOnlyTheSubmissions(t *testing.T) {
	f := newFixture(t, grant(ann, ops.PrivilegeMember))
	if rec := f.send(http.MethodPost, mountPrefix+"/api/v1/list_submissions", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("list_submissions status = %d, body %s", rec.Code, rec.Body)
	}
	for _, name := range []string{"list_members", "add_member", "remove_member", "demote_member", "list_settings", "set_setting", "reset_setting", "list_source_tokens", "set_source_token", "clear_source_token", "served_volume"} {
		rec := f.send(http.MethodPost, mountPrefix+"/api/v1/"+name, `{}`)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s status = %d, want 403", name, rec.Code)
		}
		if code, _, _ := errorAnswer(t, rec); code != ops.CodeForbidden {
			t.Errorf("%s code = %q, want forbidden", name, code)
		}
	}
	if len(f.admin.calls) != 0 {
		t.Errorf("a member's call reached the admin seam: %v", f.admin.calls)
	}
}

// TestMount_BearerHeaderAdmitsNobody proves the mount never reads an
// Authorization header: the verifier's answer alone decides, so a
// bearer header with no session is refused and a bogus one beside a
// session changes nothing.
func TestMount_BearerHeaderAdmitsNobody(t *testing.T) {
	sawBearer := false
	f := newFixture(t, func(_ http.ResponseWriter, r *http.Request) (identity.Actor, ops.Privilege, error) {
		if r.Header.Get("Authorization") == "" {
			return identity.Actor{}, 0, fmt.Errorf("no cookie: %w", ops.CodeUnauthenticated)
		}
		sawBearer = true
		return identity.Actor{}, 0, fmt.Errorf("bearer is no session: %w", ops.CodeUnauthenticated)
	})

	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{}`))
	req.URL.Path = mountPrefix + "/api/v1/list_submissions"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer 0123456789abcdef0123456789abcdef")
	rec := httptest.NewRecorder()
	f.m.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if !sawBearer {
		t.Fatal("the verifier never saw the request's header, so the test proves nothing")
	}
	if n := operationCalls(f); n != 0 {
		t.Errorf("a bearer header reached a seam")
	}
}

// TestMount_UnknownOperationAnswers404AfterVerification proves a name
// under v1 that is no operation answers not_found for a verified
// caller.
func TestMount_UnknownOperationAnswers404AfterVerification(t *testing.T) {
	f := newFixture(t, admitAnn())
	rec := f.send(http.MethodPost, mountPrefix+"/api/v1/no_such_operation", `{}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if code, _, _ := errorAnswer(t, rec); code != ops.CodeNotFound {
		t.Errorf("code = %q, want not_found", code)
	}
	if f.verified != 1 {
		t.Errorf("verifier ran %d times, want 1", f.verified)
	}
}

// TestMount_VerifierCanSetCookies proves the verifier is handed the
// response writer, so a refreshed session cookie reaches the answer.
func TestMount_VerifierCanSetCookies(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, _ *http.Request) (identity.Actor, ops.Privilege, error) {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "refreshed"})
		return identity.NetworkActor(ann, annAnchor, "192.0.2.1"), ops.PrivilegeAdmin, nil
	})

	rec := f.send(http.MethodPost, mountPrefix+"/api/v1/list_submissions", `{}`)
	if got := rec.Header().Get("Set-Cookie"); !strings.HasPrefix(got, "session=refreshed") {
		t.Errorf("Set-Cookie = %q, want the verifier's cookie", got)
	}
}

// TestNewMount_Refusals proves a mount is not built without its parts.
func TestNewMount_Refusals(t *testing.T) {
	verify := func(http.ResponseWriter, *http.Request) (identity.Actor, ops.Privilege, error) {
		return identity.Actor{}, 0, ops.CodeUnauthenticated
	}
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	admin, subs, pics, pass, vol := &fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, &fakeAppPasswords{}, &fakeVolume{}
	lists, notes, queue, repairs, genres := &fakePlaylists{}, &fakeNotes{}, &fakeQueue{}, &fakeRepairs{}, &fakeGenres{}
	prefix := testPrefix(t)
	for _, tt := range []struct {
		name string
		call func() (http.Handler, error)
		want string
	}{
		{"nil verifier", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, nil, log)
		}, "verifier is nil"},
		{"nil admin seam", func() (http.Handler, error) {
			return NewMount(nil, subs, pics, pass, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "admin operations are nil"},
		{"nil submission seam", func() (http.Handler, error) {
			return NewMount(admin, nil, pics, pass, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "submission operations are nil"},
		{"nil picture seam", func() (http.Handler, error) {
			return NewMount(admin, subs, nil, pass, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "picture operations are nil"},
		{"nil app password seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, nil, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "app password operations are nil"},
		{"nil app password admin seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, nil, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "app password admin operations are nil"},
		{"nil volume seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, nil, lists, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "volume operations are nil"},
		{"nil playlist seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, nil, notes, notes, queue, repairs, genres, prefix, verify, log)
		}, "playlist operations are nil"},
		{"nil caller seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, nil, notes, queue, repairs, genres, prefix, verify, log)
		}, "caller operations are nil"},
		{"nil album note seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, nil, queue, repairs, genres, prefix, verify, log)
		}, "album note operations are nil"},
		{"nil queue seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, nil, repairs, genres, prefix, verify, log)
		}, "queue operations are nil"},
		{"nil repair seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, queue, nil, genres, prefix, verify, log)
		}, "repair operations are nil"},
		{"nil genre seam", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, queue, repairs, nil, prefix, verify, log)
		}, "genre operations are nil"},
		{"nil logger", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, queue, repairs, genres, prefix, verify, nil)
		}, "logger is nil"},
		{"the zero prefix", func() (http.Handler, error) {
			return NewMount(admin, subs, pics, pass, pass, vol, lists, notes, notes, queue, repairs, genres, serve.Prefix{}, verify, log)
		}, "zero Prefix"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, err := tt.call()
			if err == nil || h != nil {
				t.Fatalf("NewMount = %v, %v, want a refusal", h, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("NewMount error %q lacks %q", err, tt.want)
			}
		})
	}
}
