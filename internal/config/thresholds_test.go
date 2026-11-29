package config

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRegister_AppearsInThresholds proves AddThreshold accumulates in
// registration order onto a registry a test constructs itself:
// NewRegistry registers no threshold, so a test that needs one builds
// its own registry rather than saving and restoring shared state.
func TestRegister_AppearsInThresholds(t *testing.T) {
	reg := NewRegistry()
	if got := reg.Thresholds(); len(got) != 0 {
		t.Fatalf("Thresholds() before AddThreshold = %v, want empty", got)
	}

	first := Threshold{Key: "DUBPLATE_TEST_FIRST", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "1", Form: "a positive integer"}
	second := Threshold{Key: "DUBPLATE_TEST_SECOND", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "2", Form: "a positive integer"}
	reg.AddThreshold(first)
	reg.AddThreshold(second)

	got := reg.Thresholds()
	if len(got) != 2 {
		t.Fatalf("Thresholds() len = %d, want 2", len(got))
	}
	if got[0] != first || got[1] != second {
		t.Errorf("Thresholds() = %+v, want [%+v %+v] in registration order", got, first, second)
	}
}

func TestThreshold_Int(t *testing.T) {
	th := Threshold{Key: "DUBPLATE_TEST_QUIESCENT_MIN", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "10", Form: "a positive integer number of minutes"}

	tests := []struct {
		name    string
		environ []string
		want    int
		wantErr bool
		errSub  string
	}{
		{
			name:    "unset uses default",
			environ: nil,
			want:    10,
		},
		{
			name:    "empty value uses default",
			environ: []string{"DUBPLATE_TEST_QUIESCENT_MIN="},
			want:    10,
		},
		{
			name:    "set value parses",
			environ: []string{"DUBPLATE_TEST_QUIESCENT_MIN=30"},
			want:    30,
		},
		{
			name:    "malformed value errors naming key and doc",
			environ: []string{"DUBPLATE_TEST_QUIESCENT_MIN=soon"},
			wantErr: true,
			errSub:  "DUBPLATE_TEST_QUIESCENT_MIN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := th.Int(tt.environ)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("Int() error = nil, want error containing %q", tt.errSub)
				}
				if got := err.Error(); !strings.Contains(got, tt.errSub) || !strings.Contains(got, th.Form) {
					t.Errorf("Int() error = %q, want it to contain %q and %q", got, tt.errSub, th.Form)
				}
				return
			}

			if err != nil {
				t.Fatalf("Int() error = %v, want nil", err)
			}
			if got != tt.want {
				t.Errorf("Int() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestThreshold_Int_InvalidDefaultIsRegistrationError(t *testing.T) {
	th := Threshold{Key: "DUBPLATE_TEST_BROKEN_DEFAULT", Kind: KindInt, Description: testDescription, Sensitivity: NotSensitive, Default: "not-a-number", Form: "a positive integer"}

	_, err := th.Int(nil)
	if err == nil {
		t.Fatal("Int() error = nil, want error for an unparsable Default")
	}
	if !strings.Contains(err.Error(), th.Key) {
		t.Errorf("Int() error = %q, want it to contain %q", err.Error(), th.Key)
	}
}

func TestThreshold_Duration(t *testing.T) {
	th := Threshold{Key: "DUBPLATE_TEST_WINDOW", Description: testDescription, Sensitivity: NotSensitive, Kind: KindDuration, Default: "720h", Form: "a Go duration"}
	tests := []struct {
		name    string
		environ []string
		want    time.Duration
		wantErr bool
	}{
		{name: "unset takes the default", want: 720 * time.Hour},
		{name: "empty takes the default", environ: []string{"DUBPLATE_TEST_WINDOW="}, want: 720 * time.Hour},
		{name: "set wins", environ: []string{"DUBPLATE_TEST_WINDOW=48h"}, want: 48 * time.Hour},
		{name: "a bad value errors", environ: []string{"DUBPLATE_TEST_WINDOW=soon"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := th.Duration(tt.environ)
			if tt.wantErr {
				if err == nil {
					t.Fatal("Duration() error = nil, want error")
				}
				if !strings.Contains(err.Error(), th.Key) || !strings.Contains(err.Error(), th.Form) {
					t.Errorf("Duration() error = %q, want it to contain %q and %q", err.Error(), th.Key, th.Form)
				}
				return
			}
			if err != nil {
				t.Fatalf("Duration() error = %v, want nil", err)
			}
			if got != tt.want {
				t.Errorf("Duration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestThreshold_DurationRejectsABadDefaultAsARegistrationBug(t *testing.T) {
	_, err := Threshold{Key: "K", Description: testDescription, Sensitivity: NotSensitive, Kind: KindDuration, Default: "not a duration"}.Duration(nil)
	if err == nil || !strings.Contains(err.Error(), "K") {
		t.Errorf("Duration on a bad default = %v; want an error naming the key", err)
	}
}

// TestThresholdKinds is the one test-row table the four readers share:
// one row per kind, and per row, the same four cases every reader must
// answer identically. wantErrSub is empty when the case wants no error.
//
// The set+invalid-value case is n/a for KindString, because no string
// value can fail [Threshold.Text]; that row's third cell is skipped rather
// than forced into a shape it cannot take, and the row's fourth cell
// (its one invalid Default, the empty string) is the case that still
// proves it distinct from a merely-absent third cell.
func TestThresholdKinds(t *testing.T) {
	tests := []struct {
		name           string
		kind           Kind
		doc            string
		validDefault   string
		wantDefault    string // string form validDefault parses to
		validValue     string
		wantValid      string // string form validValue parses to
		invalidValue   string // "", meaning n/a, for KindString
		invalidDefault string
		parse          func(environ []string, th Threshold) (string, error)
	}{
		{
			name:           "KindInt",
			kind:           KindInt,
			doc:            "an integer",
			validDefault:   "10",
			wantDefault:    "10",
			validValue:     "30",
			wantValid:      "30",
			invalidValue:   "soon",
			invalidDefault: "not-a-number",
			parse: func(environ []string, th Threshold) (string, error) {
				v, err := th.Int(environ)
				return strconv.Itoa(v), err
			},
		},
		{
			name:           "KindDuration",
			kind:           KindDuration,
			doc:            "a Go duration",
			validDefault:   "10m",
			wantDefault:    "10m0s",
			validValue:     "30m",
			wantValid:      "30m0s",
			invalidValue:   "soon",
			invalidDefault: "not a duration",
			parse: func(environ []string, th Threshold) (string, error) {
				d, err := th.Duration(environ)
				return d.String(), err
			},
		},
		{
			name:           "KindFloat",
			kind:           KindFloat,
			doc:            "a float",
			validDefault:   "0.1",
			wantDefault:    "0.1",
			validValue:     "0.04",
			wantValid:      "0.04",
			invalidValue:   "soon",
			invalidDefault: "not-a-float",
			parse: func(environ []string, th Threshold) (string, error) {
				f, err := th.Float(environ)
				return strconv.FormatFloat(f, 'g', -1, 64), err
			},
		},
		{
			name:         "KindString",
			kind:         KindString,
			doc:          "a string",
			validDefault: "default-value",
			wantDefault:  "default-value",
			validValue:   "set-value",
			wantValid:    "set-value",
			// invalidValue is n/a: no string fails Text.
			invalidDefault: "",
			parse: func(environ []string, th Threshold) (string, error) {
				return th.Text(environ)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := "DUBPLATE_TEST_" + tt.name

			// unset, valid default.
			th := Threshold{Key: key, Description: testDescription, Sensitivity: NotSensitive, Kind: tt.kind, Default: tt.validDefault, Form: tt.doc}
			got, err := tt.parse(nil, th)
			if err != nil {
				t.Fatalf("unset+valid-default: parse() error = %v, want nil", err)
			}
			if got != tt.wantDefault {
				t.Errorf("unset+valid-default: parse() = %q, want %q", got, tt.wantDefault)
			}

			// set, valid value.
			got, err = tt.parse([]string{key + "=" + tt.validValue}, th)
			if err != nil {
				t.Fatalf("set+valid-value: parse() error = %v, want nil", err)
			}
			if got != tt.wantValid {
				t.Errorf("set+valid-value: parse() = %q, want %q", got, tt.wantValid)
			}

			// set, invalid value: n/a for KindString.
			if tt.invalidValue != "" {
				_, err := tt.parse([]string{key + "=" + tt.invalidValue}, th)
				if err == nil {
					t.Fatal("set+invalid-value: parse() error = nil, want error naming the key and Form")
				}
				if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), tt.doc) {
					t.Errorf("set+invalid-value: parse() error = %q, want it to contain %q and %q", err.Error(), key, tt.doc)
				}
			}

			// unset, invalid default: a registration bug, naming the
			// key alone. Distinguishable from the set+invalid-value
			// case above because it must not name Form: an environment
			// error explains the accepted form, a registration error
			// does not, since no environment value is at fault.
			badDefault := Threshold{Key: key, Description: testDescription, Sensitivity: NotSensitive, Kind: tt.kind, Default: tt.invalidDefault, Form: tt.doc}
			_, err = tt.parse(nil, badDefault)
			if err == nil {
				t.Fatal("unset+invalid-default: parse() error = nil, want error naming the key alone")
			}
			if !strings.Contains(err.Error(), key) {
				t.Errorf("unset+invalid-default: parse() error = %q, want it to contain %q", err.Error(), key)
			}
			if tt.invalidValue != "" && strings.Contains(err.Error(), tt.doc) {
				t.Errorf("unset+invalid-default: parse() error = %q, must not contain Form %q, or it is indistinguishable from a set+invalid-value error", err.Error(), tt.doc)
			}
		})
	}
}

// TestThreshold_Bounds reads a value below, at, and above each
// bound under each numeric kind. A bound is inclusive, and an empty
// Floor or Ceiling leaves that side open.
func TestThreshold_Bounds(t *testing.T) {
	const key = "DUBPLATE_TEST_BOUNDED"
	defaults := map[Kind]string{KindInt: "5", KindDuration: "30s", KindFloat: "0.5"}
	tests := []struct {
		name  string
		kind  Kind
		floor string
		ceil  string
		value string
		want  string
	}{
		{"int below floor", KindInt, "3", "9", "2", `DUBPLATE_TEST_BOUNDED: value "2" is below the floor 3`},
		{"int at floor", KindInt, "3", "9", "3", ""},
		{"int at ceiling", KindInt, "3", "9", "9", ""},
		{"int above ceiling", KindInt, "3", "9", "10", `DUBPLATE_TEST_BOUNDED: value "10" is above the ceiling 9`},
		{"int no floor", KindInt, "", "9", "-100", ""},
		{"int no ceiling", KindInt, "3", "", "1000", ""},
		{"duration below floor", KindDuration, "1s", "1m", "999ms", `DUBPLATE_TEST_BOUNDED: value "999ms" is below the floor 1s`},
		{"duration at floor", KindDuration, "1s", "1m", "1s", ""},
		{"duration at ceiling", KindDuration, "1s", "1m", "60s", ""},
		{"duration above ceiling", KindDuration, "1s", "1m", "61s", `DUBPLATE_TEST_BOUNDED: value "61s" is above the ceiling 1m`},
		{"float below floor", KindFloat, "0.25", "1", "0.2", `DUBPLATE_TEST_BOUNDED: value "0.2" is below the floor 0.25`},
		{"float at floor", KindFloat, "0.25", "1", "0.25", ""},
		{"float at ceiling", KindFloat, "0.25", "1", "1", ""},
		{"float above ceiling", KindFloat, "0.25", "1", "1.5", `DUBPLATE_TEST_BOUNDED: value "1.5" is above the ceiling 1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := Threshold{Key: key, Kind: tt.kind, Default: defaults[tt.kind], Form: "a number", Floor: tt.floor, Ceiling: tt.ceil}
			environ := []string{key + "=" + tt.value}
			var err error
			switch tt.kind {
			case KindInt:
				_, err = th.Int(environ)
			case KindDuration:
				_, err = th.Duration(environ)
			case KindFloat:
				_, err = th.Float(environ)
			}
			got := ""
			if err != nil {
				got = err.Error()
				if _, ok := err.(*KeyError); !ok {
					t.Errorf("error %T, want *KeyError", err)
				}
			}
			if got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestAddThreshold_RefusesADefaultOutsideItsBounds registers a default
// below the floor and above the ceiling, and one at a bound, which
// registers.
func TestAddThreshold_RefusesADefaultOutsideItsBounds(t *testing.T) {
	const key = "DUBPLATE_TEST_BOUNDED"
	th := func(kind Kind, def, floor, ceil string) Threshold {
		return Threshold{Key: key, Kind: kind, Default: def, Form: "a number", Floor: floor, Ceiling: ceil,
			Description: testDescription, Sensitivity: NotSensitive}
	}
	tests := []struct {
		name string
		t    Threshold
		want string
	}{
		{"int below", th(KindInt, "2", "3", "9"), `DUBPLATE_TEST_BOUNDED: default "2" is below the floor 3`},
		{"int above", th(KindInt, "10", "3", "9"), `DUBPLATE_TEST_BOUNDED: default "10" is above the ceiling 9`},
		{"duration below", th(KindDuration, "1ms", "1s", "1m"), `DUBPLATE_TEST_BOUNDED: default "1ms" is below the floor 1s`},
		{"float above", th(KindFloat, "2", "0.25", "1"), `DUBPLATE_TEST_BOUNDED: default "2" is above the ceiling 1`},
		{"int at floor", th(KindInt, "3", "3", "9"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := NewRegistry()
			if tt.want == "" {
				reg.AddThreshold(tt.t)
				return
			}
			if msg := panicMessage(t, func() { reg.AddThreshold(tt.t) }); msg != tt.want {
				t.Errorf("panic = %q, want %q", msg, tt.want)
			}
		})
	}
}

// TestThreshold_FloatRefusesNonFinite proves a KindFloat threshold refuses
// the three non-finite values strconv.ParseFloat accepts by name, from
// the environment as an invalid value and as a Default as a
// registration bug, the way a KindFloat [Setting] refuses them: no
// bound comparison catches NaN, and an infinity defeats any ratio it
// scales.
func TestThreshold_FloatRefusesNonFinite(t *testing.T) {
	const key = "DUBPLATE_TEST_FINITE"
	th := Threshold{Key: key, Description: testDescription, Sensitivity: NotSensitive, Kind: KindFloat, Default: "0.5", Form: "a finite number"}
	for _, value := range []string{"NaN", "Inf", "-Inf", "+infinity"} {
		t.Run(value, func(t *testing.T) {
			got, err := th.Float([]string{key + "=" + value})
			if err == nil {
				t.Fatalf("Float(%s=%s) = %v, want an error", key, value, got)
			}
			if want := key + `: value "` + value + `" is not a finite number`; err.Error() != want {
				t.Errorf("Float(%s=%s) error = %q, want %q", key, value, err, want)
			}

			bad := Threshold{Key: key, Description: testDescription, Sensitivity: NotSensitive, Kind: KindFloat, Default: value, Form: th.Form}
			if got, err := bad.Float(nil); err == nil {
				t.Errorf("Float with Default %q = %v, want an error", value, got)
			}
			msg := panicMessage(t, func() { NewRegistry().AddThreshold(bad) })
			if want := key + ": invalid default"; !strings.Contains(msg, want) {
				t.Errorf("AddThreshold with Default %q panic = %q, want it to contain %q", value, msg, want)
			}
		})
	}
}

// TestThreshold_Value proves Value reads each kind through its own
// reader, returning the typed value, and refuses a kind no parser
// names.
func TestThreshold_Value(t *testing.T) {
	const key = "DUBPLATE_TEST_RESOLVE"
	threshold := func(kind Kind, def string) Threshold {
		return Threshold{Key: key, Description: testDescription, Sensitivity: NotSensitive, Kind: kind, Default: def, Form: "a value"}
	}
	tests := []struct {
		name    string
		t       Threshold
		environ []string
		want    any
		wantErr bool
	}{
		{name: "int default", t: threshold(KindInt, "7"), want: 7},
		{name: "int set", t: threshold(KindInt, "7"), environ: []string{key + "=12"}, want: 12},
		{name: "int invalid", t: threshold(KindInt, "7"), environ: []string{key + "=seven"}, wantErr: true},
		{name: "duration", t: threshold(KindDuration, "90s"), want: 90 * time.Second},
		{name: "float", t: threshold(KindFloat, "0.25"), want: 0.25},
		{name: "string", t: threshold(KindString, "mono"), environ: []string{key + "=stereo"}, want: "stereo"},
		{name: "unnamed kind", t: threshold(Kind(99), "x"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.t.Value(tt.environ)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Value = %v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Value: %v", err)
			}
			if got != tt.want {
				t.Errorf("Value = %v (%T), want %v (%T)", got, got, tt.want, tt.want)
			}
		})
	}
}

// TestThreshold_RefusesAReadUnderAnotherKind proves each reader refuses
// a threshold declared under another kind, naming both, rather than
// parsing its value under the reader's own kind.
func TestThreshold_RefusesAReadUnderAnotherKind(t *testing.T) {
	const key = "DUBPLATE_TEST_KIND"
	th := func(kind Kind, def string) Threshold {
		return Threshold{Key: key, Kind: kind, Default: def, Form: "a value"}
	}
	environ := []string{key + "=5"}
	tests := []struct {
		name string
		read func() error
		want string
	}{
		{"Int of a duration", func() error { _, err := th(KindDuration, "5s").Int(environ); return err }, "declared KindDuration, read as KindInt"},
		{"Duration of an int", func() error { _, err := th(KindInt, "5").Duration(environ); return err }, "declared KindInt, read as KindDuration"},
		{"Float of an int", func() error { _, err := th(KindInt, "5").Float(environ); return err }, "declared KindInt, read as KindFloat"},
		{"Text of an int", func() error { _, err := th(KindInt, "5").Text(environ); return err }, "declared KindInt, read as KindString"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keyed, ok := errors.AsType[*KeyError](tt.read())
			if !ok {
				t.Fatalf("error is not a *KeyError")
			}
			if keyed.Key != key || keyed.Reason != tt.want {
				t.Errorf("error = {%q, %q}, want {%q, %q}", keyed.Key, keyed.Reason, key, tt.want)
			}
		})
	}
}

// TestAddThreshold_RefusesAMisdeclaredRange proves registration refuses
// a bound on a KindString threshold, which no string compares against,
// and a numeric floor above its ceiling.
func TestAddThreshold_RefusesAMisdeclaredRange(t *testing.T) {
	const key = "DUBPLATE_TEST_RANGE"
	tests := []struct {
		name string
		t    Threshold
		want string
	}{
		{"string with a floor", Threshold{Kind: KindString, Default: "a", Floor: "a"},
			key + ": KindString threshold declared with a floor or ceiling"},
		{"string with a ceiling", Threshold{Kind: KindString, Default: "a", Ceiling: "z"},
			key + ": KindString threshold declared with a floor or ceiling"},
		{"int floor above ceiling", Threshold{Kind: KindInt, Default: "5", Floor: "9", Ceiling: "3"},
			key + ": floor 9 is above the ceiling 3"},
		{"duration unparsable ceiling", Threshold{Kind: KindDuration, Default: "5s", Ceiling: "soon"},
			key + `: invalid ceiling "soon"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := tt.t
			th.Key, th.Form, th.Description, th.Sensitivity = key, "a value", testDescription, NotSensitive
			if msg := panicMessage(t, func() { NewRegistry().AddThreshold(th) }); msg != tt.want {
				t.Errorf("panic = %q, want %q", msg, tt.want)
			}
		})
	}
}
