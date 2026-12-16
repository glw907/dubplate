package config

import (
	"cmp"
	"errors"
	"fmt"
	"time"
)

// Threshold describes one behavior tunable read from the environment
// at its point of use: its key, its Kind, its default value in string
// form, and, in Form, the accepted form a refusal reports. Doctor
// reports each registered threshold with its effective value.
// Description says what the key controls and Sensitivity whether a
// change to it needs care; every registered key carries both.
//
// Floor and Ceiling are the inclusive bounds of a KindInt,
// KindDuration, or KindFloat threshold, in string form, parsed under
// Kind; an empty one leaves that side open.
//
// Each reader resolves the key the same way: an unset or empty key
// reads Default, and a set value is parsed under Kind and checked
// against the bounds. Every refusal is a [*KeyError] naming Key. A set
// value that does not parse is refused naming Form; a reader whose type
// is not the declared Kind, or a Default that does not parse or lies
// outside the bounds, is refused as a declaration bug.
type Threshold struct {
	Key         string
	Kind        Kind
	Default     string
	Form        string
	Description string
	Sensitivity Sensitivity
	Floor       string
	Ceiling     string
}

func (t Threshold) decl() KeyDecl {
	return KeyDecl{Key: t.Key, Description: t.Description, Sensitivity: t.Sensitivity}
}

// validateThreshold panics if t's Kind names no parser or is KindList
// or KindBool, which only a setting takes, its Default
// does not parse under Kind, a KindString threshold carries a bound no
// string compares against, or a bound does not parse, is out of order,
// or excludes the Default. Each is a registration bug, never an
// adopter's environment problem. An empty KindString Default is
// invalid for the reason [Threshold.Text] gives.
func validateThreshold(t Threshold) {
	_, err := t.Kind.Parse(t.Default)
	switch {
	case errors.Is(err, errUnnamedKind):
		panic(fmt.Sprintf("%s: unnamed threshold kind %v", t.Key, t.Kind))
	case t.Kind == KindList, t.Kind == KindBool:
		panic(fmt.Sprintf("%s: a threshold cannot be %v; only a setting takes it", t.Key, t.Kind))
	case err != nil, t.Kind == KindString && t.Default == "":
		panic(fmt.Sprintf("%s: invalid default %q", t.Key, t.Default))
	case t.Kind == KindString && (t.Floor != "" || t.Ceiling != ""):
		panic(fmt.Sprintf("%s: KindString threshold declared with a floor or ceiling", t.Key))
	}
	if _, err := t.Value(nil); err != nil {
		panic(err.Error())
	}
}

// Int resolves t as an integer against environ.
func (t Threshold) Int(environ []string) (int, error) {
	return resolve[int](environ, t, KindInt)
}

// Duration resolves t as a duration against environ.
func (t Threshold) Duration(environ []string) (time.Duration, error) {
	return resolve[time.Duration](environ, t, KindDuration)
}

// Float resolves t as a finite float64 against environ, refusing NaN
// and both infinities.
func (t Threshold) Float(environ []string) (float64, error) {
	return resolve[float64](environ, t, KindFloat)
}

// Text resolves t as a string against environ. A set value never fails
// to parse. An empty Default is refused, since an empty key reads as
// unset and so an empty default could never be told from no default.
func (t Threshold) Text(environ []string) (string, error) {
	if err := t.requireKind(KindString); err != nil {
		return "", err
	}
	if v, ok := Lookup(environ, t.Key); ok {
		return v, nil
	}
	if t.Default == "" {
		return "", &KeyError{Key: t.Key, Reason: fmt.Sprintf("invalid default %q", t.Default)}
	}
	return t.Default, nil
}

// Value resolves t against environ through the reader for t.Kind, so
// the value is an int, a time.Duration, a float64, or a string.
func (t Threshold) Value(environ []string) (any, error) {
	switch t.Kind {
	case KindInt:
		return t.Int(environ)
	case KindDuration:
		return t.Duration(environ)
	case KindFloat:
		return t.Float(environ)
	case KindString:
		return t.Text(environ)
	default:
		return nil, fmt.Errorf("%v: %w", t.Kind, errUnnamedKind)
	}
}

