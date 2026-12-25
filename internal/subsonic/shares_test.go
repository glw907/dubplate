package subsonic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// shareNow is the clock every share test reads: 2026-12-01 00:00 UTC.
var shareNow = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// shareServer is the music API over l, signed in as member, at a fixed
// clock and public URL, deriving share tokens under an app password key
// minted for the test.
func (l *library) shareServer(t *testing.T) *Server {
	t.Helper()
	s := l.server()
	s.cfg.PublicURL = "https://music.example.invalid"
	s.cfg.Now = func() time.Time { return shareNow }
	stateDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateDir, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	s.cfg.ShareToken = key.ShareToken
	return s
}

// shareAnswer is a decoded JSON envelope from a share method.
type shareAnswer struct {
	Status string `json:"status"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Shares *struct {
		Share []decodedShare `json:"share"`
	} `json:"shares"`
}

type decodedShare struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Username    string `json:"username"`
	Created     string `json:"created"`
	Expires     string `json:"expires"`
	LastVisited string `json:"lastVisited"`
	VisitCount  int    `json:"visitCount"`
	Entry       []struct {
		ID string `json:"id"`
	} `json:"entry"`
}

// callShare sends method with query, signed in as member, and decodes the
// JSON answer.
func callShare(t *testing.T, s *Server, method, query string) shareAnswer {
	t.Helper()
	target := "/dubplate/rest/" + method + ".view?f=json&" + signedIn
	if query != "" {
		target += "&" + query
	}
	rec := serve(s, http.MethodGet, target)
	var env struct {
		Response shareAnswer `json:"subsonic-response"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("GET %s: decode %q: %v", target, rec.Body, err)
	}
	return env.Response
}

// wantFailed asserts a failed answer with code and message.
func wantFailed(t *testing.T, got shareAnswer, code int, message string) {
	t.Helper()
	if got.Status != "failed" || got.Error == nil {
		t.Fatalf("answer = %+v, want failed with error %d", got, code)
	}
	if got.Error.Code != code || got.Error.Message != message {
		t.Errorf("error = %d %q, want %d %q", got.Error.Code, got.Error.Message, code, message)
	}
}

// oneShare asserts an ok answer carrying exactly one share and returns it.
func oneShare(t *testing.T, got shareAnswer) decodedShare {
	t.Helper()
	if got.Status != "ok" || got.Shares == nil || len(got.Shares.Share) != 1 {
		t.Fatalf("answer = %+v, want ok with one share", got)
	}
	return got.Shares.Share[0]
}

// TestShareStoreNoKey proves a server with no key to derive a share's
// token makes no share and lists none: createShare answers error 0 and
// writes no row, and getShares answers an empty list though a share made
// under a key stands. Fixture state: populated, with one share member
// made under the key before the keyless requests.
func TestShareStoreNoKey(t *testing.T) {
	l := openLibrary(t)
	oneShare(t, callShare(t, l.shareServer(t), "createShare", "id="+l.blueTrain.String()))
	s := l.shareServer(t)
	s.cfg.ShareToken = nil

	wantFailed(t, callShare(t, s, "createShare", "id="+l.blueOne.String()), 0, "The server could not keep the share.")
	var rows int
	if err := l.h.QueryRow(deadline(t), `SELECT count(*) FROM shares`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Errorf("shares rows = %d, want only the 1 made under the key", rows)
	}
	got := callShare(t, s, "getShares", "")
	if got.Status != "ok" || got.Shares == nil || len(got.Shares.Share) != 0 {
		t.Errorf("getShares with no key = %+v, want ok with no share", got)
	}
}

