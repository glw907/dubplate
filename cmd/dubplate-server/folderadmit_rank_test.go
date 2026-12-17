package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

// laneMemberRelease is the release a member's probe looks up again and
// again in the lane test. Every other request the stand-in sees is the
// run's.
const laneMemberRelease = "eeeeeeee-5555-4eee-8eee-eeeeeeeeeeee"

// laneRunReleases are the releases a search for the run's album finds,
// so its probe sends one search and three lookups.
var laneRunReleases = []string{folderReleaseA, folderReleaseB, folderReleaseW}

// laneStandIn is a MusicBrainz stand-in that records whose each request
// is, in the order the requests arrive: M for the member's lookup and R
// for any of the run's.
type laneStandIn struct {
	srv *httptest.Server

	mu     sync.Mutex
	served []string
}

func newLaneStandIn(t *testing.T) *laneStandIn {
	t.Helper()
	bodies := map[string]string{
		laneMemberRelease: releaseBody(laneMemberRelease, "Member Album", "Ten", "Eleven"),
		folderReleaseA:    releaseBody(folderReleaseA, "First Album", "One", "Two"),
		folderReleaseB:    releaseBody(folderReleaseB, "Second Album", "Three", "Four"),
		folderReleaseW:    releaseBody(folderReleaseW, "Weak Album", "Five", "Six"),
	}
	m := &laneStandIn{}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release := strings.TrimPrefix(r.URL.Path, "/ws/2/release/")
		who := "R"
		if release == laneMemberRelease {
			who = "M"
		}
		m.mu.Lock()
		m.served = append(m.served, who)
		m.mu.Unlock()
		if r.URL.Path == "/ws/2/release" {
			ids := make([]string, len(laneRunReleases))
			for i, s := range laneRunReleases {
				ids[i] = fmt.Sprintf(`{"id": %q}`, s)
			}
			_, _ = fmt.Fprintf(w, `{"releases": [%s]}`, strings.Join(ids, ", "))
			return
		}
		body, ok := bodies[release]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(m.srv.Close)
	return m
}

// afterFirstRun is the n requests served after the run's first, or fewer
// when that many have not arrived.
func (m *laneStandIn) afterFirstRun(n int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, who := range m.served {
		if who == "R" {
			return m.served[i+1 : min(len(m.served), i+1+n)]
		}
	}
	return nil
}

// startLaneServer starts intake for environ as startFolderServer does,
// probing through a client of the stand-in paced at interval, and
// returns that client for the member's probe to share.
func startLaneServer(t *testing.T, environ []string, mb *laneStandIn, interval time.Duration) *musicbrainz.Client {
	t.Helper()
	ctx := t.Context()
	reg := productionRegistry()
	cfg, err := config.Load(environ, reg)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	h, err := openServeStore(ctx, environ, reg, cfg, discardTestLogger())
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	if err := applySettingsSeed(ctx, h, reg, environ, discardTestLogger()); err != nil {
		t.Fatal(err)
	}
	insertFolderMembers(t, h)
	allowlist, err := intake.Allowlist(environ)
	if err != nil {
		t.Fatal(err)
	}
	table, err := unidecodetest.TableFromCachedWheel()
	if err != nil {
		t.Fatal(err)
	}
	tun := matcher.DefaultTunables()
	tun.Quiet = true
	tun.Transliterate = table.Lookup
	client, err := musicbrainz.NewClient(musicbrainz.ClientConfig{BaseURL: mb.srv.URL, UserAgent: serverAgent,
		Now: time.Now, Interval: interval})
	if err != nil {
		t.Fatal(err)
	}
	send := func(context.Context, string, string, string) error { return nil }
	in, err := newIntake(ctx, h, cfg, settings.NewAccessor(h, reg), allowlist, member.NewRoster(h, nil, nil, nil), send,
		intake.Probe{Client: client, Tunables: tun, Deadline: 30 * time.Second}, nil, discardTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Start(ctx); err != nil {
		t.Fatalf("start intake: %v", err)
	}
	t.Cleanup(func() {
		if err := in.Close(); err != nil {
			t.Error(err)
		}
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

// TestFolderAdmitYieldsTheLane runs folder-admit over one album with no
// release id beside a member's probe that always has a request waiting,
// both through the server's one client. The run's probe takes the
// background lane (record 0079), so from its first request on the
// stand-in serves four of the member's requests to each of the run's.
// Fixture state: three member callers that never stop, and a run album
// whose search finds three releases, so its probe sends four requests.
//
// Mutation: the probe leaves a run's context unmarked (the run's
// requests take foreground turns beside the member's).
func TestFolderAdmitYieldsTheLane(t *testing.T) {
	environ := folderEnviron(t)
	mb := newLaneStandIn(t)
	client := startLaneServer(t, environ, mb, 50*time.Millisecond)
	folder := t.TempDir()
	writeAlbum(t, folder, weakAlbum)

	ctx, stop := context.WithCancel(t.Context())
	var callers sync.WaitGroup
	tun := matcher.DefaultTunables()
	for range 3 {
		callers.Go(func() {
			for ctx.Err() == nil {
				if _, _, err := client.AlbumForID(ctx, laneMemberRelease, tun); err != nil && !errors.Is(err, context.Canceled) {
					t.Errorf("the member's lookup: %v", err)
					return
				}
			}
		})
	}
	defer func() { stop(); callers.Wait() }()

	if _, errOut, code := runFolderAdmitCmd(t, environ, "--member", folderMember, folder); code != 0 {
		t.Fatalf("run: exit %d, stderr %q", code, errOut)
	}
	want := "M M M M R M M M M R"
	if got := strings.Join(mb.afterFirstRun(10), " "); got != want {
		t.Errorf("served after the run's first request: %q, want %q", got, want)
	}
}
