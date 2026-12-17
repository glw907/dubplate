package intake

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/catalog"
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
// An album whose key the collection already holds, as an album row or
// an accepted submission, is rejected, and so is an album bound for
// Unlisted music whose key the Library holds; the read is the catalog's.
// A separate track whose audio the collection, or for an upload bound
// for Unlisted music the Library, holds as a track row or a passing track
// of an accepted submission gets already_in_library, the others go on,
// and a submission left with no passing track is rejected; that read is
// the catalog's too. Other duplicates across collections are allowed.
func accept(ctx context.Context, tx *store.Tx, sub id.ID) (state, string, error) {
	var coll id.ID
	var unit gate.Unit
	if err := tx.QueryRow(ctx, `SELECT collection_id, verdict_unit FROM submissions WHERE id = ?`, sub).Scan(&coll, &unit); err != nil {
		return "", "", fmt.Errorf("read submission: %w", err)
	}
	duplicate := string(reject.AlreadyInLibrary)

	if unit == gate.UnitAlbum {
		held, err := catalog.AlbumHeld(ctx, tx, sub, string(stateAccepted))
		if err != nil {
			return "", "", err
		}
		if held {
			return stateRejected, duplicate, nil
		}
		return stateAccepted, "", nil
	}

	type passingFile struct {
		id    id.ID
		audio []byte
	}
	rows, err := tx.Query(ctx, `SELECT id, audio_key FROM submission_files WHERE submission_id = ? AND role = ? AND verdict IS NULL`,
		sub, roleAudio)
	if err != nil {
		return "", "", fmt.Errorf("read passing tracks: %w", err)
	}
	var files []passingFile
	for rows.Next() {
		var f passingFile
		if err := rows.Scan(&f.id, &f.audio); err != nil {
			_ = rows.Close()
			return "", "", fmt.Errorf("read a passing track: %w", err)
		}
		files = append(files, f)
	}
	if err := rows.Close(); err != nil {
		return "", "", fmt.Errorf("read passing tracks: %w", err)
	}
	passing := 0
	for _, f := range files {
		held, err := catalog.TrackHeld(ctx, tx, sub, f.audio, string(stateAccepted))
		if err != nil {
			return "", "", err
		}
		if !held {
			passing++
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = ? WHERE id = ?`, duplicate, f.id); err != nil {
			return "", "", fmt.Errorf("refuse a twin track: %w", err)
		}
	}
	if passing == 0 {
		return stateRejected, duplicate, nil
	}
	return stateAccepted, "", nil
}
