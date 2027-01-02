package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
)

// VerifyConfig is what [RequireAdmin], [RequireMember], and
// [VerifyRequest] need. Every field but NotFound is required.
type VerifyConfig struct {
	Verifier Verifier

	// ClientIP returns the client address under the shell's
	// trusted-proxy policy.
	ClientIP func(r *http.Request) string

	Now func() time.Time

	Logger *slog.Logger

	// NotFound answers each request [RequireAdmin] refuses. Nil answers
	// with [http.NotFound].
	NotFound http.Handler
}

// RequireAdmin admits a request to next only when its session verifies
// as an identity holding the admin flag. Every other request gets
// exactly what cfg.NotFound answers, with no cookie, so a gated path
// tells a non-admin nothing an unregistered path would not when the
// shell answers an unregistered path with the same handler.
//
// The session is refreshed only when Sec-Fetch-Site is exactly
// same-origin: the shell's cross-origin check admits every GET, so
// being reached says nothing about where a GET came from. The refreshed
// cookie is set only after the admin check, so a non-admin's 404
// carries no Set-Cookie.
func RequireAdmin(cfg VerifyConfig, next http.Handler) http.Handler {
	notFound := cfg.NotFound
	if notFound == nil {
		notFound = http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := cfg.check(r)
		if c.reason == "" && !c.v.Admin {
			c.reason, c.level = "not an admin", slog.LevelInfo
		}
		if c.reason != "" {
			cfg.Logger.Log(r.Context(), c.level, "admin gate refused", "reason", c.reason, "client_ip", cfg.ClientIP(r))
			notFound.ServeHTTP(w, r)
			return
		}
		c.setRefreshed(w)
		next.ServeHTTP(w, r)
	})
}

// RequireMember admits a request to next when its session verifies as
// any member, refreshing the session under the same same-origin rule as
// [RequireAdmin]. A request with no valid session answers 303 See Other
// to signIn with no cookie: a member page's existence says nothing the
// public sign-in page does not. A server failure answers 500, since a
// member whose roster read failed is not signed out.
func RequireMember(cfg VerifyConfig, signIn string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := VerifyRequest(cfg, w, r)
		switch {
		case errors.Is(err, ops.CodeUnauthenticated):
			// The same URL answers a member 200, so no cache may keep
			// the redirect for anyone.
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, signIn, http.StatusSeeOther)
			return
		case err != nil:
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// VerifyRequest verifies the session r carries, for a caller that admits
// every signed-in member, and returns the verified identity. It
// refreshes the session and sets its cookie on w under the same
// same-origin rule as [RequireAdmin].
//
// A request with no valid session is refused with an error wrapping
// [ops.CodeUnauthenticated] and logged at Info. Any other failure, a
// roster lookup or a setting read, is the server failing: it is returned
// without that code, so no caller reports it as a signed-out visitor,
// and logged at Error. No log record carries an error's text, which may
// quote an address.
func VerifyRequest(cfg VerifyConfig, w http.ResponseWriter, r *http.Request) (VerifiedIdentity, error) {
	c := cfg.check(r)
	if c.reason != "" {
		message := "session check refused"
		if c.level >= slog.LevelError {
			message = "session check failed"
		}
		cfg.Logger.Log(r.Context(), c.level, message, "reason", c.reason, "client_ip", cfg.ClientIP(r))
		if c.level >= slog.LevelError {
			return VerifiedIdentity{}, fmt.Errorf("verify request: %w", c.err)
		}
		return VerifiedIdentity{}, fmt.Errorf("%w: %s", ops.CodeUnauthenticated, c.reason)
	}
	c.setRefreshed(w)
	return c.v, nil
}

// A gateCheck is one request's session verified at now. reason is empty
// for a verified login and otherwise names the refusal to log at level.
type gateCheck struct {
	v      VerifiedIdentity
	now    time.Time
	reason string
	level  slog.Level
	err    error
}

// check sets no cookie, so each gate decides whether the refreshed one
// reaches the response.
func (cfg VerifyConfig) check(r *http.Request) gateCheck {
	c := gateCheck{now: cfg.Now(), level: slog.LevelInfo}
	sameOrigin := r.Header.Get("Sec-Fetch-Site") == "same-origin"
	c.v, c.err = cfg.Verifier.VerifyIdentity(r, c.now, sameOrigin)
	switch {
	case c.err != nil:
		c.reason, c.level = gateRefusalReason(c.err)
	case !c.v.Identity.Valid():
		c.reason = "identity is not a verified login"
	}
	return c
}

func (c gateCheck) setRefreshed(w http.ResponseWriter) {
	if c.v.RefreshedValue != "" {
		http.SetCookie(w, sessionCookie(c.v.RefreshedValue, c.now, c.v.Session.ExpiresAt))
	}
}

// gateRefusals are the causes the gate's log names. A verifier error's
// text is never logged, since a failed read's text may carry anything.
var gateRefusals = []error{
	http.ErrNoCookie,
	errSessionMalformed,
	errSessionMAC,
	errSessionCapReached,
	errSessionExpired,
	errSessionRevoked,
	errSessionSignedOut,
	member.ErrMemberNotFound,
}

// gateRefusalReason names err by the first of gateRefusals it wraps, at
// Info. Any other error is the server failing, named at Error.
func gateRefusalReason(err error) (string, slog.Level) {
	if errors.Is(err, errSettingUnreadable) {
		return settingFailureReason(err), slog.LevelError
	}
	for _, known := range gateRefusals {
		if errors.Is(err, known) {
			return known.Error(), slog.LevelInfo
		}
	}
	return "roster lookup failed", slog.LevelError
}
