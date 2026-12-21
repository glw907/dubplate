package subsonic

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// TestMemberStateEndpoints proves each member-state method is a row of
// its area's table, so the server answers it for either member rather
// than as a method it has no name for, and that notYet answers its one
// text for a method no table names. Fixture state: the member-state
// fixture, its two members signed in by the users.id the store holds.
//
// Mutation: a verb left out of its area's table (the request answers
// that dubplate has no method by that name).
func TestMemberStateEndpoints(t *testing.T) {
	ms := openMemberState(t)
	areas := []struct {
		file    string
		table   map[string]handler
		methods []string
	}{
		{"stars.go", starsEndpoints, []string{"star", "unstar", "setRating"}},
		{"plays.go", playsEndpoints, []string{"scrobble", "getNowPlaying"}},
		{"playlists.go", playlistsEndpoints, []string{"createPlaylist", "updatePlaylist", "deletePlaylist", "getPlaylists", "getPlaylist"}},
		{"playqueue.go", playQueueEndpoints, []string{"savePlayQueue", "getPlayQueue"}},
		{"albuminfo.go", albumInfoEndpoints, []string{"getAlbumInfo", "getAlbumInfo2"}},
	}
	all := endpointTable()
	n := 0
	for _, a := range areas {
		for _, method := range a.methods {
			n++
			t.Run(method, func(t *testing.T) {
				if _, ok := a.table[method]; !ok {
					t.Errorf("%s's table has no row for %s", a.file, method)
				}
				if _, ok := all[method]; !ok {
					t.Errorf("the server's table has no row for %s", method)
				}
				for _, username := range []string{"member", "other"} {
					got := ms.as(username, method+"?f=json")
					if strings.Contains(got, "has no method named") || !strings.HasPrefix(got, `{"subsonic-response":`) {
						t.Errorf("%s as %s answers %s", method, username, got)
					}
				}
			})
		}
	}
	if n != 14 {
		t.Errorf("the table names %d methods, want the twelve new and the two moved", n)
	}

	t.Run("notYet", func(t *testing.T) {
		const method = "someMethod"
		if _, ok := all[method]; ok {
			t.Fatalf("%s is a row of the server's table; the check needs a method no table names", method)
		}
		rec := httptest.NewRecorder()
		c := &call{
			s: testServer(t, nil), w: rec, r: httptest.NewRequest(http.MethodGet, "/dubplate/rest/"+method, nil),
			format: opensubsonic.XML, method: method,
		}
		notYet(c)
		if got, want := rec.Body.String(), xmlFailed("0", "dubplate does not serve someMethod yet."); got != want {
			t.Errorf("notYet =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("the fixture's members sign in by users.id and their own app password", func(t *testing.T) {
		want := map[string]Member{
			"member": {User: identity.UserID(mustID("e0000000000000000000000000000001")), Username: "member",
				AppPassword: mustID("7a000000000000000000000000000001")},
			"other": {User: identity.UserID(mustID("e0000000000000000000000000000002")), Username: "other",
				AppPassword: mustID("7a000000000000000000000000000002")},
		}
		for username, w := range want {
			m, err := ms.server.cfg.Authenticator.Authenticate(t.Context(), Credential{Username: username, Token: "token", Salt: "salt"})
			if err != nil || m != w {
				t.Errorf("Authenticate(%s) = %+v, %v; want %+v", username, m, err, w)
			}
			var owner identity.UserID
			if err := ms.h.QueryRow(t.Context(), `SELECT user_id FROM app_passwords WHERE id = ? AND revoked_at IS NULL`, w.AppPassword).Scan(&owner); err != nil || owner != w.User {
				t.Errorf("%s's app password: owner %s, %v; want a live row owned by %s", username, owner, err, w.User)
			}
		}
		if ms.member != want["member"].User || ms.other != want["other"].User {
			t.Errorf("the fixture holds member %s and other %s", ms.member, ms.other)
		}
		if _, err := ms.server.cfg.Authenticator.Authenticate(t.Context(), Credential{Username: "member", Token: "nope", Salt: "salt"}); err == nil {
			t.Error("a wrong token signs member in")
		}
	})
}

// TestMemberFields proves a member's own fields reach both wire forms
// under their OpenSubsonic names once an area fills them, and that an
// artist carries a star alone. The stubs fill nothing, so no answer
// shows them yet. Fixture state: an artist starred, and a song and an
// album each starred, rated 4, and played 3 times.
//
// Mutation: a field's tag renamed (starred is absent from the XML).
func TestMemberFields(t *testing.T) {
	wire := opensubsonic.Server{Type: serverType, Version: "test"}
	const at = "2026-12-20T09:00:00Z"
	filled := memberFields{Starred: at, UserRating: 4, PlayCount: 3, Played: at}
	ar := artist{ID: "a1", Name: "Augustus Pablo", CoverArt: "a1", Starred: at}
	s := song{ID: "s1", memberFields: filled}
	al := album{ID: "b1", memberFields: filled}

	tests := []struct {
		name    string
		format  opensubsonic.Format
		payload opensubsonic.Payload
		want    []string
	}{
		{"artist, xml", opensubsonic.XML, opensubsonic.Payload{Name: "artist", Value: ar},
			[]string{`<artist id="a1" name="Augustus Pablo" coverArt="a1" albumCount="0" starred="` + at + `"></artist>`}},
		{"artist, json", opensubsonic.JSON, opensubsonic.Payload{Name: "artist", Value: ar},
			[]string{`"artist":{"id":"a1","name":"Augustus Pablo","coverArt":"a1","albumCount":0,"musicBrainzId":"","sortName":"","starred":"` + at + `"}`}},
		{"song, xml", opensubsonic.XML, opensubsonic.Payload{Name: "song", Value: s},
			[]string{` starred="` + at + `" userRating="4" playCount="3" played="` + at + `"`}},
		{"song, json", opensubsonic.JSON, opensubsonic.Payload{Name: "song", Value: s},
			[]string{`"starred":"` + at + `","userRating":4,"playCount":3,"played":"` + at + `"`}},
		{"album, xml", opensubsonic.XML, opensubsonic.Payload{Name: "album", Value: al},
			[]string{` starred="` + at + `" userRating="4" playCount="3" played="` + at + `"`}},
		{"album, json", opensubsonic.JSON, opensubsonic.Payload{Name: "album", Value: al},
			[]string{`"starred":"` + at + `","userRating":4,"playCount":3,"played":"` + at + `"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := wire.EncodeOK(tt.format, tt.payload)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(body), w) {
					t.Errorf("%s\nlacks\n%s", body, w)
				}
			}
			if strings.Contains(string(body), "item") {
				t.Errorf("the item's key reached the wire: %s", body)
			}
		})
	}
}
