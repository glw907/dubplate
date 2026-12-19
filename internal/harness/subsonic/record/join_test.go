package record

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// joinRun is a session recorded from happySpec by two canned oracles, and
// a third canned server ready to join it.
type joinRun struct {
	dir, spec, committed string
	joiner               *cannedOracle
	started              *bool
}

func newJoinRun(t *testing.T) *joinRun {
	t.Helper()
	r := newRecordRun(t, happySpec, nd(), gonic())
	if err := Run(t.Context(), r.cfg); err != nil {
		t.Fatalf("record the committed session: %v", err)
	}
	return &joinRun{
		dir: t.TempDir(), spec: r.cfg.Spec, committed: r.out,
		joiner:  newCannedOracle(t, cannedOptions{prefix: "dp-", version: "dp-1"}),
		started: new(bool),
	}
}

// config returns a join of the canned joiner, started as n servers.
func (j *joinRun) config(n int) JoinConfig {
	return JoinConfig{
		Spec:        j.spec,
		Session:     j.committed,
		Out:         filepath.Join(j.dir, "joined"),
		Collections: []fixture.Collection{{Name: "music", Manifest: fixtureManifest("manifest.json")}},
		Start: func(context.Context, []fixture.BuiltCollection) ([]Server, func(), error) {
			*j.started = true
			client := &opensubsonic.Client{BaseURL: j.joiner.URL, User: "m", Password: "pw", ClientName: "t"}
			return slices.Repeat([]Server{{Name: "dubplate", Client: client}}, n), func() {}, nil
		},
		Unanswered: []string{"folder:"},
	}
}

// TestJoin proves a join adds one server's answers to a copy of a
// recorded session and leaves the recorded session as it was. Fixture
// state: populated, a happySpec session of navidrome and gonic, whose
// three getMusicDirectory requests name folder: references the joiner
// does not serve.
func TestJoin(t *testing.T) {
	j := newJoinRun(t)
	before := readDir(t, j.committed)
	cfg := j.config(1)
	if err := Join(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if after := readDir(t, j.committed); !maps.EqualFunc(before, after, bytes.Equal) {
		t.Error("the join changed the recorded session")
	}
	s, err := session.Load(cfg.Out)
	if err != nil {
		t.Fatalf("load the joined session: %v", err)
	}
	src := s.Sources["dubplate"]
	if src.ServerVersion != "dp-1" || src.ImageDigest != "" || src.LibraryDigest != s.Sources["navidrome"].LibraryDigest {
		t.Errorf("dubplate source = %+v", src)
	}
	var answered int
	for i, req := range s.Requests {
		has := slices.ContainsFunc(req.Responses, func(r session.Response) bool { return r.Source == "dubplate" })
		folder := req.Endpoint == "getMusicDirectory"
		if has == folder {
			t.Errorf("request %d (%s): dubplate answered %v", i+1, req.Key(), has)
		}
		if has {
			answered++
		}
	}
	if answered != 10 {
		t.Errorf("dubplate answered %d requests, want the 10 that name no folder", answered)
	}
	for _, ask := range j.joiner.asked() {
		if strings.HasPrefix(ask, "getMusicDirectory|") {
			t.Errorf("the joiner was asked %q", ask)
		}
	}
	if got := s.Resolutions["album:Delta Duo/Greatest Hits"]["dubplate"]; got != "dp-al3" {
		t.Errorf("dubplate's resolution of Delta Duo's album = %q, want dp-al3", got)
	}
	if _, ok := s.Resolutions["folder:Alpha Artist"]["dubplate"]; ok {
		t.Error("dubplate resolved a folder reference it was never asked")
	}
}

// TestJoinRefusals proves each refusal writes nothing, and that the ones
// a check can find before a server starts start none. Fixture state: the
// same recorded session as TestJoin, under each changed join.
func TestJoinRefusals(t *testing.T) {
	tests := []struct {
		name    string
		edit    func(t *testing.T, j *joinRun, cfg *JoinConfig)
		want    error
		started bool
	}{
		{
			name: "a spec request the session lacks",
			edit: func(t *testing.T, j *joinRun, cfg *JoinConfig) {
				cfg.Spec = filepath.Join(j.dir, "longer.json")
				spec := strings.Replace(happySpec, `{"endpoint":"ping","format":"xml"}`,
					`{"endpoint":"ping","format":"xml"},{"endpoint":"getGenres","format":"json"}`, 1)
				if err := os.WriteFile(cfg.Spec, []byte(spec), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			want: errSpecMismatch,
		},
		{
			name: "another library",
			edit: func(_ *testing.T, _ *joinRun, cfg *JoinConfig) {
				cfg.Collections = []fixture.Collection{{Name: "music", Manifest: fixtureManifest("collection-a.json")}}
			},
			want: errLibraryMismatch,
		},
		{
			name: "two servers",
			edit: func(_ *testing.T, j *joinRun, cfg *JoinConfig) {
				*cfg = j.config(2)
			},
			want: errNotOne, started: true,
		},
		{
			name: "an output directory in use",
			edit: func(t *testing.T, _ *joinRun, cfg *JoinConfig) {
				if err := os.MkdirAll(cfg.Out, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(cfg.Out, "x"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
			want: errOutExists,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j := newJoinRun(t)
			cfg := j.config(1)
			tt.edit(t, j, &cfg)
			if err := Join(t.Context(), cfg); !errors.Is(err, tt.want) {
				t.Fatalf("Join = %v, want %v", err, tt.want)
			}
			if *j.started != tt.started {
				t.Errorf("server started = %v, want %v", *j.started, tt.started)
			}
			if _, err := os.Stat(filepath.Join(cfg.Out, "session.json")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a refused join wrote a session: %v", err)
			}
		})
	}
}

// readDir returns every file in dir by name.
func readDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = b
	}
	return files
}
