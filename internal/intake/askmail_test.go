package intake

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// askMailFixture is an intake whose admins are read from the store at
// each mail, as the binary reads them: Ann and Bo, and June, who was an
// admin until removed. Ana uploads.
func askMailFixture(t *testing.T) (f *intakeFixture, ana identity.UserID, logs *logRecorder) {
	t.Helper()
	f = newIntakeFixture(t)
	insertUser(t, f.h, userSpec{admin: true, createdAt: 2})
	insertUser(t, f.h, userSpec{admin: true, tombstoned: true, createdAt: 3})
	ana = member(t, f.h)
	err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for createdAt, address := range map[int]string{1: "ann@example.invalid", 2: "bo@example.invalid", 3: "june@example.invalid"} {
			if _, err := tx.Exec(ctx, `UPDATE users SET address = ? WHERE created_at = ?`, address, createdAt); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE users SET display_name = 'Ana' WHERE id = ?`, ana)
		return err
	})
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	f.in.cfg.Admins = func(ctx context.Context) ([]string, error) {
		return store.QueryAll(ctx, f.h, func(rows *sql.Rows) (address string, err error) {
			return address, rows.Scan(&address)
		}, `SELECT address FROM users WHERE admin = 1 AND tombstoned_at IS NULL ORDER BY address`)
	}
	f.in.SetWaitingURL("https://music.example.org/waiting")
	logs = &logRecorder{}
	f.in.cfg.Log = slog.New(logs)
	return f, ana, logs
}

// pushedBackNamed is ana's pushed-back album of tracks tracks, under the
// names she entered, either of which may be empty.
func (f *intakeFixture) pushedBackNamed(t *testing.T, ana identity.UserID, artist, album string, tracks int) createdSubmission {
	t.Helper()
	var data [][]byte
	for n := 1; n <= tracks; n++ {
		data = append(data, cdTrack(1, n).encode(t))
	}
	c := f.probedTo(t, ana, statePushedBack, albumOf(data...), data...)
	err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET entered_artist = nullif(?, ''), entered_album = nullif(?, '') WHERE id = ?`,
			artist, album, c.id)
		return err
	})
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return c
}

