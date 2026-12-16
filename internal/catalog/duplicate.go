package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// AlbumHeld reports whether album submission sub's audio is already in
// its collection, or on its way there, reading in tx, the caller's
// transaction (record 0075). It is held when an album row of the
// collection carries sub's album key, or another submission of the
// collection in one of states does; for an upload bound for Unlisted
// music, the Library's albums and submissions count too. The album-key
// index decides again at admission.
func AlbumHeld(ctx context.Context, tx *store.Tx, sub id.ID, states ...string) (bool, error) {
	var held bool
	stateList := "NULL" + strings.Repeat(", ?", len(states))
	args := []any{sub}
	for _, st := range states {
		args = append(args, st)
	}
	// shelves are the collections sub's album key is read against: its
	// own, and the Library's for an upload bound for Unlisted music.
	err := tx.QueryRow(ctx, `WITH home AS (
			SELECT s.id, s.album_key, s.collection_id, c.intake_route FROM submissions s
			JOIN collections c ON c.id = s.collection_id WHERE s.id = ?1),
		shelves AS (
			SELECT collection_id AS id FROM home
			UNION SELECT c.id FROM collections c, home WHERE home.intake_route = 'unlisted' AND c.intake_route = 'default')
		SELECT EXISTS (SELECT 1 FROM albums a, home WHERE a.album_key = home.album_key
				AND a.collection_id IN (SELECT id FROM shelves))
			OR EXISTS (SELECT 1 FROM submissions twin, home WHERE twin.album_key = home.album_key AND twin.id != home.id
				AND twin.state IN (`+stateList+`) AND twin.collection_id IN (SELECT id FROM shelves))`,
		args...).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("read whether the album is held: %w", err)
	}
	return held, nil
}
