package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/analysis"
)

// componentMethods is conform's own decoder-method set: the mirror of
// analysis.CheckComponentTable's coverage check, maintained separately
// because analysis.componentMethods is unexported and behind the
// territory wall (fold, M-g). Two independently maintained lists
// stating the same fact is the point: a disagreement between them is a
// gate failure, not a silent skip. Every method here must have at
// least one replayed row (TestComponentTableReplaysAllRows), and every
// row's method must be one of these (ReplayRow).
var componentMethods = []string{
	"add",
	"add_data_source",
	"add_equality",
	"add_expr",
	"add_number",
	"add_priority",
	"add_ratio",
	"add_string",
	"generic_penalty_keys",
	"string_dist",
	"track_distance",
}

// ReplayOutcome is the result of replaying one components.json row
// against the matcher primitive its method names.
type ReplayOutcome struct {
	// RowID is the row's own id, named in every error this outcome
	// carries.
	RowID string
	// Method is the row's method, once it resolved to one conform
	// knows; empty when the method itself was unrecognized.
	Method string
	// Err is non-nil when the row failed outright: an unknown method,
	// an unresolvable argument shape, or an output that disagrees with
	// the committed row beyond the 1e-12 fallback.
	Err error
	// NearMiss is true when every field matched only within the
	// 1e-12 relative fallback and none was bit-identical: a finding to
	// report, not a failure.
	NearMiss bool
	// Detail names the field or fields that were near misses, for the
	// pass report's finding list.
	Detail string
}

// ReplaySummary is the outcome of replaying an entire component table.
type ReplaySummary struct {
	// CountByMethod is the number of rows successfully replayed under
	// each method conform dispatched to. A row that failed outright is
	// not counted here, so a decoder that silently swallows a bad row
	// cannot inflate this total.
	CountByMethod map[string]int
	// NearMisses lists every row that matched only within the 1e-12
	// fallback, which the replay must report rather than absorb.
	NearMisses []ReplayOutcome
	// TotalRows is len(table.Rows), for the "nothing was skipped"
	// check: total replayed must equal this.
	TotalRows int
}

// ReplayTable replays every row in t and returns the per-method tally,
// the near-miss findings, and every row failure joined into one error.
// A row that fails is excluded from CountByMethod, which is what makes
// "replayed count == table row count" catch a silently skipped row.
// translit is the [matcher.Tunables.Transliterate] every replayed
// string comparison runs under.
func ReplayTable(t *analysis.ComponentTable, translit func(rune) (string, bool)) (ReplaySummary, error) {
	summary := ReplaySummary{CountByMethod: make(map[string]int), TotalRows: len(t.Rows)}
	var errs []error
	for _, row := range t.Rows {
		outcome := ReplayRow(row, translit)
		if outcome.Err != nil {
			errs = append(errs, outcome.Err)
			continue
		}
		summary.CountByMethod[outcome.Method]++
		if outcome.NearMiss {
			summary.NearMisses = append(summary.NearMisses, outcome)
		}
	}
	return summary, errors.Join(errs...)
}

// ReplayRow decodes row per its method (dispatching on method, and
// inside method "add" on the argument shape: eleven methods, twelve
// shapes), replays it against the matcher, and compares the result
// against row.Output. An unknown method or an unresolvable shape is a
// failure naming row.ID, never a skip.
func ReplayRow(row analysis.ComponentRow, translit func(rune) (string, bool)) (outcome ReplayOutcome) {
	defer func() {
		if r := recover(); r != nil {
			outcome = rowErr(row, fmt.Errorf("panic: %v", r))
		}
	}()

	if !slices.Contains(componentMethods, row.Method) {
		return ReplayOutcome{RowID: row.ID, Err: fmt.Errorf("component %s: unknown method %q", row.ID, row.Method)}
	}

	switch row.Method {
	case "add":
		return replayAddMethod(row, translit)
	case "add_equality", "add_expr", "add_number", "add_priority", "add_ratio", "add_string":
		var args adderArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return rowErr(row, fmt.Errorf("args: %w", err))
		}
		return replayAdderShape(row, args, translit)
	case "generic_penalty_keys":
		var args aggregateArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return rowErr(row, fmt.Errorf("args: %w", err))
		}
		return replayGenericPenaltyKeys(row, args)
	case "string_dist":
		return replayStringDist(row, translit)
	case "track_distance":
		return replayTrackDistance(row, translit)
	case "add_data_source":
		return replayAddDataSource(row)
	default:
		// Unreachable: componentMethods was checked above, and every
		// entry in it is handled by one of the cases.
		return rowErr(row, fmt.Errorf("no dispatcher registered for method %q", row.Method))
	}
}

