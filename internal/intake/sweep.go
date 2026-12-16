package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// stallMailWait bounds the stall mail: the address read and every send.
const stallMailWait = 30 * time.Second

// sweepEvery runs the sweep each sweep interval until ctx ends.
func (in *Intake) sweepEvery(ctx context.Context) {
	ticker := time.NewTicker(in.cfg.Settings.sweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			in.sweep(ctx)
		}
	}
}

// sweep is one pass, in order: receive the uploads whose last byte
// landed with no receipt, expire the uploads idle past the resume
// window and the submissions held past the hold, clean up, so an
// expiry's bytes go in the sweep that expired it, wake the workers, so a
// check or probe a store fault left in place runs again, and record a
// stall for each check, probe, or admission past STALL_AFTER, mailing the live
// admins once the record commits. Each step's failure is logged and the
// next step runs.
func (in *Intake) sweep(ctx context.Context) {
	log := in.cfg.Log
	w, err := in.cfg.Settings.windows(ctx)
	if err != nil {
		log.Error("intake: sweep could not read its windows", "error", err)
		return
	}
	if _, err := in.receiveComplete(ctx); err != nil {
		log.Error("intake: sweep receipt", "error", err)
	}
	if err := in.expireIdle(ctx, w.resume); err != nil {
		log.Error("intake: sweep idle expiry", "error", err)
	}
	if err := in.expireHeld(ctx, w.hold); err != nil {
		log.Error("intake: sweep hold expiry", "error", err)
	}
	if _, err := in.clean(ctx, w.resume); err != nil {
		log.Error("intake: sweep cleanup", "error", err)
	}
	in.subs.poke()
	nudge(in.subs.admitWake)
	stalled, err := in.markStalled(ctx, w.stallAfter)
	if err != nil {
		log.Error("intake: sweep stall", "error", err)
	}
	if len(stalled) > 0 {
		in.mailStalled(ctx, stalled, w.stallAfter)
	}
}

// expireIdle expires each upload idle past window. Its idle clock is
// the later of its updated_at and its newest tus data file's
// modification time, since a long PATCH writes no row.
func (in *Intake) expireIdle(ctx context.Context, window time.Duration) error {
	cutoff := in.cfg.Now().Add(-window)
	type idleFile struct {
		submission, file id.ID
	}
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (idleFile, error) {
		var f idleFile
		return f, rows.Scan(&f.submission, &f.file)
	}, `SELECT s.id, f.id FROM submissions s JOIN submission_files f ON f.submission_id = s.id
		WHERE s.state = ? AND s.updated_at < ? ORDER BY s.id`, stateUploading, cutoff.UnixMicro())
	if err != nil {
		return fmt.Errorf("read idle uploads: %w", err)
	}

	var order []id.ID
	written := map[id.ID]bool{}
	for _, f := range files {
		if _, seen := written[f.submission]; !seen {
			order = append(order, f.submission)
			written[f.submission] = false
		}
		if info, err := in.root.Stat(uploadName(f.file)); err == nil && !info.ModTime().Before(cutoff) {
			written[f.submission] = true
		}
	}
	var errs []error
	for _, sub := range order {
		if written[sub] {
			continue
		}
		err := in.subs.expire(ctx, sub, "idle past the resume window", stateUploading)
		if err != nil && !errors.Is(err, errWrongState) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// expireHeld expires each submission that has waited on the member past
// hold.
func (in *Intake) expireHeld(ctx context.Context, hold time.Duration) error {
	cutoff := in.cfg.Now().Add(-hold).UnixMicro()
	subs, err := store.QueryAll(ctx, in.cfg.Store, scanID,
		`SELECT id FROM submissions WHERE state IN (`+sqlStates(heldStates)+`) AND updated_at < ?`, cutoff)
	if err != nil {
		return fmt.Errorf("read held submissions: %w", err)
	}
	var errs []error
	for _, sub := range subs {
		err := in.subs.expireHeldSince(ctx, sub, cutoff)
		if err != nil && !errors.Is(err, errWrongState) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// expireHeldSince expires held submission sub if it has held its state
// since before cutoff, in microseconds. The check is made again under the
// write: a retry that lands between expireHeld's read and this write
// starts a new hold, and that hold is not expired.
func (s *submissions) expireHeldSince(ctx context.Context, sub id.ID, cutoff int64) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		var since int64
		if err := tx.QueryRow(ctx, `SELECT updated_at FROM submissions WHERE id = ?`, sub).Scan(&since); err != nil {
			return fmt.Errorf("read the hold's start: %w", err)
		}
		if since >= cutoff {
			return fmt.Errorf("%w: %s began a new hold", errWrongState, sub)
		}
		return move(ctx, tx, sub, at, stateExpired, "held past the hold", heldStates...)
	})
}

