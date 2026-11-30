package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"runtime/debug"
	"slices"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
)

// A replayer replays one components.json row against the matcher
// primitive its method names and compares the result with row.Output.
// Its errors carry no row prefix; replayRow adds one.
type replayer func(row analysis.ComponentRow, translit func(rune) (string, bool)) ([]nearMiss, error)

// replayers is conform's own decoder-method set, keyed by method. It
// mirrors analysis.CheckComponentTable's coverage check, which this
// package cannot read, so the two lists are maintained separately on
// purpose: a disagreement between them is a gate failure, not a silent
// skip. Every method here must have at least one replayed row, and
// every row's method must be one of these.
var replayers = map[string]replayer{
	"add":                  replayAddMethod,
	"add_data_source":      replayAddDataSource,
	"add_equality":         adder(callAddEquality),
	"add_expr":             adder(callAddExpr),
	"add_number":           adder(callAddNumber),
	"add_priority":         adder(callAddPriority),
	"add_ratio":            adder(callAddRatio),
	"add_string":           adder(callAddString),
	"generic_penalty_keys": replayGenericPenaltyKeysRow,
	"string_dist":          replayStringDist,
	"track_distance":       replayTrackDistance,
}

// adder returns the replayer for a method of the adder shape, whose
// every call goes through call.
func adder(call adderCall) replayer {
	return func(row analysis.ComponentRow, translit func(rune) (string, bool)) ([]nearMiss, error) {
		var args adderArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return nil, fmt.Errorf("args: %w", err)
		}
		return replayAdderShape(row, args, call, translit)
	}
}

func replayGenericPenaltyKeysRow(row analysis.ComponentRow, _ func(rune) (string, bool)) ([]nearMiss, error) {
	var args aggregateArgs
	if err := json.Unmarshal(row.Args, &args); err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}
	return replayGenericPenaltyKeys(row, args)
}

// replaySummary is the outcome of replaying an entire component table.
type replaySummary struct {
	// countByMethod is the number of rows replayed without failure under
	// each method. A failed row is not counted, so a decoder that
	// silently swallows a bad row cannot inflate the total.
	countByMethod map[string]int
	nearMisses    []nearMiss
	totalRows     int
}

// replayTable replays every row in t and returns the per-method tally,
// the near misses, and every row failure joined into one error.
// translit is the [matcher.Tunables.Transliterate] every replayed
// string comparison runs under.
func replayTable(t *analysis.ComponentTable, translit func(rune) (string, bool)) (replaySummary, error) {
	summary := replaySummary{countByMethod: make(map[string]int), totalRows: len(t.Rows)}
	var errs []error
	for _, row := range t.Rows {
		near, err := replayRow(row, translit)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		summary.countByMethod[row.Method]++
		summary.nearMisses = append(summary.nearMisses, near...)
	}
	return summary, errors.Join(errs...)
}

// replayRow replays row through the replayer its method names. An
// unknown method or an unresolvable shape is a failure naming row.ID,
// never a skip, and so is a panic, whose stack the error carries.
func replayRow(row analysis.ComponentRow, translit func(rune) (string, bool)) (near []nearMiss, err error) {
	replay, ok := replayers[row.Method]
	if !ok {
		return nil, fmt.Errorf("component %s: unknown method %q", row.ID, row.Method)
	}
	defer func() {
		if r := recover(); r != nil {
			near, err = nil, fmt.Errorf("component %s: panic: %v\n%s", row.ID, r, debug.Stack())
		}
	}()
	near, err = replay(row, translit)
	if err != nil {
		return nil, fmt.Errorf("component %s: %w", row.ID, err)
	}
	return near, nil
}

// replayAddMethod splits method "add"'s two incompatible argument
// shapes: args.key names the adder shape (a replay of Distance.Add
// itself), args.weights names the aggregate shape (the raw, max, and
// normalized arithmetic over a set of added penalties). A row carrying
// neither, or both, is a failure.
func replayAddMethod(row analysis.ComponentRow, translit func(rune) (string, bool)) ([]nearMiss, error) {
	var probe struct {
		Key     *string             `json:"key"`
		Weights *map[string]float64 `json:"weights"`
	}
	if err := json.Unmarshal(row.Args, &probe); err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}
	switch {
	case probe.Key != nil && probe.Weights == nil:
		return adder(callAdd)(row, translit)
	case probe.Weights != nil && probe.Key == nil:
		var args aggregateArgs
		if err := json.Unmarshal(row.Args, &args); err != nil {
			return nil, fmt.Errorf("args: %w", err)
		}
		return replayAggregateShape(row, args)
	default:
		return nil, errors.New(`method "add" args carry neither key nor weights, or both`)
	}
}

// The adder shape: method "add" with args.key, plus add_equality,
// add_expr, add_number, add_priority, add_ratio, and add_string. Each
// row is a replay of the full call prefix against a fresh accumulator,
// and the output is that key's raw penalty slice in append order
// (derive_component.py's adder rows). args.key is the literal penalty key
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

func replayAdderShape(row analysis.ComponentRow, args adderArgs, call adderCall, translit func(rune) (string, bool)) ([]nearMiss, error) {
	tun := matcher.DefaultTunables()
	tun.Transliterate = translit
	dist := matcher.NewDistance(tun)
	for i, raw := range args.Calls {
		elems, err := decodeCallElems(raw)
		if err != nil {
			return nil, fmt.Errorf("calls[%d]: %w", i, err)
		}
		if err := call(dist, args.Key, elems); err != nil {
			return nil, fmt.Errorf("calls[%d]: %w", i, err)
		}
	}

	var want adderOutput
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}
	checks, err := checkFloatSlice("penalties", want.Penalties, dist.Penalties(args.Key))
	if err != nil {
		return nil, err
	}
	return checkFields(row.ID, checks)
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

