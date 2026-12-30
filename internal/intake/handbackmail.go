package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// SetUploadURL sets the address of Add music, which a hand-back's mail
// links to. Call it before serving, since the mail reads it with no lock.
func (in *Intake) SetUploadURL(url string) { in.cfg.UploadURL = url }

// handBack is an ask an admin answered with a note, as its mail tells
// the uploader. artist and album are "" for an upload that has none.
type handBack struct {
	to, admin, note string
	artist, album   string
	tracks          int
	// deletes is when the upload's hold ends.
	deletes time.Time
}

// mailHandBack tells the member who uploaded sub that an admin left a
// note on it. Like [Intake.mailAsk] it runs once the decision has
// committed, outside any write, on a context a closed request does not
// cut short, and a failure is logged while the decision stands. The note
// never reaches the log.
func (in *Intake) mailHandBack(ctx context.Context, sub id.ID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), askMailWait)
	defer cancel()
	log := in.cfg.Log.With("submission", sub.String(), "link", in.cfg.UploadURL)

	h, err := in.handBack(ctx, sub)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		log.Error("intake: hand-back mail not sent", "reason", err.Error())
		return
	}
	subject, body := h.mail(in.cfg.UploadURL)
	if err := in.cfg.Send(ctx, h.to, subject, body); err != nil {
		log.Error("intake: hand-back mail failed", "to", h.to, "reason", err.Error())
	}
}

// handBack reads sub's hand-back, or an error matching [sql.ErrNoRows]
// when no mail is owed: the uploader was removed, or has already
// canceled the upload, asked again, or sent it on.
func (in *Intake) handBack(ctx context.Context, sub id.ID) (handBack, error) {
	hold, err := in.Hold(ctx)
	if err != nil {
		// Not wrapped: a settings read can fail with sql.ErrNoRows too.
		return handBack{}, fmt.Errorf("read the hold: %v", err)
	}
	var h handBack
	var route string
	var updatedAt int64
	err = in.cfg.Store.QueryRow(ctx, `SELECT u.address, decider.display_name, q.answer, s.updated_at,
			`+shownColumns+`, `+trackCountColumn+`
		FROM submissions s JOIN collections c ON c.id = s.collection_id JOIN users u ON u.id = s.user_id`+askJoin+`
		WHERE s.id = ? AND s.state = ? AND q.outcome = ? AND u.tombstoned_at IS NULL`,
		sub, statePushedBack, queue.AskBack).
		Scan(&h.to, &h.admin, &h.note, &updatedAt, &h.artist, &h.album, &route, &h.tracks)
	if err != nil {
		return handBack{}, fmt.Errorf("read the hand-back: %w", err)
	}
	h.deletes = *expiresAt(string(statePushedBack), store.TimeFromMicros(updatedAt), hold)
	return h, nil
}

// mail is the subject and body of the mail about h. The day it names is
// the day where the server runs.
func (h handBack) mail(link string) (subject, body string) {
	about := h.album
	if about == "" {
		about = "your upload"
	}
	var b strings.Builder
	b.WriteString("You asked an admin for help with this upload:\n\n")
	writeUpload(&b, h.artist, h.album, h.tracks)
	writeNote(&b, h.admin, h.note)
	fmt.Fprintf(&b, "Decide what happens to it here:\n\n%s\n\nIf nothing changes by %s, dubplate deletes the upload.\n",
		link, h.deletes.Local().Format("January 2"))
	return h.admin + " left you a note about " + about, b.String()
}
