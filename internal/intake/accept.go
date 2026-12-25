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
// the catalog's too. A mark set against an accepted submission may clear
// later (releaseHeld). Other duplicates across collections are allowed.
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

	files, err := readKeyed(ctx, tx, `SELECT id, submission_id, audio_key FROM submission_files
		WHERE submission_id = ? AND role = ? AND verdict IS NULL`, sub, roleAudio)
	if err != nil {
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

// keyedFile is an audio file with the submission it belongs to and its
// audio key.
type keyedFile struct {
	id, sub id.ID
	audio   []byte
}

// readKeyed reads every row of query in tx, each a file's id, its
// submission's, and its audio key, and closes the rows so the caller may
// write.
func readKeyed(ctx context.Context, tx *store.Tx, query string, args ...any) ([]keyedFile, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var files []keyedFile
	for rows.Next() {
		var f keyedFile
		if err := rows.Scan(&f.id, &f.sub, &f.audio); err != nil {
			_ = rows.Close()
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Close()
}

// refusedForGood is the SQL test for a submission_files row whose verdict
// never changes. A track marked already_in_library is not one: its mark
// may clear while its submission is accepted, so staging keeps its bytes
// until the submission ends.
const refusedForGood = "(verdict IS NOT NULL AND verdict != '" + string(reject.AlreadyInLibrary) + "')"

// dropHeldTags clears the stored tags of each track submission ended
// leaves marked already_in_library, which nothing will admit, so a
// member's refused track leaves no text in the store.
func dropHeldTags(ctx context.Context, tx *store.Tx, ended id.ID) error {
	if _, err := tx.Exec(ctx, `UPDATE submission_files SET original_tags = NULL WHERE submission_id = ? AND verdict = ?`,
		ended, string(reject.AlreadyInLibrary)); err != nil {
		return fmt.Errorf("drop the held tracks' tags: %w", err)
	}
	return nil
}

// releaseHeld clears already_in_library from each track that was held
// against submission ended, once it has left accepted for good without
// being admitted. A track the catalog still finds held, in the library or
// by another accepted submission, keeps its mark. Submissions are taken in
// the order they were accepted, so of two waiting on one track the first
// gets it and the second is then held against the first.
//
// Only accepted submissions are touched. One that has ended has no staged
// bytes left, and its marks record what became of it. One with an open
// journal entry is passed over, because recovery reads its plan back from
// the files with no verdict.
func releaseHeld(ctx context.Context, tx *store.Tx, ended id.ID) error {
	// CROSS JOIN fixes SQLite's join order, submissions first: no index
	// covers a file's verdict or audio key, so the other way reads every
	// file ever uploaded.
	tracks, err := readKeyed(ctx, tx, `SELECT f.id, s.id, f.audio_key
		FROM submissions s CROSS JOIN submission_files f ON f.submission_id = s.id
		WHERE s.state = ?1 AND f.role = ?2 AND f.verdict = ?3
		AND f.audio_key IN (SELECT audio_key FROM submission_files WHERE submission_id = ?4 AND role = ?2)
		AND NOT EXISTS (SELECT 1 FROM admission_moves m WHERE m.submission_id = s.id AND m.state = 'open')
		ORDER BY s.updated_at, s.id, f.rel_path`,
		stateAccepted, roleAudio, string(reject.AlreadyInLibrary), ended)
	if err != nil {
		return fmt.Errorf("read held tracks: %w", err)
	}
	for _, t := range tracks {
		held, err := catalog.TrackHeld(ctx, tx, t.sub, t.audio, string(stateAccepted))
		if err != nil {
			return err
		}
		if held {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = NULL WHERE id = ?`, t.id); err != nil {
			return fmt.Errorf("clear a held track's mark: %w", err)
		}
	}
	return nil
}
