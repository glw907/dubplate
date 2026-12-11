package musicbrainz

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxAttempts is one plus six retries, beets' own Retry(total=6)
// (beetsplug/_utils/requests.py:78-88).
const maxAttempts = 7

// retryableStatuses is urllib3's status_forcelist: 429, 500, 502, 503,
// 504. urllib3 also retries 413 with a Retry-After header
// (urllib3/util/retry.py:202); WS/2 never answers 413 to a GET.
var retryableStatuses = map[int]bool{
	http.StatusTooManyRequests:     true,
	http.StatusInternalServerError: true,
	http.StatusBadGateway:          true,
	http.StatusServiceUnavailable:  true,
	http.StatusGatewayTimeout:      true,
}

// sleep is the backoff wait, a variable so a test observes the schedule
// without spending wall time. It is a timer rather than a bare
// time.Sleep so a caller's context can cancel the wait.
var sleep = sleepReal

func sleepReal(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// maxBackoff is the longest wait between attempts: urllib3's ceiling on
// its computed backoff. urllib3 honors a Retry-After header in full;
// this client caps the header at maxBackoff too, since the header is
// outside input.
const maxBackoff = 120 * time.Second

// retryWait picks the wait before the next attempt: a delta-seconds
// Retry-After header wins over the computed backoff, up to maxBackoff,
// so one header cannot park a caller for hours. An HTTP-date
// Retry-After falls through to the computed backoff untouched:
// reducing an HTTP date to a duration needs the current time, which the
// engine never reads, and the computed backoff is already a
// bounded monotone schedule, so the date form degrades to a correct
// wait rather than to no wait at all.
func retryWait(retryAfter string, attempt int) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(retryAfter))
	if err != nil || seconds < 0 {
		return backoff(attempt)
	}
	if seconds > int(maxBackoff/time.Second) {
		return maxBackoff
	}
	return time.Duration(seconds) * time.Second
}

// backoff is urllib3's own schedule (urllib3/util/retry.py:309-326):
// zero when the consecutive-error run is one or less, then
// 500ms * 2^(n-1), capped at 120s with no jitter. attempt is the
// 1-indexed attempt that just failed, which is that run count.
func backoff(attempt int) time.Duration {
	if attempt <= 1 {
		return 0
	}
	return min(500*time.Millisecond*time.Duration(1<<(attempt-1)), maxBackoff)
}
