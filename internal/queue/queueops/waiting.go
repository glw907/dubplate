package queueops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// ListWaiting implements [ops.Queue].
func (s *Service) ListWaiting(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.ListWaitingRequest) (ops.ListWaitingResponse, error) {
	hold, err := s.hold(ctx)
	if err != nil {
		return ops.ListWaitingResponse{}, fmt.Errorf("read the hold: %w", err)
	}
	const day = 24 * time.Hour
	list := ops.ListWaitingResponse{
		HoldDays: int((hold + day - 1) / day),
		Asks:     []ops.WaitingAsk{},
		Reports:  []ops.WaitingReport{},
		Stopped:  []ops.StoppedAlbum{},
	}
	if granted != ops.PrivilegeAdmin {
		return list, nil
	}
	asks, err := store.QueryAll(ctx, s.h, scanAsk, `SELECT s.id, u.display_name, i.opened_at, coalesce(i.note, ''),
			`+shownNames+`, (SELECT count(*) FROM submission_files f
				WHERE f.submission_id = s.id AND f.role = 'audio' AND f.verdict IS NULL),
			coalesce(s.entered_artist, ''), coalesce(s.entered_album, ''), s.entered_year, coalesce(s.entered_kind, ''),
			coalesce(s.match_candidate, ''),
			CASE WHEN i.named_dropped_at IS NOT NULL THEN coalesce(a.display_name, '') ELSE '' END
		FROM queue_items i JOIN submissions s ON s.id = i.submission_id JOIN users u ON u.id = i.user_id
		LEFT JOIN users a ON a.id = i.named_by
		WHERE `+queue.AskWaits+`
		ORDER BY i.opened_at, i.id`)
	if err != nil {
		return ops.ListWaitingResponse{}, fmt.Errorf("list the asks that wait: %w", err)
	}
	list.Asks = append(list.Asks, asks...)
	list.Reports, err = s.waitingReports(ctx, actor.UserID())
	if err != nil {
		return ops.ListWaitingResponse{}, err
	}
	list.Stopped, err = s.stoppedAlbums(ctx)
	if err != nil {
		return ops.ListWaitingResponse{}, err
	}
	if named := req.SubmissionID; named != nil &&
		!slices.ContainsFunc(asks, func(a ops.WaitingAsk) bool { return a.SubmissionID == *named }) {
		if list.Settled, err = s.settledAsk(ctx, *named); err != nil {
			return ops.ListWaitingResponse{}, err
		}
	}
	return list, nil
}

// shownNames are the artist and album list_submissions shows for a
// submissions row s: its matched release's, or the entered ones.
const shownNames = `CASE WHEN coalesce(s.mb_release_id, '') != '' AND json_valid(s.match_candidate)
		THEN coalesce(json_extract(s.match_candidate, '$.artist'), s.entered_artist, '')
		ELSE coalesce(s.entered_artist, '') END,
	CASE WHEN coalesce(s.mb_release_id, '') != '' AND json_valid(s.match_candidate)
		THEN coalesce(json_extract(s.match_candidate, '$.album'), s.entered_album, '')
		ELSE coalesce(s.entered_album, '') END`

func scanAsk(rows *sql.Rows) (ops.WaitingAsk, error) {
	var a ops.WaitingAsk
	var asked int64
	var match string
	if err := rows.Scan(&a.SubmissionID, &a.Who, &asked, &a.Note, &a.Artist, &a.Album, &a.TrackCount,
		&a.EnteredArtist, &a.EnteredAlbum, &a.EnteredYear, &a.EnteredKind, &match, &a.DroppedBy); err != nil {
		return ops.WaitingAsk{}, err
	}
	a.AskedAt = store.TimeFromMicros(asked)
	a.Closest = closestIn(match)
	return a, nil
}

// closestIn is the nearest releases a stored match holds, and none for
// a match that is absent or does not decode: the ask still needs its
// answer.
func closestIn(match string) []ops.ClosestRelease {
	var stored struct {
		Closest []ops.ClosestRelease `json:"closest"`
	}
	if json.Unmarshal([]byte(match), &stored) != nil || stored.Closest == nil {
		return []ops.ClosestRelease{}
	}
	return stored.Closest
}

// settledAsk is how the ask on submission sub stopped waiting, and nil
// when it has none that did.
func (s *Service) settledAsk(ctx context.Context, sub id.ID) (*ops.SettledAsk, error) {
	how, ok, err := queue.ReadSettled(ctx, s.h, sub)
	if err != nil || !ok {
		return nil, err
	}
	settled := ops.SettledAsk{Outcome: string(how.Outcome), By: how.By, Who: how.Who}
	err = s.h.QueryRow(ctx, `SELECT `+shownNames+` FROM submissions s WHERE s.id = ?`, sub).
		Scan(&settled.Artist, &settled.Album)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the settled upload's names: %w", err)
	}
	return &settled, nil
}
