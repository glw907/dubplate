package stack

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/opensubsonic"
)

// errNotReady marks an oracle whose scan never finished by the deadline.
var errNotReady = errors.New("oracle not ready")

// errTrackCount marks an oracle whose finished scan counted a different
// number of tracks than the manifest declares.
var errTrackCount = errors.New("scan track count differs from manifest")

// errFolderCount marks an oracle that lists a different number of music
// folders than the run has collections.
var errFolderCount = errors.New("music folder count differs from collections")

// probeTimeout bounds each request a readiness or library probe sends.
const probeTimeout = 5 * time.Second

// waitReady polls until the oracle answers ping, lists one music folder per
// collection, and reports a finished scan counting every collection's
// tracks, or the deadline passes.
func waitReady(ctx context.Context, cfg Config, o Oracle) error {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	c := o.Client(probeTimeout)
	want, total := len(cfg.Collections), cfg.total()
	finished := -1 // count of the last finished scan, -1 when none was seen
	folders := -1  // folder count of the last listing, -1 when none was seen
	err := pollUntil(ctx, func() bool {
		if _, err := c.Do(ctx, "ping", nil, opensubsonic.JSON); err != nil {
			return false
		}
		if n, err := musicFolders(ctx, c); err == nil {
			folders = n
		}
		scanning, count, err := scanStatus(ctx, c)
		if err != nil || scanning {
			return false
		}
		finished = count
		return count == total && folders == want
	})
	switch {
	case err == nil:
		return nil
	case folders >= 0 && folders != want:
		return fmt.Errorf("%w: oracle %s lists %d music folders, run has %d collections", errFolderCount, o.Name, folders, want)
	case finished >= 0:
		return fmt.Errorf("%w: oracle %s counted %d, manifest has %d", errTrackCount, o.Name, finished, total)
	}
	return fmt.Errorf("%w: %s scan did not finish: %w", errNotReady, o.Name, err)
}

// pollUntil calls ok every pollInterval until it reports true or ctx ends.
func pollUntil(ctx context.Context, ok func() bool) error {
	for !ok() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
	return nil
}

// get calls endpoint and decodes its JSON answer into into.
func get(ctx context.Context, c *opensubsonic.Client, endpoint string, into any) error {
	resp, err := c.Do(ctx, endpoint, nil, opensubsonic.JSON)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(resp.Body, into); err != nil {
		return fmt.Errorf("parse %s: %w", endpoint, err)
	}
	return nil
}

func musicFolders(ctx context.Context, c *opensubsonic.Client) (int, error) {
	var body struct {
		Response struct {
			MusicFolders struct {
				MusicFolder []struct{} `json:"musicFolder"`
			} `json:"musicFolders"`
		} `json:"subsonic-response"`
	}
	if err := get(ctx, c, "getMusicFolders", &body); err != nil {
		return 0, err
	}
	return len(body.Response.MusicFolders.MusicFolder), nil
}

func scanStatus(ctx context.Context, c *opensubsonic.Client) (scanning bool, count int, err error) {
	var body struct {
		Response struct {
			ScanStatus struct {
				Scanning bool `json:"scanning"`
				Count    int  `json:"count"`
			} `json:"scanStatus"`
		} `json:"subsonic-response"`
	}
	if err := get(ctx, c, "getScanStatus", &body); err != nil {
		return false, 0, err
	}
	st := body.Response.ScanStatus
	return st.Scanning, st.Count, nil
}
