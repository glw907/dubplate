package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/unidecode"
)

// browseMaxTracks is BROWSE_MAXTRACKS (beetsplug/musicbrainz.py:67),
// the track count beyond which album_for_id switches from a direct
// release fetch to the paged browse endpoint (:609-613). Issuing that
// alternate request is the client's work; this guard exists so a corpus
// case crossing the line is noticed the moment it lands, since nothing
// else in the pipeline would otherwise notice a lookup silently taking
// the untested path.
const browseMaxTracks = 500

// checkCaseWeights asserts that got, a committed case's echoed
// match.distance_weights, equals want key by key, naming the key and
// both values on any disagreement. No committed profile sets a match:
// key, so every committed case echoes the shipped defaults, and a
// transcription error in Tunables' own defaults shows up here directly
// rather than only through a distance mismatch.
func checkCaseWeights(caseID string, want, got map[string]float64) error {
	var errs []error
	for _, key := range sortedKeys(want) {
		g, ok := got[key]
		if !ok {
			errs = append(errs, fmt.Errorf("case %s: weights: %s: missing (want %v)", caseID, key, want[key]))
			continue
		}
		if g != want[key] {
			errs = append(errs, fmt.Errorf("case %s: weights: %s: got %v, want %v", caseID, key, g, want[key]))
		}
	}
	for _, key := range sortedKeys(got) {
		if _, ok := want[key]; !ok {
			errs = append(errs, fmt.Errorf("case %s: weights: %s: unexpected (not one of Tunables' defaults)", caseID, key))
		}
	}
	return errors.Join(errs...)
}

// checkCaseThresholds asserts that got, a committed case's echoed
// match thresholds and max_rec, equals want's shipped defaults.
func checkCaseThresholds(caseID string, want matcher.Tunables, got cassette.Thresholds) error {
	var errs []error
	if got.StrongRecThresh != want.StrongRecThresh {
		errs = append(errs, fmt.Errorf("case %s: strong_rec_thresh: got %v, want %v", caseID, got.StrongRecThresh, want.StrongRecThresh))
	}
	if got.MediumRecThresh != want.MediumRecThresh {
		errs = append(errs, fmt.Errorf("case %s: medium_rec_thresh: got %v, want %v", caseID, got.MediumRecThresh, want.MediumRecThresh))
	}
	if got.RecGapThresh != want.RecGapThresh {
		errs = append(errs, fmt.Errorf("case %s: rec_gap_thresh: got %v, want %v", caseID, got.RecGapThresh, want.RecGapThresh))
	}
	sameLevel := func(g string, w matcher.Recommendation) bool { return g == w.String() }
	if !maps.EqualFunc(got.MaxRec, want.MaxRec, sameLevel) {
		errs = append(errs, fmt.Errorf("case %s: max_rec: got %v, want %v", caseID, got.MaxRec, want.MaxRec))
	}
	return errors.Join(errs...)
}

// checkUnidecodeVersion asserts that manifest's pinned unidecode
// version equals the pinned version the binary builds its
// transliteration table from. This is the one place the corpus's own
// pin is read back against it, because reading the corpus from the
// harness is the direction the architectural invariant permits (see
// the depguard harness rule in .golangci.yml), and reading it from the
// engine would trip that same rule.
func checkUnidecodeVersion(manifest cassette.Manifest) error {
	if manifest.Unidecode != unidecode.Version {
		return fmt.Errorf("unidecode version: manifest pins %q, binary pins %q", manifest.Unidecode, unidecode.Version)
	}
	return nil
}

func sortedKeys(m map[string]float64) []string {
	return slices.Sorted(maps.Keys(m))
}

// checkNoReleaseReachesBrowseThreshold reads every committed corpus
// case's release-lookup responses under root, sums len(medium.tracks)
// across a release's own media, and fails naming the case, the
// release, and the count when any release reaches threshold. It reads
// every case rather than only the ledgered releases, because a corpus
// case crossing BROWSE_MAXTRACKS is exactly the event nobody would
// otherwise notice.
func checkNoReleaseReachesBrowseThreshold(root string, threshold int) error {
	dirs, err := caseDirs(root)
	if err != nil {
		return err
	}

	var errs []error
	for _, dir := range dirs {
		name := filepath.Base(dir)
		c, err := cassette.LoadCase(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("case %s: %w", name, err))
			continue
		}
		for _, req := range c.Requests {
			if !strings.HasPrefix(req.PathQuery, cassette.ReleaseLookupPrefix) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, req.Response))
			if err != nil {
				errs = append(errs, fmt.Errorf("case %s: read response %s: %w", name, req.Response, err))
				continue
			}
			var rel struct {
				ID    string `json:"id"`
				Media []struct {
					Tracks []json.RawMessage `json:"tracks"`
				} `json:"media"`
			}
			if err := json.Unmarshal(data, &rel); err != nil {
				errs = append(errs, fmt.Errorf("case %s: decode response %s: %w", name, req.Response, err))
				continue
			}
			count := 0
			for _, m := range rel.Media {
				count += len(m.Tracks)
			}
			if count >= threshold {
				errs = append(errs, fmt.Errorf("case %s: release %s: %d tracks reaches BROWSE_MAXTRACKS threshold %d", name, rel.ID, count, threshold))
			}
		}
	}
	return errors.Join(errs...)
}
