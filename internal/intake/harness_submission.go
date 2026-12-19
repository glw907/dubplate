package intake

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// HarnessSubmission writes, in tx, the admitted album submission that a
// catalog album entered without an upload stands on, owned by owner in
// collection coll at time at, and returns its id.
//
// The row skips the gate on purpose: it carries no files, no album key,
// and no gate verdict, and it reserves no bytes. Its one caller is the
// OpenSubsonic harness's dubplate recorder
// (internal/harness/subsonic/record/dubplate), which enters a fixture
// library into a temporary store. A member's album is admitted only through
// the gate, so internal/archtest's TestOnlyTheHarnessWritesUngatedSubmissions
// fails any non-test reference outside internal/harness.
func HarnessSubmission(ctx context.Context, tx *store.Tx, coll id.ID, owner identity.UserID, at int64) (id.ID, error) {
	sub := id.New()
	if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
		source, declared_bytes, reserved_bytes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'bought', 1, 0, ?, ?)`,
		sub, owner, coll, string(gate.UnitAlbum), string(gate.ContainerFiles), stateAdmitted, at, at); err != nil {
		return id.ID{}, fmt.Errorf("write submission: %w", err)
	}
	return sub, nil
}