// markStalled records a stalled event for each submission in checking,
// matching, or accepted since before after ago, once per stay: a stay
// begins at the latest event of the submission's state, and a stalled
// event after it marks the stay recorded, so the record survives a
// restart and is never repeated. An accepted upload waits on admission,
// whose failures append events of their own during the stay. The events
// land in one Update, and markStalled returns the ids it marked.
func (in *Intake) markStalled(ctx context.Context, after time.Duration) ([]id.ID, error) {
	cutoff := in.cfg.Now().Add(-after).UnixMicro()
	var marked []id.ID
	err := in.subs.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		rows, err := tx.Query(ctx, `SELECT e.submission_id FROM submission_events e JOIN submissions s ON s.id = e.submission_id
			WHERE s.state IN (?1, ?2, ?3) AND e.kind = s.state AND e.at < ?4
			AND e.seq = (SELECT max(seq) FROM submission_events WHERE submission_id = e.submission_id AND kind = s.state)
			AND NOT EXISTS (SELECT 1 FROM submission_events x
				WHERE x.submission_id = e.submission_id AND x.kind = ?5 AND x.seq > e.seq)
			ORDER BY e.at, e.submission_id`, stateChecking, stateMatching, stateAccepted, cutoff, eventStalled)
		if err != nil {
			return fmt.Errorf("read long checks: %w", err)
		}
		marked = nil
		for rows.Next() {
			var sub id.ID
			if err := rows.Scan(&sub); err != nil {
				_ = rows.Close()
				return fmt.Errorf("read long check: %w", err)
			}
			marked = append(marked, sub)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("read long checks: %w", err)
		}
		for _, sub := range marked {
			if err := appendEvent(ctx, tx, sub, at, eventStalled, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return marked, nil
}

// mailStalled tells every live admin that the uploads stalled have
// waited past after on a check, a probe, or admission. It runs after the stall events commit and outside any
// write, so no writer waits on the mail server, on a context of its own
// that a shutdown does not cut short, since the event that records the
// stall is never repeated. A failure is logged; the event stands.
func (in *Intake) mailStalled(ctx context.Context, stalled []id.ID, after time.Duration) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stallMailWait)
	defer cancel()
	log := in.cfg.Log.With("stalled", len(stalled))

	admins, err := in.cfg.Admins(ctx)
	if err != nil {
		log.Error("intake: stall mail not sent", "reason", err.Error())
		return
	}
	if len(admins) == 0 {
		log.Warn("intake: stall mail not sent: no live admin")
		return
	}
	ids := make([]string, len(stalled))
	for i, sub := range stalled {
		ids[i] = sub.String()
	}
	subject := "Uploads stalled on the server"
	body := fmt.Sprintf("%d uploads have waited longer than %s to be checked or added to the library. "+
		"The server keeps trying; if they stay stalled, its log names the cause.\n\nSubmissions:\n%s\n",
		len(stalled), after, strings.Join(ids, "\n"))
	for _, to := range admins {
		if err := in.cfg.Send(ctx, to, subject, body); err != nil {
			log.Error("intake: stall mail failed", "to", to, "reason", err.Error())
		}
	}
}
