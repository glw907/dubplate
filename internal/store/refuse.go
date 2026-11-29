package store

import "fmt"

// stateError is a refusal carrying the inspect state it reports as.
type stateError struct {
	state State
	err   error
}

func (e *stateError) Error() string { return e.err.Error() }

// Unwrap returns the formatted error itself, so a cause named with %w
// stays in the chain even when the format wraps more than one.
func (e *stateError) Unwrap() error { return e.err }

// refusal returns a stateError reporting as s. It calls [fmt.Errorf]
// directly because go vet admits %w only there.
func refusal(s State, format string, args ...any) error {
	return &stateError{state: s, err: fmt.Errorf(format, args...)}
}

// noStore is the refusal of a mode that never creates a store.
func noStore(l leaf) error {
	return refusal(StateAbsent, "no store at %s: start serve first", l.dbPath)
}

// interruptedCreate is how inspect and write mode report a first
// create a crash stopped, which only serve completes.
func interruptedCreate(l leaf) error {
	return refusal(StateNotAStore, "%s is an unfinished create, not a store: start serve to finish creating it", l.dbPath)
}

// newerStore is the refusal of a store above the binary's version.
func newerStore(l leaf, version, head int) error {
	return refusal(StateNewer, "%s", newerThanBinary("store "+l.dbPath, version, head))
}

// newerRestored is the refusal of a restored store above the binary's
// version, naming the binary that can resume the restore.
func newerRestored(path string, version, head int) error {
	return fmt.Errorf("%s: resume with a binary at version %d or above", newerThanBinary("restored store "+path, version, head), version)
}

// newerThanBinary words the refusal of what, a store or a copy of one,
// at a version above the binary's head.
func newerThanBinary(what string, version, head int) string {
	return fmt.Sprintf("%s at version %d is newer than this binary's version %d", what, version, head)
}

// belowAnyVersion words the refusal of a negative user_version, which
// no migration sets.
func belowAnyVersion(version int64) string {
	return fmt.Sprintf("user_version %d is below any version a migration sets", version)
}
