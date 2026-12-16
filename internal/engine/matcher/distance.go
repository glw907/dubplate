package matcher

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A Distance accumulates the weighted penalties one candidate earns and
// normalizes them into a single score, reproducing beets' Distance
// (autotag/distance.py:123-373).
//
// Penalty keys are held in insertion order beside the map, because
// beets' dict preserves that order and Go's map iteration is
// randomized. Float addition is not associative, so insertion order
// fixes the sums Raw and Max compute: the same penalties added in a
// different order can score a different number, and any code that adds
// to a Distance must add in beets' own order.
//
// Two views of the keys exist, and each accessor belongs to one. The
// added view is beets' _penalties: it holds every key ever added,
// including keys added at 0.0, and Raw, Max, Distance, AddedKeys,
// PerKey and Penalties read it. The nonzero view is beets' items(): it
// drops keys whose weighted, normalized distance is zero, whether the
// penalty or the key's weight is 0.0, and NonzeroItems and
// GenericPenaltyNames read it. match.ignored and the max_rec downgrade
// read the nonzero view, so a zero penalty never triggers either.
//
// A Distance is not safe for concurrent use, and every scoring path in
// this package is sequential.
type Distance struct {
	tun       Tunables
	penalties map[string][]float64
	order     []string

	// Tracks holds the per-track sub-distances the album-level tracks
	// component fills in, in pairing order (beets' dist.tracks,
	// distance.py:132). It is keyed by pairing position, not by
	// TrackInfo, because two TrackInfo values can be equal.
	Tracks []TrackMatch
}

// A TrackMatch pairs one candidate track with the distance
// accumulated for it.
type TrackMatch struct {
	Info *TrackInfo
	Dist *Distance
}

// A PenaltyItem is one penalty key and its weighted, normalized
// distance, the Go form of one (key, dist) pair from beets'
// Distance.items (distance.py:191-206).
type PenaltyItem struct {
	Key      string
	Distance float64
}

// NewDistance returns an empty accumulator that scores against tun's
// distance weights and, for AddDataSource, tun's loaded metadata source
// set.
func NewDistance(tun Tunables) *Distance {
	return &Distance{tun: tun, penalties: make(map[string][]float64)}
}

// Raw returns the denormalized distance: for every added key,
// the sum of its penalties times the key's weight (distance.py:172-177).
func (d *Distance) Raw() float64 {
	var raw float64
	for _, key := range d.order {
		raw += sumPenalties(d.penalties[key]) * d.weight(key)
	}
	return raw
}

// Max returns the normalization factor: for every added key,
// the number of penalties added under it times the key's weight
// (distance.py:164-169). The count is of penalties actually added, not of
// configured weights, so a key added at 0.0 still enlarges the result
// and a key never added contributes nothing. AddNumber appends one
// penalty per unit of difference, so one key can enlarge this by its
// weight several times over.
func (d *Distance) Max() float64 {
	var maxDist float64
	for _, key := range d.order {
		maxDist += float64(len(d.penalties[key])) * d.weight(key)
	}
	return maxDist
}

// Distance returns the weighted, normalized distance across every added
// penalty, and 0.0 when Max is zero. The zero-max case is
// beets' own guard (distance.py:158-161) and is reachable: an
// accumulator with no penalties has one, and so does one whose every
// added key carries weight 0.0.
func (d *Distance) Distance() float64 {
	return d.normalized("")
}

// DistanceWithout returns the weighted, normalized distance as
// [Distance.Distance] computes it with every penalty under key left out
// of both the sum and the normalization factor, and 0.0 when nothing
// else is left. It is the score a candidate would earn were key not
// weighed at all; no beets view has it.
func (d *Distance) DistanceWithout(key string) float64 {
	return d.normalized(key)
}

// normalized is Raw over Max, both summed in insertion order over every
// added key but skip, and 0.0 when that Max is zero. No key is empty, so
// an empty skip leaves out nothing.
func (d *Distance) normalized(skip string) float64 {
	var raw, maxDist float64
	for _, key := range d.order {
		if key == skip {
			continue
		}
		raw += sumPenalties(d.penalties[key]) * d.weight(key)
		maxDist += float64(len(d.penalties[key])) * d.weight(key)
	}
	if maxDist == 0 {
		return 0
	}
	return raw / maxDist
}

// Penalties returns key's individual added penalties, in append order,
// unweighted and unnormalized: beets' dist._penalties[key]
// (distance.py:131). It is the one raw view Distance exposes; every
// other accessor already weights, normalizes, or aggregates. A key
// never added returns nil.
func (d *Distance) Penalties(key string) []float64 {
	return slices.Clone(d.penalties[key])
}

