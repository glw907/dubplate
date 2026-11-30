package grade

import "slices"

// idSpace separates the ids of entities from the ids of cover art, since
// a server may use one string for an album and for its cover.
type idSpace uint8

const (
	spaceEntity idSpace = iota
	spaceCover
)

func spaceOf(member string) idSpace {
	if member == "coverArt" {
		return spaceCover
	}
	return spaceEntity
}

type tableKey struct {
	scope string // the subtree row id, or "" for the session-wide table
	space idSpace
}

// idTable is the pairing between the two sources' ids in one scope and
// space, in both directions.
type idTable struct {
	fwd, back map[string][]string
}

// pairing holds every id pair the grader has learned. A pair learned
// inside a subtree row's scope is filed under that row and is
// visible only to comparisons inside the same scope.
type pairing struct {
	tables map[tableKey]*idTable
}

func newPairing() *pairing {
	return &pairing{tables: map[tableKey]*idTable{}}
}

func (p *pairing) add(scope string, space idSpace, left, right string) {
	if left == "" || right == "" {
		return
	}
	k := tableKey{scope, space}
	t := p.tables[k]
	if t == nil {
		t = &idTable{fwd: map[string][]string{}, back: map[string][]string{}}
		p.tables[k] = t
	}
	if !slices.Contains(t.fwd[left], right) {
		t.fwd[left] = append(t.fwd[left], right)
	}
	if !slices.Contains(t.back[right], left) {
		t.back[right] = append(t.back[right], left)
	}
}

// partners returns the ids id pairs with from scope: the session-wide
// pairs and the scope's own.
func (p *pairing) partners(scope string, space idSpace, id string, forward bool) []string {
	var out []string
	for _, s := range slices.Compact([]string{"", scope}) {
		t := p.tables[tableKey{s, space}]
		if t == nil {
			continue
		}
		m := t.back
		if forward {
			m = t.fwd
		}
		for _, v := range m[id] {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	slices.Sort(out)
	return out
}