// requireKind refuses a read of t as want when t declares another kind.
func (t Threshold) requireKind(want Kind) error {
	if t.Kind != want {
		return &KeyError{Key: t.Key, Reason: fmt.Sprintf("declared %v, read as %v", t.Kind, want)}
	}
	return nil
}

// resolve reads t against environ as T, the type want parses to.
func resolve[T cmp.Ordered](environ []string, t Threshold, want Kind) (T, error) {
	var zero T
	if err := t.requireKind(want); err != nil {
		return zero, err
	}
	bounds := parseRange[T](t.Key, t.Kind, t.Floor, t.Ceiling)

	v, ok := Lookup(environ, t.Key)
	if !ok {
		def, err := parseAs[T](t.Kind, t.Default)
		if err != nil {
			return zero, &KeyError{Key: t.Key, Reason: fmt.Sprintf("invalid default %q", t.Default)}
		}
		if phrase, out := bounds.outside(def); out {
			return zero, &KeyError{Key: t.Key, Reason: fmt.Sprintf("default %q is %s", t.Default, phrase)}
		}
		return def, nil
	}

	n, reason := bounds.check(t.Kind, v, t.Form)
	if reason != "" {
		return zero, &KeyError{Key: t.Key, Reason: reason}
	}
	return n, nil
}

// valueRange is an inclusive range over T, either side of which may be
// open. It keeps each bound's declared text for the refusal it prints.
type valueRange[T cmp.Ordered] struct {
	floor, ceiling         T
	hasFloor, hasCeiling   bool
	floorText, ceilingText string
}

// parseRange parses floor and ceiling under kind, an empty one leaving
// its side open. A bound that does not parse, or a floor above the
// ceiling, panics naming key: both are declaration bugs.
func parseRange[T cmp.Ordered](key string, kind Kind, floor, ceiling string) valueRange[T] {
	r := valueRange[T]{floorText: floor, ceilingText: ceiling}
	var err error
	if floor != "" {
		if r.floor, err = parseAs[T](kind, floor); err != nil {
			panic(fmt.Sprintf("%s: invalid floor %q", key, floor))
		}
		r.hasFloor = true
	}
	if ceiling != "" {
		if r.ceiling, err = parseAs[T](kind, ceiling); err != nil {
			panic(fmt.Sprintf("%s: invalid ceiling %q", key, ceiling))
		}
		r.hasCeiling = true
	}
	if r.hasFloor && r.hasCeiling && r.floor > r.ceiling {
		panic(fmt.Sprintf("%s: floor %s is above the ceiling %s", key, floor, ceiling))
	}
	return r
}

// check parses raw under kind and returns it, or the reason it is
// refused: not a finite number, not of form, or outside r. A threshold
// and a setting both refuse a value through check, so the two word a
// refusal alike.
func (r valueRange[T]) check(kind Kind, raw, form string) (T, string) {
	v, err := parseAs[T](kind, raw)
	switch {
	case errors.Is(err, errNotFinite):
		return v, fmt.Sprintf("value %q is not a finite number", raw)
	case err != nil:
		return v, fmt.Sprintf("invalid value %q, want %s", raw, form)
	}
	if phrase, out := r.outside(v); out {
		return v, fmt.Sprintf("value %q is %s", raw, phrase)
	}
	return v, ""
}

// outside returns the phrase, completing "is ...", for the side of r
// that v lies beyond, and false when v lies within r.
func (r valueRange[T]) outside(v T) (string, bool) {
	switch {
	case r.hasFloor && v < r.floor:
		return "below the floor " + r.floorText, true
	case r.hasCeiling && v > r.ceiling:
		return "above the ceiling " + r.ceilingText, true
	}
	return "", false
}
