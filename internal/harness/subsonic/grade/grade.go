// Package grade compares what several servers answered to one recorded
// session and applies the divergence ledger to the differences found.
//
// A finding is one difference, or one failed check, in a session. The
// ledger adjudicates findings: a row says which differences are known and
// why, and a row that matches nothing is itself an error, so the ledger
// cannot outlive the behavior it describes.
//
// The golden grades the grader, not the oracles. A ledger row must never
// name a difference that exists between the oracles alone; only a row naming
// dubplate as one side is live.
package grade

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// errLibraryMismatch marks a pair of sources that served different
// fixture libraries, whose answers cannot be compared.
var errLibraryMismatch = errors.New("sources served different libraries")

// errCollectionMismatch marks a session recorded over other collections
// than the grader was given.
var errCollectionMismatch = errors.New("session was recorded over other collections")

// envelopePath is where a contract finding about a whole body sits: a
// body with no route, an undeclared status, or nothing to validate has no
// narrower place, and the envelope member is one every row can name.
const envelopePath = "subsonic-response"

// Config names the files a grade reads.
type Config struct {
	// Ledger is the divergence ledger, and Sessions the directory holding
	// the sessions its active rows name.
	Ledger, Sessions string
	// OpenAPI is the directory holding the pinned OpenAPI document.
	OpenAPI string
	// Manifest is the shape manifest: the fixture manifest whose albums
	// the assignment's album shapes must name. When Collections is empty,
	// it is also the one collection a session was served from.
	Manifest string
	// Collections is the ordered list of collections a graded session was
	// served from, with the names the recording gave them. The grader's
	// library is their union in list order.
	Collections []fixture.Collection
	// Assignment is the oracle assignment, which decides the oracle
	// tier's requests whenever a graded source is dubplate.
	Assignment string
}

// Grader grades recorded sessions against one ledger, one OpenAPI
// document, and one fixture library.
type Grader struct {
	ledger   *ledger
	contract *contract
	lib      *library
	assign   *assignment
	// digest is the combined library digest of the collections, which
	// every graded session must carry.
	digest string
}

// New loads everything cfg names. The OpenAPI document must match the
// pinned sha256.
func New(cfg Config) (*Grader, error) {
	l, err := loadLedger(cfg.Ledger, cfg.Sessions)
	if err != nil {
		return nil, err
	}
	c, err := loadContract(cfg.OpenAPI, pinnedDocSum)
	if err != nil {
		return nil, err
	}
	cols := cfg.Collections
	if len(cols) == 0 {
		cols = []fixture.Collection{{Name: fixture.DefaultCollectionName, Manifest: cfg.Manifest}}
	}
	built, digest, err := buildCollections(cols)
	if err != nil {
		return nil, err
	}
	shape, err := fixture.Load(cfg.Manifest)
	if err != nil {
		return nil, err
	}
	a, err := loadAssignment(cfg.Assignment, shape.Tracks())
	if err != nil {
		return nil, err
	}
	var tracks []fixture.Track
	names := make([]string, len(built))
	for i, b := range built {
		tracks = append(tracks, b.Library.Tracks()...)
		names[i] = b.Name
	}
	return &Grader{ledger: l, contract: c, lib: newLibrary(tracks, names), assign: a, digest: digest}, nil
}

