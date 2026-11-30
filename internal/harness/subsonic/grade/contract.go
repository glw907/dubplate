package grade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/glw907/dubplate/internal/harness/subsonic/jsonrule"
	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/harness/subsonic/xmlrule"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// openapiFile is the pinned OpenAPI document's name in the data directory.
const openapiFile = "openapi.json"

// pinnedDocSum is the sha256 of the committed OpenAPI document. A
// re-pin replaces the file, its provenance record, and this sum together.
// Tests swap it.
var pinnedDocSum = "cb54c03c33835d132c555863e9771e30dfaa2930312853ca27dfece2ed46bfb6"

// contract is the pinned OpenAPI document's two checkers: the JSON
// checker, and the XML tier, which scopes the Subsonic XSD by the same
// document.
type contract struct {
	json *jsonrule.Checker
	xml  *xmlrule.Checker
}

// loadContract reads the OpenAPI document in dir, verifies its sha256
// against [pinnedDocSum], and returns both checkers over it. The XML tier reads the
// cached XSD and needs xmllint at its pinned version.
func loadContract(dir string) (*contract, error) {
	path := filepath.Join(dir, openapiFile)
	doc, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read openapi document: %w", err)
	}
	got := sha256.Sum256(doc)
	if hex.EncodeToString(got[:]) != pinnedDocSum {
		return nil, fmt.Errorf("openapi document %s has sha256 %x, want %s", path, got, pinnedDocSum)
	}
	c, err := jsonrule.New(doc)
	if err != nil {
		return nil, fmt.Errorf("openapi document %s: %w", path, err)
	}
	x, err := xmlrule.New(doc)
	if err != nil {
		return nil, fmt.Errorf("openapi document %s: %w", path, err)
	}
	return &contract{json: c, xml: x}, nil
}

// contractTier checks every answer either source of the pair gave against
// the OpenAPI document: JSON bodies through the OpenAPI checker, XML
// bodies through the XML tier. Any outcome but valid is a finding
// carrying that one source, except a body the XML tier declares
// unvalidated, which is tallied by endpoint and source instead. A failed
// XML tier ends the check with an error.
func (g *Grader) contractTier(ctx context.Context, s *session.Session, pair [2]string) ([]finding, map[string]int, error) {
	var found []finding
	unvalidated := map[string]int{}
	for _, req := range s.Requests {
		for _, resp := range req.Responses {
			if !slices.Contains(pair[:], resp.Source) {
				continue
			}
			base := finding{
				Request: req.Key(), Endpoint: req.Endpoint, Format: req.Format,
				Sources: []string{resp.Source}, Kind: kindContract, Path: envelopePath,
			}
			if req.Format != opensubsonic.JSON {
				fs, skipped, err := g.contractXML(ctx, req, resp, base)
				if err != nil {
					return nil, nil, fmt.Errorf("xml contract check of %s from %s: %w", req.Key(), resp.Source, err)
				}
				if skipped {
					unvalidated[req.Endpoint+" "+resp.Source]++
				}
				found = append(found, fs...)
				continue
			}
			found = append(found, g.contractJSON(req, resp, base)...)
		}
	}
	return found, unvalidated, nil
}

func (g *Grader) contractJSON(req session.Request, resp session.Response, base finding) []finding {
	res := g.contract.json.Check(http.MethodGet, "/rest/"+req.Endpoint, resp.Status, resp.ContentType, resp.Body)
	if res.Outcome != jsonrule.Invalid {
		if res.Outcome == jsonrule.Valid {
			return nil
		}
		base.Values = []string{string(res.Outcome)}
		return []finding{base}
	}
	// A body the contract check judged Invalid may not decode; a nil tree
	// makes tree.at return nil, which renders as the absent value.
	tree, _ := decode(resp.Body, opensubsonic.JSON)
	var found []finding
	for _, v := range res.Violations {
		f := base
		if v.Path != "" {
			f.Path = v.Path
		}
		f.Values = []string{tree.at(f.Path).render() + ": " + v.Message}
		found = append(found, f)
	}
	return found
}

// contractXML checks one XML answer. An endpoint the document declares no
// path for is the no-route finding the JSON tier gives, and a binary
// endpoint's non-XML answer has nothing for this tier to check. The
// second result reports a body declared unvalidated. Every other failure
// of the tier is an error.
func (g *Grader) contractXML(ctx context.Context, req session.Request, resp session.Response, base finding) (found []finding, unvalidated bool, err error) {
	res, err := g.contract.xml.Check(ctx, req.Endpoint, resp.Status, resp.ContentType, resp.Body)
	switch {
	case errors.Is(err, xmlrule.ErrNotXML):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case res.Outcome == xmlrule.NoRoute:
		base.Values = []string{string(xmlrule.NoRoute)}
		return []finding{base}, false, nil
	case res.Outcome == xmlrule.Unvalidated:
		return nil, true, nil
	}
	tree, _ := decode(resp.Body, opensubsonic.XML)
	for _, v := range res.Violations {
		f := base
		if v.Path != "" {
			f.Path = v.Path
		}
		f.Values = []string{tree.at(f.Path).render() + ": " + v.Message}
		found = append(found, f)
	}
	return found, false, nil
}