func replayAggregateShape(row analysis.ComponentRow, args aggregateArgs) ([]nearMiss, error) {
	tun := tunablesWithOverrides(args.Weights)
	dist := matcher.NewDistance(tun)
	if err := applyAggregateCalls(dist, args.Calls); err != nil {
		return nil, err
	}

	var want aggregateOutput
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}
	wantItems, err := decodeItems(want.Items)
	if err != nil {
		return nil, fmt.Errorf("output.items: %w", err)
	}

	checks := []fieldCheck{
		{name: "distance", want: want.Distance, got: dist.Distance()},
		{name: "raw_distance", want: want.RawDistance, got: dist.Raw()},
		{name: "max_distance", want: want.MaxDistance, got: dist.Max()},
	}
	perKeyChecks, err := checkFloatMap("per_key", want.PerKey, dist.PerKey())
	if err != nil {
		return nil, err
	}
	checks = append(checks, perKeyChecks...)

	gotItems := make([]keyDist, 0, len(want.PerKey))
	for _, item := range dist.NonzeroItems() {
		gotItems = append(gotItems, keyDist{key: item.Key, dist: item.Distance})
	}
	itemChecks, err := checkItems("items", wantItems, gotItems)
	if err != nil {
		return nil, err
	}
	checks = append(checks, itemChecks...)

	return checkFields(row.ID, checks)
}

func replayGenericPenaltyKeys(row analysis.ComponentRow, args aggregateArgs) ([]nearMiss, error) {
	tun := tunablesWithOverrides(args.Weights)
	dist := matcher.NewDistance(tun)
	if err := applyAggregateCalls(dist, args.Calls); err != nil {
		return nil, err
	}

	var want struct {
		Keys []string `json:"keys"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}
	got := dist.GenericPenaltyNames()
	if !slices.Equal(want.Keys, got) {
		return nil, fmt.Errorf("keys: got %v, want %v", got, want.Keys)
	}
	return nil, nil
}

// replayStringDist replays a string_dist row: args is a bare
// two-element array of possibly-null strings, output is {"distance"}.
func replayStringDist(row analysis.ComponentRow, translit func(rune) (string, bool)) ([]nearMiss, error) {
	elems, err := decodeCallElems(row.Args)
	if err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}
	if err := wantArity("string_dist", elems, 2); err != nil {
		return nil, err
	}
	var s1, s2 *string
	if err := json.Unmarshal(elems[0], &s1); err != nil {
		return nil, fmt.Errorf("args[0]: %w", err)
	}
	if err := json.Unmarshal(elems[1], &s2); err != nil {
		return nil, fmt.Errorf("args[1]: %w", err)
	}

	var want struct {
		Distance float64 `json:"distance"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}
	var got float64
	if s1 == nil || s2 == nil {
		got = noneStringDist(s1, s2)
	} else {
		tun := matcher.DefaultTunables()
		tun.Transliterate = translit
		got = matcher.StringDist(tun, *s1, *s2)
	}
	return checkFields(row.ID, []fieldCheck{{name: "distance", want: want.Distance, got: got}})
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
// penalty field, so tunablesWithOverrides' shipped default needs no
// compensation here.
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

func replayTrackDistance(row analysis.ComponentRow, translit func(rune) (string, bool)) ([]nearMiss, error) {
	var args trackDistanceArgs
	if err := json.Unmarshal(row.Args, &args); err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}

	tun := tunablesWithOverrides(args.Weights)
	tun.Transliterate = translit
	if args.DataSourceMismatchPenalty != nil {
		multiple := args.MultipleDataSources == nil || *args.MultipleDataSources
		tun.DataSourcePenalties = metadataSourceSet(*args.DataSourceMismatchPenalty, multiple)
	}

	item := projectItemFields(args.Item)
	info, err := decodeTrackInfo(args.TrackInfo)
	if err != nil {
		return nil, fmt.Errorf("track_info: %w", err)
	}
	dist := matcher.TrackDistance(tun, item, info, args.InclArtist)

	var want struct {
		Distance  float64              `json:"distance"`
		Penalties map[string][]float64 `json:"penalties"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}

	got := rawPenaltyMap(dist)
	checks := []fieldCheck{{name: "distance", want: want.Distance, got: dist.Distance()}}
	penaltyChecks, err := checkPenaltyMap("penalties", want.Penalties, got)
	if err != nil {
		return nil, err
	}
	checks = append(checks, penaltyChecks...)
	return checkFields(row.ID, checks)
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

func replayAddDataSource(row analysis.ComponentRow, _ func(rune) (string, bool)) ([]nearMiss, error) {
	var args addDataSourceArgs
	if err := json.Unmarshal(row.Args, &args); err != nil {
		return nil, fmt.Errorf("args: %w", err)
	}

	tun := tunablesWithOverrides(args.Weights)
	tun.DataSourcePenalties = metadataSourceSet(args.DataSourceMismatchPenalty, args.MultipleDataSources)

	dist := matcher.NewDistance(tun)
	dist.AddDataSource(derefOr(args.Before, ""), derefOr(args.After, ""))

	var want struct {
		Penalties map[string][]float64 `json:"penalties"`
	}
	if err := json.Unmarshal(row.Output, &want); err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}

	got := rawPenaltyMap(dist)
	checks, err := checkPenaltyMap("penalties", want.Penalties, got)
	if err != nil {
		return nil, err
	}
	return checkFields(row.ID, checks)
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
		items[i] = keyDist{key: key, dist: dist}
	}
	return items, nil
}
