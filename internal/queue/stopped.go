package queue

// The reasons of the event that records that the admitter can't finish an
// album: a file changed after it moved into the library, the collection
// already holds the album or one of its tracks, or anything else.
const (
	StopChanged = "stopped_changed"
	StopHeld    = "stopped_held"
	StopOther   = "stopped"
)

// StoppedAlbums is a FROM clause's rows for the stopped albums that wait
// for an admin: an admission_moves row m, still open, and the
// submission_events row e of its latest stop. An album in flight has an
// open entry and no stop, and a failure that isn't a stop has its cause's
// text for a reason.
const StoppedAlbums = `admission_moves m JOIN submission_events e ON m.state = 'open' AND e.id = (
	SELECT x.id FROM submission_events x
	WHERE x.submission_id = m.submission_id AND x.kind = 'admission_failed'
		AND x.reason IN ('` + StopChanged + `', '` + StopHeld + `', '` + StopOther + `')
	ORDER BY x.seq DESC LIMIT 1)`
