package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// pushedBackUpload is a one-file album session's member uploads, pushed back.
func (a *apiHarness) pushedBackUpload(t *testing.T, session string) id.ID {
	t.Helper()
	sub := a.createdID(session)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET state = 'pushed_back' WHERE id = ?`, sub)
		return err
	})
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return sub
}

// TestAskMailLink reads the link in the mail an intake sends at each
// prefix, then asks through the serve build. The mail server that build
// names refuses every connection, so each admin's mail fails, and the
// record of each failure carries the link the mail held.
func TestAskMailLink(t *testing.T) {
	a := newAPIHarness(t, submissionMembers, func(environ []string) []string {
		environ = replaceKey(environ, "DUBPLATE_PUBLIC_URL", "https://music.example.org")
		environ = replaceKey(environ, "DUBPLATE_SERVE_PREFIX", "/music")
		environ = replaceKey(environ, "DUBPLATE_SMTP_HOST", "127.0.0.1")
		return replaceKey(environ, "DUBPLATE_SMTP_PORT", strconv.Itoa(reservedPort()))
	})
	writeAdminRows(t, a.h, map[string]string{"DUBPLATE_INTAKE_FREE_SPACE_FLOOR": "1073741824"})
	session := a.session("member@example.com", time.Now())

	for _, tt := range []struct {
		name   string
		prefix serve.Prefix
		want   string
	}{
		{"empty prefix", serve.Prefix{}, "https://music.example.org/waiting?open=<id>"},
		{"prefix", a.prefix, "https://music.example.org/music/waiting?open=<id>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(a.environ, productionRegistry())
			if err != nil {
				t.Fatalf("config.Load: %v", err)
			}
			allowlist, err := intake.Allowlist(a.environ)
			if err != nil {
				t.Fatal(err)
			}
			acc := settings.NewAccessor(a.h, productionRegistry())
			var bodies []string
			send := func(_ context.Context, _, _, body string) error {
				bodies = append(bodies, body)
				return nil
			}
			in, err := newIntake(t.Context(), a.h, cfg, acc, allowlist, member.NewRoster(a.h, nil, nil, nil), send,
				intake.Probe{}, nil, nil, discardTestLogger())
			if err != nil {
				t.Fatalf("newIntake: %v", err)
			}
			t.Cleanup(func() {
				if err := in.Close(); err != nil {
					t.Error(err)
				}
			})
			waiting, err := pageURL(authConfigFor(t, cfg, acc).PublicOrigin, tt.prefix, "waiting")
			if err != nil {
				t.Fatalf("pageURL: %v", err)
			}
			in.SetWaitingURL(waiting)

			sub := a.pushedBackUpload(t, session)
			var uploader id.ID
			if err := a.h.QueryRow(t.Context(), `SELECT user_id FROM submissions WHERE id = ?`, sub).Scan(&uploader); err != nil {
				t.Fatal(err)
			}
			actor := identity.NetworkActor(identity.Identity{Address: "member@example.com", UserID: identity.UserID(uploader),
				Username: "member", Channel: identity.ChannelCookie}, time.Now(), "192.0.2.1")
			if _, err := in.Service().AskAdmin(t.Context(), actor, ops.AskAdminRequest{SubmissionID: sub}); err != nil {
				t.Fatalf("AskAdmin: %v", err)
			}
			if len(bodies) != 2 {
				t.Fatalf("an ask mailed %d admins, want 2", len(bodies))
			}
			for _, body := range bodies {
				lines := strings.Split(strings.ReplaceAll(body, sub.String(), "<id>"), "\n")
				if !slices.Contains(lines, tt.want) {
					t.Errorf("no line of the mail is %s:\n%s", tt.want, body)
				}
			}
		})
	}

	t.Run("serve build", func(t *testing.T) {
		sub := a.pushedBackUpload(t, session)
		rec := a.call("ask_admin", session, `{"submission_id":"`+sub.String()+`","note":"Which pressing is it?"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("ask_admin = %d %s, want 200", rec.Code, rec.Body)
		}
		var links []string
		for line := range strings.Lines(a.logs.String()) {
			var r struct{ Msg, Link string }
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatalf("decode log line %s: %v", line, err)
			}
			if r.Msg == "intake: ask mail failed" {
				links = append(links, strings.ReplaceAll(r.Link, sub.String(), "<id>"))
			}
		}
		want := []string{"https://music.example.org/music/waiting?open=<id>", "https://music.example.org/music/waiting?open=<id>"}
		if !slices.Equal(links, want) {
			t.Errorf("the two admins' links = %q, want %q", links, want)
		}
		if strings.Contains(a.logs.String(), "Which pressing") {
			t.Error("the log carries the member's note")
		}
	})
}

// TestHandBackMailLink hands an upload back through the serve build. As in
// [TestAskMailLink], the uploader's mail fails, and the record of the
// failure carries the link the mail held.
func TestHandBackMailLink(t *testing.T) {
	a := newAPIHarness(t, submissionMembers, func(environ []string) []string {
		environ = replaceKey(environ, "DUBPLATE_PUBLIC_URL", "https://music.example")
		environ = replaceKey(environ, "DUBPLATE_SERVE_PREFIX", "/dubplate")
		environ = replaceKey(environ, "DUBPLATE_SMTP_HOST", "127.0.0.1")
		return replaceKey(environ, "DUBPLATE_SMTP_PORT", strconv.Itoa(reservedPort()))
	})
	writeAdminRows(t, a.h, map[string]string{"DUBPLATE_INTAKE_FREE_SPACE_FLOOR": "1073741824"})
	uploader, admin := a.session("member@example.com", time.Now()), a.session("admin@example.com", time.Now())
	sub := a.pushedBackUpload(t, uploader)
	if rec := a.call("ask_admin", uploader, `{"submission_id":"`+sub.String()+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("ask_admin = %d %s, want 200", rec.Code, rec.Body)
	}
	rec := a.call("decide_ask", admin, `{"submission_id":"`+sub.String()+`","move":"back","note":"Tracks 3 and 4 are swapped."}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("decide_ask = %d %s, want 200", rec.Code, rec.Body)
	}

	var links []any
	for _, r := range a.logs.records(t) {
		if r["msg"] == "intake: hand-back mail failed" {
			links = append(links, r["link"])
		}
	}
	if len(links) != 1 || links[0] != "https://music.example/dubplate/upload" {
		t.Errorf("the hand-back's links = %q, want https://music.example/dubplate/upload once", links)
	}
	if strings.Contains(a.logs.String(), "are swapped") {
		t.Error("the log carries the admin's note")
	}
}
