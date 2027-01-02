package auth

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
)

var errSessionSignedOut = errors.New("session signed out")

// signOutRecordVersion labels the sign-out record layout, as
// [epochRecordVersion] does the epoch's.
const signOutRecordVersion = "dubplate-signout-1"

// signOutRecordLife is how long past its session's anchor a sign-out
// record is kept. It is the absolute cap's registered ceiling, not the
// cap in force, so raising the cap never revives a signed-out session.
const signOutRecordLife = 17520 * time.Hour

// recordSignOut makes [EpochStore.checkSignOut] refuse s and every
// refresh of it. The caller has verified s, so an unauthenticated value
// cannot fill the folder. The record has survived to disk when
// recordSignOut returns nil.
func (e *EpochStore) recordSignOut(s Session) error {
	path, err := e.signOutPath(s)
	if err != nil {
		return fmt.Errorf("record sign-out: %w", err)
	}
	expiresAt := s.AnchoredAt.Add(signOutRecordLife)
	if err := atomicfile.WriteFile(path, timeRecord(signOutRecordVersion, expiresAt), filePerm); err != nil {
		return fmt.Errorf("record sign-out: %w", err)
	}
	return nil
}

// checkSignOut refuses s when it has a sign-out record. The record's
// presence decides, whatever it holds, and a failed read refuses too.
func (e *EpochStore) checkSignOut(s Session) error {
	path, err := e.signOutPath(s)
	if err != nil {
		return fmt.Errorf("check sign-out: %w", err)
	}
	_, err = os.Stat(path)
	switch {
	case err == nil:
		return errSessionSignedOut
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("check sign-out: %w", err)
	}
}

// signOutPath names s's record by its anchor and address. A refresh keeps
// both, and the anchor tells a member's devices apart unless two signed
// in within one second. The anchor comes first because an address may
// hold any character and the digits may not.
func (e *EpochStore) signOutPath(s Session) (string, error) {
	value := strconv.FormatInt(s.AnchoredAt.Unix(), 10) + " " + s.Address
	return e.authDir.recordPath(signOutSubdir, recordID(signOutSubdir, value))
}

// RunSignOutSweep calls [EpochStore.SweepSignOuts] for every value
// received on tick, until ctx is done. The caller owns the ticker.
func (e *EpochStore) RunSignOutSweep(ctx context.Context, tick <-chan time.Time, now func() time.Time, logger *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			e.SweepSignOuts(now(), logger)
		}
	}
}

// SweepSignOuts removes the sign-out records expired at now. Its error is
// logged, never returned: a record left behind only refuses a session
// that has already ended.
func (e *EpochStore) SweepSignOuts(now time.Time, logger *slog.Logger) {
	sweep, err := e.sweepSignOuts(now)
	if err != nil {
		logger.Error("sign-out sweep failed", "reason", err.Error())
		return
	}
	logger.Info("sign-out sweep completed", "removed", sweep.removed, "malformed", sweep.malformed)
}

// A signOutSweep reports one sweep's counts. malformed counts the records
// kept because they could not be read or parsed.
type signOutSweep struct {
	removed   int
	malformed int
}

// sweepSignOuts removes every sign-out record whose expiry has passed at
// now. A record at exactly its expiry is kept, and so is one that cannot
// be read or parsed, since its presence may still refuse a live session.
func (e *EpochStore) sweepSignOuts(now time.Time) (signOutSweep, error) {
	dir := e.authDir.subdir(signOutSubdir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return signOutSweep{}, fmt.Errorf("sweep sign-outs: %w", err)
	}
	var sweep signOutSweep
	var errs []error
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			// A temp file renamed into place since the listing.
			continue
		}
		if err != nil {
			sweep.malformed++
			continue
		}
		expiresAt, err := parseTimeRecord(signOutRecordVersion, data)
		if err != nil {
			sweep.malformed++
			continue
		}
		if !now.After(expiresAt) {
			continue
		}
		if err := os.Remove(path); err != nil {
			errs = append(errs, err)
			continue
		}
		sweep.removed++
	}
	if len(errs) > 0 {
		return sweep, fmt.Errorf("sweep sign-outs: %w", errors.Join(errs...))
	}
	return sweep, nil
}
