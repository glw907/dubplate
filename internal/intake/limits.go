package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// limits are the settings one create or extraction runs under, read
// before its Update: a setting read inside one would be read under the
// write lock. Byte counts are in bytes.
type limits struct {
	policy            gate.Policy
	sessionsPerMember int
	// groupQuotaBytes is the group's cap; zero sets none.
	groupQuotaBytes int64
	freeSpaceFloor  int64
}

// limitError is a create or an extraction refused by its first failing
// limit. For could_not_check, err is the failed free-space read.
type limitError struct {
	code reject.Code
	err  error
}

func (e *limitError) Error() string {
	if e.err != nil {
		return string(e.code) + ": " + e.err.Error()
	}
	return string(e.code)
}

func (e *limitError) Unwrap() error { return e.err }

// freeRead is one read of staging's free space. A failed read is
// carried rather than returned, because it answers only once every limit
// before the floor has passed.
type freeRead struct {
	bytes uint64
	err   error
}

func (s *submissions) readFree() freeRead {
	b, err := s.freeBytes(s.staging)
	return freeRead{bytes: b, err: err}
}

// checkCreate runs the create limits in order over tx, the transaction
// that writes the reservation, so no other create lands between their
// reads and that write: uploads switched off, the session count, then
// the space limits.
func checkCreate(ctx context.Context, tx *store.Tx, uploader identity.UserID, total int64, lim limits, free freeRead) error {
	var mayUpload, sessionCap sql.NullInt64
	err := tx.QueryRow(ctx, `SELECT may_upload, upload_concurrency_cap FROM member_overrides WHERE user_id = ?`,
		uploader).Scan(&mayUpload, &sessionCap)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read member overrides: %w", err)
	}
	if mayUpload.Valid && mayUpload.Int64 == 0 {
		return &limitError{code: reject.UploadsOff}
	}

	sessions := int64(lim.sessionsPerMember)
	if sessionCap.Valid {
		sessions = sessionCap.Int64
	}
	// A folder-admit run's rows carry its job and are no member's
	// session.
	var uploading int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM submissions WHERE user_id = ? AND state = ? AND job_id IS NULL`,
		uploader, stateUploading).Scan(&uploading); err != nil {
		return fmt.Errorf("count upload sessions: %w", err)
	}
	if uploading >= sessions {
		return &limitError{code: reject.TooManySessions}
	}
	return checkSpace(ctx, tx, uploader, id.ID{}, total, lim, free, true)
}

// checkSpace runs the space limits over tx for total more bytes reserved
// by uploader: the member's quota when override is true, the group's,
// and the floor. Each sum counts a folder-admit run's reservations
// (run_reservations) as open submissions. except is a submission whose
// own reservation total replaces, left out of every sum; the zero id
// leaves none out. A
// folder-admit run's create passes override false: an admin's run is
// never refused by a member's override.
func checkSpace(ctx context.Context, tx *store.Tx, uploader identity.UserID, except id.ID, total int64, lim limits,
	free freeRead, override bool) error {
	var quota sql.NullInt64
	if override {
		err := tx.QueryRow(ctx, `SELECT quota_bytes FROM member_overrides WHERE user_id = ?`, uploader).Scan(&quota)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read member quota: %w", err)
		}
	}
	skip := nullID(except)
	if quota.Valid {
		use, err := memberUse(ctx, tx, uploader, except)
		if err != nil {
			return err
		}
		if use+total > quota.Int64 {
			return &limitError{code: reject.OverQuota}
		}
	}

	if lim.groupQuotaBytes > 0 {
		held, err := catalog.TotalBytes(ctx, tx)
		if err != nil {
			return err
		}
		var reserved int64
		err = tx.QueryRow(ctx, `SELECT (SELECT coalesce(sum(reserved_bytes), 0) FROM submissions
			WHERE `+openSubmission+` AND id IS NOT ?1)
			+ (SELECT coalesce(sum(bytes), 0) FROM run_reservations WHERE id IS NOT ?1)`, skip).Scan(&reserved)
		if err != nil {
			return fmt.Errorf("read group reservations: %w", err)
		}
		if held+reserved+total > lim.groupQuotaBytes {
			return &limitError{code: reject.OverQuota}
		}
	}

	if free.err != nil {
		return &limitError{code: reject.CouldNotCheck, err: free.err}
	}
	// An upload's unwritten bytes are its reservation less its received
	// files, and a checking ZIP's are its reservation, the extracted
	// total once extraction reserves it. Partly written files count in
	// full, which errs toward refusing.
	var unwritten int64
	err := tx.QueryRow(ctx, `SELECT (SELECT coalesce(sum(CASE
			WHEN s.state = ?2 THEN s.reserved_bytes - coalesce((SELECT sum(f.size) FROM submission_files f
				WHERE f.submission_id = s.id AND f.received_at IS NOT NULL), 0)
			WHEN s.state = ?3 AND s.container = ?4 THEN s.reserved_bytes
			ELSE 0 END), 0)
		FROM submissions s WHERE s.id IS NOT ?1)
		+ (SELECT coalesce(sum(bytes), 0) FROM run_reservations WHERE id IS NOT ?1)`, skip, stateUploading, stateChecking, gate.ContainerZip).Scan(&unwritten)
	if err != nil {
		return fmt.Errorf("read unwritten bytes: %w", err)
	}
	available := int64(min(free.bytes, math.MaxInt64))
	if available-unwritten-total < lim.freeSpaceFloor {
		return &limitError{code: reject.NoSpace}
	}
	return nil
}

// memberUse is what counts against uploader's quota: the bytes of the
// tracks they added plus every open submission's and run's reservation,
// less except's.
func memberUse(ctx context.Context, tx *store.Tx, uploader identity.UserID, except id.ID) (int64, error) {
	charged, err := catalog.ChargedBytes(ctx, tx, uploader)
	if err != nil {
		return 0, err
	}
	var reserved int64
	err = tx.QueryRow(ctx, `SELECT (SELECT coalesce(sum(reserved_bytes), 0) FROM submissions
		WHERE user_id = ?1 AND `+openSubmission+` AND id IS NOT ?2)
		+ (SELECT coalesce(sum(bytes), 0) FROM run_reservations WHERE user_id = ?1 AND id IS NOT ?2)`,
		uploader, nullID(except)).Scan(&reserved)
	if err != nil {
		return 0, fmt.Errorf("read member use: %w", err)
	}
	return charged + reserved, nil
}

// reserveExtracted replaces a checking ZIP's reservation, its archive's
// size, with total, its members' extracted size, re-running the space
// limits with every other submission's bytes counted. A failing limit
// rejects the submission in the same Update and returns its code; a
// failed free-space read is gate.ErrCouldNotRun, which leaves the
// submission for check_unfinished with its archive kept.
func (s *submissions) reserveExtracted(ctx context.Context, sub id.ID, total int64, lim limits) (reject.Code, error) {
	free := s.readFree()
	var refused reject.Code
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		var uploader identity.UserID
		var current state
		err := tx.QueryRow(ctx, `SELECT user_id, state FROM submissions WHERE id = ?`, sub).Scan(&uploader, &current)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("read submission: %w", err)
		}
		if current != stateChecking {
			return fmt.Errorf("%w: reserving for a %s submission", errWrongState, current)
		}

		err = checkSpace(ctx, tx, uploader, sub, total, lim, free, true)
		var lr *limitError
		switch {
		case err == nil:
			if _, err := tx.Exec(ctx, `UPDATE submissions SET reserved_bytes = ?, updated_at = ? WHERE id = ?`, total, at, sub); err != nil {
				return fmt.Errorf("write extracted reservation: %w", err)
			}
			return nil
		case errors.As(err, &lr) && lr.code == reject.CouldNotCheck:
			return fmt.Errorf("%w: %w", gate.ErrCouldNotRun, lr.err)
		case errors.As(err, &lr):
			refused = lr.code
			return move(ctx, tx, sub, at, stateRejected, string(lr.code), stateChecking)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return refused, nil
}

// collectionAllowlist reads a collection's admission_format_allowlist
// by id.
const collectionAllowlist = `SELECT admission_format_allowlist FROM collections WHERE id = ?`

// effectiveAllowlist narrows bound, the formats the server admits, to
// those the collection row admits when its admission_format_allowlist
// names any: a collection may narrow the bound and never widen it. row
// is collectionAllowlist's result, from a transaction or the handle.
func effectiveAllowlist(row interface{ Scan(...any) error }, bound []string) ([]string, error) {
	var own sql.NullString
	if err := row.Scan(&own); err != nil {
		return nil, fmt.Errorf("read collection allowlist: %w", err)
	}
	return narrow(own, bound), nil
}

// narrow is bound less every format a collection's allowlist column own,
// comma-separated, does not name; a NULL column leaves bound whole.
func narrow(own sql.NullString, bound []string) []string {
	if !own.Valid {
		return bound
	}
	admits := strings.Split(own.String, ",")
	for i := range admits {
		admits[i] = strings.TrimSpace(admits[i])
	}
	return slices.DeleteFunc(slices.Clone(bound), func(name string) bool {
		return !slices.Contains(admits, name)
	})
}
