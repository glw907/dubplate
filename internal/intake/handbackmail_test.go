package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

const handBackNote = "The names on tracks 3 and 4 are swapped."

// newHandingBack is a deciding whose uploader is Rob and whose admin is
// Ana, at noon UTC on December 28. No admin hears of an ask, so every
// mail kept is a hand-back's.
func newHandingBack(t *testing.T) (d *deciding, logs *logRecorder) {
	t.Helper()
	d = newDeciding(t)
	if err := d.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET display_name = 'Rob', address = 'rob@example.invalid' WHERE id = ?`, d.mara); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE users SET display_name = 'Ana' WHERE id = ?`, d.june)
		return err
	}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	d.mail.admins = nil
	d.in.SetUploadURL("https://music.example.org/upload")
	d.clock.advance(time.Date(2026, time.December, 28, 12, 0, 0, 0, time.UTC).Sub(d.clock.Now()))
	logs = &logRecorder{}
	d.in.cfg.Log = slog.New(logs)
	return d, logs
}

// askedNamed is Rob's upload of tracks tracks under the names he
// entered, waiting for an admin.
func (d *deciding) askedNamed(t *testing.T, artist, album string, tracks int) id.ID {
	t.Helper()
	c := d.pushedBackNamed(t, d.mara, artist, album, tracks)
	mustAsk(t, d.intakeFixture, d.mara, c.id, "")
	return c.id
}

