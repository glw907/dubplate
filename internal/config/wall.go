package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/identity"
)

// Lookup returns key's value in environ (os.Environ() form) and
// reports whether it is set, by the wall's own rule: a later entry
// wins over an earlier one for the same key, and an empty value is
// unset.
func Lookup(environ []string, key string) (string, bool) {
	var value string
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			value = v
		}
	}
	return value, value != ""
}

// wall indexes one environment snapshot and accumulates load errors.
// Its get reads env by [Lookup]'s rule; the map exists because
// rejectNamespace walks every name in it.
type wall struct {
	environ []string
	env     map[string]string
	errs    []error
	// missing records the names require has already flagged, so a name
	// required twice is reported once. The identity selector is the
	// case: it is an owned wall row and the source family's selector
	// both, and an adopter who left it unset should read one line.
	missing map[string]bool
}

// newWall indexes environ (os.Environ() form) into a wall, later
// entries winning over earlier ones for the same name.
func newWall(environ []string) *wall {
	env := make(map[string]string, len(environ))
	for _, kv := range environ {
		name, value, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		env[name] = value
	}
	return &wall{environ: environ, env: env, missing: make(map[string]bool)}
}

// get returns name's value, treating an empty value as unset.
func (w *wall) get(name string) (string, bool) {
	v, ok := w.env[name]
	if !ok || v == "" {
		return "", false
	}
	return v, true
}

// require returns name's value, recording [ErrMissing] against name
// when it is unset.
func (w *wall) require(name string) string {
	v, ok := w.get(name)
	if !ok && !w.missing[name] {
		w.missing[name] = true
		w.errs = append(w.errs, &KeyError{Key: name, Reason: ErrMissing.Error(), Err: ErrMissing})
	}
	return v
}

// requireAddress is [wall.require] for DUBPLATE_ADMIN_EMAIL. It
// normalizes the value through [identity.NormalizeAddress], the form
// the roster keys members by, and records a refusal against name when
// the value is set but is not a login address.
func (w *wall) requireAddress(name string) string {
	v := w.require(name)
	if v == "" {
		return ""
	}
	addr, err := identity.NormalizeAddress(v)
	if err != nil {
		w.errs = append(w.errs, &KeyError{Key: name, Reason: fmt.Sprintf("invalid email address %q", v), Err: err})
		return ""
	}
	return addr
}

// siteNameMaxBytes bounds DUBPLATE_SITE_NAME: room for any group's
// name, and short enough for a page title and a mail subject.
const siteNameMaxBytes = 100

// requireSiteName is [wall.require] for DUBPLATE_SITE_NAME, which
// every served document and page title carries: it records an error
// against name when the value is over siteNameMaxBytes, is not valid
// UTF-8, or holds a C0, DEL, or C1 control character or a
// bidirectional embedding, override, or isolate, any of which could
// hide or reorder the text around it. The error never echoes the
// value.
func (w *wall) requireSiteName(name string) string {
	v := w.require(name)
	var problem string
	switch {
	case v == "":
		return ""
	case len(v) > siteNameMaxBytes:
		problem = fmt.Sprintf("is over %d bytes", siteNameMaxBytes)
	case !utf8.ValidString(v):
		problem = "is not valid UTF-8"
	case strings.ContainsFunc(v, unicode.IsControl):
		problem = "holds a control character"
	case strings.ContainsFunc(v, isBidiControl):
		problem = "holds a bidirectional override"
	default:
		return v
	}
	w.errs = append(w.errs, &KeyError{Key: name, Reason: "the site name " + problem})
	return ""
}

// isBidiControl reports whether r is a bidirectional embedding or
// override (U+202A to U+202E) or isolate (U+2066 to U+2069).
func isBidiControl(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// rejectNamespace walks every DUBPLATE_*-prefixed name present in the
// wall's environment and records an error for any that is not a row reg
// owns: a reserved name errors naming its class, a superseded
// name errors naming its replacement, and anything else errors as
// unknown. Owned rows are validated by their own require calls, not
// here, so a valid owned value is never flagged. Names are walked in
// sorted order so the joined refusal reads the same on every run.
func (w *wall) rejectNamespace(reg *Registry) {
	for _, name := range slices.Sorted(maps.Keys(w.env)) {
		if !strings.HasPrefix(name, "DUBPLATE_") {
			continue
		}
		if _, ok := w.get(name); !ok {
			continue // set but empty reads as unset
		}
		family, _ := reg.familyOf(name)
		switch family {
		case familyOwnedWall, familyIdentitySource, familyThresholds, familySettings:
			// Each is read and refused where it is used.
		case familyIntegration:
			class, _ := reg.integrationClassOf(name)
			// Load reports an unparseable flag itself.
			if name == class.Flag.Key {
				continue
			}
			if enabled, err := class.Enabled(w.environ); err == nil && !enabled {
				w.errs = append(w.errs, &KeyError{Key: name, Reason: fmt.Sprintf("set without %s, the %s integration's enable flag", class.Flag.Key, class.Name)})
			}
		case familyReserved:
			class, _ := reg.reservedClassOf(name)
			w.errs = append(w.errs, &KeyError{Key: name, Reason: fmt.Sprintf("reserved for %s", class.Name)})
		case familySuperseded:
			w.errs = append(w.errs, &KeyError{Key: name, Reason: reg.superseded[name]})
		default:
			w.errs = append(w.errs, &KeyError{Key: name, Reason: "unknown configuration key"})
		}
	}
}

// resolveIdentitySource requires the selector the declared sources
// share, resolves the selected source's keys, and runs that source's
// validation hook, recording every failure on w. It returns the
// selected source's name and its resolved values, both zero when the
// selector is unset or names no declared source.
func (w *wall) resolveIdentitySource(sources []IdentitySource, environ []string) (string, map[string]string) {
	selector := sources[0].Selector
	name := w.require(selector)
	if name == "" {
		return "", nil
	}

	i := slices.IndexFunc(sources, func(s IdentitySource) bool { return s.Name == name })
	if i < 0 {
		declared := make([]string, len(sources))
		for j, s := range sources {
			declared[j] = s.Name
		}
		w.errs = append(w.errs, &KeyError{Key: selector, Reason: fmt.Sprintf("unknown identity source %q, want one of %s", name, strings.Join(declared, ", "))})
		return "", nil
	}

	src := sources[i]
	values := make(map[string]string, len(src.Required)+len(src.Optional))
	for _, decl := range src.Required {
		if v := w.require(decl.Key); v != "" {
			values[decl.Key] = v
		}
	}
	for _, decl := range src.Optional {
		if v, ok := w.get(decl.Key); ok {
			values[decl.Key] = v
		}
	}
	if src.Validate != nil {
		if err := src.Validate(values, environ); err != nil {
			w.errs = append(w.errs, err)
		}
	}
	return src.Name, values
}