// rowErr returns the failure outcome for row, wrapping err under the
// "component <id>" prefix every error this package reports carries.
func rowErr(row analysis.ComponentRow, err error) ReplayOutcome {
	return ReplayOutcome{RowID: row.ID, Method: row.Method, Err: fmt.Errorf("component %s: %w", row.ID, err)}
}

// replayAddMethod splits method "add"'s two incompatible argument
// shapes: args.key names the adder shape (a replay of Distance.Add
// itself), args.weights names the aggregate shape (the raw, max, and
// normalized arithmetic over a set of added penalties). A row carrying
// neither, or both, is a failure naming the row id.
func replayAddMethod(row analysis.ComponentRow, translit func(rune) (string, bool)) ReplayOutcome {
	var probe struct {
		Key     *string             `json:"key"`
		Weights *map[string]float64 `json:"weights"`
	}
	if err := json.Unmarshal(row.Args, &probe); err != nil {
		return rowErr(row, fmt.Errorf("args: %w", err))
	}
	switch {
	case probe.Key != nil && probe.Weights == nil:
		var args adderArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return rowErr(row, fmt.Errorf("args: %w", err))
		}
		return replayAdderShape(row, args, translit)
	case probe.Weights != nil && probe.Key == nil:
		var args aggregateArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return rowErr(row, fmt.Errorf("args: %w", err))
		}
		return replayAggregateShape(row, args)
	default:
		return rowErr(row, errors.New(`method "add" args carry neither key nor weights, or both`))
	}
}

// The adder shape: method "add" with args.key, plus add_equality,
// add_expr, add_number, add_priority, add_ratio, and add_string. Each
// row is a replay of the full call prefix against a fresh accumulator,
// and the output is that key's raw penalty slice in append order
// (derive_component.py:241-254). args.key is the literal penalty key
// the adder was called with, not a beets weight key, so replay scores
// against plain default tunables: no view in this shape ever consults
// a weight.

type adderArgs struct {
	Key   string            `json:"key"`
	Calls []json.RawMessage `json:"calls"`
}

type adderOutput struct {
	Penalties []float64 `json:"penalties"`
}

// adderCall applies one call, already split into its raw JSON
// elements, to dist under key.
type adderCall func(dist *matcher.Distance, key string, elems []json.RawMessage) error

var adderCalls = map[string]adderCall{
	"add":          callAdd,
	"add_equality": callAddEquality,
	"add_expr":     callAddExpr,
	"add_number":   callAddNumber,
	"add_priority": callAddPriority,
	"add_ratio":    callAddRatio,
	"add_string":   callAddString,
}

func replayAdderShape(row analysis.ComponentRow, args adderArgs, translit func(rune) (string, bool)) ReplayOutcome {
	call := adderCalls[row.Method]
	tun := matcher.DefaultTunables()
	tun.Transliterate = translit
	dist := matcher.NewDistance(tun)
	for i, raw := range args.Calls {
		elems, err := decodeCallElems(raw)
		if err != nil {
			return rowErr(row, fmt.Errorf("calls[%d]: %w", i, err))
		}
		if err := call(dist, args.Key, elems); err != nil {
			return rowErr(row, fmt.Errorf("calls[%d]: %w", i, err))
		}
	}

	var want adderOutput
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}
	checks, err := checkFloatSlice("penalties", want.Penalties, dist.Penalties(args.Key))
	if err != nil {
		return rowErr(row, err)
	}
	return checkFields(row, checks)
}

