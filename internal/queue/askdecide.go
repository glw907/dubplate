package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// The outcomes an admin decides.
const (
	// AskRelease closes the ask of an upload matched to the release an
	// admin named.
	AskRelease AskOutcome = "release"
	// AskUnlisted closes the ask of an upload an admin put in the
	// unlisted collection.
	AskUnlisted AskOutcome = "unlisted"
	// AskBack closes the ask of an upload an admin handed back.
	AskBack AskOutcome = "back"
	// AskReject closes the ask of an upload an admin rejected.
	AskReject AskOutcome = "reject"
)

// checking is the condition, over a queue_items row i, of an open ask
// whose named release the probe has yet to take or drop.
const checking = `i.kind = 'ask' AND i.closed_at IS NULL AND i.named_by IS NOT NULL AND i.named_dropped_at IS NULL`

// errNoOpenAsk refuses to decide a submission no open ask covers.
var errNoOpenAsk = errors.New("the submission has no open ask")

// DecideAsk closes submission's open ask with the outcome admin decided,
// other than [AskRelease], which [TakeRelease] writes. answer is what
// admin wrote to the uploader, as [CleanNote] returned it.
func DecideAsk(ctx context.Context, tx *store.Tx, submission id.ID, admin identity.UserID, outcome AskOutcome, answer string, at int64) error {
	changed, err := updateAsk(ctx, tx, `UPDATE queue_items SET closed_at = ?, outcome = ?, decided_by = ?, answer = nullif(?, '')
		WHERE submission_id = ? AND kind = 'ask' AND closed_at IS NULL`, at, outcome, admin, answer, submission)
	if err == nil && !changed {
		err = errNoOpenAsk
	}
	return err
}

// NameRelease records that admin named a release for the upload of
// submission's open ask. The ask stays open until [TakeRelease] or
// [DropRelease] says how the release fared.
func NameRelease(ctx context.Context, tx *store.Tx, submission id.ID, admin identity.UserID, at int64) error {
	changed, err := updateAsk(ctx, tx, `UPDATE queue_items SET named_by = ?, named_at = ?, named_dropped_at = NULL
		WHERE submission_id = ? AND kind = 'ask' AND closed_at IS NULL`, admin, at, submission)
	if err == nil && !changed {
		err = errNoOpenAsk
	}
	return err
}

// TakeRelease closes submission's ask as [AskRelease], decided by the
// admin who named the release. It reports false, and writes nothing,
// when no admin's release is being checked.
func TakeRelease(ctx context.Context, tx *store.Tx, submission id.ID, at int64) (bool, error) {
	return updateAsk(ctx, tx, `UPDATE queue_items AS i SET closed_at = ?, outcome = ?, decided_by = i.named_by
		WHERE i.submission_id = ? AND `+checking, at, AskRelease, submission)
}

// DropRelease records that the release an admin named could not be
// taken, and leaves submission's ask open. It reports false, and writes
// nothing, when no admin's release is being checked.
func DropRelease(ctx context.Context, tx *store.Tx, submission id.ID, at int64) (bool, error) {
	return updateAsk(ctx, tx, `UPDATE queue_items AS i SET named_dropped_at = ?
		WHERE i.submission_id = ? AND `+checking, at, submission)
}

// ReleaseChecking reports whether an admin named the release submission
// is being matched to, which the probe has yet to take or drop.
func ReleaseChecking(ctx context.Context, h *store.Handle, submission id.ID) (bool, error) {
	var named bool
	if err := h.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM queue_items i WHERE i.submission_id = ? AND `+checking+`)`,
		submission).Scan(&named); err != nil {
		return false, fmt.Errorf("read who named the release: %w", err)
	}
	return named, nil
}

// updateAsk runs an update of one ask and reports whether it matched.
func updateAsk(ctx context.Context, tx *store.Tx, query string, args ...any) (bool, error) {
	res, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("update the ask: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count the asks updated: %w", err)
	}
	return n > 0, nil
}

// A Querier reads one row, as [store.Handle] and [store.Tx] each do.
type Querier[R interface{ Scan(...any) error }] interface {
	QueryRow(ctx context.Context, query string, args ...any) R
}

// Settled is how an ask stopped waiting for an admin. By is the display
// name of the admin who decided it, and Who that of the member who
// cancelled it; each is empty for any other outcome.
type Settled struct {
	Outcome AskOutcome
	By, Who string
}

// ReadSettled reads how submission's latest ask stopped waiting. An ask
// whose named release is being checked has stopped, as [AskRelease]. It
// reports false when the ask still waits, and when there is none.
func ReadSettled[R interface{ Scan(...any) error }](ctx context.Context, q Querier[R], submission id.ID) (Settled, bool, error) {
	var s Settled
	err := q.QueryRow(ctx, `SELECT CASE WHEN `+checking+` THEN 'release' ELSE coalesce(i.outcome, '') END,
			coalesce(a.display_name, ''), CASE WHEN i.outcome = 'cancelled' THEN u.display_name ELSE '' END
		FROM queue_items i JOIN users u ON u.id = i.user_id
		LEFT JOIN users a ON a.id = coalesce(i.decided_by, CASE WHEN `+checking+` THEN i.named_by END)
		WHERE i.submission_id = ? AND i.kind = 'ask'
		ORDER BY i.closed_at IS NULL DESC, i.opened_at DESC, i.id LIMIT 1`, submission).Scan(&s.Outcome, &s.By, &s.Who)
	if errors.Is(err, sql.ErrNoRows) {
		return Settled{}, false, nil
	}
	if err != nil {
		return Settled{}, false, fmt.Errorf("read how the ask stopped waiting: %w", err)
	}
	return s, s.Outcome != "", nil
}
