// Package cassette reads and writes the conformance corpus's case
// directories. A case directory holds case.json, encoded through
// [Case], and a responses/ directory of verbatim MusicBrainz response
// bodies. A case references each body by filename and never decodes it.
package cassette

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// caseFileName is the metadata file inside every case directory.
const caseFileName = "case.json"

// schemaVersion is the corpus/manifest.json schema this package reads.
// A bump revalidates the corpus like any other pin change.
const schemaVersion = "4"

// Case is one corpus case, loaded from its directory.
type Case struct {
	ID       string    `json:"id"`
	Input    Input     `json:"input"`   // items in pinned order
	Profile  string    `json:"profile"` // profile name under corpus/profiles ("estate", "stock")
	EvalDate string    `json:"eval_date"`
	Requests []Request `json:"requests"`
	Expected *Outcome  `json:"expected,omitempty"` // nil until derived
}

// Input is the matcher's input: synthetic beets items, file-free.
type Input struct {
	Items []ItemFields `json:"items"`
}

// ItemFields is the field bag one item carries into matching
// (title, artist, album, track, disc, length, year, mb ids, ...),
// serialized as a flat JSON object; length is set directly.
type ItemFields map[string]any

// Request is one logged reference request.
type Request struct {
	Method    string `json:"method"`
	PathQuery string `json:"path_query"` // in [CanonicalizePathQuery] form
	Response  string `json:"response"`   // response filename within the case dir
}

// Outcome is the reference record the shim emits for a case, decoded.
type Outcome struct {
	Recommendation string             `json:"recommendation"` // strong | medium | low | none
	Action         string             `json:"action"`         // apply | skip; executed via beets' own quiet-mode mapping
	EchoedDate     string             `json:"echoed_date"`    // the date the shim observed; must equal EvalDate
	ConfigHash     string             `json:"config_hash"`    // hash of the shim's effective config
	Weights        map[string]float64 `json:"weights"`        // match.distance_weights the run scored under
	Thresholds     Thresholds         `json:"thresholds"`     // match.*_thresh and max_rec the run scored under
	Candidates     []Candidate        `json:"candidates"`     // in beets' final order
	Assignment     map[int]int        `json:"assignment"`     // item index -> track index, best candidate
	ExtraItems     []int              `json:"extra_items"`    // unmatched item indexes, in beets' sort order
	ExtraTracks    []int              `json:"extra_tracks"`   // unmatched track indexes, in beets' sort order
	AppliedFields  map[string]any     `json:"applied_fields"` // post-apply in-memory item fields, best candidate
}

// Thresholds is match's recommendation-boundary config, echoed
// verbatim by the shim. MaxRec maps a penalty-key name to the
// recommendation level it caps a match at (for example
// "missing_tracks": "medium").
type Thresholds struct {
	StrongRecThresh float64           `json:"strong_rec_thresh"`
	MediumRecThresh float64           `json:"medium_rec_thresh"`
	RecGapThresh    float64           `json:"rec_gap_thresh"`
	MaxRec          map[string]string `json:"max_rec"`
}

// Candidate is one scored release candidate.
type Candidate struct {
	Source    string             `json:"source"`   // metadata source name ("MusicBrainz")
	AlbumID   string             `json:"album_id"` // the shared-subset key with Source
	Distance  float64            `json:"distance"`
	Penalties map[string]float64 `json:"penalties"` // per-key weighted distances
	Tracks    []float64          `json:"tracks"`    // per-track distances, assignment order
}

// Manifest pins everything the corpus's meaning depends on.
type Manifest struct {
	SchemaVersion string            `json:"schema_version"`
	Beets         string            `json:"beets"` // version and commit
	Unidecode     string            `json:"unidecode"`
	Jellyfish     string            `json:"jellyfish"`
	Lap           string            `json:"lap"`
	Numpy         string            `json:"numpy"`
	MediaFile     string            `json:"mediafile"` // the file-tags ledger's write/read-back layer
	ShimVersion   string            `json:"shim_version"`
	ProfileHashes map[string]string `json:"profile_hashes"` // profile name -> content hash
}

