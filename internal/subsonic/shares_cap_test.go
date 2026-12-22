package subsonic

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// shareCapsRefusal is the text a share past the cap is refused with.
const shareCapsRefusal = "The server could not keep the share."

// shareCapsMake makes n shares of Blue Train through createShare, each
// expiring at expires.
func (l *library) shareCapsMake(t *testing.T, s *Server, n int, expires time.Time) []decodedShare {
	t.Helper()
	made := make([]decodedShare, 0, n)
	for range n {
		made = append(made, oneShare(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()+"&expires="+ms(expires))))
	}
	return made
}

// shareCapsLive counts the shares that serve at now, read from the rows.
func (l *library) shareCapsLive(t *testing.T, now time.Time) int {
	t.Helper()
	var n int
	if err := l.h.QueryRow(t.Context(), `SELECT count(*) FROM shares WHERE deleted_at IS NULL AND expires_at > ?`, now.UnixMicro()).
		Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestShareCap proves a member keeps at most 20 live shares, whichever
// request would make the 21st. Fixture state: each case is populated
// with 19 or 20 shares member made through createShare.
func TestShareCap(t *testing.T) {
	week := shareNow.Add(7 * 24 * time.Hour)

	t.Run("the 21st share is refused and logged once at INFO", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		l.shareCapsMake(t, s, 20, week)
		var log bytes.Buffer
		s.cfg.Logger = slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))

		wantFailed(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()), 0, shareCapsRefusal)

		var record struct{ Level string }
		if err := json.Unmarshal(log.Bytes(), &record); err != nil {
			t.Fatalf("log = %q, want one record: %v", log.String(), err)
		}
		if record.Level != "INFO" {
			t.Errorf("log level = %s, want INFO", record.Level)
		}
		if n := l.shareCapsLive(t, shareNow); n != 20 {
			t.Errorf("live shares = %d, want 20", n)
		}
	})

	t.Run("two concurrent requests at 19 leave 20", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		l.shareCapsMake(t, s, 19, week)

		// The test holds the store's one writer while both requests run
		// up to it, so a count read before the write transaction reads 19
		// in each.
		answers := make(chan string, 2)
		if err := l.h.Update(deadline(t), func(context.Context, *store.Tx) error {
			for range 2 {
				go func() {
					rec := serve(s, http.MethodGet, "/dubplate/rest/createShare.view?f=json&"+signedIn+"&id="+l.blueTrain.String())
					answers <- rec.Body.String()
				}()
			}
			time.Sleep(300 * time.Millisecond)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		made, refused := 0, 0
		for range 2 {
			switch body := <-answers; {
			case strings.Contains(body, `"status":"ok"`):
				made++
			case strings.Contains(body, shareCapsRefusal):
				refused++
			default:
				t.Errorf("answer = %s, want a share or the refusal", body)
			}
		}
		if n := l.shareCapsLive(t, shareNow); made != 1 || refused != 1 || n != 20 {
			t.Errorf("made %d, refused %d, live %d; want 1, 1, 20", made, refused, n)
		}
	})

	t.Run("an expired and a deleted share each free a place", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		l.shareCapsMake(t, s, 1, shareNow.Add(time.Hour))
		kept := l.shareCapsMake(t, s, 19, week)

		// A share ends at its expiry, not after it.
		later := shareNow.Add(time.Hour)
		s.cfg.Now = func() time.Time { return later }
		if got := callShare(t, s, "deleteShare", "id="+kept[0].ID); got.Status != "ok" {
			t.Fatalf("deleteShare = %+v", got)
		}
		l.shareCapsMake(t, s, 2, week)
		wantFailed(t, callShare(t, s, "createShare", "id="+l.blueTrain.String()), 0, shareCapsRefusal)
		if n := l.shareCapsLive(t, later); n != 20 {
			t.Errorf("live shares = %d, want 20", n)
		}
	})

	t.Run("another member's first share succeeds", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		l.shareCapsMake(t, s, 20, week)
		s.cfg.Authenticator = fixtureMembers{"member": {Username: "other"}}
		if got := l.shareCapsMake(t, s, 1, week); got[0].Username != "other" {
			t.Errorf("username = %q, want other", got[0].Username)
		}
	})

	t.Run("an update revives an expired share only under the cap", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		expired := l.shareCapsMake(t, s, 1, shareNow.Add(time.Hour))[0]
		later := shareNow.Add(2 * time.Hour)
		s.cfg.Now = func() time.Time { return later }
		kept := l.shareCapsMake(t, s, 20, week)

		revive := "id=" + expired.ID + "&expires=" + ms(week)
		wantFailed(t, callShare(t, s, "updateShare", revive), 0, shareCapsRefusal)
		if n := l.shareCapsLive(t, later); n != 20 {
			t.Errorf("live shares after the refused update = %d, want 20", n)
		}
		// A live share's edit and an expired share's new description make
		// no share live, so the cap leaves both alone.
		for _, query := range []string{"id=" + kept[0].ID + "&expires=" + ms(week.Add(time.Hour)), "id=" + expired.ID + "&description=Old"} {
			if got := callShare(t, s, "updateShare", query); got.Status != "ok" {
				t.Errorf("updateShare %s = %+v, want ok", query, got)
			}
		}
		if got := callShare(t, s, "deleteShare", "id="+kept[0].ID); got.Status != "ok" {
			t.Fatalf("deleteShare = %+v", got)
		}
		if got := callShare(t, s, "updateShare", revive); got.Status != "ok" {
			t.Errorf("updateShare under the cap = %+v, want ok", got)
		}
	})

	t.Run("an update whose share expires while it waits to write is a revival", func(t *testing.T) {
		l := openLibrary(t)
		s := l.shareServer(t)
		ending := l.shareCapsMake(t, s, 1, shareNow.Add(time.Hour))[0]
		l.shareCapsMake(t, s, 19, week)
		var passed atomic.Int64
		s.cfg.Now = func() time.Time { return shareNow.Add(time.Duration(passed.Load())) }

		// The update runs up to the held writer while its share is live.
		// The share then expires, and a new one takes its place first.
		answer := make(chan string, 1)
		if err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			go func() {
				rec := serve(s, http.MethodGet, "/dubplate/rest/updateShare.view?f=json&"+signedIn+"&id="+ending.ID+"&expires="+ms(week))
				answer <- rec.Body.String()
			}()
			time.Sleep(300 * time.Millisecond)
			passed.Store(int64(time.Hour))
			_, err := tx.Exec(ctx, `INSERT INTO shares (id, user_id, lookup, album_id, description, created_at, expires_at, pause_at)
				SELECT ?, id, zeroblob(32), ?, '', ?, ?, 50 FROM users WHERE username = 'member'`,
				id.New(), l.blueTrain, shareNow.UnixMicro(), week.UnixMicro())
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if body := <-answer; !strings.Contains(body, shareCapsRefusal) {
			t.Errorf("answer = %s, want the refusal", body)
		}
		if n := l.shareCapsLive(t, shareNow.Add(time.Hour)); n != 20 {
			t.Errorf("live shares = %d, want 20", n)
		}
	})
}