// buildCollections builds cols with [fixture.BuildCollections]. Build is
// the only source of a library digest, so the libraries are written to a
// directory that is removed before it returns.
func buildCollections(cols []fixture.Collection) ([]fixture.BuiltCollection, string, error) {
	root, err := os.MkdirTemp("", "dubplate-grade-")
	if err != nil {
		return nil, "", fmt.Errorf("create build directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(root) }()
	return fixture.BuildCollections(root, cols)
}

// Grade grades the session in dir, comparing the two sources in pair.
// The session's name, the directory's base name, is the name ledger rows
// use.
//
// When one source is dubplate, the assignment decides which requests the
// oracle tier compares: a request to an endpoint the assignment does not
// grant to the other source, or lacks, is graded by the contract tier
// alone and counted in the report. A pair of oracles never consults the
// assignment.
//
// Grade returns no Report when the grade cannot be trusted. It refuses a
// source the session lacks. It refuses two sources recorded over different
// libraries, and names both digests. It refuses a session recorded over
// other collections than the grader's, and names both digests. It refuses
// a ledger row adjudicated against another oracle version. It returns the
// XML contract tier's failure, such as an xmllint run that could not
// finish, because a report without that tier would pass for a clean one.
//
// When an applied row matches nothing, Grade returns the Report and an
// error naming the stale row.
func (g *Grader) Grade(ctx context.Context, dir string, pair [2]string) (*Report, error) {
	s, err := session.Load(dir)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(dir)
	var missing []error
	for _, src := range pair {
		if _, ok := s.Sources[src]; !ok {
			missing = append(missing, fmt.Errorf("session %s has no source %q", name, src))
		}
	}
	if err := errors.Join(missing...); err != nil {
		return nil, err
	}
	if pair[0] == pair[1] {
		return nil, fmt.Errorf("grade %s against itself", pair[0])
	}
	left, right := s.Sources[pair[0]].LibraryDigest, s.Sources[pair[1]].LibraryDigest
	if left != right {
		return nil, fmt.Errorf("%w: %s %s, %s %s", errLibraryMismatch, pair[0], left, pair[1], right)
	}
	if left != g.digest {
		return nil, fmt.Errorf("%w: session %s carries library digest %s, collections %q combine to %s",
			errCollectionMismatch, name, left, g.lib.collections, g.digest)
	}
	var scopes []ledgerRow
	for _, r := range g.ledger.Rows {
		if classRules[r.Class].subtree && r.applies(name, pair) {
			scopes = append(scopes, r)
		}
	}
	oracleView, skipped := g.assigned(s, pair)
	findings := g.oracleTier(oracleView, pair, scopes)
	contractFound, unvalidated, err := g.contractTier(ctx, s, pair)
	if err != nil {
		return nil, err
	}
	findings = append(findings, contractFound...)
	slices.SortFunc(findings, compareFindings)
	res, err := g.ledger.apply(s, name, pair, findings)
	if errors.Is(err, errVersionMismatch) {
		return nil, err
	}
	return &Report{findings: findings, session: name, sources: pair, ledger: res, unvalidated: unvalidated, skips: skipped}, err
}

// assigned returns the view of s the oracle tier compares. For a pair
// that names dubplate it holds only the requests the assignment grants to
// the pair's oracle, and the skips report counts the rest; any other pair
// gets s whole and no report.
func (g *Grader) assigned(s *session.Session, pair [2]string) (*session.Session, *skips) {
	var oracleSource string
	switch {
	case pair[0] == sourceDubplate:
		oracleSource = pair[1]
	case pair[1] == sourceDubplate:
		oracleSource = pair[0]
	default:
		return s, nil
	}
	sk := &skips{oracle: oracleSource, notAssigned: map[string]int{}, unmapped: map[string]int{}}
	view := *s
	view.Requests = nil
	for _, req := range s.Requests {
		e, ok := g.assign.lookup(req.Endpoint)
		switch {
		case !ok:
			sk.unmapped[req.Endpoint]++
		case !e.Oracle.grants(oracleSource):
			sk.notAssigned[req.Endpoint]++
		default:
			view.Requests = append(view.Requests, req)
		}
	}
	return &view, sk
}

func compareFindings(a, b finding) int {
	return cmp.Or(
		cmp.Compare(a.Request, b.Request),
		cmp.Compare(a.Path, b.Path),
		cmp.Compare(a.Kind, b.Kind),
		slices.Compare(a.Sources, b.Sources),
		slices.Compare(a.Values, b.Values),
	)
}

// answerPair is one request's two answers, decoded.
type answerPair struct {
	req   session.Request
	trees [2]*node
}

// oracleTier diffs the pair's answers to every request. It decodes every
// answer first, seeds the id pairing from the session's resolution map,
// learns every pair the answers yield, and only then compares, so an id
// first paired by a later request is known to an earlier one.
func (g *Grader) oracleTier(s *session.Session, pair [2]string, scopes []ledgerRow) []finding {
	var found []finding
	var work []answerPair
	for _, req := range s.Requests {
		base := finding{Request: req.Key(), Endpoint: req.Endpoint, Format: req.Format, Sources: pair[:]}
		var resps [2]*session.Response
		for i, src := range pair {
			for k := range req.Responses {
				if req.Responses[k].Source == src {
					resps[i] = &req.Responses[k]
				}
			}
		}
		if resps[0] == nil || resps[1] == nil {
			f := base
			f.Kind, f.Path, f.Values = kindMissingSource, envelopePath, []string{answered(resps[0]), answered(resps[1])}
			found = append(found, f)
			continue
		}
		var w answerPair
		w.req = req
		var errs [2]error
		for i, r := range resps {
			w.trees[i], errs[i] = decode(r.Body, req.Format)
		}
		if errs[0] != nil || errs[1] != nil {
			f := base
			f.Kind, f.Path, f.Values = kindParse, envelopePath, []string{parseNote(req.Format, errs[0]), parseNote(req.Format, errs[1])}
			found = append(found, f)
			continue
		}
		work = append(work, w)
	}

	folders := [2]map[string]string{folderCollections(s, pair[0]), folderCollections(s, pair[1])}
	ids, reported := newPairing(), map[reportKey]bool{}
	for _, w := range work {
		d := g.differFor(w.req, pair, ids, reported, scopes)
		path := payloadPath(w.trees[0])
		for _, p := range w.req.Params {
			if bySource, ok := s.Resolutions[p.Value]; ok {
				ids.add(d.scope(path), spaceEntity, bySource[pair[0]], bySource[pair[1]])
			}
		}
	}
	for _, learn := range []bool{true, false} {
		for _, w := range work {
			d := g.differFor(w.req, pair, ids, reported, scopes)
			d.learn = learn
			ca := entityScope{endpoint: w.req.Endpoint, param: d.param, folders: folders[0]}
			cb := ca
			cb.folders = folders[1]
			d.compare("", "", w.trees[0], w.trees[1], ca, cb)
			found = append(found, d.found...)
		}
	}
	return found
}

// folderCollections returns the collection each music folder of source
// stands for, by folder id, as the session's collection resolutions
// record it.
func folderCollections(s *session.Session, source string) map[string]string {
	m := map[string]string{}
	for key, bySource := range s.Resolutions {
		if name, ok := strings.CutPrefix(key, "collection:"); ok && bySource[source] != "" {
			m[bySource[source]] = name
		}
	}
	return m
}

func (g *Grader) differFor(req session.Request, pair [2]string, ids *pairing, reported map[reportKey]bool, scopes []ledgerRow) *differ {
	d := &differ{
		lib: g.lib, ids: ids, reported: reported, scopes: scopes,
		request: req.Key(), endpoint: req.Endpoint, format: req.Format, sources: pair,
	}
	for _, p := range req.Params {
		if p.Name == "id" {
			d.param = p.Value
		}
	}
	return d
}

// payloadPath is the path of the one member an answer carries beside the
// envelope's own fields, where the entity a request names sits.
func payloadPath(root *node) string {
	env := root.fields[envelopePath]
	if env == nil || env.kind != kindObject {
		return envelopePath
	}
	var members []string
	for name, n := range env.fields {
		if n.kind == kindObject || n.kind == kindArray {
			members = append(members, name)
		}
	}
	if len(members) != 1 {
		return envelopePath
	}
	return envelopePath + "/" + members[0]
}

func answered(r *session.Response) string {
	if r == nil {
		return "no response"
	}
	return "status " + strconv.Itoa(r.Status)
}

func parseNote(format opensubsonic.Format, err error) string {
	if err == nil {
		return "parsed"
	}
	return string(format) + ": " + err.Error()
}