// ms is t as createShare's expires parameter, milliseconds since 1970.
func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// TestShareBounds proves createShare holds record 0030's bounds. Fixture
// state: populated, member sees the group Library and their own Demo
// Tape shelf, and other's private Secret shelf is hidden from them.
func TestShareBounds(t *testing.T) {
	l := openLibrary(t)
	s := l.shareServer(t)
	const oneItem = "dubplate shares one song or one album at a time."

	refused := []struct {
		name, query string
		code        int
		message     string
	}{
		{"an artist id", "id=" + l.coltrane.String(), 50, oneItem},
		{"two ids", "id=" + l.blueOne.String() + "&id=" + l.blueTrain.String(), 50, oneItem},
		// A client shares a playlist by sending each of its songs' ids.
		{"a playlist", "id=" + l.blueOne.String() + "&id=" + l.blueTwo.String() + "&id=" + l.demoOne.String(), 50, oneItem},
		{"a music folder", "id=1", 50, oneItem},
		{"an album in another member's private collection", "id=" + l.secret.String(), 70, notFoundMessage},
		{"a song in another member's private collection", "id=" + l.secretOne.String(), 70, notFoundMessage},
		{"an artist only a hidden album credits", "id=" + l.hiddenBand.String(), 70, notFoundMessage},
		{"another member's private music folder", "id=3", 70, notFoundMessage},
		{"an id never issued", "id=" + id.New().String(), 70, notFoundMessage},
		{"a malformed id", "id=blue-train", 70, notFoundMessage},
		{"no id", "", 10, "Required parameter is missing: id."},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			wantFailed(t, callShare(t, s, "createShare", tt.query), tt.code, tt.message)
		})
	}

	clamped := []struct {
		name, query, expires string
	}{
		{"expires absent", "", "2026-12-08T00:00:00Z"},
		{"expires zero", "expires=0", "2026-12-08T00:00:00Z"},
		{"expires past", "expires=" + ms(shareNow.Add(-time.Hour)), "2026-12-08T00:00:00Z"},
		{"expires not a number", "expires=soon", "2026-12-08T00:00:00Z"},
		{"expires at 10 days", "expires=" + ms(shareNow.Add(10*24*time.Hour)), "2026-12-11T00:00:00Z"},
		{"expires at 60 days", "expires=" + ms(shareNow.Add(60*24*time.Hour)), "2026-12-31T00:00:00Z"},
	}
	for _, tt := range clamped {
		t.Run(tt.name, func(t *testing.T) {
			got := oneShare(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()+"&"+tt.query))
			if got.Created != "2026-12-01T00:00:00Z" || got.Expires != tt.expires {
				t.Errorf("created %s, expires %s; want 2026-12-01T00:00:00Z, %s", got.Created, got.Expires, tt.expires)
			}
		})
	}

	t.Run("a song in member's own private collection", func(t *testing.T) {
		got := oneShare(t, callShare(t, s, "createShare", "id="+l.demoOne.String()+"&description=For+the+road"))
		if got.Username != "member" || got.Description != "For the road" || got.VisitCount != 0 {
			t.Errorf("share = %+v, want member's, described, unvisited", got)
		}
		if len(got.Entry) != 1 || got.Entry[0].ID != l.demoOne.String() {
			t.Errorf("entries = %+v, want the one song %s", got.Entry, l.demoOne)
		}
		token, ok := strings.CutPrefix(got.URL, "https://music.example.invalid/dubplate/listen#s=")
		if !ok || len(token) != 22 {
			t.Errorf("url = %q, want the listen document with a 22-character token", got.URL)
		}
	})

	t.Run("an album, with an owner field naming another member", func(t *testing.T) {
		got := oneShare(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()+"&username=other&user=other&owner=other"))
		if got.Username != "member" {
			t.Errorf("username = %q, want member", got.Username)
		}
		if len(got.Entry) != 2 || got.Entry[0].ID != l.blueOne.String() || got.Entry[1].ID != l.blueTwo.String() {
			t.Errorf("entries = %+v, want Blue Train's two songs", got.Entry)
		}
		v, err := id.Parse(got.ID)
		if err != nil {
			t.Fatalf("share id %q: %v", got.ID, err)
		}
		owner := l.readID(t, `SELECT user_id FROM shares WHERE id = ?`, v)
		if want := mustID("e0000000000000000000000000000001"); owner != want {
			t.Errorf("row's owner = %s, want member %s", owner, want)
		}
	})
}

