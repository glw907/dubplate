package pictures

import (
	"context"
	"slices"

	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/tokens"
)

// A planned source is one a walk asks, with its saved token values, nil
// for a source that takes none.
type planned struct {
	name   string
	values map[string]string
}

// A planner reads which sources a walk asks, and in what order, from
// the source lists in force and the tokens leaf.
type planner struct {
	lists  settings.Reader[sourceLists]
	tokens tokens.Store
}

// newPlanner reads the lists h holds and the tokens in leaf.
func newPlanner(h *store.Handle, leaf tokens.Store) planner {
	return planner{lists: listsReader(h), tokens: leaf}
}

// sources returns the sources of k that are turned on, in the admin's
// order, less any that takes a token and has none saved, read afresh so
// a change applies at the next walk. A source the order omits ranks
// after those it names, in the default order.
func (p planner) sources(ctx context.Context, k kind) ([]planned, error) {
	l, err := p.lists(ctx)
	if err != nil {
		return nil, err
	}
	order, on, all := l.coverOrder, l.coverOn, coverSources
	if k == kindPhoto {
		order, on, all = l.photoOrder, l.photoOn, photoSources
	}
	order = slices.Clone(order)
	for _, name := range all {
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	takesToken := tokens.Sources()
	var plan []planned
	for _, name := range order {
		if !slices.Contains(on, name) {
			continue
		}
		var values map[string]string
		if slices.Contains(takesToken, name) {
			// An unreadable token file passes the source over, as an
			// unset one does; doctor names the fault.
			v, set, err := p.tokens.Values(name)
			if err != nil || !set {
				continue
			}
			values = v
		}
		plan = append(plan, planned{name: name, values: values})
	}
	return plan, nil
}
