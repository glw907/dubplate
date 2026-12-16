package config

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ApplyMode names when a changed setting takes effect in a running
// server. The zero value names no mode, so a declaration that forgets
// the field panics at [Registry.AddSetting] rather than silently
// taking one.
type ApplyMode int

const (
	// ApplyImmediately takes effect on the next read of the setting.
	ApplyImmediately ApplyMode = iota + 1
	// ApplyNextOperation takes effect when the next operation that
	// reads the setting starts; one already running keeps the value it
	// started with.
	ApplyNextOperation
	// ApplyRestart takes effect when the server next starts.
	ApplyRestart
)

// String returns m's name as a report prints it, or "ApplyMode(N)"
// for a mode no one named, the zero value included.
func (m ApplyMode) String() string {
	switch m {
	case ApplyImmediately:
		return "immediately"
	case ApplyNextOperation:
		return "next operation"
	case ApplyRestart:
		return "restart"
	default:
		return fmt.Sprintf("ApplyMode(%d)", int(m))
	}
}

// Setting describes one store-homed key: a value the store holds, for
// which the environment supplies only a seed. It is a family of its
// own rather than a [Threshold] with a home field, so no function that
// reads a threshold from the environment accepts one; this package
// exports no reader of a setting's environment value at all.
//
// Floor and Ceiling are the inclusive bounds of a KindInt,
// KindDuration, or KindFloat setting, in string form, parsed under
// Kind. Values is a KindString or KindList setting's bound instead:
// the closed set of values a string accepts, or of names a list may
// hold, compared byte for byte. A list names each at most once, may be
// empty, and keeps its order. A KindBool setting takes no bound.
// [Registry.AddSetting]
// builds the setting's validator from whichever bound its kind takes,
// so every refusal and every report prints a bound from the same data
// the check compares against.
type Setting struct {
	Key string
	// Kind names the parser the value is read through: KindInt,
	// KindDuration, KindFloat, KindString, KindList, or KindBool.
	Kind Kind
	// Default is the value in force while the store holds no row for
	// Key, in string form.
	Default string
	// Form is the accepted form a refusal reports on a parse failure.
	Form    string
	Apply   ApplyMode
	Floor   string
	Ceiling string
	Values  []string
	// Description says what the setting controls, in a sentence a
	// member of the group can read.
	Description string
	// Sensitivity is whether a live change to the value is dangerous, though
	// it is no secret: a write to a Sensitive setting requires fresh
	// re-authentication. A report prints its sensitivity; doctor
	// withholds its value.
	Sensitivity Sensitivity

	// validate is the check AddSetting built from the setting's bound;
	// nil on a Setting that never passed through registration.
	validate func(value string) error
}

func (s Setting) decl() KeyDecl {
	return KeyDecl{Key: s.Key, Description: s.Description, Sensitivity: s.Sensitivity}
}

// Validate reports whether value parses under s's kind and falls
// within its bounds. A refusal is a *[KeyError] whose Reason names the
// bound or the accepted form the value failed. A float that is NaN or infinite is refused
// by name, since no comparison against a bound would catch it.
//
// Only a Setting returned by [Registry.Settings] carries a validator;
// any other refuses every value, naming s.Key as unregistered.
func (s Setting) Validate(value string) error {
	if s.validate == nil {
		return &KeyError{Key: s.Key, Reason: "not a registered setting"}
	}
	return s.validate(value)
}

// CorrelatedRule is a check over two or more settings that no single
// setting's bounds can express, such as one duration having to cover
// another. Check receives each of Keys' values in force, in string
// form and keyed by key, and returns an error naming every key it
// compares, or nil when the values agree. The error quotes each value
// it prints with %q, the form doctor matches to withhold a
// [Sensitive] setting's value.
type CorrelatedRule struct {
	Name  string
	Keys  []string
	Check func(values map[string]string) error
}