func decodeCallElems(raw json.RawMessage) ([]json.RawMessage, error) {
	var elems []json.RawMessage
	if err := json.Unmarshal(raw, &elems); err != nil {
		return nil, err
	}
	return elems, nil
}

func wantArity(method string, elems []json.RawMessage, n int) error {
	if len(elems) != n {
		return fmt.Errorf("%s: want %d arguments, got %d", method, n, len(elems))
	}
	return nil
}

func callAdd(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add", elems, 1); err != nil {
		return err
	}
	var v float64
	if err := json.Unmarshal(elems[0], &v); err != nil {
		return fmt.Errorf("add: value: %w", err)
	}
	dist.Add(key, v)
	return nil
}

func callAddExpr(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_expr", elems, 1); err != nil {
		return err
	}
	var v bool
	if err := json.Unmarshal(elems[0], &v); err != nil {
		return fmt.Errorf("add_expr: value: %w", err)
	}
	dist.AddExpr(key, v)
	return nil
}

func callAddNumber(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_number", elems, 2); err != nil {
		return err
	}
	var n1, n2 int
	if err := json.Unmarshal(elems[0], &n1); err != nil {
		return fmt.Errorf("add_number: n1: %w", err)
	}
	if err := json.Unmarshal(elems[1], &n2); err != nil {
		return fmt.Errorf("add_number: n2: %w", err)
	}
	dist.AddNumber(key, n1, n2)
	return nil
}

func callAddRatio(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_ratio", elems, 2); err != nil {
		return err
	}
	var n1, n2 float64
	if err := json.Unmarshal(elems[0], &n1); err != nil {
		return fmt.Errorf("add_ratio: n1: %w", err)
	}
	if err := json.Unmarshal(elems[1], &n2); err != nil {
		return fmt.Errorf("add_ratio: n2: %w", err)
	}
	dist.AddRatio(key, n1, n2)
	return nil
}

func callAddString(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_string", elems, 2); err != nil {
		return err
	}
	var s1, s2 *string
	if err := json.Unmarshal(elems[0], &s1); err != nil {
		return fmt.Errorf("add_string: str1: %w", err)
	}
	if err := json.Unmarshal(elems[1], &s2); err != nil {
		return fmt.Errorf("add_string: str2: %w", err)
	}
	if s1 == nil || s2 == nil {
		dist.Add(key, noneStringDist(s1, s2))
		return nil
	}
	dist.AddString(key, *s1, *s2)
	return nil
}

// noneStringDist is string_dist's score when either side is None: 0.0
// for two Nones, 1.0 for one. The engine
// takes plain strings, so the replay scores a null row itself.
func noneStringDist(s1, s2 *string) float64 {
	if s1 == nil && s2 == nil {
		return 0
	}
	return 1
}

func callAddEquality(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_equality", elems, 2); err != nil {
		return err
	}
	var value string
	if err := json.Unmarshal(elems[0], &value); err != nil {
		return fmt.Errorf("add_equality: value: %w", err)
	}
	options, err := decodeOptions(elems[1])
	if err != nil {
		return fmt.Errorf("add_equality: options: %w", err)
	}
	// The engine's AddEquality takes literals only, because no scoring
	// path hands it a pattern. A lone pattern option replays through
	// AddPriority, whose one-option score is equality's: 0.0 on a match,
	// 1.0 otherwise.
	if len(options) == 1 && options[0].isPattern {
		dist.AddPriority(key, value, options[0].pattern)
		return nil
	}
	literals := make([]string, len(options))
	for i, opt := range options {
		if opt.isPattern {
			return fmt.Errorf("add_equality: options[%d]: a pattern beside other options has no engine form", i)
		}
		literals[i] = opt.literal
	}
	dist.AddEquality(key, value, literals...)
	return nil
}

