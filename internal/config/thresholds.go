package config

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Kind names the parser a threshold's or a setting's value is read
// through. The zero value names no kind, so a declaration that forgets
// the field panics at registration rather than silently reading as an
// integer.
type Kind int

const (
	KindInt Kind = iota + 1
	KindDuration
	KindFloat
	KindString
)

// String returns k's name, or "Kind(N)" for a kind no one named, the
// zero value included.
func (k Kind) String() string {
	switch k {
	case KindInt:
		return "KindInt"
	case KindDuration:
		return "KindDuration"
	case KindFloat:
		return "KindFloat"
	case KindString:
		return "KindString"
	default:
		return fmt.Sprintf("Kind(%d)", int(k))
	}
}

// errUnnamedKind marks a parse under a kind no one named.
var errUnnamedKind = errors.New("kind has no parser")

// Parse reads s under k, returning an int, a time.Duration, a finite
// float64, or s itself for KindString, so two values parsed under one
// kind compare with ==. A float refuses NaN and both infinities, which
// strconv.ParseFloat accepts by name.
func (k Kind) Parse(s string) (any, error) {
	switch k {
	case KindInt:
		return strconv.Atoi(s)
	case KindDuration:
		return time.ParseDuration(s)
	case KindFloat:
		return parseFiniteFloat(s)
	case KindString:
		return s, nil
	default:
		return nil, fmt.Errorf("%v: %w", k, errUnnamedKind)
	}
}

// parseAs is [Kind.Parse] typed as T, the type k parses to.
func parseAs[T any](k Kind, s string) (T, error) {
	var zero T
	v, err := k.Parse(s)
	if err != nil {
		return zero, err
	}
	typed, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("%v parses to %T, not %T", k, v, zero)
	}
	return typed, nil
}

// Threshold describes one behavior tunable read from the environment
// at its point of use: its key, its Kind, its default value in string
// form, and, in Doc, the accepted form a refusal reports. Doctor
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
// value that does not parse is refused naming Doc; a reader whose type
// is not the declared Kind, or a Default that does not parse or lies
// outside the bounds, is refused as a declaration bug.
type Threshold struct {
	Key         string
	Kind        Kind
	Default     string
	Doc         string
	Description string
	Sensitivity Sensitivity
	Floor       string
	Ceiling     string
}

func (t Threshold) decl() KeyDecl {
	return KeyDecl{Key: t.Key, Description: t.Description, Sensitivity: t.Sensitivity}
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

	n, err := parseAs[T](t.Kind, v)
	if err != nil {
		return zero, &KeyError{Key: t.Key, Reason: fmt.Sprintf("invalid value %q, want %s", v, t.Doc)}
	}
	if phrase, out := bounds.outside(n); out {
		return zero, &KeyError{Key: t.Key, Reason: fmt.Sprintf("value %q is %s", v, phrase)}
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

// hasThreshold reports whether name is a threshold registered on r.
func (r *Registry) hasThreshold(name string) bool {
	for _, t := range r.thresholds {
		if t.Key == name {
			return true
		}
	}
	return false
}
