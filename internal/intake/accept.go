package intake

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// accept refuses duplicates in submission sub's target collection as it
// moves to accepted, and returns the state it ends in with that event's
// reason. It reads and writes through the caller's transaction, the one
// that writes the move, so of two twins the second to commit is refused.
//
// An album whose key equals an accepted submission's is rejected, and so
// is an album bound for Unlisted music whose key the Library already
// holds. A separate track whose audio key equals a passing track of an
// accepted submission gets already_in_library, the others go on, and a
// submission left with no passing track is rejected. Other duplicates
// across collections are allowed.
func accept(ctx context.Context, tx *store.Tx, sub id.ID) (state, string, error) {
	var coll id.ID
	var unit gate.Unit
	if err := tx.QueryRow(ctx, `SELECT collection_id, verdict_unit FROM submissions WHERE id = ?`, sub).Scan(&coll, &unit); err != nil {
		return "", "", fmt.Errorf("read submission: %w", err)
	}
	duplicate := string(reject.AlreadyInLibrary)

	if unit == gate.UnitAlbum {
		var twins int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM submissions s
			JOIN collections home ON home.id = s.collection_id
			JOIN submissions twin ON twin.album_key = s.album_key
			JOIN collections shelf ON shelf.id = twin.collection_id
			WHERE s.id = ?1 AND twin.id != s.id AND twin.state = ?2
				AND (twin.collection_id = s.collection_id
					OR (home.intake_route = ?3 AND shelf.intake_route = ?4))`,
			sub, stateAccepted, string(routeUnlisted), string(routeDefault)).Scan(&twins)
		if err != nil {
			return "", "", fmt.Errorf("find a twin album: %w", err)
		}
		if twins > 0 {
			return stateRejected, duplicate, nil
		}
		return stateAccepted, "", nil
	}

	_, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = ?1
		WHERE submission_id = ?2 AND role = ?5 AND verdict IS NULL AND audio_key IN (
			SELECT f.audio_key FROM submission_files f JOIN submissions s ON s.id = f.submission_id
			WHERE s.collection_id = ?3 AND s.state = ?4 AND s.id != ?2 AND f.role = ?5 AND f.verdict IS NULL)`,
		duplicate, sub, coll, stateAccepted, roleAudio)
	if err != nil {
		return "", "", fmt.Errorf("refuse twin tracks: %w", err)
	}
	var passing int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM submission_files WHERE submission_id = ? AND role = ? AND verdict IS NULL`,
		sub, roleAudio).Scan(&passing); err != nil {
		return "", "", fmt.Errorf("count kept tracks: %w", err)
	}
	if passing == 0 {
		return stateRejected, duplicate, nil
	}
	return stateAccepted, "", nil
}
