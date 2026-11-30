// Package jsonrule checks a recorded JSON response against an OpenAPI
// document. It is the JSON twin of xmlrule.
//
// The caller supplies the document's bytes; the package reads no file and
// embeds none. A check reports an [Outcome], and only [Valid] is a pass.
// The checker finds the response's schema itself and validates the body
// against it, so a response it cannot validate is reported as
// [Unvalidated], never as a pass.
//
// When a body's subsonic-response member names a status, the violations
// of a failed oneOf are limited to the branches whose status enum admits
// it.
package jsonrule

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// Outcome is the result class of one check. Only [Valid] is a pass.
type Outcome string

const (
	// Valid means the body satisfies the document's schema.
	Valid Outcome = "valid"
	// Invalid means the body violates the schema, is empty, is not JSON,
	// or arrived under a content type the document does not declare.
	Invalid Outcome = "invalid"
	// NoRoute means the document declares no operation for the method
	// and path.
	NoRoute Outcome = "no-route"
	// UndeclaredStatus means the operation declares neither the status nor
	// a default response.
	UndeclaredStatus Outcome = "undeclared-status"
	// Unvalidated means nothing was validated: the response has no
	// content entry or no schema, or the request was a HEAD, which
	// carries no body.
	Unvalidated Outcome = "unvalidated"
)

// Violation is one place a body departs from its schema.
type Violation struct {
	// Path locates the offending value in the grader's tree form: its
	// member names and array indexes from the document root, joined by
	// "/", and "" for the root itself.
	Path string
	// Message says how the value departs from the schema.
	Message string
}

// Result is the outcome of a check; Violations is set only for [Invalid].
type Result struct {
	Outcome    Outcome
	Violations []Violation
}

// Checker validates responses against one OpenAPI document.
type Checker struct {
	router routers.Router
	opts   []openapi3.SchemaValidationOption
}

// New loads the OpenAPI document in spec. Its servers are cleared, so a
// check routes by path alone.
func New(spec []byte) (*Checker, error) {
	doc, err := openapi3.NewLoader().LoadFromData(spec)
	if err != nil {
		return nil, fmt.Errorf("load openapi document: %w", err)
	}
	// A server URL of "{url}" consumes input up to the next "/", so a full
	// URL never matches a path such as /rest/ping.
	doc.Servers = nil
	router, err := legacy.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("route openapi document: %w", err)
	}
	opts := []openapi3.SchemaValidationOption{openapi3.MultiErrors(), openapi3.VisitAsResponse()}
	if doc.IsOpenAPI31OrLater() {
		opts = append(opts, openapi3.EnableJSONSchema2020())
	}
	return &Checker{router: router, opts: opts}, nil
}

// Check validates one response to the operation at method and path.
// contentType is the response's Content-Type header value.
func (c *Checker) Check(method, path string, status int, contentType string, body []byte) Result {
	if method == http.MethodHead {
		return Result{Outcome: Unvalidated}
	}
	route, _, err := c.router.FindRoute(&http.Request{Method: method, URL: &url.URL{Path: path}})
	if err != nil {
		return Result{Outcome: NoRoute}
	}
	responses := route.Operation.Responses
	ref := responses.Status(status)
	if ref == nil {
		ref = responses.Default()
	}
	if ref == nil {
		return Result{Outcome: UndeclaredStatus}
	}
	if ref.Value == nil || len(ref.Value.Content) == 0 {
		return Result{Outcome: Unvalidated}
	}
	media := ref.Value.Content.Get(contentType)
	if media == nil {
		return invalid(Violation{Message: fmt.Sprintf("content type %q is not declared for the response", contentType)})
	}
	if media.Schema == nil || media.Schema.Value == nil {
		return Result{Outcome: Unvalidated}
	}
	if len(body) == 0 {
		return invalid(Violation{Message: "empty body"})
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return invalid(Violation{Message: fmt.Sprintf("body is not JSON: %v", err)})
	}
	err = media.Schema.Value.VisitJSON(decoded, c.opts...)
	if err == nil {
		return Result{Outcome: Valid}
	}
	out := appendViolations(nil, err, claimedStatus(decoded))
	slices.SortFunc(out, func(a, b Violation) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Message, b.Message))
	})
	return invalid(slices.Compact(out)...)
}

func invalid(v ...Violation) Result { return Result{Outcome: Invalid, Violations: v} }

// claimedStatus returns the status the body's subsonic-response member
// declares, or "" when it declares none.
func claimedStatus(decoded any) string {
	root, _ := decoded.(map[string]any)
	resp, _ := root["subsonic-response"].(map[string]any)
	status, _ := resp["status"].(string)
	return status
}

// appendViolations appends a violation for every leaf of err to dst and
// returns the extended slice. A failed oneOf reports one error per
// branch; when the body claims a status, only the branches whose status
// enum holds it are kept, so a success body is not also reported against
// the failure branch.
func appendViolations(dst []Violation, err error, claimed string) []Violation {
	switch e := err.(type) {
	case openapi3.MultiError:
		for _, sub := range e {
			dst = appendViolations(dst, sub, claimed)
		}
	case *openapi3.SchemaError:
		var branches openapi3.MultiError
		if e.Origin != nil && errors.As(e.Origin, &branches) {
			for _, b := range pickBranches(e.Schema, branches, claimed) {
				dst = appendViolations(dst, b, claimed)
			}
			return dst
		}
		dst = append(dst, Violation{Path: strings.Join(e.JSONPointer(), "/"), Message: cmp.Or(e.Reason, e.SchemaField)})
	default:
		dst = append(dst, Violation{Message: err.Error()})
	}
	return dst
}

// pickBranches filters the per-branch errors of a failed oneOf. Entry i
// belongs to OneOf[i] only when every branch failed, which holds exactly
// when the counts agree.
func pickBranches(schema *openapi3.Schema, branches openapi3.MultiError, claimed string) []error {
	if claimed == "" || schema == nil || len(branches) != len(schema.OneOf) {
		return branches
	}
	var kept []error
	for i, b := range branches {
		if branch := schema.OneOf[i].Value; branch != nil && slices.Contains(statusEnum(branch), any(claimed)) {
			kept = append(kept, b)
		}
	}
	if len(kept) == 0 {
		return branches
	}
	return kept
}

// statusEnum returns the enum of the schema's status property, looking
// through allOf members.
func statusEnum(s *openapi3.Schema) []any {
	if p := s.Properties["status"]; p != nil && p.Value != nil && len(p.Value.Enum) > 0 {
		return p.Value.Enum
	}
	for _, m := range s.AllOf {
		if m.Value == nil {
			continue
		}
		if enum := statusEnum(m.Value); enum != nil {
			return enum
		}
	}
	return nil
}
