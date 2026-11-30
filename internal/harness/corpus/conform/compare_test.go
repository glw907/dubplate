package conform

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

// nearMissTolerance is the relative agreement a float comparison admits
// before it is a disagreement. A match inside it that is not
// bit-identical is reported as a nearMiss, so the port's remaining
// arithmetic drift stays visible.
const nearMissTolerance = 1e-12

// A nearMiss is a comparison that agreed within nearMissTolerance
// without being bit-identical. id names the case or the component row.
type nearMiss struct {
	id    string
	field string
	want  float64
	got   float64
}

// withinTolerance reports whether want and got are bit-identical, and
// if not, whether they agree within nearMissTolerance relative to the
// larger magnitude. A NaN or an infinity on either side agrees with
// nothing but an identical value, since relative tolerance is
// meaningless there.
func withinTolerance(want, got float64) (exact, near bool) {
	if want == got {
		return true, false
	}
	if math.IsNaN(want) || math.IsNaN(got) || math.IsInf(want, 0) || math.IsInf(got, 0) {
		return false, false
	}
	return false, math.Abs(want-got) <= nearMissTolerance*max(math.Abs(want), math.Abs(got))
}

// fieldCheck is one committed value and the value the matcher produced
// for it, named for the error and the near-miss report a mismatch
// carries.
type fieldCheck struct {
	name string
	want float64
	got  float64
}

// checkFields fails on the first check outside nearMissTolerance and
// otherwise returns, under id, every check that agreed only within it.
func checkFields(id string, checks []fieldCheck) ([]nearMiss, error) {
	var near []nearMiss
	for _, c := range checks {
		exact, within := withinTolerance(c.want, c.got)
		if exact {
			continue
		}
		if !within {
			return nil, fmt.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
		near = append(near, nearMiss{id: id, field: c.name, want: c.want, got: c.got})
	}
	return near, nil
}

// checkFloatSlice compares two float64 slices elementwise, failing
// outright on a length mismatch (a components.json row never omits or
// adds a penalty) before any float comparison runs.
func checkFloatSlice(field string, want, got []float64) ([]fieldCheck, error) {
	if len(want) != len(got) {
		return nil, fmt.Errorf("%s: got %d values, want %d", field, len(got), len(want))
	}
	checks := make([]fieldCheck, len(want))
	for i := range want {
		checks[i] = fieldCheck{name: fmt.Sprintf("%s[%d]", field, i), want: want[i], got: got[i]}
	}
	return checks, nil
}

// checkFloatMap compares two key -> float64 maps, failing outright on
// a key-set mismatch (missing or extra key) before any float
// comparison runs.
func checkFloatMap(field string, want, got map[string]float64) ([]fieldCheck, error) {
	if len(want) != len(got) {
		return nil, fmt.Errorf("%s: got %d keys, want %d", field, len(got), len(want))
	}
	keys := slices.Sorted(maps.Keys(want))
	checks := make([]fieldCheck, 0, len(keys))
	for _, key := range keys {
		gotValue, ok := got[key]
		if !ok {
			return nil, fmt.Errorf("%s: missing key %q", field, key)
		}
		checks = append(checks, fieldCheck{name: field + "." + key, want: want[key], got: gotValue})
	}
	return checks, nil
}

// checkPenaltyMap compares two key -> []float64 maps (a raw penalty
// map, track_distance's and add_data_source's own output shape),
// failing outright on a key-set or per-key length mismatch before any
// float comparison runs.
func checkPenaltyMap(field string, want, got map[string][]float64) ([]fieldCheck, error) {
	if len(want) != len(got) {
		return nil, fmt.Errorf("%s: got %d keys, want %d", field, len(got), len(want))
	}
	var checks []fieldCheck
	for _, key := range slices.Sorted(maps.Keys(want)) {
		gotSlice, ok := got[key]
		if !ok {
			return nil, fmt.Errorf("%s: missing key %q", field, key)
		}
		sub, err := checkFloatSlice(field+"."+key, want[key], gotSlice)
		if err != nil {
			return nil, err
		}
		checks = append(checks, sub...)
	}
	return checks, nil
}

// keyDist is one (key, weighted distance) pair, the Go form of one
// entry in a components.json aggregate row's "items" array.
type keyDist struct {
	key  string
	dist float64
}

// checkItems compares two ordered (key, distance) lists (an aggregate
// row's "items" view), failing outright on a length or key mismatch at
// any position before any float comparison runs: order is part of the
// contract (NonzeroItems' sort), not incidental.
func checkItems(field string, want, got []keyDist) ([]fieldCheck, error) {
	if len(want) != len(got) {
		return nil, fmt.Errorf("%s: got %d items, want %d", field, len(got), len(want))
	}
	checks := make([]fieldCheck, len(want))
	for i := range want {
		if want[i].key != got[i].key {
			return nil, fmt.Errorf("%s[%d]: got key %q, want %q", field, i, got[i].key, want[i].key)
		}
		checks[i] = fieldCheck{name: fmt.Sprintf("%s[%d]", field, i), want: want[i].dist, got: got[i].dist}
	}
	return checks, nil
}
