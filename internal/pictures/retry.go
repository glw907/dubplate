package pictures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/tokens"
)

// retrySchedule is how long a row waits after each walk that kept no
// picture and met a failed source, before it is walked again: after the
// first such walk 1 minute, then 5 minutes, 30 minutes, 2 hours, 12
// hours, and then 24 hours, eight tries in all. A row whose eighth try
// fails rests until the plan changes.
var retrySchedule = []time.Duration{
	time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour,
	24 * time.Hour, 24 * time.Hour, 24 * time.Hour,
}

// A walkRecord is the retry columns one walk's outcome sets on its row:
// tries, next_try_at in Unix microseconds or nil, and walked_plan.
type walkRecord struct {
	tries int
	next  any
	plan  string
}

// record returns the walk record of res, a walk under plan of a row
// that had already failed prior walks in a row under that plan. A walk
// that kept a picture ends the matter even when a source before it
// failed, and one that kept none with no failure is final; neither
// schedules a try. A walk that kept none and met a failure schedules the
// next try by retrySchedule, or none once the row has used its tries.
func (s *Store) record(res walkResult, prior int, plan string) walkRecord {
	if res.kept != nil || len(res.failed) == 0 {
		return walkRecord{plan: plan}
	}
	tries := prior + 1
	if tries > len(retrySchedule) {
		return walkRecord{tries: tries, plan: plan}
	}
	return walkRecord{tries: tries, next: s.now().Add(retrySchedule[tries-1]).UnixMicro(), plan: plan}
}

// priorTries is the failed walks a none row carries into its next walk
// under plan: its tries when its last walk ran under plan, and none when
// the plan has changed since, so a new plan starts the schedule afresh.
func priorTries(tries int, walked *string, plan string) int {
	if walked == nil || *walked != plan {
		return 0
	}
	return tries
}

// digest returns the plan a walk now runs under, as the hex SHA-256 of
// the four source lists as stored and of which sources have a usable
// token saved. Two walks under one digest ask the same sources in the
// same order. A caller reads it before it builds a walk's steps, so a
// change between the two reads leaves a digest older than the steps,
// and the row is walked once more rather than never.
func (p planner) digest(ctx context.Context) (string, error) {
	l, err := p.lists(ctx)
	if err != nil {
		return "", err
	}
	// Every name is from a closed vocabulary spelled in lowercase letters
	// and the low line, so no value can forge a separator below.
	var b strings.Builder
	for _, list := range []struct {
		name  string
		names []string
	}{
		{"cover_order", l.coverOrder}, {"cover_on", l.coverOn},
		{"photo_order", l.photoOrder}, {"photo_on", l.photoOn},
	} {
		fmt.Fprintf(&b, "%s=%s\n", list.name, strings.Join(list.names, ","))
	}
	b.WriteString("tokens=")
	for _, name := range tokens.Sources() {
		// An unreadable token file counts as unset, as the plan passes
		// its source over.
		_, set, err := p.tokens.Values(name)
		if err == nil && set {
			fmt.Fprintf(&b, "%s,", name)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:]), nil
}