// AddedKeys returns every penalty key in insertion order, including
// keys added at 0.0 (the added view of [Distance]).
func (d *Distance) AddedKeys() []string {
	return slices.Clone(d.order)
}

// PerKey returns the weighted, normalized distance of every added key,
// including keys added at 0.0, which map to 0.0 rather than being
// dropped. Use AddedKeys for the insertion order this map cannot carry.
func (d *Distance) PerKey() map[string]float64 {
	perKey := make(map[string]float64, len(d.order))
	for _, key := range d.order {
		perKey[key] = d.keyDistance(key)
	}
	return perKey
}

// NonzeroItems returns every key whose weighted, normalized distance is
// nonzero, sorted by (-distance, key): biggest distance first, ties
// broken by key ascending (distance.py:191-206). It is the nonzero
// view of [Distance].
func (d *Distance) NonzeroItems() []PenaltyItem {
	var items []PenaltyItem
	for _, key := range d.order {
		if dist := d.keyDistance(key); dist != 0 {
			items = append(items, PenaltyItem{Key: key, Distance: dist})
		}
	}
	slices.SortFunc(items, func(a, b PenaltyItem) int {
		return cmp.Or(cmp.Compare(-a.Distance, -b.Distance), cmp.Compare(a.Key, b.Key))
	})
	return items
}

// nonzeroKeys returns the keys of NonzeroItems, in the same order.
func (d *Distance) nonzeroKeys() []string {
	items := d.NonzeroItems()
	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = item.Key
	}
	return keys
}

// GenericPenaltyNames returns the human-facing name of every key whose
// weighted distance is nonzero, in insertion order rather than sorted
// (distance.py:143-149), applying the nonzero view's test.
//
// A name is the key with "album_" removed, then "track_" removed, then
// every remaining underscore turned into a space, in that order: run
// the underscore step first and "album_id" reads "album id" instead of
// "id".
func (d *Distance) GenericPenaltyNames() []string {
	var names []string
	for _, key := range d.order {
		if d.keyDistance(key) == 0 {
			continue
		}
		name := strings.ReplaceAll(key, "album_", "")
		name = strings.ReplaceAll(name, "track_", "")
		names = append(names, strings.ReplaceAll(name, "_", " "))
	}
	return names
}

// Add appends one penalty under key.
//
// dist must lie in [0, 1]; anything else, NaN included, is a
// programming error in a component and panics naming the key and the
// value, which is beets' own ValueError (distance.py:285-286) in the
// form Go reserves for a broken invariant. A clamped penalty would
// score a wrong candidate quietly, so Add never clamps. The range test
// is written as the negation of "inside the range" so that NaN fails
// it, which "below zero or above one" would not.
//
// key needs a configured weight only when an aggregate or a view is
// read, so adding under a key beets does not weight is fine on its own.
func (d *Distance) Add(key string, dist float64) {
	if !(dist >= 0 && dist <= 1) {
		panic(fmt.Sprintf("matcher: penalty %v for key %q is outside [0, 1]", dist, key))
	}
	if _, seen := d.penalties[key]; !seen {
		d.order = append(d.order, key)
	}
	d.penalties[key] = append(d.penalties[key], dist)
}

// AddEquality adds 0.0 when value equals any of options and 1.0 when
// none of them does (distance.py:289-305).
//
// beets wraps a bare scalar option into a one-element list
// (distance.py:297-298), and distance() relies on that wrap, passing a
// scalar at :476 and :532-533. The variadic form is that wrap, so one
// option and a spread slice both work, and no options at all scores
// 1.0.
func (d *Distance) AddEquality(key, value string, options ...string) {
	if slices.Contains(options, value) {
		d.Add(key, 0)
		return
	}
	d.Add(key, 1)
}

// AddExpr adds 1.0 when expr holds and 0.0 when it does not
// (distance.py:307-314).
func (d *Distance) AddExpr(key string, expr bool) {
	dist := 0.0
	if expr {
		dist = 1
	}
	d.Add(key, dist)
}

// AddNumber adds one 1.0 penalty for each unit of difference between
// n1 and n2, or a single 0.0 penalty when they are equal
// (distance.py:316-327).
//
// The several penalties are the point: each one enlarges Max by
// the key's weight, so a difference of three costs three times the
// denominator a difference of one does. Use this only where the
// difference has no upper bound.
func (d *Distance) AddNumber(key string, n1, n2 int) {
	diff := absInt(n1 - n2)
	if diff == 0 {
		d.Add(key, 0)
		return
	}
	for range diff {
		d.Add(key, 1)
	}
}

