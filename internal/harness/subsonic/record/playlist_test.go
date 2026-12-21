package record

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// playlistOracle mints a playlist id for each createPlaylist that names
// one, prefix then a count, and answers every other request with an empty
// ok. It records each request's query as the server read it.
type playlistOracle struct {
	URL string

	mu      sync.Mutex
	queries []string
}

func newPlaylistOracle(t *testing.T, prefix, version string) *playlistOracle {
	t.Helper()
	o := &playlistOracle{}
	minted := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		endpoint := strings.TrimPrefix(r.URL.Path, "/rest/")
		q := r.URL.Query()
		for _, name := range []string{"u", "p", "t", "s", "c", "v", "f"} {
			q.Del(name)
		}
		o.mu.Lock()
		o.queries = append(o.queries, endpoint+"?"+q.Encode())
		payload := ""
		if name := q.Get("name"); endpoint == "createPlaylist" && name != "" {
			minted++
			payload = fmt.Sprintf(`,"playlist":{"id":"%spl%d","name":%q,"songCount":0}`, prefix, minted, name)
		}
		o.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","serverVersion":%q%s}}`, version, payload)
	}))
	t.Cleanup(srv.Close)
	o.URL = srv.URL
	return o
}

func (o *playlistOracle) asked() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.queries)
}

// playlistRun records spec against two playlist oracles, one per prefix.
func playlistRun(t *testing.T, spec string) (out string, nd, gon *playlistOracle, err error) {
	t.Helper()
	dir := t.TempDir()
	specPath := filepath.Join(dir, "spec.json")
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	nd = newPlaylistOracle(t, "nd-", cannedNavidromeVersion)
	gon = newPlaylistOracle(t, "g-", cannedGonicVersion)
	out = filepath.Join(dir, "session")
	mk := func(name, url, digest string) Server {
		return Server{
			Name:        name,
			Client:      &opensubsonic.Client{BaseURL: url, User: "admin", Password: "pw", ClientName: "t"},
			ImageDigest: digest,
		}
	}
	err = Run(t.Context(), Config{
		Spec:        specPath,
		Out:         out,
		Collections: []fixture.Collection{{Name: "music", Manifest: fixtureManifest("manifest.json")}},
		Start: func(context.Context, []fixture.BuiltCollection) ([]Server, func(), error) {
			return []Server{mk("navidrome", nd.URL, pinnedNavidrome), mk("gonic", gon.URL, pinnedGonic)}, func() {}, nil
		},
	})
	return out, nd, gon, err
}

func TestPlaylistReference(t *testing.T) {
	t.Run("resolves to each source's own id for the playlist the answer named", func(t *testing.T) {
		// Two playlists are created, so a reference that took the first
		// answer, or any answer whatever its name, resolves to pl1.
		spec := `{"requests":[
 {"endpoint":"createPlaylist","format":"json","params":{"name":"Scratch list"}},
 {"endpoint":"createPlaylist","format":"json","params":{"name":"Probe list"}},
 {"endpoint":"getPlaylist","format":"json","params":{"id":"playlist:Probe list"}},
 {"endpoint":"updatePlaylist","format":"json","params":{"comment":"later","playlistId":"playlist:Probe list"}},
 {"endpoint":"deletePlaylist","format":"json","params":{"id":"playlist:Scratch list"}}
]}`
		out, nd, gon, err := playlistRun(t, spec)
		if err != nil {
			t.Fatal(err)
		}
		s, err := session.Load(out)
		if err != nil {
			t.Fatalf("load recorded session: %v", err)
		}
		want := map[string]map[string]string{
			"playlist:Probe list":   {"navidrome": "nd-pl2", "gonic": "g-pl2"},
			"playlist:Scratch list": {"navidrome": "nd-pl1", "gonic": "g-pl1"},
		}
		for key, bySource := range want {
			for src, id := range bySource {
				if got := s.Resolutions[key][src]; got != id {
					t.Errorf("resolution %q on %s = %q, want %q", key, src, got, id)
				}
			}
		}
		for _, c := range []struct {
			o      *playlistOracle
			prefix string
		}{{nd, "nd-"}, {gon, "g-"}} {
			asks := c.o.asked()
			for _, q := range []string{
				"getPlaylist?id=" + c.prefix + "pl2",
				"updatePlaylist?comment=later&playlistId=" + c.prefix + "pl2",
				"deletePlaylist?id=" + c.prefix + "pl1",
			} {
				if !slices.Contains(asks, q) {
					t.Errorf("%s oracle never asked %q; asked %q", c.prefix, q, asks)
				}
			}
		}
	})

	t.Run("a name no earlier createPlaylist answered is unreachable", func(t *testing.T) {
		spec := `{"requests":[
 {"endpoint":"createPlaylist","format":"json","params":{"name":"Scratch list"}},
 {"endpoint":"getPlaylist","format":"json","params":{"id":"playlist:Probe list"}}
]}`
		_, _, _, err := playlistRun(t, spec)
		if !errors.Is(err, errUnreachable) || !strings.Contains(err.Error(), "playlist:Probe list") {
			t.Fatalf("err = %v, want %v naming the reference", err, errUnreachable)
		}
	})

	t.Run("a reference before the createPlaylist that names it is unreachable", func(t *testing.T) {
		spec := `{"requests":[
 {"endpoint":"getPlaylist","format":"json","params":{"id":"playlist:Probe list"}},
 {"endpoint":"createPlaylist","format":"json","params":{"name":"Probe list"}}
]}`
		if _, _, _, err := playlistRun(t, spec); !errors.Is(err, errUnreachable) {
			t.Fatalf("err = %v, want %v", err, errUnreachable)
		}
	})
}

func TestRecordRepeatedParameter(t *testing.T) {
	t.Run("every value is sent and the session stores them sorted", func(t *testing.T) {
		spec := `{"requests":[
 {"endpoint":"scrobble","format":"json","params":{"id":["c","a","b"],"submission":"true"}}
]}`
		out, nd, gon, err := playlistRun(t, spec)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range []*playlistOracle{nd, gon} {
			if got, want := o.asked(), []string{"scrobble?id=a&id=b&id=c&submission=true"}; !slices.Equal(got, want) {
				t.Errorf("asked %q, want %q", got, want)
			}
		}
		s, err := session.Load(out)
		if err != nil {
			t.Fatal(err)
		}
		want := []session.Param{{Name: "id", Value: "a"}, {Name: "id", Value: "b"}, {Name: "id", Value: "c"}, {Name: "submission", Value: "true"}}
		if got := s.Requests[0].Params; !slices.Equal(got, want) {
			t.Errorf("stored params = %v, want %v", got, want)
		}
	})

	for _, c := range []struct{ name, params string }{
		{"an empty list", `{"id":[]}`},
		{"a number", `{"id":7}`},
	} {
		t.Run("refuses "+c.name, func(t *testing.T) {
			spec := `{"requests":[{"endpoint":"scrobble","format":"json","params":` + c.params + `}]}`
			if _, _, _, err := playlistRun(t, spec); !errors.Is(err, errBadSpec) {
				t.Fatalf("err = %v, want %v", err, errBadSpec)
			}
		})
	}
}
