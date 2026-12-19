package volume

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

// A crossing is a member's passing of the notice line, as the notice
// names it.
type crossing struct {
	member string
	tracks int
	// names are the member's app passwords that sent a track in the
	// window, in name order.
	names []string
}

// cross reads the distinct tracks served in the window to user and
// moves user's volume_notices row: it writes the row and returns the
// crossing when the count first passes the line, and removes it when the
// count is back under, so the next pass is a new crossing. A crossing
// holds for the window: until its row is a day old, the member is not
// counted again, so a member hovering at the line hears at most one
// notice a day, and a sync past the line costs no recount. It returns
// nil when no notice is due. The line is floor or half the library's
// tracks, whichever is larger; the library is counted only once the
// member is past the floor.
func cross(ctx context.Context, tx *store.Tx, user id.ID, floor int, now time.Time) (*crossing, error) {
	since := now.Add(-window).UnixMicro()
	var crossedAt int64
	held := true
	switch err := tx.QueryRow(ctx, `SELECT crossed_at FROM volume_notices WHERE user_id = ?`, user).Scan(&crossedAt); {
	case errors.Is(err, sql.ErrNoRows):
		held = false
	case err != nil:
		return nil, fmt.Errorf("read the member's crossing: %w", err)
	case crossedAt > since:
		return nil, nil
	}
	var tracks int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (
			SELECT track_id FROM served WHERE user_id = ?1 AND served_at > ?2 AND track_id IS NOT NULL
			UNION
			SELECT t.id FROM served AS s JOIN tracks AS t ON t.album_id = s.album_id
				WHERE s.user_id = ?1 AND s.served_at > ?2)`, user, since).Scan(&tracks); err != nil {
		return nil, fmt.Errorf("count the member's tracks: %w", err)
	}
	over := tracks > floor
	if over {
		var library int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tracks`).Scan(&library); err != nil {
			return nil, fmt.Errorf("count the library's tracks: %w", err)
		}
		over = tracks > library/2
	}

	if !over {
		if _, err := tx.Exec(ctx, `DELETE FROM volume_notices WHERE user_id = ?`, user); err != nil {
			return nil, fmt.Errorf("clear the member's crossing: %w", err)
		}
		return nil, nil
	}
	if held {
		// Still past the line a day on: the same crossing, held for
		// another day with no second notice.
		if _, err := tx.Exec(ctx, `UPDATE volume_notices SET crossed_at = ?, tracks = ? WHERE user_id = ?`,
			now.UnixMicro(), tracks, user); err != nil {
			return nil, fmt.Errorf("hold the member's crossing: %w", err)
		}
		return nil, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO volume_notices (user_id, crossed_at, tracks) VALUES (?, ?, ?)`,
		user, now.UnixMicro(), tracks); err != nil {
		return nil, fmt.Errorf("record the member's crossing: %w", err)
	}

	c := &crossing{tracks: tracks}
	if err := tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = ?`, user).Scan(&c.member); err != nil {
		return nil, fmt.Errorf("read the member's name: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT p.name FROM served AS s JOIN app_passwords AS p ON p.id = s.credential_id
		WHERE s.user_id = ? AND s.served_at > ? AND (s.track_id IS NOT NULL OR s.album_id IS NOT NULL)
		ORDER BY p.name`, user, since)
	if err != nil {
		return nil, fmt.Errorf("read the member's app passwords: %w", err)
	}
	for rows.Next() {
		var name string
		if rows.Scan(&name) != nil {
			break
		}
		c.names = append(c.names, name)
	}
	// Close returns the first error the transaction recorded, a failed
	// Scan or Next among them.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("read the member's app passwords: %w", err)
	}
	return c, nil
}

// notify mails each live admin c's notice. It runs after the crossing
// commits and outside the write, so no writer waits on the mail server,
// with a deadline of its own that the write's wait has not spent. A
// failure is logged and changes nothing: the crossing stays recorded,
// and the next notice waits for the next crossing.
func (m *Meter) notify(ctx context.Context, c crossing) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), noticeWait)
	defer cancel()
	admins, err := m.cfg.Admins(ctx)
	if err != nil {
		m.cfg.Logger.Error("volume: notice not sent", "reason", err.Error())
		return
	}
	if len(admins) == 0 {
		m.cfg.Logger.Warn("volume: notice not sent: no live admin")
		return
	}
	subject, body := noticeText(c)
	for _, to := range admins {
		if err := m.cfg.Send(ctx, to, subject, body); err != nil {
			m.cfg.Logger.Error("volume: notice failed", "reason", err.Error())
			continue
		}
		m.cfg.Logger.Info("volume: notice sent")
	}
}

// noticeText is the notice's subject and body under the spec's words.
func noticeText(c crossing) (subject, body string) {
	subject = fmt.Sprintf("%s streamed %d tracks today", c.member, c.tracks)
	body = fmt.Sprintf("%s streamed %d tracks in 24 hours through %s. Syncing a whole library to a phone looks like this. "+
		"If these app passwords aren't %s's, remove them on the App passwords page.\n",
		c.member, c.tracks, joined(c.names), c.member)
	return subject, body
}

// joined lists names in a sentence: "a", "a and b", or "a, b, and c".
func joined(names []string) string {
	switch len(names) {
	case 0:
		return "no app password"
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}
