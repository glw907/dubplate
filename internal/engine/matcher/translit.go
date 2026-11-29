package matcher

import "strings"

// transliterate reproduces `unidecode(s)`'s default errors="ignore"
// behavior (autotag/distance.py:9,55-56) through lookup: every rune maps
// to its ASCII approximation, and a rune with no mapping contributes
// nothing. A nil lookup panics, because a Tunables that skipped
// [Tunables.Validate] is a wiring defect, never a condition to degrade
// from.
func transliterate(lookup func(rune) (string, bool), s string) string {
	if lookup == nil {
		panic("matcher: Tunables.Transliterate is nil")
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		repl, _ := lookup(r)
		b.WriteString(repl)
	}
	return b.String()
}
