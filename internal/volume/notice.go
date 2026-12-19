package volume

import (
	"context"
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
	// admins are the live admins' addresses.
	admins []string
}

// cross reads the distinct tracks served in the window to the member
// who holds cred, and moves the member's volume_notices row: it writes
// the row and returns the crossing when the count first passes the
// line, and removes it when the count is back under, so the next pass
// is a new crossing. It returns nil when no notice is due. The line is
// floor or half the library's tracks, whichever is larger.
func cross(ctx context.Context, tx *store.Tx, cred id.ID, floor int, now time.Time) (*crossing, error) {
	var user id.ID
	var member string
	if err := tx.QueryRow(ctx, `SELECT u.id, u.display_name FROM app_passwords AS p JOIN users AS u ON u.id = p.user_id
		WHERE p.id = ?`, cred).Scan(&user, &member); err != nil {
		return nil, fmt.Errorf("read the app password's member: %w", err)
	}
	since := now.Add(-window).UnixMicro()
	var tracks, library int
	if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM (
				SELECT track_id FROM served WHERE user_id = ?1 AND served_at > ?2 AND track_id IS NOT NULL
				UNION
				SELECT t.id FROM served AS s JOIN tracks AS t ON t.album_id = s.album_id
					WHERE s.user_id = ?1 AND s.served_at > ?2)),
			(SELECT count(*) FROM tracks)`, user, since).Scan(&tracks, &library); err != nil {
		return nil, fmt.Errorf("count the member's tracks: %w", err)
	}

	if tracks <= max(floor, library/2) {
		if _, err := tx.Exec(ctx, `DELETE FROM volume_notices WHERE user_id = ?`, user); err != nil {
			return nil, fmt.Errorf("clear the member's crossing: %w", err)
		}
		return nil, nil
	}
	res, err := tx.Exec(ctx, `INSERT INTO volume_notices (user_id, crossed_at, tracks) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO NOTHING`, user, now.UnixMicro(), tracks)
	if err != nil {
		return nil, fmt.Errorf("record the member's crossing: %w", err)
	}
	if first, err := store.Affected(res); err != nil || !first {
		return nil, err
	}

	c := &crossing{member: member, tracks: tracks}
	if c.names, err = column(ctx, tx, `SELECT DISTINCT p.name FROM served AS s JOIN app_passwords AS p ON p.id = s.credential_id
		WHERE s.user_id = ? AND s.served_at > ? AND (s.track_id IS NOT NULL OR s.album_id IS NOT NULL)
		ORDER BY p.name`, user, since); err != nil {
		return nil, fmt.Errorf("read the member's app passwords: %w", err)
	}
	// The admins are read inside the write, so an admin removed before
	// it commits hears nothing.
	if c.admins, err = column(ctx, tx, `SELECT address FROM users WHERE admin = 1 AND tombstoned_at IS NULL
		ORDER BY created_at, id`); err != nil {
		return nil, fmt.Errorf("read the admins: %w", err)
	}
	return c, nil
}

// column runs query, which selects one text column, inside tx.
func column(ctx context.Context, tx *store.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Close()
}

// notify mails each admin c's notice. It runs after the crossing
// commits and outside the write, so no writer waits on the mail server.
// A failure is logged and changes nothing: the crossing stays recorded,
// and the next notice waits for the next crossing.
func (m *Meter) notify(ctx context.Context, c crossing) {
	if len(c.admins) == 0 {
		m.cfg.Logger.Warn("volume: notice not sent: no live admin")
		return
	}
	subject, body := noticeText(c)
	for _, to := range c.admins {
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
