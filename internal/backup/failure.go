package backup

import (
	"errors"
	"fmt"
)

// The failure codes a job record carries. They are stored, and job
// records outlive a release, so a code's text never changes.
const (
	codeJobInvalid         = "job_invalid"
	codeRcloneMissing      = "rclone_missing"
	codeRemoteInvalid      = "remote_invalid"
	codeSnapshotFailed     = "snapshot_failed"
	codeReferenceFailed    = "reference_failed"
	codeLibraryMissing     = "library_missing"
	codeLibraryInvalid     = "library_invalid"
	codeLibraryUnreadable  = "library_unreadable"
	codeLibraryEmpty       = "library_empty"
	codeLibraryShort       = "library_short"
	codeLibraryChanging    = "library_changing"
	codePicturesMissing    = "pictures_missing"
	codePicturesInvalid    = "pictures_invalid"
	codePicturesUnreadable = "pictures_unreadable"
	codePicturesShort      = "pictures_short"

	// codeRcloneExit and codeRcloneSignal prefix rclone's exit status
	// and the lowercase name of the signal that killed it.
	codeRcloneExit   = "rclone_exit_"
	codeRcloneSignal = "rclone_signal_"

	// codeRcloneNotFound is rclone v1.74.3's exit on a directory not
	// found.
	codeRcloneNotFound = codeRcloneExit + "3"
)

// A failure is a run's failure as its job record carries it: a stable
// code and a message for a person.
type failure struct {
	code    string
	message string
}

func fail(code, format string, args ...any) *failure {
	return &failure{code: code, message: fmt.Sprintf(format, args...)}
}

func (f *failure) Error() string { return f.message }

// FailureCode returns the stable code a job record carries for f.
func (f *failure) FailureCode() string { return f.code }

// codeErr prefixes err's text with its failure code when it carries
// one, so an operator reading a restore's error sees the code a job
// record would carry.
func codeErr(err error) error {
	if f, ok := errors.AsType[*failure](err); ok {
		return fmt.Errorf("%s: %w", f.code, err)
	}
	return err
}
