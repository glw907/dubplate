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

// byteStep is the unit a Total's bytes round up to. One song's exact
// size names it, since a member can read every file's size, so a total
// as fine as a byte would tell the admin which song a one-track row
// played. Many songs share a size at this step.
const byteStep = 10_000_000

// trackStep is the unit a Total's tracks round up to. An album zip
// counts the album's tracks, and an album's exact count would name it.
// The notice reads its own exact count and is not banded.
const trackStep = 25

// A Total is what one member's app password, or one share, sent in the
// 24 whole hours before a reading. Exactly one of AppPasswordID and
// ShareID is set. AppPasswordName is empty for a share. Bytes is rounded
// up to a multiple of 10 MB, so a row that sent any byte reads at least
// 10 MB. Tracks counts the distinct tracks sent from their first byte,
// an album's zip counting each of its tracks, rounded up to a multiple
// of 25, so a row that sent any track reads at least 25. A Total names
// no track, album, or time, so the admin who reads it learns how much a
// member listened and never what (record 0087).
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
	// in the 24 whole hours before the reading, by username and then
	// name.
	Rows []Total
	// WeekStreams counts the songs streamed or downloaded from their
	// first byte, to anyone, in the 7 days of whole hours before the
	// reading. An album's zip is a download of the album, not a stream,
	// and adds nothing.
	WeekStreams int
}

// ReadTotals reads the admin's view of h's served rows at now. Both
// windows end at the start of now's hour, so an admin who reads again
// and again sees a count move once an hour at most, never at the minute
// a member pressed play: the view shows no time of day.
func ReadTotals(ctx context.Context, h *store.Handle, now time.Time) (Totals, error) {
	end := now.Truncate(time.Hour)
	rows, err := store.QueryAll(ctx, h, scanTotal, `WITH recent AS (
			SELECT user_id, credential_id, share_id, track_id, album_id, bytes FROM served
			WHERE served_at >= ?1 AND served_at < ?2
		), sums AS (
			SELECT user_id, credential_id, share_id, sum(bytes) AS bytes FROM recent GROUP BY user_id, credential_id, share_id
		), counts AS (
			SELECT user_id, credential_id, share_id, count(*) AS tracks FROM (
				SELECT user_id, credential_id, share_id, track_id FROM recent WHERE track_id IS NOT NULL
				UNION
				SELECT r.user_id, r.credential_id, r.share_id, t.id FROM recent AS r JOIN tracks AS t ON t.album_id = r.album_id
			) GROUP BY user_id, credential_id, share_id
		)
		SELECT s.user_id, u.username, u.display_name, s.credential_id, coalesce(p.name, ''), s.share_id, s.bytes,
			coalesce(c.tracks, 0)
		FROM sums AS s
			JOIN users AS u ON u.id = s.user_id
			LEFT JOIN app_passwords AS p ON p.id = s.credential_id
			LEFT JOIN counts AS c ON c.user_id = s.user_id AND c.credential_id IS s.credential_id AND c.share_id IS s.share_id
		ORDER BY u.username, coalesce(p.name, ''), s.credential_id, s.share_id`,
		end.Add(-window).UnixMicro(), end.UnixMicro())
	if err != nil {
		return Totals{}, fmt.Errorf("read the day's totals: %w", err)
	}
	t := Totals{Rows: rows}
	if err := h.QueryRow(ctx, `SELECT count(*) FROM served WHERE served_at >= ? AND served_at < ? AND track_id IS NOT NULL`,
		end.Add(-week).UnixMicro(), end.UnixMicro()).Scan(&t.WeekStreams); err != nil {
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
	t.Bytes = (t.Bytes + byteStep - 1) / byteStep * byteStep
	t.Tracks = (t.Tracks + trackStep - 1) / trackStep * trackStep
	return t, err
}
