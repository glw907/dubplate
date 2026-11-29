package unidecode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
)

// maxWheelSize bounds how much of a wheel download or offline file
// this package reads, well above Unidecode 1.4.0's actual size
// (235,837 bytes).
const maxWheelSize = 1 << 20 // 1 MiB

// errWheelTooLarge reports that a wheel download or file exceeded
// maxWheelSize.
var errWheelTooLarge = errors.New("wheel exceeds maximum size")

// FetchWheel downloads Unidecode 1.4.0's pinned wheel over client,
// refusing a non-200 response and any body [ReadWheel] refuses. The
// caller's ctx bounds the request; FetchWheel sets no timeout of its own.
func FetchWheel(ctx context.Context, client *http.Client) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, WheelURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build wheel request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get %s: unexpected status %s", WheelURL, resp.Status)
	}

	return ReadWheel(resp.Body)
}

// ReadWheel reads the pinned wheel from r and returns its bytes. It
// reads at most maxWheelSize+1 bytes, so an oversized source refuses
// before anything is hashed, and refuses bytes whose sha256 disagrees
// with WheelSHA256.
func ReadWheel(r io.Reader) ([]byte, error) {
	wheel, err := readCapped(r, maxWheelSize, errWheelTooLarge)
	if err != nil {
		return nil, err
	}
	if err := validateWheel(wheel); err != nil {
		return nil, err
	}
	return wheel, nil
}

// readCapped reads r to EOF, or returns errTooLarge for a source longer
// than limit bytes without buffering more than limit+1 of it.
func readCapped(r io.Reader, limit int, errTooLarge error) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errTooLarge
	}
	return data, nil
}

// WheelCachePath returns the workstation file the pinned wheel caches
// to, under the user's cache directory in a subdirectory named for
// this package.
func WheelCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate cache directory: %w", err)
	}
	return filepath.Join(dir, "unidecode", path.Base(WheelURL)), nil
}
