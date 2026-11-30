package grade

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
)

// errInvalidAssignment marks an assignment the loader refuses; the error
// carries every problem found.
var errInvalidAssignment = errors.New("invalid assignment")

// notServed is the slice of an endpoint dubplate answers with error 0.
const notServed = "not-served-0.8"

// oracle says which recorded server grades an endpoint beyond the
// contract tier, which every endpoint takes.
type oracle string

const (
	// oracleBoth: Navidrome is primary and gonic secondary.
	oracleBoth oracle = "both"
	// oracleNavidrome: Navidrome alone grades the endpoint.
	oracleNavidrome oracle = sourceNavidrome
	// oracleGonic: gonic alone grades the endpoint.
	oracleGonic oracle = sourceGonic
	// oracleContractOnly: neither oracle is a fair grader.
	oracleContractOnly oracle = "contract-only"
)

// oracles lists every oracle an endpoint entry may name.
var oracles = []oracle{oracleBoth, oracleNavidrome, oracleGonic, oracleContractOnly}

// grants reports whether o lets the oracle source grade an endpoint.
func (o oracle) grants(source string) bool {
	switch o {
	case oracleBoth:
		return source == sourceNavidrome || source == sourceGonic
	case oracleNavidrome:
		return source == sourceNavidrome
	case oracleGonic:
		return source == sourceGonic
	}
	return false
}

// endpointEntry assigns one endpoint of the pinned OpenAPI document.
type endpointEntry struct {
	Endpoint string `json:"endpoint"`
	Oracle   oracle `json:"oracle"`
	// Slice is the slice that first serves the endpoint, or [notServed].
	Slice  string `json:"slice"`
	Reason string `json:"reason"`
}

// areaEntry is one cross-cutting class of behavior the harness tests.
type areaEntry struct {
	Name   string `json:"name"`
	Slice  string `json:"slice"`
	Reason string `json:"reason"`
}

// agreementEntry is a behavior dubplate shares with both oracles. It
// suppresses nothing; its test is owed.
type agreementEntry struct {
	ID       string `json:"id"`
	Area     string `json:"area"`
	Behavior string `json:"behavior"`
	Evidence string `json:"evidence"`
	Test     string `json:"test"`
	// Slice is the slice whose plan builds the test.
	Slice string `json:"slice"`
}

// shapeEntry names the manifest album ("album artist/album") that carries
// one album shape.
type shapeEntry struct {
	Shape  string `json:"shape"`
	Album  string `json:"album"`
	Reason string `json:"reason"`
}

// notApplicableEntry is an album shape the library cannot hold.
type notApplicableEntry struct {
	Shape  string `json:"shape"`
	Reason string `json:"reason"`
}

// shapes holds, for each album shape an entry may name, the test that an
// album's tracks carry it.
var shapes = map[string]func([]fixture.Track) bool{
	"compilation": func(ts []fixture.Track) bool {
		return slices.ContainsFunc(ts, func(t fixture.Track) bool { return t.AlbumArtist == "Various Artists" })
	},
	"multi-disc": func(ts []fixture.Track) bool {
		return slices.ContainsFunc(ts, func(t fixture.Track) bool { return t.Disc > 1 })
	},
	"collaboration credit": func(ts []fixture.Track) bool {
		return slices.ContainsFunc(ts, func(t fixture.Track) bool { return len(t.Artists) > 1 })
	},
	"unicode": func(ts []fixture.Track) bool {
		return slices.ContainsFunc(ts, func(t fixture.Track) bool {
			return strings.ContainsFunc(t.AlbumArtist+t.Album+t.Title, func(r rune) bool { return r > unicode.MaxASCII })
		})
	},
}

// assignment is the loaded oracle assignment and area list. Only its file
// sets an endpoint's oracle.
type assignment struct {
	Endpoints     []endpointEntry      `json:"endpoints"`
	Areas         []areaEntry          `json:"areas"`
	Agreements    []agreementEntry     `json:"agreements"`
	AlbumShapes   []shapeEntry         `json:"album_shapes"`
	NotApplicable []notApplicableEntry `json:"not_applicable"`

	byEndpoint map[string]endpointEntry
}

