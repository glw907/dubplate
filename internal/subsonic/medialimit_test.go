package subsonic

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
)

// TestMediaRateBound proves a member's stream and download requests
// share one bucket of 60 that refills one a second, whichever app
// password each came through, and that another member's bucket is their
// own. Fixture state: the shelf under a fixed clock, with member signed
// in through two app passwords and other through one, each asking for a
// song both can see.
//
// Mutations: no-bucket (the 61st request answers audio);
// bucket-per-password (P2's 31st request does).
func TestMediaRateBound(t *testing.T) {
	sh := openShelf(t)
	member := identity.UserID(mustID("e0000000000000000000000000000001"))
	other := identity.UserID(mustID("e0000000000000000000000000000002"))
	s := sh.server()
	s.cfg.Authenticator = fixtureMembers{
		"P1":    {User: member, Username: "member", AppPassword: mustID("7a000000000000000000000000000001")},
		"P2":    {User: member, Username: "member", AppPassword: mustID("7a000000000000000000000000000002")},
		"other": {User: other, Username: "other", AppPassword: mustID("7a000000000000000000000000000003")},
	}
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	s.cfg.Now = func() time.Time { return now }

	audio := sh.files["library/John Coltrane/Blue Train/01 Blue Train.flac"]
	get := func(method, password string) *httptest.ResponseRecorder {
		return serve(s, http.MethodGet, "/dubplate/rest/"+method+"?f=json&id="+sh.blueOne.String()+"&u="+password+"&t=token&s=salt")
	}
	answersAudio := func(method, password string, n int) {
		t.Helper()
		for i := range n {
			if rec := get(method, password); rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), audio) {
				t.Fatalf("%s %d of %d through %s = %d %.120q, want the song's %d bytes", method, i+1, n, password, rec.Code, rec.Body, len(audio))
			}
		}
	}
	refused := func(method, password string) {
		t.Helper()
		if rec := get(method, password); rec.Body.String() != unreadableJSON {
			t.Fatalf("%s through %s = %d %.120q, want %s", method, password, rec.Code, rec.Body, unreadableJSON)
		}
	}

	answersAudio("stream", "P1", 30)
	answersAudio("download", "P2", 30)
	refused("stream", "P2")
	refused("download", "P1")
	answersAudio("stream", "other", 1)

	now = now.Add(5 * time.Second)
	answersAudio("stream", "P2", 5)
	refused("stream", "P1")
}