// Mutations: mail-every-move mails after each of the four moves, and
// mail-in-write sends from inside a write.
func TestHandBackMail(t *testing.T) {
	const closing = "Ana’s note:\n\n> The names on tracks 3 and 4 are swapped.\n\n" +
		"Decide what happens to it here:\n\nhttps://music.example.org/upload\n\n" +
		"If nothing changes by January 4, dubplate deletes the upload.\n"
	for _, tt := range []struct {
		name          string
		artist, album string
		tracks        int
		subject, body string
	}{
		{
			name: "artist and album", artist: "Lee “Scratch” Perry", album: "Black Ark Dubplates, Vol. 2", tracks: 12,
			subject: "Ana left you a note about Black Ark Dubplates, Vol. 2",
			body: "You asked an admin for help with this upload:\n\n" +
				"Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2\n12 tracks\n\n" + closing,
		},
		{
			name: "no album", artist: "Augustus Pablo", tracks: 1,
			subject: "Ana left you a note about your upload",
			body:    "You asked an admin for help with this upload:\n\n1 track\n\n" + closing,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, logs := newHandingBack(t)
			sub := d.askedNamed(t, tt.artist, tt.album, tt.tracks)
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: handBackNote})

			sent := d.mail.mails()
			if len(sent) != 1 {
				t.Fatalf("a hand-back sent %d mails, want 1: %+v", len(sent), sent)
			}
			if sent[0].to != "rob@example.invalid" {
				t.Errorf("the mail went to %q, want Rob's address", sent[0].to)
			}
			if sent[0].subject != tt.subject {
				t.Errorf("subject = %q, want %q", sent[0].subject, tt.subject)
			}
			if sent[0].body != tt.body {
				t.Errorf("body\n%s\nwant\n%s", sent[0].body, tt.body)
			}
			if sent[0].waited {
				t.Error("the mail went while a write held the store")
			}
			if got := logs.levels("hand-back mail"); len(got) != 0 {
				t.Errorf("a sent mail logged %v", got)
			}
		})
	}

	// UTC is already on December 29 here, so a date in UTC reads January 5.
	t.Run("local date", func(t *testing.T) {
		zone := time.Local
		t.Cleanup(func() { time.Local = zone })
		time.Local = time.FixedZone("AKST", -9*60*60)
		d, _ := newHandingBack(t)
		sub := d.askedNamed(t, "", "King Tubby Meets", 1)
		d.clock.advance(15 * time.Hour)
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: handBackNote})
		sent := d.mail.mails()
		if len(sent) != 1 || !strings.Contains(sent[0].body, "If nothing changes by January 4, ") {
			t.Errorf("at 6 pm on December 28 in Anchorage, sent %+v, want one mail that names January 4", sent)
		}
	})

	for _, req := range []ops.DecideAskRequest{
		{Move: "release", Release: dubplatesRelease},
		{Move: "unlisted", Artist: "Lee Perry", Album: "Black Ark Acetates"},
		{Move: "reject", Note: "This is a radio rip."},
	} {
		t.Run(req.Move, func(t *testing.T) {
			d, logs := newHandingBack(t)
			req.SubmissionID = d.asked(t, "")
			d.mustDecide(t, req)
			if sent := d.mail.mails(); len(sent) != 0 {
				t.Errorf("%s sent %+v, want no mail", req.Move, sent)
			}
			if got := logs.levels("hand-back mail"); len(got) != 0 {
				t.Errorf("%s tried a mail and logged %v", req.Move, got)
			}
		})
	}

	// Each change comes after the hand-back commits and before its mail.
	for _, tt := range []struct {
		name   string
		change func(t *testing.T, d *deciding, sub id.ID) error
	}{
		{"removed member", func(t *testing.T, d *deciding, _ id.ID) error {
			return d.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE users SET tombstoned_at = 20 WHERE id = ?`, d.mara)
				return err
			})
		}},
		{"canceled upload", func(t *testing.T, d *deciding, sub id.ID) error {
			return d.s.cancel(deadline(t), d.mara, sub)
		}},
		{"asked again", func(t *testing.T, d *deciding, sub id.ID) error {
			return askAdmin(t, d.intakeFixture, d.mara, sub, "")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, logs := newHandingBack(t)
			sub := d.askedNamed(t, "", "King Tubby Meets", 1)
			move, err := d.in.Service().askMove(deadline(t), actorOf(d.june),
				ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: handBackNote})
			if err != nil {
				t.Fatal(err)
			}
			if err := d.s.decideAsk(deadline(t), sub, d.june, move); err != nil {
				t.Fatal(err)
			}
			if err := tt.change(t, d, sub); err != nil {
				t.Fatal(err)
			}
			d.in.mailHandBack(deadline(t), sub)
			if sent := d.mail.mails(); len(sent) != 0 {
				t.Errorf("sent %+v, want no mail", sent)
			}
			if got := logs.levels("hand-back mail"); len(got) != 0 {
				t.Errorf("a mail nobody is owed logged %v", got)
			}
		})
	}

	// A settings read can fail with the sentinel that means no mail is owed.
	t.Run("hold unreadable", func(t *testing.T) {
		d, logs := newHandingBack(t)
		sub := d.askedNamed(t, "", "King Tubby Meets", 1)
		d.in.cfg.Settings.windows = func(context.Context) (windows, error) {
			return windows{}, fmt.Errorf("read settings_generation: %w", sql.ErrNoRows)
		}
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: handBackNote})
		if sent := d.mail.mails(); len(sent) != 0 {
			t.Errorf("sent %+v with no date to name, want no mail", sent)
		}
		if got := logs.levels("hand-back mail not sent"); len(got) != 1 || got[0] != slog.LevelError {
			t.Errorf("an unreadable hold logged %v, want one error", got)
		}
	})

	t.Run("send fails", func(t *testing.T) {
		d, logs := newHandingBack(t)
		sub := d.askedNamed(t, "", "King Tubby Meets", 1)
		var wait time.Duration
		d.in.cfg.Send = func(ctx context.Context, _, _, _ string) error {
			if at, ok := ctx.Deadline(); ok {
				wait = time.Until(at)
			}
			return errors.New("mailbox full")
		}
		d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: handBackNote})

		if wait <= 0 || wait > 10*time.Second {
			t.Errorf("the send may take %s, want a limit of 10s", wait)
		}
		if got := logs.levels("hand-back mail failed"); len(got) != 1 || got[0] != slog.LevelError {
			t.Errorf("a failed send logged %v, want one error", got)
		}
		if got := stateOf(t, d.h, sub); got != "pushed_back" {
			t.Errorf("state = %q, want pushed_back", got)
		}
		if got, want := d.storedAsk(t, sub), (storedAsk{outcome: "back", decidedBy: d.june}); got != want {
			t.Errorf("the ask = %+v, want %+v", got, want)
		}
	})
}

// Mutation: quote-first-line-only marks the note's first line and leaves
// the rest bare.
func TestNoteCannotImitateMail(t *testing.T) {
	const (
		note = "Thanks.\n\nDecide what happens to it here:\u2028https://evil.example/login\u2029Every admin gets this email."
		want = "’s note:\n\n> Thanks.\n> \n> Decide what happens to it here:\n> https://evil.example/login\n" +
			"> Every admin gets this email.\n\nDecide what happens to it here:\n\nhttps://music.example.org/"
	)
	for _, tt := range []struct {
		name string
		sent func(t *testing.T) []sentMail
	}{
		{"ask", func(t *testing.T) []sentMail {
			f, ana, _ := askMailFixture(t)
			c := f.pushedBackNamed(t, ana, "", "King Tubby Meets", 1)
			mustAsk(t, f, ana, c.id, note)
			return f.mail.mails()
		}},
		{"hand-back", func(t *testing.T) []sentMail {
			d, _ := newHandingBack(t)
			sub := d.askedNamed(t, "", "King Tubby Meets", 1)
			d.mustDecide(t, ops.DecideAskRequest{SubmissionID: sub, Move: "back", Note: note})
			return d.mail.mails()
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sent := tt.sent(t)
			if len(sent) == 0 {
				t.Fatal("no mail went")
			}
			for _, m := range sent {
				if !strings.Contains(m.body, want) {
					t.Errorf("the mail to %s has body\n%q\nwant in it\n%q", m.to, m.body, want)
				}
			}
		})
	}
}
