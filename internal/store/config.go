package store

import (
	"errors"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/config"
)

// busyTimeoutThreshold is DUBPLATE_STORE_BUSY_TIMEOUT, which bounds how
// long any statement, in every open mode, waits inside SQLite on
// another connection's lock. The 15s default is long enough to ride out
// a snapshot or a migration holding the lock, short enough that a stuck
// writer surfaces as a failure rather than a hang.
var busyTimeoutThreshold = config.Threshold{
	Key:         "DUBPLATE_STORE_BUSY_TIMEOUT",
	Kind:        config.KindDuration,
	Default:     "15s",
	Form:        "a Go duration string, for example 15s",
	Description: "how long a statement waits on another connection's lock",
	Sensitivity: config.NotSensitive,
}

// busyTimeoutFloor and busyTimeoutCeiling bound
// DUBPLATE_STORE_BUSY_TIMEOUT. SQLite's _busy_timeout takes whole
// milliseconds, so the floor is 1ms: a positive duration under it would
// truncate to zero, no busy wait at all. The ceiling is the largest
// value a probe measured the driver's DSN parser
// (strconv.ParseInt(..., 10, 64) in sqlite.go) reading back unchanged;
// values above it read back as 0. The parsed value is compared at
// nanosecond precision, so 500us fails the floor even though it would
// round to a whole millisecond.
const (
	busyTimeoutFloor   = time.Millisecond
	busyTimeoutCeiling = 2147483647 * time.Millisecond
)

// migrationWaitThreshold is DUBPLATE_STORE_MIGRATION_WAIT: how
// long serve waits for the store lock before it exits naming the
// holders. A current store waits only on an exclusive holder,
// another start settling the store, since shared locks coexist; a
// migrating start waits on
// every shared holder, a backup's sync above all, which on a first run
// lasts hours. The 5m default outlasts every member verb and every
// snapshot copy a group-scale store takes and is far shorter than a
// first sync; the unit's restart policy retries a start that gave up.
var migrationWaitThreshold = config.Threshold{
	Key:         "DUBPLATE_STORE_MIGRATION_WAIT",
	Kind:        config.KindDuration,
	Default:     "5m",
	Form:        "a Go duration string, for example 5m",
	Description: "how long a start waits for the store lock before it gives up",
	Sensitivity: config.NotSensitive,
}

// migrationWaitFloor and migrationWaitCeiling bound
// DUBPLATE_STORE_MIGRATION_WAIT.
const (
	migrationWaitFloor   = time.Second
	migrationWaitCeiling = 24 * time.Hour
)

// LocalSnapshotKeepSetting is DUBPLATE_STORE_LOCAL_SNAPSHOT_KEEP:
// how many local pre-migration snapshot copies OpenServe's own keep
// bound retains. Its default of 3 holds the newest copy a rollback
// needs and two older copies for a bad upgrade found a release late,
// each a full store whose size doctor shows.
var LocalSnapshotKeepSetting = config.Setting{
	Key:         "DUBPLATE_STORE_LOCAL_SNAPSHOT_KEEP",
	Kind:        config.KindInt,
	Default:     "3",
	Form:        "an integer count of local snapshot copies to keep, for example 3",
	Apply:       config.ApplyNextOperation,
	Floor:       "1",
	Ceiling:     "100",
	Description: "how many local pre-migration snapshot copies the server keeps",
	Sensitivity: config.NotSensitive,
}

// Register registers the store's own thresholds and store-homed
// settings against reg.
func Register(reg *config.Registry) {
	reg.AddThreshold(busyTimeoutThreshold)
	reg.AddThreshold(migrationWaitThreshold)
	reg.AddSetting(LocalSnapshotKeepSetting)
}

// errOutOfRange marks a threshold that parsed but fell outside its
// range, as opposed to one that did not parse at all.
var errOutOfRange = errors.New("out of range")

// rangeError is an out-of-range refusal whose message is its own
// sentence and whose Unwrap is [errOutOfRange].
type rangeError string

func (e rangeError) Error() string { return string(e) }

func (e rangeError) Unwrap() error { return errOutOfRange }

// BusyTimeout resolves DUBPLATE_STORE_BUSY_TIMEOUT from environ and
// checks it against its range, naming a bound in milliseconds, the unit
// SQLite takes. A value that fails to parse is returned as
// [config.Threshold.Duration] reports it, a failure doctor's own
// threshold row already names.
func BusyTimeout(environ []string) (time.Duration, error) {
	return boundedDuration(environ, busyTimeoutThreshold, busyTimeoutFloor, busyTimeoutCeiling, func(d time.Duration) string {
		return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
	})
}

// MigrationWait resolves DUBPLATE_STORE_MIGRATION_WAIT from environ and
// checks it against its range.
func MigrationWait(environ []string) (time.Duration, error) {
	return boundedDuration(environ, migrationWaitThreshold, migrationWaitFloor, migrationWaitCeiling, time.Duration.String)
}

// boundedDuration parses th from environ and refuses a value outside
// floor and ceiling with a [rangeError] that names th's key and the
// bound it crossed, rendered by show.
func boundedDuration(environ []string, th config.Threshold, floor, ceiling time.Duration, show func(time.Duration) string) (time.Duration, error) {
	d, err := th.Duration(environ)
	if err != nil {
		return 0, err
	}
	switch {
	case d < floor:
		return 0, rangeError(th.Key + " must be at least " + show(floor))
	case d > ceiling:
		return 0, rangeError(th.Key + " must be at most " + show(ceiling))
	}
	return d, nil
}