func callAddPriority(dist *matcher.Distance, key string, elems []json.RawMessage) error {
	if err := wantArity("add_priority", elems, 2); err != nil {
		return err
	}
	var value string
	if err := json.Unmarshal(elems[0], &value); err != nil {
		return fmt.Errorf("add_priority: value: %w", err)
	}
	options, err := decodeOptions(elems[1])
	if err != nil {
		return fmt.Errorf("add_priority: options: %w", err)
	}
	patterns := make([]matcher.PatternOption, len(options))
	for i, opt := range options {
		if opt.isPattern {
			patterns[i] = opt.pattern
			continue
		}
		// A literal option matches only the value equal to it, which
		// is how beets compares one.
		patterns[i], err = matcher.CompilePatternOption(regexp.QuoteMeta(opt.literal)+`\z`, false)
		if err != nil {
			return fmt.Errorf("add_priority: options[%d]: %w", i, err)
		}
	}
	dist.AddPriority(key, value, patterns...)
	return nil
}

// A replayOption is one decoded add_equality or add_priority option:
// a literal string, or a compiled pattern when isPattern is set.
type replayOption struct {
	literal   string
	pattern   matcher.PatternOption
	isPattern bool
}

// decodeOptions decodes an add_equality or add_priority option
// argument: either a bare option (a string, or a compiled-regex object)
// or a JSON array of options. A bare option is wrapped into a
// one-element slice, mirroring beets' own scalar wrap;
// AddEquality and AddPriority's variadic parameter is that wrap, so
// passing the decoded slice through reproduces it exactly.
func decodeOptions(raw json.RawMessage) ([]replayOption, error) {
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, err
	}
	if list, ok := probe.([]any); ok {
		options := make([]replayOption, len(list))
		for i, item := range list {
			opt, err := decodeOption(item)
			if err != nil {
				return nil, fmt.Errorf("options[%d]: %w", i, err)
			}
			options[i] = opt
		}
		return options, nil
	}
	opt, err := decodeOption(probe)
	if err != nil {
		return nil, err
	}
	return []replayOption{opt}, nil
}

// decodeOption decodes one option value: a compiled-regex object
// ({"regex", "ignorecase"}) becomes a matcher.PatternOption,
// anchored at position 0 as beets anchors it, and a string is a
// literal. An object lacking "regex" is a decode failure, never a
// silent compile of the empty pattern: an empty PatternOption matches
// every value at position 0, so a missing key would otherwise pass as
// a match-anything option.
func decodeOption(raw any) (replayOption, error) {
	if s, ok := raw.(string); ok {
		return replayOption{literal: s}, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return replayOption{}, fmt.Errorf("option: got %T, want a string or a pattern object", raw)
	}
	regex, ok := m["regex"]
	if !ok {
		return replayOption{}, fmt.Errorf("option object has no %q key", "regex")
	}
	pattern, ok := regex.(string)
	if !ok {
		return replayOption{}, fmt.Errorf("option object %q: got %T, want string", "regex", regex)
	}
	ignorecase, _ := m["ignorecase"].(bool)
	opt, err := matcher.CompilePatternOption(pattern, ignorecase)
	if err != nil {
		return replayOption{}, fmt.Errorf("compile pattern option %q: %w", pattern, err)
	}
	return replayOption{pattern: opt, isPattern: true}, nil
}

// The aggregate shape: method "add" with args.weights, plus
// generic_penalty_keys, which shares the same args. args.weights is an
// OVERRIDE layered key by key onto matcher.DefaultTunables's
// DistanceWeights, never a complete table:
// derive_component.py's weights() context manager patches
// Distance._weights and restores it afterward, so every key the row
// does not name keeps beets' shipped default. A key beets does not
// ship (zero_weighted) is tolerated: it simply becomes a new map
// entry.

