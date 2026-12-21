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
	s, err := session.Load(recordJoined(t, "member-state", nil))
	if err != nil {
		t.Fatal(err)
	}
	together := s.Resolutions["song:Alpha Artist/Single Disc/Together"]["dubplate"]
	if together == "" {
		t.Fatal("the session resolves no dubplate id for Together")
	}

	cases := []struct {
		row   string
		match func(session.Request) bool
		want  []string
		never []string
	}{
		{"L-03", call("getNowPlaying", "json"),
			[]string{`"nowPlaying":{"entry":[]}`}, nil},
		{"L-41", call("getNowPlaying", "xml"),
			[]string{`<entry id="` + together + `"`}, []string{"playCount="}},
		{"L-42", call("scrobble", "json", func(ps paramSet) bool { return len(ps["id"]) == 3 }),
			[]string{`"status":"ok"`}, []string{`"error"`}},
		{"L-43", call("scrobble", "json", func(ps paramSet) bool { return slices.Contains(ps["id"], "bogus") }),
			[]string{`"error":{"code":70,`}, nil},
		{"L-44", call("scrobble", "json", func(ps paramSet) bool { return slices.Equal(ps["submission"], []string{"maybe"}) }),
			[]string{`"error":{"code":0,"message":"Invalid value for parameter: submission."}`}, nil},
		{"L-45", call("savePlayQueue", "json", func(ps paramSet) bool { return len(ps) == 0 }),
			[]string{`"status":"ok"`}, []string{`"error"`}},
		{"L-46 ids without current", call("savePlayQueue", "json", func(ps paramSet) bool {
			return len(ps["id"]) > 0 && len(ps["current"]) == 0
		}),
			[]string{`"error":{"code":10,"message":"Required parameter is missing: current."}`}, nil},
		{"L-46 a current outside the ids", call("savePlayQueue", "json", func(ps paramSet) bool {
			return len(ps["current"]) == 1 && len(ps["id"]) > 0 && !slices.Contains(ps["id"], ps["current"][0])
		}),
			[]string{`"error":{"code":0,"message":"Invalid value for parameter: current."}`}, nil},
		{"L-47", call("savePlayQueue", "json", func(ps paramSet) bool { return slices.Contains(ps["id"], "bogus") }),
			[]string{`"error":{"code":70,`}, nil},
		{"L-48", call("getPlayQueue", "json"),
			[]string{`"changed":"0001-01-01T00:00:00Z","changedBy":""`}, nil},
		{"L-49", call("savePlayQueue", "json", func(ps paramSet) bool { return slices.Equal(ps["position"], []string{"-5"}) }),
			[]string{`"error":{"code":0,"message":"Invalid value for parameter: position."}`}, nil},
	}
	for _, c := range cases {
		t.Run(c.row, func(t *testing.T) {
			i := slices.IndexFunc(s.Requests, c.match)
			if i < 0 {
				t.Fatal("no request in the session makes this case")
			}
			body := dubplateBody(t, s.Requests[i])
			for _, w := range c.want {
				if !strings.Contains(body, w) {
					t.Errorf("request %d: dubplate answered %s, want it to hold %s", i+1, body, w)
				}
			}
			for _, n := range c.never {
				if strings.Contains(body, n) {
					t.Errorf("request %d: dubplate answered %s, want no %s", i+1, body, n)
				}
			}
		})
	}
}

// paramSet is a request's parameters by name, each with every value given.
type paramSet map[string][]string

// call matches a request to endpoint in format whose parameters satisfy
// every predicate.
func call(endpoint, format string, preds ...func(paramSet) bool) func(session.Request) bool {
	return func(r session.Request) bool {
		if r.Endpoint != endpoint || string(r.Format) != format {
			return false
		}
		ps := paramSet{}
		for _, p := range r.Params {
			ps[p.Name] = append(ps[p.Name], p.Value)
		}
		for _, ok := range preds {
			if !ok(ps) {
				return false
			}
		}
		return true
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
