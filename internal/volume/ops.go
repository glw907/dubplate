package volume

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// week is how far back the admin's stream total reaches.
const week = 7 * 24 * time.Hour

// A Total is what one member's app password, or one share, sent in the
// 24 hours before a reading. Exactly one of AppPasswordID and ShareID is
// set. AppPasswordName is empty for a share. Tracks counts the distinct
// tracks sent from their first byte, an album's zip counting each of its
// tracks. A Total names no track, album, or time, so the admin who reads
// it learns how much a member listened and never what (record 0087).
type Total struct {
	UserID          id.ID
	Username        string
	DisplayName     string
	AppPasswordID   *id.ID
	AppPasswordName string
	ShareID         *id.ID
	Bytes           int64
	Tracks          int
}

// Totals is the admin's view of served volume at one reading.
type Totals struct {
	// Rows holds a Total for each app password or share that sent bytes
	// in the 24 hours before the reading, by username and then name.
	Rows []Total
	// WeekStreams counts the songs sent from their first byte to anyone
	// in the 7 days before the reading.
	WeekStreams int
}

// ReadTotals reads the admin's view of h's served rows at now.
func ReadTotals(ctx context.Context, h *store.Handle, now time.Time) (Totals, error) {
	rows, err := store.QueryAll(ctx, h, scanTotal, `WITH recent AS (
			SELECT user_id, credential_id, share_id, track_id, album_id, bytes FROM served WHERE served_at > ?1
		), sums AS (
			SELECT user_id, credential_id, share_id, sum(bytes) AS bytes FROM recent GROUP BY user_id, credential_id, share_id
		), sent AS (
			SELECT user_id, credential_id, share_id, track_id AS track FROM recent WHERE track_id IS NOT NULL
			UNION
			SELECT r.user_id, r.credential_id, r.share_id, t.id FROM recent AS r JOIN tracks AS t ON t.album_id = r.album_id
		), counts AS (
			SELECT user_id, credential_id, share_id, count(*) AS tracks FROM sent GROUP BY user_id, credential_id, share_id
		)
		SELECT s.user_id, u.username, u.display_name, s.credential_id, coalesce(p.name, ''), s.share_id, s.bytes,
			coalesce(c.tracks, 0)
		FROM sums AS s
			JOIN users AS u ON u.id = s.user_id
			LEFT JOIN app_passwords AS p ON p.id = s.credential_id
			LEFT JOIN counts AS c ON c.user_id = s.user_id AND c.credential_id IS s.credential_id AND c.share_id IS s.share_id
		ORDER BY u.username, coalesce(p.name, ''), s.credential_id, s.share_id`, now.Add(-window).UnixMicro())
	if err != nil {
		return Totals{}, fmt.Errorf("read the day's totals: %w", err)
	}
	t := Totals{Rows: rows}
	if err := h.QueryRow(ctx, `SELECT count(*) FROM served WHERE served_at > ? AND track_id IS NOT NULL`,
		now.Add(-week).UnixMicro()).Scan(&t.WeekStreams); err != nil {
		return Totals{}, fmt.Errorf("count the week's streams: %w", err)
	}
	return t, nil
}

func scanTotal(r *sql.Rows) (Total, error) {
	var t Total
	var cred, share sql.Null[id.ID]
	err := r.Scan(&t.UserID, &t.Username, &t.DisplayName, &cred, &t.AppPasswordName, &share, &t.Bytes, &t.Tracks)
	if cred.Valid {
		t.AppPasswordID = &cred.V
	}
	if share.Valid {
		t.ShareID = &share.V
	}
	return t, err
}
