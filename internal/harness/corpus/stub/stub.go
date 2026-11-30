// Package stub replays a [cassette.Case]'s captured MusicBrainz
// responses over a real loopback HTTP server, so pinned beets can point
// its musicbrainz.host at a fixed, offline fixture set instead of the
// live API. A request the case's log does not cover gets a 404 and is
// recorded, never silently made up.
package stub

import (
	"fmt"
	"net"
	"net/http"
	"slices"
	"sync"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// key identifies one logged request the way the incoming HTTP request is
// matched against it: method plus the canonical path+query form.
type key struct {
	method    string
	pathQuery string
}

func newKey(method, pathQuery string) key {
	return key{method: method, pathQuery: pathQuery}
}

// Server replays one [cassette.Case] over HTTP on an ephemeral loopback
// port. Close it when done; it does not stop itself.
type Server struct {
	listener  net.Listener
	srv       *http.Server
	responses map[key][]byte
	requests  []cassette.Request // the case's log, in order, for [Server.Unused]

	mu     sync.Mutex
	misses []cassette.Miss
	hits   map[key]bool
}

// New reads c's referenced response files from dir (the case's own
// directory, the same one [cassette.LoadCase] was given) and starts
// serving them on 127.0.0.1 at an OS-assigned port.
func New(c *cassette.Case, dir string) (*Server, error) {
	responses := make(map[key][]byte, len(c.Requests))
	for _, req := range c.Requests {
		body, err := cassette.ReadResponse(dir, req.Response)
		if err != nil {
			return nil, fmt.Errorf("stub: %w", err)
		}
		responses[newKey(req.Method, req.PathQuery)] = body
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("stub: listen: %w", err)
	}

	s := &Server{
		listener:  ln,
		responses: responses,
		requests:  slices.Clone(c.Requests),
		hits:      make(map[key]bool, len(c.Requests)),
	}
	s.srv = &http.Server{Handler: http.HandlerFunc(s.serve)}
	go func() {
		// http.Server.Serve returns ErrServerClosed once Close stops the
		// listener; that is the expected exit, not a failure to report.
		_ = s.srv.Serve(ln)
	}()
	return s, nil
}

// serve replays the response filed under the request's canonical
// path+query, or records a [cassette.Miss] and answers 404 if the log
// lacks it.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	pathQuery := cassette.CanonicalizePathQuery(r.URL.EscapedPath() + "?" + r.URL.RawQuery)
	k := newKey(r.Method, pathQuery)

	if body, ok := s.responses[k]; ok {
		s.recordHit(k)
		writeResponse(w, body)
		return
	}
	s.recordMiss(r.Method, pathQuery)
	w.WriteHeader(http.StatusNotFound)
}

func writeResponse(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(body) //nolint:errcheck // best-effort write to a replay stub; the client sees a truncated body either way
}

func (s *Server) recordMiss(method, pathQuery string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.misses = append(s.misses, cassette.Miss{Method: method, PathQuery: pathQuery})
}

func (s *Server) recordHit(k key) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits[k] = true
}

// Misses returns every unmatched request the server has received so
// far, in the order it received them.
func (s *Server) Misses() []cassette.Miss {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.misses)
}

// Unused returns the logged requests the server never received, in log
// order. Where [Server.Misses] reports requests the case never logged,
// Unused reports logged requests that never arrived, so it catches a
// client that issues fewer requests than the log records.
func (s *Server) Unused() []cassette.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var unused []cassette.Request
	for _, req := range s.requests {
		if !s.hits[newKey(req.Method, req.PathQuery)] {
			unused = append(unused, req)
		}
	}
	return unused
}

// Addr returns the server's host:port, suitable for a beets
// musicbrainz.host override.
func (s *Server) Addr() string {
	return s.listener.Addr().String()
}

// Close shuts the server down and releases its port.
func (s *Server) Close() error {
	return s.srv.Close()
}
