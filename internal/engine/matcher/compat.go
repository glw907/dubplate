package matcher

// Compat selects, per ledgered defect class, whether the matcher
// reproduces pinned beets' defect or the adjudicated corrected
// behavior. A true field means "reproduce beets". A defect gets a
// field only when the matcher can express its fix.
type Compat struct {
	// RemixParenthetical reproduces bug-remix-parenthetical: the two
	// 0.3-weight bracket discounts.
	RemixParenthetical bool
}

// FullCompat returns the selection that reproduces every ledgered beets
// defect.
func FullCompat() Compat {
	return Compat{RemixParenthetical: true}
}

// DefaultCompat returns the selection the adjudicated dispositions
// imply: every defect judged wrong is corrected.
func DefaultCompat() Compat {
	return Compat{
		RemixParenthetical: false, // bug-remix-parenthetical: oracle-wrong
	}
}

// stringDistPatterns returns the pattern table StringDist runs under c.
func (c Compat) stringDistPatterns() []sdPattern {
	if c.RemixParenthetical {
		return beetsSDPatterns
	}
	return sdPatternsNoBracketDiscount
}
