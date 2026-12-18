package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// restCredentialParts are the values a test sends as t, s, p, and
// apiKey. Each is distinctive, so a log line holding one is found by a
// plain substring search.
const (
	restToken       = "tokenf00dfeed0bad"        // secret-guard-allow: a fake the test sends
	restSalt        = "saltcafe5a1t"             // secret-guard-allow: a fake the test sends
	restPassword    = "plainPassw0rdSent"        // secret-guard-allow gitleaks:allow: a fake the test sends
	restHexPassword = "6869657870617373776f7264" // secret-guard-allow: a fake the test sends
	restAPIKey      = "apiKeyNeverLogged77"      // secret-guard-allow gitleaks:allow: a fake the test sends
)

var restCredentialParts = []string{restToken, restSalt, restPassword, restHexPassword, restAPIKey}

// TestRestIgnoresTheCookie proves the music API never reads the session
// cookie (#54): with an admin's valid session and no Subsonic credential
// it answers error 10, and with a wrong credential error 40, each answer
// byte-identical to the same request without the cookie. The cookie is
// first shown to open an admin page, so it is one the server honors.
func TestRestIgnoresTheCookie(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	handler := shell.Handler()
	admin := mintServeSession(t, environ, rosterAdminAddress, time.Now())

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, sessionRequest(http.MethodGet, "/dubplate/members", admin, "", ""))
	if page.Code != http.StatusOK {
		t.Fatalf("the admin session opens /dubplate/members with %d, want 200; the fixture proves nothing", page.Code)
	}

	tests := []struct{ name, target, code string }{
		{"no credential", "/dubplate/rest/ping.view?f=json&v=1.16.1&c=test", `"code":10`},
		{"wrong credential", "/dubplate/rest/ping.view?f=json&v=1.16.1&c=test&u=admin&t=0123456789abcdef0123456789abcdef&s=abcdef", `"code":40`},
		{"no credential, xml", "/dubplate/rest/getLicense", `code="10"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			with := httptest.NewRecorder()
			handler.ServeHTTP(with, sessionRequest(http.MethodGet, tt.target, admin, "same-origin", ""))
			without := httptest.NewRecorder()
			handler.ServeHTTP(without, sessionRequest(http.MethodGet, tt.target, "", "same-origin", ""))

			if with.Code != http.StatusOK || !strings.Contains(with.Body.String(), tt.code) || !strings.Contains(with.Body.String(), "failed") {
				t.Errorf("with the admin cookie: %d %s, want a failed envelope with %s", with.Code, with.Body, tt.code)
			}
			if with.Code != without.Code || !bytes.Equal(with.Body.Bytes(), without.Body.Bytes()) {
				t.Errorf("the cookie changes the answer:\nwith    %d %s\nwithout %d %s", with.Code, with.Body, without.Code, without.Body)
			}
			if !headersEqualButDate(with.Header(), without.Header()) {
				t.Errorf("the cookie changes the headers:\nwith    %v\nwithout %v", with.Header(), without.Header())
			}
		})
	}
}

// TestRestServerAddress proves a music app's server address, the public
// URL itself, answers a plain GET below 400 once redirects are followed,
// as Amperfy requires before it signs in.
func TestRestServerAddress(t *testing.T) {
	environ := rosterAPIEnviron(t)
	shell, err := buildServeShell(t, environ)
	if err != nil {
		t.Fatalf("buildServeShell: %v", err)
	}
	srv := httptest.NewServer(shell.Handler())
	t.Cleanup(srv.Close)

	for _, target := range []string{srv.URL + "/dubplate", srv.URL + "/dubplate/", srv.URL + "/dubplate/rest"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", target, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			t.Errorf("GET %s ends at %s with %d, want below 400", target, resp.Request.URL, resp.StatusCode)
		}
	}
}

// TestRestLogsNoCredential proves no line the shell's logger takes holds
// a sent t, s, p, or apiKey, across a request the shell refuses, an
// error 40, an error 44, an error 42, and an ok answer. The refusal and
// the error 40 must each have logged a line, so the search reads a log
// that was written.
func TestRestLogsNoCredential(t *testing.T) {
	environ := rosterAPIEnviron(t)
	var logs bytes.Buffer
	shell, err := buildServeShellWithLogger(t, environ, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatalf("buildServeShellWithLogger: %v", err)
	}
	handler := shell.Handler()
	requests := []struct {
		name, method, target string
		wantCode             int
		wantBody             string
	}{
		// A POST with no Origin and no Sec-Fetch-Site is the shell's refusal.
		{"shell refusal", http.MethodPost, "/dubplate/rest/ping.view?u=member&t=" + restToken + "&s=" + restSalt, http.StatusForbidden, "Forbidden"},
		{"error 40", http.MethodGet, "/dubplate/rest/ping.view?u=member&t=" + restToken + "&s=" + restSalt, http.StatusOK, `code="40"`},
		{"error 44", http.MethodGet, "/dubplate/rest/ping.view?apiKey=" + restAPIKey, http.StatusOK, `code="44"`},
		{"error 42", http.MethodGet, "/dubplate/rest/ping.view?u=member&p=" + restPassword, http.StatusOK, `code="42"`},
		{"error 42, hex", http.MethodGet, "/dubplate/rest/ping.view?u=member&p=enc:" + restHexPassword, http.StatusOK, `code="42"`},
		{"ok", http.MethodGet, "/dubplate/rest/getOpenSubsonicExtensions.view?u=member&t=" + restToken + "&s=" + restSalt + "&apiKey=" + restAPIKey, http.StatusOK, `status="ok"`},
	}
	for _, req := range requests {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(req.method, req.target, nil))
		if rec.Code != req.wantCode || !strings.Contains(rec.Body.String(), req.wantBody) {
			t.Errorf("%s answered %d %s, want %d holding %s", req.name, rec.Code, rec.Body, req.wantCode, req.wantBody)
		}
	}

	log := logs.String()
	for _, want := range []string{"serve: refused request", "subsonic: credential refused"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log holds no %q line:\n%s", want, log)
		}
	}
	for _, part := range restCredentialParts {
		if strings.Contains(log, part) {
			t.Errorf("the log holds the sent value %q:\n%s", part, log)
		}
	}
}