// loadAssignment reads and validates the assignment at path against the
// albums tracks declares. Every problem found is reported in one error.
func loadAssignment(path string, tracks []fixture.Track) (*assignment, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read assignment: %w", err)
	}
	var a assignment
	if err := json.Unmarshal(raw, &a, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("decode assignment %s: %w", path, err)
	}
	if len(a.Endpoints) == 0 {
		return nil, fmt.Errorf("%w: %s: no endpoints", errInvalidAssignment, path)
	}
	if err := errors.Join(a.problems(tracks)...); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errInvalidAssignment, path, err)
	}
	a.byEndpoint = make(map[string]endpointEntry, len(a.Endpoints))
	for _, e := range a.Endpoints {
		a.byEndpoint[e.Endpoint] = e
	}
	return &a, nil
}

func (a *assignment) problems(tracks []fixture.Track) []error {
	var ps problemList
	a.checkEndpoints(&ps)
	a.checkAreas(&ps)
	a.checkAgreements(&ps)
	a.checkShapes(tracks, &ps)
	return ps
}

// checkEndpoints adds to ps each endpoint entry with an empty or
// repeated name, an unknown oracle, an empty slice or reason, or an
// oracle other than contract-only while the endpoint is not served.
func (a *assignment) checkEndpoints(ps *problemList) {
	seen := map[string]bool{}
	for i, e := range a.Endpoints {
		at := label("endpoint", i, e.Endpoint)
		switch {
		case e.Endpoint == "":
			ps.add("%s: empty name", at)
		case seen[e.Endpoint]:
			ps.add("%s: listed twice", at)
		}
		seen[e.Endpoint] = true
		if !slices.Contains(oracles, e.Oracle) {
			ps.add("%s: unknown oracle %q", at, e.Oracle)
		}
		if e.Slice == "" {
			ps.add("%s: empty slice", at)
		}
		if e.Reason == "" {
			ps.add("%s: empty reason", at)
		}
		if e.Slice == notServed && e.Oracle != oracleContractOnly {
			ps.add("%s: not served at launch, so oracle %q must be %q", at, e.Oracle, oracleContractOnly)
		}
	}
}

// checkAreas adds to ps each area with an empty or repeated name, or an
// empty slice or reason.
func (a *assignment) checkAreas(ps *problemList) {
	areas := map[string]bool{}
	for _, ar := range a.Areas {
		switch {
		case ar.Name == "":
			ps.add("area with no name")
		case areas[ar.Name]:
			ps.add("area %q: listed twice", ar.Name)
		}
		areas[ar.Name] = true
		if ar.Slice == "" || ar.Reason == "" {
			ps.add("area %q: empty slice or reason", ar.Name)
		}
	}
}

// checkAgreements adds to ps each agreement with an empty or repeated
// id, and each of its fields that is empty.
func (a *assignment) checkAgreements(ps *problemList) {
	agreements := map[string]bool{}
	for i, ag := range a.Agreements {
		at := label("agreement", i, ag.ID)
		switch {
		case ag.ID == "":
			ps.add("%s: empty id", at)
		case agreements[ag.ID]:
			ps.add("%s: listed twice", at)
		}
		agreements[ag.ID] = true
		ps.requireSet(at,
			field{"area", ag.Area}, field{"behavior", ag.Behavior}, field{"evidence", ag.Evidence},
			field{"test", ag.Test}, field{"slice", ag.Slice})
	}
}

// checkShapes adds to ps each album shape entry whose shape is unknown,
// whose album tracks does not hold, or whose album lacks the shape, and
// each shape entry, applicable or not, with an empty reason.
func (a *assignment) checkShapes(tracks []fixture.Track, ps *problemList) {
	albums := map[string][]fixture.Track{}
	for _, t := range tracks {
		key := t.AlbumArtist + "/" + t.Album
		albums[key] = append(albums[key], t)
	}
	for _, s := range a.AlbumShapes {
		has, known := shapes[s.Shape]
		ts, inLibrary := albums[s.Album]
		switch {
		case !known:
			ps.add("album shape %q: unknown shape", s.Shape)
		case !inLibrary:
			ps.add("album shape %q: album %q is not in the manifest", s.Shape, s.Album)
		case !has(ts):
			ps.add("album shape %q: album %q lacks the shape", s.Shape, s.Album)
		}
		if s.Reason == "" {
			ps.add("album shape %q: empty reason", s.Shape)
		}
	}
	for _, s := range a.NotApplicable {
		if s.Shape == "" || s.Reason == "" {
			ps.add("not-applicable shape %q: empty shape or reason", s.Shape)
		}
	}
}

// lookup returns the entry for endpoint, and whether the assignment
// has one.
func (a *assignment) lookup(endpoint string) (endpointEntry, bool) {
	e, ok := a.byEndpoint[endpoint]
	return e, ok
}