type aggregateArgs struct {
	Weights map[string]float64 `json:"weights"`
	Calls   []json.RawMessage  `json:"calls"` // each a [key, value] pair
}

type aggregateOutput struct {
	Distance    float64            `json:"distance"`
	RawDistance float64            `json:"raw_distance"`
	MaxDistance float64            `json:"max_distance"`
	PerKey      map[string]float64 `json:"per_key"`
	Items       json.RawMessage    `json:"items"`
}

// tunablesWithOverrides returns beets' shipped defaults with overrides
// layered on top key by key, never replacing the table wholesale.
func tunablesWithOverrides(overrides map[string]float64) matcher.Tunables {
	tun := matcher.DefaultTunables()
	maps.Copy(tun.DistanceWeights, overrides)
	return tun
}

// applyAggregateCalls replays calls, each a [key, value] pair, against
// dist in order.
func applyAggregateCalls(dist *matcher.Distance, calls []json.RawMessage) error {
	for i, raw := range calls {
		elems, err := decodeCallElems(raw)
		if err != nil {
			return fmt.Errorf("calls[%d]: %w", i, err)
		}
		if err := wantArity("add", elems, 2); err != nil {
			return fmt.Errorf("calls[%d]: %w", i, err)
		}
		var key string
		var value float64
		if err := json.Unmarshal(elems[0], &key); err != nil {
			return fmt.Errorf("calls[%d]: key: %w", i, err)
		}
		if err := json.Unmarshal(elems[1], &value); err != nil {
			return fmt.Errorf("calls[%d]: value: %w", i, err)
		}
		dist.Add(key, value)
	}
	return nil
}

func replayAggregateShape(row analysis.ComponentRow, args aggregateArgs) ReplayOutcome {
	tun := tunablesWithOverrides(args.Weights)
	dist := matcher.NewDistance(tun)
	if err := applyAggregateCalls(dist, args.Calls); err != nil {
		return rowErr(row, err)
	}

	var want aggregateOutput
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}
	wantItems, err := decodeItems(want.Items)
	if err != nil {
		return rowErr(row, fmt.Errorf("output.items: %w", err))
	}

	checks := []fieldCheck{
		{Name: "distance", Want: want.Distance, Got: dist.Distance()},
		{Name: "raw_distance", Want: want.RawDistance, Got: dist.RawDistance()},
		{Name: "max_distance", Want: want.MaxDistance, Got: dist.MaxDistance()},
	}
	perKeyChecks, err := checkFloatMap("per_key", want.PerKey, dist.PerKey())
	if err != nil {
		return rowErr(row, err)
	}
	checks = append(checks, perKeyChecks...)

	gotItems := make([]keyDist, 0, len(want.PerKey))
	for _, item := range dist.NonzeroItems() {
		gotItems = append(gotItems, keyDist{Key: item.Key, Dist: item.Distance})
	}
	itemChecks, err := checkItems("items", wantItems, gotItems)
	if err != nil {
		return rowErr(row, err)
	}
	checks = append(checks, itemChecks...)

	return checkFields(row, checks)
}

