package queue

// The reasons of the event that records that the admitter can't finish an
// album: a file changed after it moved into the library, the collection
// already holds the album or one of its tracks, or anything else.
const (
	StopChanged = "stopped_changed"
	StopHeld    = "stopped_held"
	StopOther   = "stopped"
)

// StopWaits is the condition, over an admission_moves row m and a
// submission_events row e, of a stopped album that waits for an admin,
// with e its latest stop. An album still in flight has an open entry and
// no stop, and a failure that isn't a stop has its cause for a reason.
const StopWaits = `m.state = 'open' AND e.id = (SELECT x.id FROM submission_events x
	WHERE x.submission_id = m.submission_id AND x.kind = 'admission_failed'
		AND x.reason IN ('` + StopChanged + `', '` + StopHeld + `', '` + StopOther + `')
	ORDER BY x.seq DESC LIMIT 1)`
