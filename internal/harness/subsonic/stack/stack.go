// Package stack runs the pinned Navidrome and gonic oracle images under
// podman against the fixture library, so a session records what each
// oracle answers for the same files.
//
// Configuration comes from Navidrome's documentation
// (https://www.navidrome.org/docs/usage/configuration/options/) and
// gonic's README. Telemetry and every metadata agent are off, so an
// oracle's answers never depend on the network. Each container publishes
// to a loopback port podman assigns, and every container carries a
// run-unique name and label, so an orphan left by a killed process can be
// found with podman ps --filter label=dubplate-harness-run.
//
// Navidrome serves its first collection from the library it creates
// itself, and that library keeps the name Music Library, so nothing may
// resolve a folder by name. Every later library comes from a POST to
// /auth/login for a token, then a POST to /api/library carrying that token
// in the X-ND-Authorization header.
//
// gonic cannot serve under a sub-path on its own: GONIC_PROXY_PREFIX only
// suits a proxy that strips the prefix, so the stack always serves each
// oracle at its root.
package stack

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/opensubsonic"
)

// errNoPodman marks a workstation without a podman executable.
var errNoPodman = errors.New("podman not found in PATH")

// The podman executable, the bound on each oracle's wait for a finished
// scan, and the interval between readiness probes. Tests swap them.
var (
	podmanName   = "podman"
	readyTimeout = time.Minute
	pollInterval = 500 * time.Millisecond
)

// Config describes one stack run.
type Config struct {
	// Collections is the ordered list of libraries the oracles serve. A
	// single collection mounts at /music; a longer list mounts each at
	// /collections/<name>. Navidrome's first collection is its
	// MusicFolder.
	Collections []Collection
	// DigestFile is the committed file naming the pinned images.
	DigestFile string
}

// total returns the track count a finished scan must report.
func (c Config) total() int {
	n := 0
	for _, col := range c.Collections {
		n += col.Tracks
	}
	return n
}

// mount returns where the oracles see col.
func (c Config) mount(col Collection) string {
	if len(c.Collections) == 1 {
		return "/music"
	}
	return "/collections/" + col.Name
}

// Oracle is one running server.
type Oracle struct {
	Name     string
	BaseURL  string
	User     string
	Password string

	image     string // the pinned reference the container was started from
	container string
}

// Client returns a client for o whose requests are each bounded by timeout.
func (o Oracle) Client(timeout time.Duration) *opensubsonic.Client {
	return &opensubsonic.Client{
		BaseURL: o.BaseURL, User: o.User, Password: o.Password,
		ClientName: "dubplate-harness", HTTP: &http.Client{Timeout: timeout},
	}
}

// Stack is the running pair.
type Stack struct {
	// Oracles holds one running server per oracle spec, in spec order.
	Oracles []Oracle

	podman string
	secret string
}

// spec is how one oracle image is run.
type spec struct {
	name       string
	ref        string
	port       int
	user       string
	password   string
	env        []string
	secretName string // set from the process environment, never argv
	tmpfs      []string
	// restLibraries marks an oracle that takes every collection past the
	// first through its REST API once it is up.
	restLibraries bool
}

// oracle returns the Oracle sp starts in run runID, before its port is known.
func (sp spec) oracle(runID string) Oracle {
	return Oracle{
		Name: sp.name, User: sp.user, Password: sp.password,
		image: sp.ref, container: "dubplate-oracle-" + runID + "-" + sp.name,
	}
}

// oracleSpecs returns Navidrome's spec, then gonic's. Navidrome serves the
// first collection as its music folder; gonic takes every collection as an
// alias list once there is more than one.
func oracleSpecs(cfg Config, pins digestFile, secret string) []spec {
	first := cfg.mount(cfg.Collections[0])
	gonicPath := first
	if len(cfg.Collections) > 1 {
		var aliases []string
		for _, col := range cfg.Collections {
			aliases = append(aliases, col.Name+"->"+cfg.mount(col))
		}
		gonicPath = strings.Join(aliases, ",")
	}
	return []spec{
		{
			name: "navidrome", ref: pins.Navidrome, port: 4533,
			user: "admin", password: secret,
			env: []string{
				"ND_MUSICFOLDER=" + first,
				"ND_ENABLEINSIGHTSCOLLECTOR=false",
				"ND_DEEZER_ENABLED=false",
				"ND_LASTFM_ENABLED=false",
				"ND_LISTENBRAINZ_ENABLED=false",
				"ND_SCANNER_SCANONSTARTUP=true",
			},
			secretName:    "ND_DEVAUTOCREATEADMINPASSWORD",
			restLibraries: true,
		},
		{
			name: "gonic", ref: pins.Gonic, port: 4747,
			user: "admin", password: "admin",
			env: []string{
				"GONIC_MUSIC_PATH=" + gonicPath,
				"GONIC_LISTEN_ADDR=0.0.0.0:4747",
				"GONIC_SCAN_AT_START_ENABLED=true",
				"GONIC_MULTI_VALUE_ARTIST=multi",
				"GONIC_MULTI_VALUE_ALBUM_ARTIST=multi",
			},
			tmpfs: []string{"/data", "/cache", "/podcasts", "/playlists"},
		},
	}
}

// Start runs both oracles and returns once each lists one music folder per
// collection and has finished scanning every collection's tracks. On any
// failure it removes whatever it started before returning.
func Start(ctx context.Context, cfg Config) (*Stack, error) {
	if err := checkCollections(cfg.Collections); err != nil {
		return nil, err
	}
	pins, err := loadDigests(cfg.DigestFile)
	if err != nil {
		return nil, err
	}
	bin, err := exec.LookPath(podmanName)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoPodman, err)
	}
	runID, err := randomHex(6)
	if err != nil {
		return nil, err
	}
	secret, err := randomHex(12)
	if err != nil {
		return nil, err
	}
	s := &Stack{podman: bin, secret: secret}

	specs := oracleSpecs(cfg, pins, secret)
	for i, sp := range specs {
		// The oracle joins s before its container runs, so a partial
		// start still tears down.
		s.Oracles = append(s.Oracles, sp.oracle(runID))
		base, err := s.run(ctx, cfg, sp, s.Oracles[i], runID)
		if err != nil {
			s.Close(ctx)
			return nil, fmt.Errorf("start %s: %w", sp.name, err)
		}
		s.Oracles[i].BaseURL = base
	}

	for i, sp := range specs {
		if !sp.restLibraries || len(cfg.Collections) == 1 {
			continue
		}
		o := s.Oracles[i]
		if err := s.addLibraries(ctx, cfg, o); err != nil {
			err = fmt.Errorf("%s: %w%s", o.Name, err, s.logTail(ctx, o.container))
			s.Close(ctx)
			return nil, err
		}
	}

	var errs []error
	for _, o := range s.Oracles {
		if err := waitReady(ctx, cfg, o); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w%s", o.Name, err, s.logTail(ctx, o.container)))
		}
	}
	if err := errors.Join(errs...); err != nil {
		s.Close(ctx)
		return nil, err
	}
	return s, nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}