func replayGenericPenaltyKeys(row analysis.ComponentRow, args aggregateArgs) ReplayOutcome {
	tun := tunablesWithOverrides(args.Weights)
	dist := matcher.NewDistance(tun)
	if err := applyAggregateCalls(dist, args.Calls); err != nil {
		return rowErr(row, err)
	}

	var want struct {
		Keys []string `json:"keys"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}
	got := dist.GenericPenaltyKeys()
	if !slices.Equal(want.Keys, got) {
		return rowErr(row, fmt.Errorf("keys: got %v, want %v", got, want.Keys))
	}
	return ReplayOutcome{RowID: row.ID, Method: row.Method}
}

// replayStringDist replays a string_dist row: args is a bare
// two-element array of possibly-null strings, output is {"distance"}.
func replayStringDist(row analysis.ComponentRow, translit func(rune) (string, bool)) ReplayOutcome {
	elems, err := decodeCallElems(row.Args)
	if err != nil {
		return rowErr(row, fmt.Errorf("args: %w", err))
	}
	if err := wantArity("string_dist", elems, 2); err != nil {
		return rowErr(row, err)
	}
	var s1, s2 *string
	if err := json.Unmarshal(elems[0], &s1); err != nil {
		return rowErr(row, fmt.Errorf("args[0]: %w", err))
	}
	if err := json.Unmarshal(elems[1], &s2); err != nil {
		return rowErr(row, fmt.Errorf("args[1]: %w", err))
	}

	var want struct {
		Distance float64 `json:"distance"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}
	var got float64
	if s1 == nil || s2 == nil {
		got = noneStringDist(s1, s2)
	} else {
		tun := matcher.DefaultTunables()
		tun.Transliterate = translit
		got = matcher.StringDist(tun, *s1, *s2)
	}
	return checkFields(row, []fieldCheck{{Name: "distance", Want: want.Distance, Got: got}})
}

// track_distance's args: incl_artist, item, and track_info always;
// weights, data_source_mismatch_penalty, and multiple_data_sources
// only on the data-source rows, which is why the last two are
// pointers: their absence, not their zero value, is what tells the
// decoder to leave Tunables' metadata-source set at its own default.

type trackDistanceArgs struct {
	InclArtist                bool               `json:"incl_artist"`
	Item                      map[string]any     `json:"item"`
	TrackInfo                 map[string]any     `json:"track_info"`
	Weights                   map[string]float64 `json:"weights"`
	DataSourceMismatchPenalty *float64           `json:"data_source_mismatch_penalty"`
	MultipleDataSources       *bool              `json:"multiple_data_sources"`
}

// metadataSourceSet builds the get_penalty two-plugin stub's loaded-
// source set: {"Original": 0.5, "Other": penalty}, or just
// {"Other": penalty} when multiple is false. The fallback dataSourcePenalty
// resolves to when after names no loaded source is matcher's own
// defaultDataSourceMismatchPenalty class constant, never the row's own
// penalty field or Tunables.DataSourceMismatchPenalty, so
// tunablesWithOverrides' shipped default
// needs no compensation here.
func metadataSourceSet(penalty float64, multiple bool) map[string]float64 {
	sources := map[string]float64{"Other": penalty}
	if multiple {
		sources["Original"] = 0.5
	}
	return sources
}

// decodeTrackInfo builds a matcher.TrackInfo from raw, a track_info or
// item entry decoded as untyped JSON. A key raw omits reads as the
// field's zero value (beets' own typed default); a key raw carries
// under the wrong JSON type is a decode failure, not a silent zero
// value, because that would mask a corpus authoring bug as a passing
// row.
func decodeTrackInfo(raw map[string]any) (*matcher.TrackInfo, error) {
	var errs []error
	str := func(key string) string {
		v, err := stringAny(raw, key)
		errs = append(errs, err)
		return v
	}
	num := func(key string) int {
		v, err := intAny(raw, key)
		errs = append(errs, err)
		return v
	}
	flt := func(key string) float64 {
		v, err := floatAny(raw, key)
		errs = append(errs, err)
		return v
	}
	info := matcher.TrackInfo{
		Title:       str("title"),
		Artist:      str("artist"),
		Length:      flt("length"),
		Index:       num("index"),
		MediumIndex: num("medium_index"),
		Medium:      num("medium"),
		TrackID:     str("track_id"),
		DataSource:  str("data_source"),
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &info, nil
}

func stringAny(raw map[string]any, key string) (string, error) {
	// A key that is absent, or present with a JSON null, is beets'
	// own None: derive_component.py serializes an unset TrackInfo
	// attribute as null, and that reads as the typed default, the
	// same as an absent key. Only a present, non-null value of the
	// wrong JSON type is a decode failure.
	v, present := raw[key]
	if !present || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("field %q: got %T, want string", key, v)
	}
	return s, nil
}

