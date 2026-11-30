package grade

import "fmt"

// problemList collects every problem a validation finds, so that one
// error reports them all.
type problemList []error

func (ps *problemList) add(format string, args ...any) {
	*ps = append(*ps, fmt.Errorf(format, args...))
}

// field is one named value a validation requires.
type field struct{ name, value string }

// requireSet adds an "empty <name>" problem for each field with an empty
// value, after "<prefix>: " when prefix is set.
func (ps *problemList) requireSet(prefix string, fields ...field) {
	for _, f := range fields {
		switch {
		case f.value != "":
		case prefix == "":
			ps.add("empty %s", f.name)
		default:
			ps.add("%s: empty %s", prefix, f.name)
		}
	}
}

// label names the entry of kind at index i by key when key is set, and
// by its one-based position otherwise.
func label(kind string, i int, key string) string {
	if key != "" {
		return fmt.Sprintf("%s %q", kind, key)
	}
	return fmt.Sprintf("%s %d", kind, i+1)
}
