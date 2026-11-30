package stack

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// errRefNotPinned marks an image reference that carries no sha256 digest.
var errRefNotPinned = errors.New("image reference is not digest-pinned")

// errDigestFile marks a digest file that is absent, empty, or malformed.
var errDigestFile = errors.New("bad image digest file")

// errDigestMismatch marks a running image whose inspect output does not
// carry the pinned digest.
var errDigestMismatch = errors.New("running image does not carry the pinned digest")

var pinned = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

// digestFile names the oracle images by repository and digest.
type digestFile struct {
	Navidrome string `json:"navidrome"`
	Gonic     string `json:"gonic"`
}

// loadDigests reads the digest file at path. Every reference must end in
// "@sha256:" and 64 hex digits; a tag is never enough, because a tag can
// move under a recorded session. A file with several bad references
// names each.
func loadDigests(path string) (digestFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return digestFile{}, fmt.Errorf("%w: %s: %w", errDigestFile, path, err)
	}
	if len(data) == 0 {
		return digestFile{}, fmt.Errorf("%w: %s is empty", errDigestFile, path)
	}
	var pins digestFile
	if err := json.Unmarshal(data, &pins, json.RejectUnknownMembers(true)); err != nil {
		return digestFile{}, fmt.Errorf("%w: %s: %w", errDigestFile, path, err)
	}
	if err := pins.check(); err != nil {
		return digestFile{}, fmt.Errorf("%s: %w", path, err)
	}
	return pins, nil
}

// check reports every reference that is absent or lacks a digest.
func (d digestFile) check() error {
	var errs []error
	for _, m := range []struct{ name, ref string }{{"navidrome", d.Navidrome}, {"gonic", d.Gonic}} {
		switch {
		case m.ref == "":
			errs = append(errs, fmt.Errorf("%w: no %s member", errDigestFile, m.name))
		case !pinned.MatchString(m.ref):
			errs = append(errs, fmt.Errorf("%w: %q", errRefNotPinned, m.ref))
		}
	}
	return errors.Join(errs...)
}

// ImageDigest inspects the image o's container is running and returns the
// pinned digest, taken from the inspect output: the image's Digest field
// or the digest half of one of its RepoDigests. It refuses an Oracle that
// is not one of s.Oracles, and an image where neither field carries the
// digest o's image reference pins, so a container started from a moved or
// substituted image never records.
func (s *Stack) ImageDigest(ctx context.Context, o Oracle) (string, error) {
	if !slices.ContainsFunc(s.Oracles, func(x Oracle) bool { return x.container == o.container }) {
		return "", fmt.Errorf("oracle %q is not one this stack started", o.Name)
	}
	_, pin, _ := strings.Cut(o.image, "@")
	if pin == "" {
		// An empty pin would match an image whose inspect reports no digest.
		return "", fmt.Errorf("%w: %s names no digest", errDigestMismatch, o.image)
	}
	id, err := s.runPodman(ctx, nil, "container", "inspect", "--format", "{{.Image}}", o.container)
	if err != nil {
		return "", err
	}
	out, err := s.runPodman(ctx, nil, "image", "inspect", strings.TrimSpace(id))
	if err != nil {
		return "", err
	}
	var infos []struct {
		Digest      string
		RepoDigests []string
	}
	if err := json.Unmarshal([]byte(out), &infos); err != nil {
		return "", fmt.Errorf("%w: %s: parse inspect output: %v", errDigestMismatch, o.image, err)
	}
	var seen []string
	for _, info := range infos {
		seen = append(seen, fmt.Sprintf("Digest %q RepoDigests %q", info.Digest, info.RepoDigests))
		if info.Digest == pin {
			return pin, nil
		}
		for _, rd := range info.RepoDigests {
			if _, d, ok := strings.Cut(rd, "@"); ok && d == pin {
				return pin, nil
			}
		}
	}
	return "", fmt.Errorf("%w: %s: inspect reports %s", errDigestMismatch, o.image, strings.Join(seen, "; "))
}