// buildValidator returns s's validator, panicking if s's kind has no
// bound, its bounds do not parse or are out of order, or it carries
// the bound of another kind.
func buildValidator(s Setting) func(string) error {
	if s.Kind != KindString && s.Kind != KindList && len(s.Values) > 0 {
		panic(fmt.Sprintf("%s: a %v setting carries allowed values, which only a KindString or KindList setting takes", s.Key, s.Kind))
	}
	switch s.Kind {
	case KindInt:
		return boundedValidator[int](s)
	case KindDuration:
		return boundedValidator[time.Duration](s)
	case KindFloat:
		return boundedValidator[float64](s)
	case KindString:
		return setValidator(s)
	case KindList:
		return listValidator(s)
	case KindBool:
		return boolValidator(s)
	default:
		panic(fmt.Sprintf("%s: setting kind %v has no bounds, want KindInt, KindDuration, KindFloat, KindString, KindList, or KindBool", s.Key, s.Kind))
	}
}

// closedSet returns a copy of s.Values and its names joined for a
// refusal, panicking when the set is empty or s carries a floor or
// ceiling, which no name compares against.
func closedSet(s Setting) (values []string, set string) {
	if len(s.Values) == 0 {
		panic(fmt.Sprintf("%s: %v setting declared with no allowed values", s.Key, s.Kind))
	}
	if s.Floor != "" || s.Ceiling != "" {
		panic(fmt.Sprintf("%s: %v setting declared with a floor or ceiling; its bound is Values", s.Key, s.Kind))
	}
	values = slices.Clone(s.Values)
	return values, strings.Join(values, ", ")
}

// setValidator returns a check that a value is one of s.Values.
func setValidator(s Setting) func(string) error {
	key := s.Key
	values, set := closedSet(s)
	return func(value string) error {
		if !slices.Contains(values, value) {
			return &KeyError{Key: key, Reason: fmt.Sprintf("value %q is not one of %s", value, set)}
		}
		return nil
	}
}

// listValidator returns a check that a value is a comma-joined list of
// names from s.Values, none twice, the empty string being the empty
// list. Beyond [closedSet]'s checks, it panics when a name in the set
// is empty, holds a comma, or appears twice.
func listValidator(s Setting) func(string) error {
	key := s.Key
	values, set := closedSet(s)
	for i, v := range values {
		switch {
		case v == "":
			panic(fmt.Sprintf("%s: KindList setting declares an empty allowed value", key))
		case strings.Contains(v, ","):
			panic(fmt.Sprintf("%s: allowed value %q holds a comma, which joins a list", key, v))
		case slices.Contains(values[:i], v):
			panic(fmt.Sprintf("%s: allowed value %q declared twice", key, v))
		}
	}
	return func(value string) error {
		if value == "" {
			return nil
		}
		names := strings.Split(value, ",")
		for i, name := range names {
			if !slices.Contains(values, name) {
				return &KeyError{Key: key, Reason: fmt.Sprintf("name %q is not one of %s", name, set)}
			}
			if slices.Contains(names[:i], name) {
				return &KeyError{Key: key, Reason: fmt.Sprintf("name %q is listed twice", name)}
			}
		}
		return nil
	}
}

// boolValidator returns a check that a value is "true" or "false",
// panicking when s carries a floor or ceiling, which no yes-or-no
// compares against.
func boolValidator(s Setting) func(string) error {
	if s.Floor != "" || s.Ceiling != "" {
		panic(fmt.Sprintf("%s: KindBool setting declared with a floor or ceiling", s.Key))
	}
	key := s.Key
	return func(value string) error {
		if _, err := parseBool(value); err != nil {
			return &KeyError{Key: key, Reason: fmt.Sprintf("invalid value %q, want true or false", value)}
		}
		return nil
	}
}

// boundedValidator parses s's bounds under s.Kind once and returns a
// check of a value against them. T is the type s.Kind parses to, and
// the value is parsed under the same kind, so a bound and a value
// compare as one type. Unlike a threshold's, a setting's range has no
// open side: a live write is always bounded on both.
func boundedValidator[T cmp.Ordered](s Setting) func(string) error {
	if s.Floor == "" {
		panic(fmt.Sprintf("%s: invalid floor %q", s.Key, s.Floor))
	}
	bounds := parseRange[T](s.Key, s.Kind, s.Floor, s.Ceiling)
	if !bounds.hasCeiling {
		panic(fmt.Sprintf("%s: invalid ceiling %q", s.Key, s.Ceiling))
	}

	return func(value string) error {
		if _, reason := bounds.check(s.Kind, value, s.Form); reason != "" {
			return &KeyError{Key: s.Key, Reason: reason}
		}
		return nil
	}
}
