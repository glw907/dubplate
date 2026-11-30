package grade

import "github.com/glw907/dubplate/internal/opensubsonic"

// findingKind names what a finding found.
type findingKind string

const (
	// kindValue is a leaf whose two values differ.
	kindValue findingKind = "value"
	// kindType is a leaf whose two sides differ in type or XML form.
	kindType findingKind = "type"
	// kindPresence is a member one side has and the other lacks.
	kindPresence findingKind = "presence"
	// kindOrder is an order-significant array whose two orders differ.
	kindOrder findingKind = "order"
	// kindIdentity is an id that pairs with two ids, or an entity that
	// pairs with none.
	kindIdentity findingKind = "identity"
	// kindMissingSource is a request only one source answered.
	kindMissingSource findingKind = "missing-source"
	// kindParse is a body that does not decode.
	kindParse findingKind = "parse"
	// kindContract is a body the OpenAPI document does not admit.
	kindContract findingKind = "contract"
)

// oracleTierKinds are the oracle-tier kinds a subtree row may suppress.
// The tier also reports kindMissingSource and kindParse, which stay out:
// a source that did not answer or an answer that does not decode is never
// a known divergence.
var oracleTierKinds = []findingKind{kindValue, kindType, kindPresence, kindOrder, kindIdentity}

// The source names a session gives the server under test and the two
// oracles.
const (
	sourceDubplate  = "dubplate"
	sourceNavidrome = "navidrome"
	sourceGonic     = "gonic"
)

// finding is one difference between sources, or one source's contract
// violation.
//
// Path is a "/"-separated list of segment names with no leading slash;
// an XML attribute and a child element take the same segment name as the
// JSON key, and an array element is its decimal index. A finding from the
// oracle tier carries the graded pair in Sources and one value per
// source in Values; a [kindContract] finding carries the one source whose
// body failed and that body's value.
type finding struct {
	// Request is the [session.Request.Key] of the request.
	Request  string
	Endpoint string
	Format   opensubsonic.Format
	Sources  []string
	Kind     findingKind
	Path     string
	Values   []string
}
