package admin

import (
	"testing"

	"github.com/glw907/dubplate/internal/ops"
)

// TestRequireFresh proves the exported check passes a session signed in
// inside the re-authentication window and refuses one signed in before
// it opened.
func TestRequireFresh(t *testing.T) {
	f := newFixture(t)
	if err := f.seam.RequireFresh(t.Context(), actor(alice, fresh)); err != nil {
		t.Errorf("a fresh session: %v, want nil", err)
	}
	err := f.seam.RequireFresh(t.Context(), actor(alice, stale))
	wantCode(t, err, ops.CodeReauthenticationRequired, "")
}