// Mutations: the note line is written with no note; the mail goes inside
// the write that opens the ask; the mail goes to every admin row, the
// removed one's included.
func TestAskMail(t *testing.T) {
	const (
		opening = "Ana uploaded an album that MusicBrainz doesn’t have a match for:\n\n"
		closing = "Decide what happens to it here:\n\n" +
			"https://music.example.org/waiting?open=<id>\n\n" +
			"Every admin gets this email. When one of you decides, it leaves the list for everyone.\n"
	)
	for _, tt := range []struct {
		name          string
		artist, album string
		tracks        int
		note          string
		subject, body string
	}{
		{
			name: "note", artist: "Lee “Scratch” Perry", album: "Black Ark Dubplates, Vol. 2", tracks: 12,
			note:    "It’s the Pressure Sounds reissue. MusicBrainz lists it, but with 14 tracks, and my copy has 12.",
			subject: "Ana needs help with Black Ark Dubplates, Vol. 2",
			body: opening + "Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2\n12 tracks\n\n" +
				"Ana’s note:\n\n> It’s the Pressure Sounds reissue. MusicBrainz lists it, but with 14 tracks, and my copy has 12.\n\n" + closing,
		},
		{
			name: "no note", artist: "Lee “Scratch” Perry", album: "Black Ark Dubplates, Vol. 2", tracks: 2,
			subject: "Ana needs help with Black Ark Dubplates, Vol. 2",
			body:    opening + "Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2\n2 tracks\n\n" + closing,
		},
		{
			name: "one track", artist: "Augustus Pablo", album: "King Tubby Meets", tracks: 1,
			subject: "Ana needs help with King Tubby Meets",
			body:    opening + "Augustus Pablo, King Tubby Meets\n1 track\n\n" + closing,
		},
		{
			name: "no artist", album: "King Tubby Meets", tracks: 2,
			subject: "Ana needs help with King Tubby Meets",
			body:    opening + "King Tubby Meets\n2 tracks\n\n" + closing,
		},
		{
			name: "no album", artist: "Augustus Pablo", tracks: 2,
			subject: "Ana needs help with an upload",
			body:    opening + "2 tracks\n\n" + closing,
		},
		{
			name: "note shaped like a header", album: "King Tubby Meets", tracks: 2,
			note:    "Please look\r\nBcc: eve@example.invalid",
			subject: "Ana needs help with King Tubby Meets",
			body: opening + "King Tubby Meets\n2 tracks\n\n" +
				"Ana’s note:\n\n> Please look\n> Bcc: eve@example.invalid\n\n" + closing,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, ana, logs := askMailFixture(t)
			c := f.pushedBackNamed(t, ana, tt.artist, tt.album, tt.tracks)
			mustAsk(t, f, ana, c.id, tt.note)

			sent := f.mail.mails()
			var to []string
			for _, m := range sent {
				to = append(to, m.to)
				if m.subject != tt.subject {
					t.Errorf("mail to %s has subject %q, want %q", m.to, m.subject, tt.subject)
				}
				if got := strings.ReplaceAll(m.body, c.id.String(), "<id>"); got != tt.body {
					t.Errorf("mail to %s has body\n%s\nwant\n%s", m.to, got, tt.body)
				}
				if m.waited {
					t.Errorf("the mail to %s went while a write held the store", m.to)
				}
			}
			if got := strings.Join(to, " "); got != "ann@example.invalid bo@example.invalid" {
				t.Errorf("mail went to %q, want each live admin once", got)
			}
			if got := logs.levels("ask mail"); len(got) != 0 {
				t.Errorf("a sent mail logged %v", got)
			}
		})
	}

	t.Run("send fails", func(t *testing.T) {
		f, ana, logs := askMailFixture(t)
		c := f.pushedBackNamed(t, ana, "", "King Tubby Meets", 1)
		f.in.cfg.Send = func(ctx context.Context, to, subject, body string) error {
			if to == "ann@example.invalid" {
				return errors.New("mailbox full")
			}
			return f.mail.send(ctx, to, subject, body)
		}
		mustAsk(t, f, ana, c.id, "Which pressing is it?")

		if got := logs.levels("ask mail failed"); len(got) != 1 || got[0] != slog.LevelError {
			t.Errorf("a failed send logged %v, want one error", got)
		}
		if sent := f.mail.mails(); len(sent) != 1 || sent[0].to != "bo@example.invalid" {
			t.Errorf("after ann's mail failed, sent %+v, want bo's alone", sent)
		}
		wantAnswer(t, f, ana, c.id, heldAnswer{state: "asked", asked: true,
			ask: askAnswer{askedAt: testNow, note: "Which pressing is it?"}})
	})

	t.Run("refused ask", func(t *testing.T) {
		f, ana, _ := askMailFixture(t)
		c := f.pushedBackNamed(t, ana, "", "King Tubby Meets", 1)
		if err := askAdmin(t, f, member(t, f.h), c.id, ""); err == nil {
			t.Fatal("another member's ask was taken")
		}
		if sent := f.mail.mails(); len(sent) != 0 {
			t.Errorf("a refused ask sent %+v", sent)
		}
	})
}

// The server cuts off a response 30 seconds after the request
// (defaultWriteTimeout in internal/serve), so the mail, after an ask that
// waited its longest for the store's writer, ends before that.
func TestAskMailAnswersInTime(t *testing.T) {
	f, ana, _ := askMailFixture(t)
	c := f.pushedBackNamed(t, ana, "", "King Tubby Meets", 1)
	var longest time.Duration
	f.in.cfg.Send = func(ctx context.Context, _, _, _ string) error {
		if at, ok := ctx.Deadline(); ok {
			longest = max(longest, time.Until(at))
		} else {
			longest = time.Hour
		}
		return nil
	}
	mustAsk(t, f, ana, c.id, "")
	if longest == 0 {
		t.Fatal("no admin was mailed")
	}
	if got := longest + writeWait; got >= 30*time.Second {
		t.Errorf("an ask and its mail may wait %s, want under 30s", got)
	}
}
