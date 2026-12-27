package intake

import (
	"context"
	"testing"
	"time"
)

// TestHoldReadsTheHoldWindow proves [Intake.Hold] answers the hold, and
// neither of the two windows read beside it, at each call.
func TestHoldReadsTheHoldWindow(t *testing.T) {
	hold := 25 * time.Hour
	in := &Intake{cfg: Config{Settings: Settings{windows: func(context.Context) (windows, error) {
		return windows{resume: time.Hour, hold: hold, stallAfter: 2 * time.Hour}, nil
	}}}}
	for _, want := range []time.Duration{25 * time.Hour, 168 * time.Hour} {
		hold = want
		if got, err := in.Hold(t.Context()); got != want || err != nil {
			t.Errorf("Hold = %v, %v, want %v", got, err, want)
		}
	}
}
