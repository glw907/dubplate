package pictures

import "testing"

// TestFitSide proves a size keeps its shape and brings its longer side,
// across or down, to at most side, and never grows.
func TestFitSide(t *testing.T) {
	tests := []struct {
		name         string
		w, h, side   int
		wantW, wantH int
	}{
		{"landscape", 600, 400, 300, 300, 200},
		{"portrait", 400, 600, 300, 200, 300},
		{"square", 1500, 1500, 64, 64, 64},
		{"a sliver keeps a pixel", 1500, 2, 30, 30, 1},
		{"already within side", 200, 100, 300, 200, 100},
		{"no side", 600, 400, 0, 600, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, h := fitSide(tt.w, tt.h, tt.side)
			if w != tt.wantW || h != tt.wantH {
				t.Errorf("fitSide(%d, %d, %d) = %d x %d, want %d x %d", tt.w, tt.h, tt.side, w, h, tt.wantW, tt.wantH)
			}
		})
	}
}
