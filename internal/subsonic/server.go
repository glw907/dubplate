package subsonic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/volume"
)

// RouteName is the subtree the server answers under the owned prefix.
const RouteName = "rest"

// serverType is the envelope's type: the server's name on the wire.
const serverType = "dubplate"

// Config is what a [Server] is built from. Authenticator, Logger, and
// ClientIP must be set; the other fields are what the methods read as
// their tasks land.
type Config struct {
	// Prefix is the owned prefix the shell mounts the server under, as
	// in "/dubplate".
	Prefix string
	// Version is the server's own version, sent as serverVersion.
	Version string
	// PublicURL is the origin members reach the server at, which every
	// share's link is built from. Empty builds a link with no origin.
	PublicURL string

	Store       *store.Handle
	Pictures    Pictures
	LibraryRoot string
	StateDir    string
	// Send mails one message.
	Send func(ctx context.Context, to, subject, body string) error
	Now  func() time.Time
	// ClientIP names the address a request came from.
	ClientIP func(*http.Request) string
	// Meter counts each audio answer against the member's app password.
	// Nil counts nothing.
	Meter *volume.Meter
	// ShareToken derives a share's token from its id under the server's
	// key (record 0093). Nil refuses createShare with error 0, and
	// getShares lists nothing.
	ShareToken func(id.ID) [16]byte

	Authenticator Authenticator
	Logger        *slog.Logger
}

// Server answers every request under <prefix>/rest.
type Server struct {
	cfg       Config
	base      string
	wire      opensubsonic.Server
	endpoints map[string]handler
	media     *mediaLimits
}

// New builds the one Server the process serves.
func New(cfg Config) *Server {
	return &Server{
		cfg:       cfg,
		base:      cfg.Prefix + "/" + RouteName,
		wire:      opensubsonic.Server{Type: serverType, Version: cfg.Version},
		endpoints: endpointTable(),
		media:     newMediaLimits(),
	}
}

// A handler answers one method for a verified member.
type handler func(c *call)

// A call is one request on its way to its answer.
type call struct {
	s      *Server
	w      http.ResponseWriter
	r      *http.Request
	query  url.Values
	format opensubsonic.Format
	method string
	member Member
}

// endpointTable joins the areas' tables. A method two areas both name
// is a wiring mistake, so it panics.
func endpointTable() map[string]handler {
	all := map[string]handler{}
	for _, area := range []map[string]handler{
		systemEndpoints, browseEndpoints, listsEndpoints, searchEndpoints,
		mediaEndpoints, artEndpoints, sharesEndpoints, userEndpoints,
		starsEndpoints, playsEndpoints, playlistsEndpoints, playQueueEndpoints, albumInfoEndpoints,
	} {
		for name, h := range area {
			if _, dup := all[name]; dup {
				panic("subsonic: method " + name + " is in two areas")
			}
			all[name] = h
		}
	}
	return all
}

// ServeHTTP answers a request under <prefix>/rest.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
	switch r.Method {
	case http.MethodOptions:
		h.Set("Access-Control-Allow-Methods", "GET, POST")
		h.Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		h.Set("Allow", "GET, HEAD, POST, OPTIONS")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()
	c := &call{s: s, w: w, r: r, query: q, format: formatOf(q), method: s.methodName(r.URL.Path)}
	if c.method == extensionsMethod {
		getOpenSubsonicExtensions(c)
		return
	}
	if !s.authenticate(c) {
		return
	}
	handle, ok := s.endpoints[c.method]
	if !ok {
		c.fail(opensubsonic.CodeGeneric, "dubplate has no method named "+quoted(c.method)+".")
		return
	}
	handle(c)
}

// formatOf is the format q asks for: JSON for f=json, and XML for any
// other f, jsonp included.
func formatOf(q url.Values) opensubsonic.Format {
	if q.Get("f") == string(opensubsonic.JSON) {
		return opensubsonic.JSON
	}
	return opensubsonic.XML
}

// methodName cuts the method's name from path, dropping a ".view"
// suffix. The bare subtree names no method.
func (s *Server) methodName(path string) string {
	name, ok := strings.CutPrefix(path, s.base+"/")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(name, ".view")
}

// authenticate reads c's credential and checks it, answering the
// refusal itself and reporting false when there is one.
func (s *Server) authenticate(c *call) bool {
	cred, f := parseCredential(c.query)
	if f != nil {
		c.fail(f.code, f.message)
		return false
	}
	m, err := s.cfg.Authenticator.Authenticate(c.r.Context(), cred)
	if err == nil {
		c.member = m
		return true
	}
	code, message := opensubsonic.CodeWrongCredentials, "Wrong username or password."
	switch {
	case errors.Is(err, ErrInvalidAPIKey):
		code, message = opensubsonic.CodeInvalidAPIKey, "Invalid API key."
	case !errors.Is(err, ErrWrongCredentials):
		s.cfg.Logger.Error("subsonic: credential check failed", "method", c.method, "error", err)
		c.fail(opensubsonic.CodeGeneric, "The server could not check the credential.")
		return false
	}
	// No part of the credential reaches a log as sent: the username is
	// hashed, since a password pasted into its field arrives as one.
	s.cfg.Logger.Info("subsonic: credential refused",
		"method", bounded(c.method), "code", int(code), "username_sha256", usernameHash(cred.Username), "client_ip", s.cfg.ClientIP(c.r))
	c.fail(code, message)
	return false
}

// usernameHash is the first 12 hex characters of username's SHA-256,
// which an operator can match against a username they already know. It is
// empty for a credential that carried no username.
func usernameHash(username string) string {
	if username == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(username))
	return hex.EncodeToString(sum[:6])
}

// reply answers c with an ok envelope carrying p.
func (c *call) reply(p opensubsonic.Payload) {
	body, err := c.s.wire.EncodeOK(c.format, p)
	if err != nil {
		c.s.cfg.Logger.Error("subsonic: encode an answer", "method", c.method, "error", err)
		c.fail(opensubsonic.CodeGeneric, "The server could not encode its answer.")
		return
	}
	c.write(body)
}

// fail answers c with a failed envelope.
func (c *call) fail(code opensubsonic.Code, message string) {
	body, err := c.s.wire.EncodeError(c.format, code, message)
	if err != nil {
		c.s.cfg.Logger.Error("subsonic: encode an error", "method", c.method, "error", err)
		http.Error(c.w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	c.write(body)
}

func (c *call) write(body []byte) {
	c.w.Header().Set("Content-Type", c.format.ContentType())
	if _, err := c.w.Write(body); err != nil {
		c.s.cfg.Logger.Debug("subsonic: write an answer", "method", c.method, "error", err)
	}
}

// quoted bounds a method name taken from the request before it is
// echoed in a message.
func quoted(name string) string {
	return `"` + bounded(name) + `"`
}

// maxEchoed bounds a request's string before a message or a log line
// carries it, so no caller can fill the log with one request.
const maxEchoed = 64

// bounded cuts s to [maxEchoed] runes, marking a cut with "...".
func bounded(s string) string {
	if r := []rune(s); len(r) > maxEchoed {
		return string(r[:maxEchoed]) + "..."
	}
	return s
}
