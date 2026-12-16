package config

import (
	"errors"
	"fmt"
	"math"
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
	// KindList is a comma-joined list of names drawn from a setting's
	// closed set, in the order the list gives them. Only a setting
	// takes it, since the set it is checked against is the setting's.
	KindList
	// KindBool is a yes or no, spelled "true" or "false" and no other
	// way, so a stored value has one form. Only a setting takes it.
	KindBool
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
	case KindList:
		return "KindList"
	case KindBool:
		return "KindBool"
	default:
		return fmt.Sprintf("Kind(%d)", int(k))
	}
}

// errUnnamedKind marks a parse under a kind no one named.
var errUnnamedKind = errors.New("kind has no parser")

// Parse reads s under k, returning an int, a time.Duration, a finite
// float64, a bool, or s itself for KindString and KindList, so two values
// parsed under one kind compare with == and two lists are equal only
// in the same order. Parse checks no list against its set; the
// setting's validator does. A float refuses NaN and both infinities, which
// strconv.ParseFloat accepts by name.
func (k Kind) Parse(s string) (any, error) {
	switch k {
	case KindInt:
		return strconv.Atoi(s)
	case KindDuration:
		return time.ParseDuration(s)
	case KindFloat:
		return parseFiniteFloat(s)
	case KindString, KindList:
		return s, nil
	case KindBool:
		return parseBool(s)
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

// parseBool reads "true" or "false". It refuses the other spellings
// strconv.ParseBool takes, such as "1" and "T".
func parseBool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("%q is not true or false", s)
}

// errNotFinite marks a float value that parsed but is NaN or infinite.
var errNotFinite = errors.New("not a finite number")

// parseFiniteFloat parses s as a float64, refusing NaN and both
// infinities, which strconv.ParseFloat accepts by name.
func parseFiniteFloat(s string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errNotFinite
	}
	return f, nil
}
