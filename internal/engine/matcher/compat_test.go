package matcher

import (
	"slices"
	"testing"
)

func TestCompatSelectsATableForEveryCombination(t *testing.T) {
	tests := []struct {
		name string
		c    Compat
		want []sdPattern
	}{
		{"on reproduces beets", Compat{RemixParenthetical: true}, beetsSDPatterns},
		{"remix fixed", Compat{RemixParenthetical: false}, sdPatternsNoBracketDiscount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.stringDistPatterns(); !slices.Equal(got, tt.want) {
				t.Errorf("stringDistPatterns() = %v, want %v", got, tt.want)
			}
		})
	}
}
