package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// errTrackHeld reports that the library came to hold one of an upload's
// separate tracks after the plan that marked the others.
var errTrackHeld = errors.New("the library already holds this track")

// stopReason is the reason recorded for a pass that failed with cause.
func stopReason(cause error) string {
	switch {
	case errors.Is(cause, errBuildUnfit):
		return queue.StopChanged
	case errors.Is(cause, catalog.ErrAlbumHeld), errors.Is(cause, errTrackHeld):
		return queue.StopHeld
	default:
		return queue.StopOther
	}
}

// recordStop records that a pass could not finish open entry m, and mails
// the live admins, since nothing else is admitted until one of them
// settles it. The passes that follow meet the same cause and record
// nothing more. A retry starts the record over, but mails no one, because
// the admin who asked for it is at the page. A canceled pass and a busy
// store say nothing about the album, and the next pass tries again.
func (in *Intake) recordStop(ctx context.Context, m catalog.Move, cause error) error {
	if ctx.Err() != nil || errors.Is(cause, context.Canceled) || errors.Is(cause, store.ErrWriteBusy) {
		return nil
	}
	reason := stopReason(cause)
	var mail bool
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		mail = false
		// The failed pass closes an entry whose files never moved, and an
		// admin's drop can close it first.
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admission_moves m JOIN submissions s ON s.id = m.submission_id
			WHERE m.id = ? AND m.state = 'open' AND s.state = ?)`, m.ID, stateAccepted).Scan(&open); err != nil {
			return fmt.Errorf("read the stopped entry: %w", err)
		}
		if !open {
			return nil
		}
		var kind, last string
		err := tx.QueryRow(ctx, `SELECT kind, coalesce(reason, '') FROM submission_events
			WHERE submission_id = ? AND kind IN (?, ?, ?) ORDER BY seq DESC LIMIT 1`,
			m.Submission, stateAccepted, eventAdmissionFailed, eventAdmissionRetried).Scan(&kind, &last)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read the last stop: %w", err)
		}
		if kind == eventAdmissionFailed && last == reason {
			return nil
		}
		mail = kind != eventAdmissionRetried
		return appendAdmission(ctx, tx, m.Submission, at, eventAdmissionFailed, reason)
	})
	if err != nil {
		return fmt.Errorf("record the stop: %w", err)
	}
	if mail {
		in.mailStopped(ctx, m.Submission, reason)
	}
	return nil
}

// mailStopped tells every live admin that submission sub stopped for
// reason. It runs once the stop has committed, outside any write, on a
// context a shutdown does not cut short, since the event is not repeated.
func (in *Intake) mailStopped(ctx context.Context, sub id.ID, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stallMailWait)
	defer cancel()
	log := in.cfg.Log.With("submission", sub.String(), "link", in.cfg.WaitingURL)

	var artist, album, route string
	err := in.cfg.Store.QueryRow(ctx, `SELECT `+shownColumns+`
		FROM submissions s JOIN collections c ON c.id = s.collection_id WHERE s.id = ?`, sub).Scan(&artist, &album, &route)
	if err != nil {
		log.Error("intake: stop mail not sent", "reason", err.Error())
		return
	}
	subject, body := stopMail(album, in.cfg.SiteName, in.cfg.WaitingURL, reason)
	in.mailAdmins(ctx, log, "stop", subject, body)
}

// stopMail is the subject and body of the mail about album, or about an
// upload with no album when it is "", stopped for reason on its way into
// site's library.
func stopMail(album, site, link, reason string) (subject, body string) {
	opening := album
	if album == "" {
		opening, album = "An album", "an album"
	}
	var first string
	switch reason {
	case queue.StopChanged:
		first = fmt.Sprintf("One of the files in %s changed on the server, so dubplate stopped adding the album.", album)
	case queue.StopHeld:
		first = fmt.Sprintf("%s already has %s or one of its tracks, so dubplate stopped adding the album.", site, album)
	default:
		first = fmt.Sprintf("dubplate couldn’t finish adding %s, and the server’s log has the error.", album)
	}
	return fmt.Sprintf("%s stopped on its way into %s", opening, site),
		first + " No other uploads can be added until you settle this one.\n\n" +
			"Try again, or choose not to add it:\n\n" + link + "\n"
}
