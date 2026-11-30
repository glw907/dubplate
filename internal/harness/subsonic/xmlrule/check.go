// Package xmlrule is the XML tier of the OpenSubsonic harness. It checks
// a recorded XML response against the Subsonic 1.16.1 schema with
// xmllint, after projecting away the names the OpenSubsonic OpenAPI
// document adds to each schema type, and binds each response to what its
// endpoint answers. It is the XML twin of jsonrule.
//
// The schema ships without a license text, so no committed file carries
// its bytes: it lives in the user cache, pinned by size and sha256, and
// every consumer reads it through [Cached].
package xmlrule

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/getkin/kin-openapi/openapi3"
)

// ErrNotXML reports a binary success the operation declares: it is not
// an input to the XML tier.
var ErrNotXML = errors.New("not an xml response")

// Outcome is the result class of one check. Only [Valid] is a pass.
type Outcome string

const (
	// Valid means the projected body satisfies the schema, and the body
	// fits its endpoint.
	Valid Outcome = "valid"
	// Invalid means the result carries at least one violation.
	Invalid Outcome = "invalid"
	// NoRoute means the OpenAPI document declares no path for the
	// endpoint.
	NoRoute Outcome = "no-route"
	// Unvalidated means the body's payload element is outside the
	// schema's choice, so no authority covers it. It is never a pass.
	Unvalidated Outcome = "declared-unvalidated"
)

// Source names the check a violation came from.
type Source string

const (
	// SourceDocument marks a body the projection cannot walk: empty,
	// malformed, or namespace-prefixed.
	SourceDocument Source = "document"
	// SourceBinding marks a body that does not fit its endpoint, HTTP
	// status, or content type.
	SourceBinding Source = "binding"
	// SourceXSD marks a validity error xmllint reported against the XSD.
	SourceXSD Source = "xsd"
	// SourceResidual marks a name declared by neither the schema type at
	// its position nor that type's OpenAPI counterpart.
	SourceResidual Source = "residual"
)

// sourceRank orders violations sharing an ordinal.
var sourceRank = map[Source]int{SourceDocument: 0, SourceBinding: 1, SourceXSD: 2, SourceResidual: 3}

// Violation is one place a body departs from the XML contract.
type Violation struct {
	// Path locates the offending node in the grader's tree form: element
	// names from the envelope down, joined by "/", with an index after a
	// name its siblings repeat, and the attribute last when the violation
	// names one. An attribute of the envelope, or of an element no walk
	// could place, hangs off the envelope's name. Path is "" when the
	// violation names nothing below the envelope.
	Path    string
	Message string
	Source  Source
	// ordinal is the offending element's 1-based position in the
	// original body's document order; 1 is the envelope, and 0 means no
	// element could be located.
	ordinal int
	// attr is the attribute the violation names, or "".
	attr string
}

// Result is the outcome of one check. Violations is set only for
// [Invalid], in document order.
type Result struct {
	Outcome    Outcome
	Violations []Violation
}

// Checker checks XML responses against the Subsonic XSD, scoped by the
// OpenAPI document's additions, and against each endpoint's binding.
type Checker struct {
	schema  *schema
	xsdPath string
	// choice holds the payload elements the envelope's type admits.
	choice   map[string]bool
	bindings map[string]binding
	xmllint  *runner
}

// New returns a checker over the cached XSD and the OpenAPI document in
// openapi, which the caller has verified. It fails when the XSD is not
// cached or fails its pin, when the document lacks a schema the rename
// table names, and when xmllint is absent or not the pinned version.
func New(openapi []byte) (*Checker, error) {
	xsdPath, xsd, err := cached()
	if err != nil {
		return nil, err
	}
	run, err := systemXmllint()
	if err != nil {
		return nil, err
	}
	return newChecker(xsd, xsdPath, openapi, subsonicRenames, run)
}

func newChecker(xsd []byte, xsdPath string, openapi []byte, renames map[string]string, run *runner) (*Checker, error) {
	s, err := parseSchema(xsd)
	if err != nil {
		return nil, err
	}
	doc, err := openapi3.NewLoader().LoadFromData(openapi)
	if err != nil {
		return nil, fmt.Errorf("load openapi document: %w", err)
	}
	if err := s.addAdditions(doc, renames); err != nil {
		return nil, err
	}
	bindings, err := readBindings(doc, s.envelopeNames(envelopeMember))
	if err != nil {
		return nil, err
	}
	return &Checker{
		schema:   s,
		xsdPath:  xsdPath,
		choice:   s.choice(envelopeMember),
		bindings: bindings,
		xmllint:  run,
	}, nil
}

// Check validates one XML response to endpoint. A body that does not fit
// the endpoint is checked in full besides, so its schema errors are
// reported with the binding's. A non-XML answer to a binary endpoint
// wraps [ErrNotXML]; any other error is a failure of the tier itself,
// such as an xmllint run that could not finish.
func (c *Checker) Check(ctx context.Context, endpoint string, status int, contentType string, body []byte) (Result, error) {
	b, ok := c.bindings[endpoint]
	if !ok {
		return Result{Outcome: NoRoute}, nil
	}
	if b.binary && !xmlMedia(contentType) {
		return Result{}, fmt.Errorf("%w: %s answered %q", ErrNotXML, endpoint, contentType)
	}
	p, err := c.schema.project(body)
	if derr, ok := errors.AsType[*documentError](err); ok {
		return invalid(body, []Violation{{Message: derr.msg, Source: SourceDocument, ordinal: derr.ordinal}}), nil
	}
	if err != nil {
		return Result{}, err
	}

	violations := b.check(endpoint, status, contentType, p.env, c.choice)
	if len(violations) == 0 && b.unvalidated(p.env, c.choice) {
		return Result{Outcome: Unvalidated}, nil
	}

	errs, err := c.xmllint.validate(ctx, c.xsdPath, p.doc)
	if err != nil {
		return Result{}, err
	}
	for _, e := range errs {
		violations = append(violations, Violation{Message: e.msg, Source: SourceXSD, ordinal: p.lines[e.line], attr: e.attr})
	}
	violations = append(violations, p.residuals...)
	if len(violations) == 0 {
		return Result{Outcome: Valid}, nil
	}
	return invalid(body, violations), nil
}

// invalid sorts vs by ordinal and sets each one's Path from body's
// element paths. A violation of the document itself names no element,
// and a body whose elements cannot be walked places none.
func invalid(body []byte, vs []Violation) Result {
	slices.SortStableFunc(vs, func(a, b Violation) int {
		return cmp.Or(
			cmp.Compare(a.ordinal, b.ordinal),
			cmp.Compare(sourceRank[a.Source], sourceRank[b.Source]),
		)
	})
	paths, _ := elementPaths(body)
	for i := range vs {
		v := &vs[i]
		elem := ""
		if v.Source != SourceDocument && v.ordinal >= 2 && v.ordinal <= len(paths) {
			elem = paths[v.ordinal-1]
		}
		switch {
		case v.attr == "":
			v.Path = elem
		case elem == "":
			v.Path = envelopeMember + "/" + v.attr
		default:
			v.Path = elem + "/" + v.attr
		}
	}
	return Result{Outcome: Invalid, Violations: vs}
}