// AddPriority adds a penalty for the position of the first of patterns
// that matches value: 0.0 for the first, and i/len(patterns) for the
// one at index i (distance.py:329-347). Nothing matching scores 1.0.
//
// As with AddEquality the variadic form is beets' scalar wrap
// (distance.py:338-339), and the unit is computed after that wrap, so a
// single option makes the unit 1.0. The max guard is beets' own
// "len(options) or 1".
func (d *Distance) AddPriority(key, value string, patterns ...PatternOption) {
	unit := 1.0 / float64(max(len(patterns), 1))
	for i, pattern := range patterns {
		if pattern.re.MatchString(value) {
			d.Add(key, float64(i)*unit)
			return
		}
	}
	d.Add(key, 1)
}

// AddRatio adds n1 as a ratio of n2, with n1 bound below at 0 and above
// at n2, and adds 0.0 when n2 is zero (distance.py:349-360).
//
// The clamp is what keeps the ratio inside Add's range, and the
// zero-denominator rule is beets' falsy test on n2 rather than a guard
// against dividing by zero: a zero n2 scores no penalty, not an
// infinite one.
func (d *Distance) AddRatio(key string, n1, n2 float64) {
	if n2 == 0 {
		d.Add(key, 0)
		return
	}
	d.Add(key, max(min(n1, n2), 0)/n2)
}

// AddString adds the string distance between str1 and str2 under key
// (distance.py:362-367).
func (d *Distance) AddString(key, str1, str2 string) {
	d.Add(key, StringDist(d.tun, str1, str2))
}

// AddDataSource adds the data_source penalty for a candidate that came
// from a different metadata source than the item already carries
// (distance.py:369-373).
//
// It adds nothing at all, not even 0.0, in two cases: when before and
// after agree, and when the item carries no source and only one
// metadata source is loaded, which is what a fresh single-source import
// looks like. Adding nothing keeps data_source out of the denominator
// entirely, so the distinction matters to every other key's normalized
// value.
//
// An unset source is the empty string on either side. The penalty is
// the loaded source's own, taken from Tunables.DataSourcePenalties, and
// defaultDataSourceMismatchPenalty when no loaded source is named
// after, which is beets' get_penalty (metadata_plugins.py:162-171).
func (d *Distance) AddDataSource(before, after string) {
	if before == after {
		return
	}
	if before == "" && len(d.tun.DataSourcePenalties) <= 1 {
		return
	}
	d.Add("data_source", d.dataSourcePenalty(after))
}

// A PatternOption is an AddPriority option, the Go form of beets'
// compiled-pattern option (distance.py:270-277).
//
// The match is anchored at position 0, because Python's
// re.Pattern.match is. Options anchor and SD_PATTERNS never do, so
// this type exists rather than a bare *regexp.Regexp:
// an unanchored MatchString on a pattern meant for .match accepts
// values beets rejects.
type PatternOption struct {
	re *regexp.Regexp
}

// CompilePatternOption compiles pattern into an option anchored at
// position 0. ignoreCase is Python's re.I and compiles as Go's (?i).
func CompilePatternOption(pattern string, ignoreCase bool) (PatternOption, error) {
	anchored := "^(?:" + pattern + ")"
	if ignoreCase {
		anchored = "(?i)" + anchored
	}
	re, err := regexp.Compile(anchored)
	if err != nil {
		return PatternOption{}, fmt.Errorf("compile option pattern %q: %w", pattern, err)
	}
	return PatternOption{re: re}, nil
}

// keyDistance is beets' Distance.__getitem__ (distance.py:242-248): the
// key's summed penalties times its weight, normalized by Max,
// and 0.0 when that factor is zero.
func (d *Distance) keyDistance(key string) float64 {
	dist := sumPenalties(d.penalties[key]) * d.weight(key)
	maxDist := d.Max()
	if maxDist == 0 {
		return 0
	}
	return dist / maxDist
}

// defaultDataSourceMismatchPenalty is beets' class-level get_penalty
// fallback (metadata_plugins.py:182), never a loaded source's penalty.
const defaultDataSourceMismatchPenalty = 0.5

func (d *Distance) dataSourcePenalty(source string) float64 {
	if penalty, loaded := d.tun.DataSourcePenalties[source]; loaded {
		return penalty
	}
	return defaultDataSourceMismatchPenalty
}

// weight returns key's configured weight and panics when the tunables
// carry none, which is the KeyError beets raises out of the same lookup
// (distance.py:168). Treating an unweighted key as weight 0.0 instead
// would drop it from both the numerator and the denominator without
// saying so.
func (d *Distance) weight(key string) float64 {
	w, configured := d.tun.DistanceWeights[key]
	if !configured {
		panic(fmt.Sprintf("matcher: no distance weight configured for key %q", key))
	}
	return w
}

func sumPenalties(penalties []float64) float64 {
	var total float64
	for _, penalty := range penalties {
		total += penalty
	}
	return total
}