func intAny(raw map[string]any, key string) (int, error) {
	v, present := raw[key]
	if !present || v == nil {
		return 0, nil
	}
	switch n := v.(type) {
	case float64:
		return int(n), nil
	case int:
		return n, nil
	default:
		return 0, fmt.Errorf("field %q: got %T, want number", key, v)
	}
}

func floatAny(raw map[string]any, key string) (float64, error) {
	v, present := raw[key]
	if !present || v == nil {
		return 0, nil
	}
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	default:
		return 0, fmt.Errorf("field %q: got %T, want number", key, v)
	}
}

func replayTrackDistance(row analysis.ComponentRow, translit func(rune) (string, bool)) ReplayOutcome {
	var args trackDistanceArgs
	if err := json.Unmarshal(row.Args, &args); err != nil {
		return rowErr(row, fmt.Errorf("args: %w", err))
	}

	tun := tunablesWithOverrides(args.Weights)
	tun.Transliterate = translit
	if args.DataSourceMismatchPenalty != nil {
		multiple := args.MultipleDataSources == nil || *args.MultipleDataSources
		tun.DataSourcePenalties = metadataSourceSet(*args.DataSourceMismatchPenalty, multiple)
	}

	item := matcher.ProjectItemFields(args.Item)
	info, err := decodeTrackInfo(args.TrackInfo)
	if err != nil {
		return rowErr(row, fmt.Errorf("track_info: %w", err))
	}
	dist := matcher.DistanceForTrack(tun, item, info, args.InclArtist)

	var want struct {
		Distance  float64              `json:"distance"`
		Penalties map[string][]float64 `json:"penalties"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}

	got := rawPenaltyMap(dist)
	checks := []fieldCheck{{Name: "distance", Want: want.Distance, Got: dist.Distance()}}
	penaltyChecks, err := checkPenaltyMap("penalties", want.Penalties, got)
	if err != nil {
		return rowErr(row, err)
	}
	checks = append(checks, penaltyChecks...)
	return checkFields(row, checks)
}

// add_data_source's args: before and after may each be null (Python
// None), and the penalty and multiple-source shape is the same
// get_penalty stub track_distance's data-source rows use.

type addDataSourceArgs struct {
	Before                    *string            `json:"before"`
	After                     *string            `json:"after"`
	Weights                   map[string]float64 `json:"weights"`
	DataSourceMismatchPenalty float64            `json:"data_source_mismatch_penalty"`
	MultipleDataSources       bool               `json:"multiple_data_sources"`
}

func replayAddDataSource(row analysis.ComponentRow) ReplayOutcome {
	var args addDataSourceArgs
	if err := json.Unmarshal(row.Args, &args); err != nil {
		return rowErr(row, fmt.Errorf("args: %w", err))
	}

	tun := tunablesWithOverrides(args.Weights)
	tun.DataSourcePenalties = metadataSourceSet(args.DataSourceMismatchPenalty, args.MultipleDataSources)

	dist := matcher.NewDistance(tun)
	dist.AddDataSource(derefOr(args.Before, ""), derefOr(args.After, ""))

	var want struct {
		Penalties map[string][]float64 `json:"penalties"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return rowErr(row, fmt.Errorf("output: %w", err))
	}

	got := rawPenaltyMap(dist)
	checks, err := checkPenaltyMap("penalties", want.Penalties, got)
	if err != nil {
		return rowErr(row, err)
	}
	return checkFields(row, checks)
}

func derefOr(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}

// rawPenaltyMap reads dist's raw, unweighted penalty slice for every
// key it holds, in the shape track_distance and add_data_source rows
// commit their "penalties" output as.
func rawPenaltyMap(dist *matcher.Distance) map[string][]float64 {
	got := make(map[string][]float64, len(dist.AddedKeys()))
	for _, key := range dist.AddedKeys() {
		got[key] = dist.Penalties(key)
	}
	return got
}

