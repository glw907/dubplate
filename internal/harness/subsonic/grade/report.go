package grade

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Report is one graded session: every finding, sorted, and the ledger
// applied to them.
type Report struct {
	findings []finding // paired by index with ledger.Matches
	session  string
	sources  [2]string
	ledger   result
	// unvalidated counts the XML bodies the contract tier declared
	// unvalidated, keyed by endpoint and source.
	unvalidated map[string]int
	// skips is set when one graded source is dubplate, and says which
	// requests the assignment kept out of the oracle tier.
	skips *skips
}

// skips counts, by endpoint, the requests a grade of dubplate against one
// oracle did not send to the oracle tier.
type skips struct {
	oracle string
	// notAssigned holds the endpoints the assignment does not grant to
	// the oracle, and unmapped the endpoints it lacks.
	notAssigned, unmapped map[string]int
}

// Len returns the number of findings.
func (r *Report) Len() int { return len(r.findings) }

// Unledgered returns the number of findings no ledger row covers.
func (r *Report) Unledgered() int {
	n := 0
	for _, m := range r.ledger.Matches {
		if m == "" {
			n++
		}
	}
	return n
}

// Bytes renders the report. Two grades of one session under one ledger
// format to the same bytes.
func (r *Report) Bytes() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "session %s: %s against %s\n", r.session, r.sources[0], r.sources[1])
	byKind := map[findingKind]int{}
	for _, f := range r.findings {
		byKind[f.Kind]++
	}
	writeCounts(&b, fmt.Sprintf("findings: %d, unledgered %d", len(r.findings), r.Unledgered()), byKind)
	writeCounts(&b, "declared unvalidated xml bodies:", r.unvalidated)
	if r.skips != nil {
		writeCounts(&b, "not assigned to "+r.skips.oracle+":", r.skips.notAssigned)
		writeCounts(&b, "unmapped:", r.skips.unmapped)
	}
	writeCounts(&b, "ledger rows matched:", r.ledger.Counts)
	writeCounts(&b, "owed rows by slice:", r.ledger.Owed)
	request := ""
	for i, f := range r.findings {
		if f.Request != request {
			request = f.Request
			fmt.Fprintf(&b, "\n%s\n", request)
		}
		fmt.Fprintf(&b, "  %s %s\n", f.Kind, f.Path)
		for j, src := range f.Sources {
			fmt.Fprintf(&b, "    %s: %s\n", src, f.Values[j])
		}
		fmt.Fprintf(&b, "    ledger: %s\n", cmp.Or(r.ledger.Matches[i], "unledgered"))
	}
	return []byte(b.String())
}

// writeCounts writes heading on a line of its own, then one indented
// "key: count" line for each key of m in sorted order.
func writeCounts[K ~string](b *strings.Builder, heading string, m map[K]int) {
	b.WriteString(heading + "\n")
	for _, k := range slices.Sorted(maps.Keys(m)) {
		fmt.Fprintf(b, "  %s: %d\n", k, m[k])
	}
}
