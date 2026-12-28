package queue

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// A ReportOutcome is how an admin closed a report.
type ReportOutcome string

const (
	// ReportAnswered closes a report with an answer to its reporter.
	ReportAnswered ReportOutcome = "answered"
	// ReportDismissed closes a report with no change made.
	ReportDismissed ReportOutcome = "dismissed"
)

var reportKinds = []string{"names", "audio", "cover", "missing", "other"}

var (
	// ErrReportKind refuses a report of a kind that does not exist. Its
	// text names the ones that do.
	ErrReportKind = errors.New("kind must be one of " + strings.Join(reportKinds, ", "))
	// ErrReported refuses a member's second open report of one kind on
	// one album.
	ErrReported = errors.New("the member already has this report open")

	errNoOpenReport = errors.New("no such report is open")
)

// A Report is a problem User says Album has, or its track Track when
// that is not nil. Note is as [CleanNote] returned it.
type Report struct {
	User  identity.UserID
	Album id.ID
	Track *id.ID
	Kind  string
	Note  string
}

// OpenReport records r at at, in Unix microseconds, and returns the
// report's id. The caller has checked that r.User can see the album and
// that the track is one of its own.
func OpenReport(ctx context.Context, tx *store.Tx, r Report, at int64) (id.ID, error) {
	if !slices.Contains(reportKinds, r.Kind) {
		return id.ID{}, ErrReportKind
	}
	report := id.New()
	res, err := tx.Exec(ctx, `INSERT INTO queue_items (id, kind, user_id, album_id, track_id, report_kind, note, opened_at)
		VALUES (?, 'report', ?, ?, ?, ?, nullif(?, ''), ?)
		ON CONFLICT (album_id, user_id, report_kind) WHERE kind = 'report' AND closed_at IS NULL DO NOTHING`,
		report, r.User, r.Album, r.Track, r.Kind, r.Note, at)
	if err != nil {
		return id.ID{}, fmt.Errorf("open the report: %w", err)
	}
	opened, err := store.Affected(res)
	if err != nil {
		return id.ID{}, err
	}
	if !opened {
		return id.ID{}, ErrReported
	}
	return report, nil
}

// CloseReport closes report with the outcome admin decided. answer is
// what admin wrote to the reporter, as [CleanNote] returned it. The
// caller has checked in tx that the report is open.
func CloseReport(ctx context.Context, tx *store.Tx, report id.ID, admin identity.UserID, outcome ReportOutcome, answer string, at int64) error {
	res, err := tx.Exec(ctx, `UPDATE queue_items SET closed_at = ?, outcome = ?, decided_by = ?, answer = nullif(?, '')
		WHERE id = ? AND kind = 'report' AND closed_at IS NULL`, at, outcome, admin, answer, report)
	if err != nil {
		return fmt.Errorf("close the report: %w", err)
	}
	closed, err := store.Affected(res)
	if err != nil {
		return err
	}
	if !closed {
		return errNoOpenReport
	}
	return nil
}
