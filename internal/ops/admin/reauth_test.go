package admin

import (
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/ops"
)

// TestRequireFresh proves the exported check passes a session signed in
// just now and refuses one signed in before the re-authentication
// window opened.
func TestRequireFresh(t *testing.T) {
	f := newFixture(t)
	if err := f.seam.RequireFresh(t.Context(), actor(alice, testNow)); err != nil {
		t.Errorf("a fresh session: %v, want nil", err)
	}
	err := f.seam.RequireFresh(t.Context(), actor(alice, testNow.Add(-1000*time.Hour)))
	wantCode(t, err, ops.CodeReauthenticationRequired, "")
}
