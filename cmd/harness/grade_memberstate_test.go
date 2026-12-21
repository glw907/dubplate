package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/harness/subsonic/session"
)

// TestMemberStateLedgerRows records dubplate in process into the committed
// member-state session and checks that dubplate's answer to each ledger
// case is the one its row in the ledger names. Fixture state: populated,
// the committed manifest, with the session's requests run in their
// recorded order, so the now-playing entry follows the
// submission=false scrobble and the empty queue follows the clear.
func TestMemberStateLedgerRows(t *testing.T) {
	s, err := session.Load(recordJoined(t, "member-state"))
	if err != nil {
		t.Fatal(err)
	}
	together := s.Resolutions["song:Alpha Artist/Single Disc/Together"]["dubplate"]
	if together == "" {
		t.Fatal("the session resolves no dubplate id for Together")
	}

	cases := []struct {
		row   string
		match func(msRequest) bool
		want  string
		never string
	}{
		{"L-03", call("getNowPlaying", "json", nil), `"nowPlaying":{"entry":[]}`, ""},
		{"L-41", call("getNowPlaying", "xml", nil), `<entry id="` + together + `"`, "playCount="},
		{"L-42", call("scrobble", "json", func(r msRequest) bool { return len(r.values("id")) == 3 }),
			`"status":"ok"`, `"error"`},
		{"L-43", call("scrobble", "json", func(r msRequest) bool { return r.is("id", "bogus") }),
			`"error":{"code":70,`, ""},
		{"L-44", call("scrobble", "json", func(r msRequest) bool { return r.is("submission", "maybe") }),
			`"error":{"code":0,"message":"Invalid value for parameter: submission."}`, ""},
		{"L-45", call("savePlayQueue", "json", func(r msRequest) bool { return len(r.Params) == 0 }),
			`"status":"ok"`, `"error"`},
		{"L-46 ids without current", call("savePlayQueue", "json", func(r msRequest) bool { return r.has("id") && !r.has("current") }),
			`"error":{"code":10,"message":"Required parameter is missing: current."}`, ""},
		{"L-46 a current outside the ids", call("savePlayQueue", "json", func(r msRequest) bool {
			c := r.values("current")
			return r.has("id") && len(c) == 1 && !slices.Contains(r.values("id"), c[0])
		}), `"error":{"code":0,"message":"Invalid value for parameter: current."}`, ""},
		{"L-47", call("savePlayQueue", "json", func(r msRequest) bool { return slices.Contains(r.values("id"), "bogus") }),
			`"error":{"code":70,`, ""},
		{"L-48", call("getPlayQueue", "json", nil), `"changed":"0001-01-01T00:00:00Z","changedBy":""`, ""},
		{"L-49", call("savePlayQueue", "json", func(r msRequest) bool { return r.is("position", "-5") }),
			`"error":{"code":0,"message":"Invalid value for parameter: position."}`, ""},
	}
	for _, c := range cases {
		t.Run(c.row, func(t *testing.T) {
			i := slices.IndexFunc(s.Requests, func(r session.Request) bool { return c.match(asSpecRequest(r)) })
			if i < 0 {
				t.Fatal("no request in the session makes this case")
			}
			body := dubplateBody(t, s.Requests[i])
			if !strings.Contains(body, c.want) {
				t.Errorf("request %d: dubplate answered %s, want it to hold %s", i+1, body, c.want)
			}
			if c.never != "" && strings.Contains(body, c.never) {
				t.Errorf("request %d: dubplate answered %s, want no %s", i+1, body, c.never)
			}
		})
	}
}

// asSpecRequest reads a recorded request as the spec wrote it, so the
// spec's helpers select it.
func asSpecRequest(r session.Request) msRequest {
	params := map[string]any{}
	for _, p := range r.Params {
		vs, _ := params[p.Name].([]any)
		params[p.Name] = append(vs, p.Value)
	}
	return msRequest{Endpoint: r.Endpoint, Format: string(r.Format), Params: params}
}

// call matches a request to endpoint in format that also satisfies ok,
// when ok is not nil.
func call(endpoint, format string, ok func(msRequest) bool) func(msRequest) bool {
	return func(r msRequest) bool {
		return r.Endpoint == endpoint && r.Format == format && (ok == nil || ok(r))
	}
}

func dubplateBody(t *testing.T, r session.Request) string {
	t.Helper()
	for _, resp := range r.Responses {
		if resp.Source == "dubplate" {
			return string(resp.Body)
		}
	}
	t.Fatalf("dubplate did not answer %s", r.Key())
	return ""
}
