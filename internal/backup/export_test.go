package backup

import (
	"context"
	"time"
)

// RemoteStatus lets the external tests run the remote row's probe
// under a bound of their own, which [DoctorRows] fixes.
func RemoteStatus(ctx context.Context, environ []string, timeout time.Duration) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return remoteStatus(ctx, environ)
}
