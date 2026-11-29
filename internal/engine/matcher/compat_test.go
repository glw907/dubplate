package matcher

import (
	"slices"
	"testing"
)

func TestApplySelectsATableForEveryCombination(t *testing.T) {
	tests := []struct {
		name string
		c    Compat
		want []SDPattern
	}{
		{"on reproduces beets", Compat{RemixParenthetical: true}, beetsSDPatterns},
		{"remix fixed", Compat{RemixParenthetical: false}, SDPatternsNoBracketDiscount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.c.Apply(DefaultTunables()).StringDistPatterns
			if !slices.Equal(got, tt.want) {
				t.Errorf("Apply().StringDistPatterns = %v, want %v", got, tt.want)
			}
		})
	}
}
