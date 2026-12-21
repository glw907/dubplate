package main

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/session"
)

// msRequest is one request of the member-state spec, read here apart from
// the recorder so the test checks the committed file as written.
type msRequest struct {
	Endpoint string         `json:"endpoint"`
	Format   string         `json:"format"`
	Params   map[string]any `json:"params"`
}

// values returns every value of the named parameter: one for a string, each
// element for an array.
func (r msRequest) values(name string) []string {
	switch v := r.Params[name].(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			s, _ := e.(string)
			out = append(out, s)
		}
		return out
	}
	return nil
}

func (r msRequest) has(name string) bool { return len(r.values(name)) > 0 }

func (r msRequest) is(name, value string) bool { return slices.Equal(r.values(name), []string{value}) }

// symbolic reports whether v is a reference the recorder resolves to an id
// the servers know; any other id value is unknown to them.
func symbolic(v string) bool {
	kind, _, ok := strings.Cut(v, ":")
	return ok && slices.Contains([]string{"artist", "album", "song", "folder", "collection", "playlist"}, kind)
}

func loadMemberStateSpec(t *testing.T) (string, []msRequest) {
	t.Helper()
	p, err := defaultSubsonicPaths()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(p.sessions, "member-state.spec.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Requests []msRequest `json:"requests"`
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	return p.sessions, spec.Requests
}

func TestMemberStateSessionCases(t *testing.T) {
	sessions, reqs := loadMemberStateSpec(t)

	// first returns the index of the first request ok accepts, or -1.
	first := func(ok func(msRequest) bool) int { return slices.IndexFunc(reqs, ok) }
	endpoint := func(e string) func(msRequest) bool { return func(r msRequest) bool { return r.Endpoint == e } }
	scrobble, save := endpoint("scrobble"), endpoint("savePlayQueue")

	verbs := []string{
		"star", "unstar", "setRating",
		"scrobble", "getNowPlaying",
		"createPlaylist", "updatePlaylist", "deletePlaylist", "getPlaylists", "getPlaylist",
		"savePlayQueue", "getPlayQueue",
		"getAlbumInfo", "getAlbumInfo2",
	}
	for _, v := range verbs {
		t.Run("verb "+v, func(t *testing.T) {
			if first(endpoint(v)) < 0 {
				t.Errorf("no request calls %s", v)
			}
		})
	}

	cleared := first(func(r msRequest) bool { return r.Endpoint == "savePlayQueue" && len(r.Params) == 0 })
	nowPlaying := first(func(r msRequest) bool { return r.Endpoint == "getNowPlaying" && r.Format == "json" })
	afterClear := false
	if cleared >= 0 {
		rest := reqs[cleared+1:]
		at := slices.IndexFunc(rest, func(r msRequest) bool { return r.Endpoint == "getPlayQueue" && r.Format == "json" })
		afterClear = at >= 0 && !slices.ContainsFunc(rest[:at], save)
	}
	some := func(ok func(msRequest) bool) bool { return first(ok) >= 0 }
	unknown := func(ids []string) bool { return slices.ContainsFunc(ids, func(s string) bool { return !symbolic(s) }) }
	cases := []struct {
		name string
		ok   bool
	}{
		{"L-03 getNowPlaying before any report", nowPlaying >= 0 && (first(scrobble) < 0 || nowPlaying < first(scrobble))},
		{"L-41 scrobble with submission=false", some(func(r msRequest) bool { return scrobble(r) && r.is("submission", "false") })},
		{"L-42 scrobble with three ids", some(func(r msRequest) bool {
			return scrobble(r) && len(r.values("id")) == 3 && !unknown(r.values("id"))
		})},
		{"L-43 scrobble with an unknown id", some(func(r msRequest) bool { return scrobble(r) && unknown(r.values("id")) })},
		{"L-44 scrobble with submission=maybe", some(func(r msRequest) bool { return scrobble(r) && r.is("submission", "maybe") })},
		{"L-45 savePlayQueue with no id", cleared >= 0},
		{"L-46 ids without current", some(func(r msRequest) bool { return save(r) && r.has("id") && !r.has("current") })},
		{"L-46 a current outside the ids", some(func(r msRequest) bool {
			c := r.values("current")
			return save(r) && r.has("id") && len(c) == 1 && !slices.Contains(r.values("id"), c[0])
		})},
		{"L-47 savePlayQueue with an unknown id", some(func(r msRequest) bool { return save(r) && unknown(r.values("id")) })},
		{"L-48 getPlayQueue after the clear", afterClear},
		{"L-49 savePlayQueue with position=-5", some(func(r msRequest) bool { return save(r) && r.is("position", "-5") })},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !c.ok {
				t.Error("no request in the spec makes this case")
			}
		})
	}

	t.Run("both references answered every request", func(t *testing.T) {
		s, err := session.Load(filepath.Join(sessions, "member-state"))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Requests) != len(reqs) {
			t.Fatalf("session holds %d requests, the spec lists %d", len(s.Requests), len(reqs))
		}
		for i, r := range s.Requests {
			var srcs []string
			for _, resp := range r.Responses {
				srcs = append(srcs, resp.Source)
			}
			slices.Sort(srcs)
			if !slices.Equal(srcs, []string{"gonic", "navidrome"}) {
				t.Errorf("request %d (%s) answered by %v", i+1, r.Endpoint, srcs)
			}
		}
	})
}