// TestShareLifecycle proves updateShare, deleteShare, and getShares act
// only on the caller's own shares: an update clamps from the share's
// creation, a paused share resumes once with its pause line doubled and
// a second pause is final, and a deleted share leaves the list. Fixture
// state: populated, with one share of other's made before the requests,
// and the pauses written as the share route will write them.
func TestShareLifecycle(t *testing.T) {
	l := openLibrary(t)
	s := l.shareServer(t)
	made := oneShare(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()+"&description=Side+one"))
	mine := mustID(made.ID)

	theirs := id.New()
	if err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO shares (id, user_id, lookup, track_id, album_id, description, created_at, expires_at, pause_at)
			VALUES (?, ?, zeroblob(32), NULL, ?, '', 1, 2, 50)`, theirs, mustID("e0000000000000000000000000000002"), l.blueTrain)
		return err
	}); err != nil {
		t.Fatalf("plant other's share: %v", err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, query, args...)
			return err
		}); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	// pause reads mine's pause line and whether it is paused and resumed.
	pause := func() (line int, paused, resumed bool) {
		t.Helper()
		if err := l.h.QueryRow(t.Context(), `SELECT pause_at, paused_at IS NOT NULL, resumed_at IS NOT NULL FROM shares WHERE id = ?`, mine).
			Scan(&line, &paused, &resumed); err != nil {
			t.Fatal(err)
		}
		return line, paused, resumed
	}

	t.Run("another member's share is unknown", func(t *testing.T) {
		wantFailed(t, callShare(t, s, "updateShare", "id="+theirs.String()+"&description=Mine+now"), 70, notFoundMessage)
		wantFailed(t, callShare(t, s, "deleteShare", "id="+theirs.String()), 70, notFoundMessage)
		var description string
		var deleted bool
		if err := l.h.QueryRow(t.Context(), `SELECT description, deleted_at IS NOT NULL FROM shares WHERE id = ?`, theirs).Scan(&description, &deleted); err != nil {
			t.Fatal(err)
		}
		if description != "" || deleted {
			t.Errorf("other's share = %q, deleted %v; want it untouched", description, deleted)
		}
	})

	t.Run("an update clamps from creation", func(t *testing.T) {
		// The updates come five days after the share was made, so a clamp
		// measured from the update's time lands five days late.
		later := shareNow.Add(5 * 24 * time.Hour)
		s.cfg.Now = func() time.Time { return later }
		defer func() { s.cfg.Now = func() time.Time { return shareNow } }()
		for _, tt := range []struct{ query, expires string }{
			{"expires=" + ms(later.Add(90*24*time.Hour)), "2026-12-31T00:00:00Z"},
			{"expires=" + ms(later.Add(3*24*time.Hour)), "2026-12-09T00:00:00Z"},
			{"expires=" + ms(later.Add(-time.Hour)), "2026-12-08T00:00:00Z"},
			{"expires=0", "2026-12-08T00:00:00Z"},
		} {
			if got := callShare(t, s, "updateShare", "id="+made.ID+"&"+tt.query); got.Status != "ok" {
				t.Fatalf("updateShare %s = %+v", tt.query, got)
			}
			list := callShare(t, s, "getShares", "")
			if got := oneShare(t, list); got.Expires != tt.expires || got.Description != "Side one" {
				t.Errorf("after %s: expires %s, description %q; want %s, Side one", tt.query, got.Expires, got.Description, tt.expires)
			}
		}
	})

	t.Run("a pause resumes once", func(t *testing.T) {
		exec(`UPDATE shares SET paused_at = 5 WHERE id = ?`, mine)
		if got := callShare(t, s, "updateShare", "id="+made.ID+"&description=Side+two"); got.Status != "ok" {
			t.Fatalf("updateShare = %+v", got)
		}
		if line, paused, resumed := pause(); line != 100 || paused || !resumed {
			t.Errorf("after the resume: line %d, paused %v, resumed %v; want 100, false, true", line, paused, resumed)
		}
		exec(`UPDATE shares SET paused_at = 6 WHERE id = ?`, mine)
		if got := callShare(t, s, "updateShare", "id="+made.ID); got.Status != "ok" {
			t.Fatalf("updateShare = %+v", got)
		}
		if line, paused, resumed := pause(); line != 100 || !paused || !resumed {
			t.Errorf("after a second pause: line %d, paused %v, resumed %v; want 100, true, true", line, paused, resumed)
		}
	})

	t.Run("getShares lists only the caller's live shares", func(t *testing.T) {
		exec(`INSERT INTO share_listeners (id, share_id, listener, first_at) VALUES (?, ?, zeroblob(32), ?)`,
			id.New(), mine, shareNow.Add(time.Hour).UnixMicro())
		got := oneShare(t, callShare(t, s, "getShares", ""))
		if got.ID != made.ID || got.Description != "Side two" || got.VisitCount != 1 || got.LastVisited != "2026-12-01T01:00:00Z" {
			t.Errorf("share = %+v, want mine, described Side two, one visit at 01:00", got)
		}
		if got := callShare(t, s, "deleteShare", "id="+made.ID); got.Status != "ok" {
			t.Fatalf("deleteShare = %+v", got)
		}
		wantFailed(t, callShare(t, s, "deleteShare", "id="+made.ID), 70, notFoundMessage)
		wantFailed(t, callShare(t, s, "updateShare", "id="+made.ID), 70, notFoundMessage)
		if got := callShare(t, s, "getShares", ""); got.Status != "ok" || got.Shares == nil || len(got.Shares.Share) != 0 {
			t.Errorf("getShares after the delete = %+v, want ok and empty", got)
		}
	})
}

// deadline is a context the store's writes accept.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestShareLink proves a share's link is the listen document under the
// public URL and the prefix, with the token in the fragment, whatever
// the public URL's trailing slash, and a rooted path with none set.
func TestShareLink(t *testing.T) {
	tests := []struct{ publicURL, want string }{
		{"https://music.example.invalid", "https://music.example.invalid/dubplate/listen#s=tok"},
		{"https://music.example.invalid/", "https://music.example.invalid/dubplate/listen#s=tok"},
		{"", "/dubplate/listen#s=tok"},
	}
	for _, tt := range tests {
		s := New(Config{Prefix: "/dubplate", PublicURL: tt.publicURL})
		if got := s.shareLink("tok"); got != tt.want {
			t.Errorf("shareLink with %q = %q, want %q", tt.publicURL, got, tt.want)
		}
	}
}

// TestShareDescription proves a share keeps its description as valid
// UTF-8 with no control or bidirectional formatting character, cut to
// 200 runes. Fixture state: populated, a song member can see.
func TestShareDescription(t *testing.T) {
	l := openLibrary(t)
	s := l.shareServer(t)
	raw := "Side\u202e one\x07\n\xff" + strings.Repeat("é", 300)
	got := oneShare(t, callShare(t, s, "createShare", "id="+l.blueOne.String()+"&description="+url.QueryEscape(raw)))
	if want := "Side one" + strings.Repeat("é", 192); got.Description != want {
		t.Errorf("description = %q, want %q", got.Description, want)
	}
}