// LoadCase reads and validates the case directory at dir. case.json
// must parse into a [Case] with a non-empty ID, Profile, and EvalDate.
// Each request must be in canonical form, be the only request with its
// method and path, and name a readable response file inside dir, and
// every file under responses/ must be some request's response. Every
// error names the case.json path.
func LoadCase(dir string) (*Case, error) {
	path := filepath.Join(dir, caseFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read case: %w", err)
	}

	var c Case
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := c.validate(dir); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func (c *Case) validate(dir string) error {
	if c.ID == "" {
		return errors.New("missing id")
	}
	if c.Profile == "" {
		return errors.New("missing profile")
	}
	if c.EvalDate == "" {
		return errors.New("missing eval_date")
	}

	type key struct{ method, pathQuery string }
	seen := make(map[key]string, len(c.Requests))
	consumed := make(map[string]bool, len(c.Requests))
	for i, req := range c.Requests {
		if req.Method == "" {
			return fmt.Errorf("requests[%d]: missing method", i)
		}
		if canon := CanonicalizePathQuery(req.PathQuery); canon != req.PathQuery {
			return fmt.Errorf("requests[%d]: path_query %q is not canonical, want %q", i, req.PathQuery, canon)
		}
		k := key{req.Method, req.PathQuery}
		if prior, dup := seen[k]; dup {
			return fmt.Errorf("requests[%d]: %s %s is already logged with response %s", i, req.Method, req.PathQuery, prior)
		}
		seen[k] = req.Response
		if req.Response == "" {
			return fmt.Errorf("requests[%d]: missing response", i)
		}
		if err := checkResponse(dir, req.Response); err != nil {
			return fmt.Errorf("requests[%d]: %w", i, err)
		}
		consumed[filepath.Clean(req.Response)] = true
	}
	return checkNoOrphanResponses(dir, consumed)
}

// checkResponse opens the response file name inside dir and closes it
// unread. [os.OpenInRoot] refuses a name that escapes dir.
func checkResponse(dir, name string) error {
	f, err := os.OpenInRoot(dir, name)
	if err != nil {
		return fmt.Errorf("response %s: %w", name, err)
	}
	return f.Close()
}

func checkNoOrphanResponses(dir string, consumed map[string]bool) error {
	entries, err := os.ReadDir(filepath.Join(dir, responsesDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list responses: %w", err)
	}
	for _, e := range entries {
		name := filepath.Join(responsesDir, e.Name())
		if !e.IsDir() && !consumed[name] {
			return fmt.Errorf("response file %s is no request's response", name)
		}
	}
	return nil
}

// SaveCase encodes c to dir/case.json atomically, creating dir if
// needed. encoding/json sorts map keys, so the same Case always encodes
// to the same bytes. Response bodies are written by [WriteResponse].
func SaveCase(dir string, c *Case) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create case dir: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode case.json: %w", err)
	}
	data = append(data, '\n')

	if err := atomicfile.WriteFile(filepath.Join(dir, caseFileName), data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", caseFileName, err)
	}
	return nil
}

// ReleaseLookupPrefix is the WS/2 path a release lookup by id starts
// with. The search endpoint is /ws/2/release? and never matches it, so
// the prefix alone separates the two kinds of request a case logs.
const ReleaseLookupPrefix = "/ws/2/release/"

// maximalReleaseIncludes mirrors beets' RELEASE_INCLUDES, so a case
// already holds any field a later matcher change wants. The client's
// releaseIncludes is a second, independent definition, and the
// conformance run is what proves the two agree.
const maximalReleaseIncludes = "artists+media+recordings+release-groups+labels+" +
	"artist-credits+aliases+recording-level-rels+work-rels+work-level-rels+" +
	"artist-rels+isrcs+url-rels+release-rels+genres+tags"

// ReleaseLookupPathQuery returns the canonical path and query of the
// maximal release lookup for mbid. The inc= value is percent-encoded as
// Python's requests library encodes it for beets, so each joining "+"
// is "%2B" on the wire.
func ReleaseLookupPathQuery(mbid string) string {
	return CanonicalizePathQuery(ReleaseLookupPrefix + mbid +
		"?fmt=json&inc=" + url.QueryEscape(maximalReleaseIncludes))
}

// ReleaseLookupMBID is the inverse of [ReleaseLookupPathQuery]: it
// returns the release mbid r looks up by id, with ok false when r is
// not a release lookup or names no mbid. A search request never
// matches, since its path carries no slash after "release".
func (r Request) ReleaseLookupMBID() (mbid string, ok bool) {
	rest, ok := strings.CutPrefix(r.PathQuery, ReleaseLookupPrefix)
	if !ok {
		return "", false
	}
	mbid, _, _ = strings.Cut(rest, "?")
	return mbid, mbid != ""
}

// CanonicalizePathQuery returns the canonical form of a logged request:
// the path, untouched, and its raw "&"-joined key=value pairs sorted
// byte-wise. It never decodes and re-encodes a pair, because the wire
// forms beets sends ("%2B" inside inc= values, Lucene escapes in search
// queries) would not survive that round trip. Two strings that differ
// only in pair order canonicalize alike; any other difference,
// including a trailing slash, stays a difference.
func CanonicalizePathQuery(pathQuery string) string {
	path, query, hasQuery := strings.Cut(pathQuery, "?")
	if !hasQuery || query == "" {
		return path
	}
	pairs := strings.Split(query, "&")
	slices.Sort(pairs)
	return path + "?" + strings.Join(pairs, "&")
}

// LoadManifest reads the manifest at path. It must parse as a
// [Manifest] at the schema version this package reads and name a Beets
// pin. The venv pins are reconciled against a live venv at derivation
// time, not here.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("manifest %s: schema_version %q, want %q", path, m.SchemaVersion, schemaVersion)
	}
	if m.Beets == "" {
		return nil, fmt.Errorf("manifest %s has no beets version", path)
	}
	return &m, nil
}