// keyDist is one (key, weighted distance) pair, the Go form of one
// entry in a components.json aggregate row's "items" array.
type keyDist struct {
	Key  string
	Dist float64
}

// decodeItems decodes an aggregate row's "items" field: a JSON array
// of [key, distance] pairs.
func decodeItems(raw json.RawMessage) ([]keyDist, error) {
	var pairs [][]any
	if err := json.Unmarshal(raw, &pairs); err != nil {
		return nil, err
	}
	items := make([]keyDist, len(pairs))
	for i, pair := range pairs {
		if len(pair) != 2 {
			return nil, fmt.Errorf("items[%d]: want 2 elements, got %d", i, len(pair))
		}
		key, ok := pair[0].(string)
		if !ok {
			return nil, fmt.Errorf("items[%d]: key is not a string", i)
		}
		dist, ok := pair[1].(float64)
		if !ok {
			return nil, fmt.Errorf("items[%d]: distance is not a number", i)
		}
		items[i] = keyDist{Key: key, Dist: dist}
	}
	return items, nil
}

// fieldCheck is one committed value and the value the matcher
// produced for it, named for the error and the near-miss report a
// mismatch carries.
type fieldCheck struct {
	Name string
	Want float64
	Got  float64
}

// checkFields runs compareFloats over every check, failing outright on
// the first check beyond the 1e-12 fallback and otherwise reporting a
// near miss when any check matched only within it.
func checkFields(row analysis.ComponentRow, checks []fieldCheck) ReplayOutcome {
	var nearMissFields []string
	for _, c := range checks {
		near, err := compareFloats(c.Name, c.Want, c.Got)
		if err != nil {
			return rowErr(row, err)
		}
		if near {
			nearMissFields = append(nearMissFields, c.Name)
		}
	}
	outcome := ReplayOutcome{RowID: row.ID, Method: row.Method}
	if len(nearMissFields) > 0 {
		outcome.NearMiss = true
		outcome.Detail = fmt.Sprintf("%s: bit-identity failed but matched within 1e-12 relative tolerance; suspected floating-point operation-order divergence", strings.Join(nearMissFields, ", "))
	}
	return outcome
}

// compareFloats reports whether want and got are bit-identical, and if
// not, whether they still agree within 1e-12 relative tolerance
// (the fallback). A row that passes only via the tolerance is not
// silently treated as bit-identical: near is true and the caller
// records it as a finding.
func compareFloats(field string, want, got float64) (near bool, err error) {
	if want == got {
		return false, nil
	}
	scale := math.Max(math.Abs(want), 1)
	if math.IsNaN(got) || math.Abs(got-want)/scale > 1e-12 {
		return false, fmt.Errorf("%s: got %v, want %v", field, got, want)
	}
	return true, nil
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
		checks[i] = fieldCheck{Name: fmt.Sprintf("%s[%d]", field, i), Want: want[i], Got: got[i]}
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
		checks = append(checks, fieldCheck{Name: field + "." + key, Want: want[key], Got: gotValue})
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

// checkItems compares two ordered (key, distance) lists (an
// aggregate row's "items" view), failing outright on a length or key
// mismatch at any position before any float comparison runs: order is
// part of the contract (NonzeroItems' sort), not incidental.
func checkItems(field string, want, got []keyDist) ([]fieldCheck, error) {
	if len(want) != len(got) {
		return nil, fmt.Errorf("%s: got %d items, want %d", field, len(got), len(want))
	}
	checks := make([]fieldCheck, len(want))
	for i := range want {
		if want[i].Key != got[i].Key {
			return nil, fmt.Errorf("%s[%d]: got key %q, want %q", field, i, got[i].Key, want[i].Key)
		}
		checks[i] = fieldCheck{Name: fmt.Sprintf("%s[%d]", field, i), Want: want[i].Dist, Got: got[i].Dist}
	}
	return checks, nil
}
