package config

import (
	"fmt"
	"strconv"
)

// Sensitivity is the class every registered key carries: whether a
// change to it needs care. The zero value is no class, so a declaration
// that forgets the field panics at registration rather than reading as
// not sensitive, on the precedent of ops.Privilege.
//
// On a store-homed [Setting] the sensitivity gates the live write. On a
// key only the environment sets, which changes only at a restart, it marks
// a path, an address, a credential, or a trust boundary. It never says
// whether a value is a secret.
type Sensitivity int

const (
	// NotSensitive marks a key whose change needs no particular care.
	NotSensitive Sensitivity = iota + 1
	// Sensitive marks a key whose change needs care.
	Sensitive
)

// String returns m's name as a report prints it, or "Sensitivity(N)"
// for a sensitivity no one named, the zero value included.
func (m Sensitivity) String() string {
	switch m {
	case NotSensitive:
		return "not sensitive"
	case Sensitive:
		return "sensitive"
	default:
		return fmt.Sprintf("Sensitivity(%d)", int(m))
	}
}

// KeyDecl declares one environment key with the description and
// sensitivity every registered key carries: an owned wall row, or a key
// an [IntegrationClass] or an [IdentitySource] names.
type KeyDecl struct {
	Key         string
	Description string
	Sensitivity Sensitivity
}

// KeyNames returns the names of keys in order.
func KeyNames(keys []KeyDecl) []string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.Key
	}
	return names
}

// ReservedClass is one named class of configuration the wall
// recognizes but does not yet accept: setting any of its Keys is a
// load error naming the class, distinct from an unrecognized key.
type ReservedClass struct {
	Name string
	Keys []string
}

// IntegrationClass is one named integration the wall accepts only when
// its Flag is set: an adopter-optional capability rather than an owned
// one. Setting any of its keys with the flag unset is a
// load error naming the flag, so a half-configured integration is
// refused rather than silently ignored.
//
// Load requires every Required key when the flag is set.
type IntegrationClass struct {
	Name     string
	Flag     KeyDecl
	Required []KeyDecl
}

// Enabled reports whether c's flag resolves true in environ. An unset
// or empty flag is off. A value strconv.ParseBool refuses is a
// *[KeyError] rather than off, because a typo silently disabling an
// integration is the failure this class exists to prevent.
func (c IntegrationClass) Enabled(environ []string) (bool, error) {
	v, ok := Lookup(environ, c.Flag.Key)
	if !ok {
		return false, nil
	}
	enabled, err := strconv.ParseBool(v)
	if err != nil {
		return false, &KeyError{Key: c.Flag.Key, Reason: fmt.Sprintf("invalid value %q, want a boolean", v)}
	}
	return enabled, nil
}

// IdentitySource is one way a deployment establishes who a request
// comes from. A deployment runs exactly one, named by the value of
// Selector, which is why the family selects over declarations rather
// than gating each on a boolean flag the way [IntegrationClass] does.
// The package that builds a source declares it, so this package names
// no source and no key of one.
//
// Required and Optional differ in what [Load] does with them, not in
// what the wall accepts: Load requires every Required key once the
// source is selected and reads every Optional key that is set, while
// an unselected source's keys are accepted and never read, so an
// adopter can keep a second source's configuration in place and switch
// between them by one value.
type IdentitySource struct {
	// Name is the value Selector carries to select this source, and
	// the name doctor prints for its row.
	Name string
	// Selector is the environment key whose value names the active
	// source. Every declared source names the same one. It is not
	// claimed as this family's key: the package declaring the first
	// source registers it as an owned wall row, which is what makes
	// Load require it.
	Selector string
	Required []KeyDecl
	Optional []KeyDecl
	// Validate reports what this source makes of its own
	// configuration: values carries its resolved Required and Optional
	// values by key, absent for any that resolved unset, and environ
	// is the same os.Environ() snapshot Load read. The snapshot is
	// what lets a hook validate a registered [Threshold], which
	// resolves at its point of use and never through Load.
	//
	// Load runs the hook whenever the source is selected, including
	// when a required key is unset, so a value rule and a missing row
	// are reported together rather than one pass at a time; a hook
	// therefore checks a value only when values carries it. Its error
	// joins Load's others. A nil Validate is a source with no value
	// rules of its own.
	Validate func(values map[string]string, environ []string) error
}

// Selected reports whether environ selects s, by comparing s.Name
// against the value of s.Selector. It is doctor's own derivation, on
// [IntegrationClass.Enabled]'s precedent.
func (s IdentitySource) Selected(environ []string) bool {
	v, _ := Lookup(environ, s.Selector)
	return v == s.Name
}
