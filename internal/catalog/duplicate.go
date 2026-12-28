package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// AlbumHeld reports whether album submission sub's audio, or the
// release it matched, is already in its collection, or on its way there,
// reading in tx, the caller's transaction (record 0075). It is held when
// an album row of the collection carries sub's album key or its release
// id, or another submission of the collection in one of states does; for
// an upload bound for Unlisted music, the Library's albums and
// submissions count too. The album-key and release indexes decide again
// at admission.
func AlbumHeld(ctx context.Context, tx *store.Tx, sub id.ID, states ...string) (bool, error) {
	held, err := readHeld(ctx, tx, `EXISTS (SELECT 1 FROM albums a, home
			WHERE (a.album_key = home.album_key OR a.mb_release_id = home.mb_release_id)
			AND a.collection_id IN (SELECT id FROM shelves))
		OR EXISTS (SELECT 1 FROM submissions twin, home
			WHERE (twin.album_key = home.album_key OR twin.mb_release_id = home.mb_release_id) AND twin.id != home.id
			AND twin.state IN (STATES) AND twin.collection_id IN (SELECT id FROM shelves))`, []any{sub}, states)
	if err != nil {
		return false, fmt.Errorf("read whether the album is held: %w", err)
	}
	return held, nil
}

// readHeld runs a held read in tx: test, an SQL boolean over home,
// submission ?1 with its album key, release, collection, and route, and over
// shelves, the collections ?1 is read against, its own and, for an
// upload bound for Unlisted music, the Library. args bind test's
// numbered parameters, and states fill the list its STATES names.
func readHeld(ctx context.Context, tx *store.Tx, test string, args []any, states []string) (bool, error) {
	test, args = bindStates(test, args, states)
	var held bool
	err := tx.QueryRow(ctx, `WITH home AS (
			SELECT s.id, s.album_key, s.mb_release_id, s.collection_id, c.intake_route FROM submissions s
			JOIN collections c ON c.id = s.collection_id WHERE s.id = ?1),
		`+shelves+`
		SELECT `+test, args...).Scan(&held)
	return held, err
}

// shelves is the SQL of the collections an album bound for home's
// collection is read against. home is a query of one row, with that
// collection's id as collection_id and its intake_route.
const shelves = `shelves AS (
			SELECT collection_id AS id FROM home
			UNION SELECT c.id FROM collections c, home WHERE home.intake_route = 'unlisted' AND c.intake_route = 'default')`

// bindStates fills the list test's STATES names with states, and args
// with their values.
func bindStates(test string, args []any, states []string) (string, []any) {
	for _, st := range states {
		args = append(args, st)
	}
	return strings.Replace(test, "STATES", "NULL"+strings.Repeat(", ?", len(states)), 1), args
}

// TrackHeld reports whether the audio key audio, of a track of
// separate-tracks submission sub, is already in sub's collection, or on
// its way there, reading in tx, the caller's transaction (#266). It is
// held when a track row of the collection carries it, or a passing audio
// file of another submission of the collection in one of states does;
// for an upload bound for Unlisted music, the Library's tracks and
// submissions count too.
func TrackHeld(ctx context.Context, tx *store.Tx, sub id.ID, audio []byte, states ...string) (bool, error) {
	// CROSS JOIN keeps SQLite from reading every file ever uploaded: no
	// index covers submission_files.audio_key.
	held, err := readHeld(ctx, tx, `EXISTS (SELECT 1 FROM tracks t WHERE t.audio_key = ?2 AND t.collection_id IN (SELECT id FROM shelves))
		OR EXISTS (SELECT 1 FROM submissions twin CROSS JOIN submission_files f ON twin.id = f.submission_id
			WHERE f.audio_key = ?2 AND f.role = 'audio' AND f.verdict IS NULL AND twin.id != ?1
			AND twin.state IN (STATES) AND twin.collection_id IN (SELECT id FROM shelves))`, []any{sub, audio}, states)
	if err != nil {
		return false, fmt.Errorf("read whether the track is held: %w", err)
	}
	return held, nil
}

// ReleaseHeld reports whether collection already holds release, or an
// upload in one of states is on its way there with it, before any
// submission has matched that release. Album except is passed over; the
// zero id passes over none. For Unlisted music, the Library's albums and
// submissions count too, as they do in [AlbumHeld].
func ReleaseHeld(ctx context.Context, h *store.Handle, collection id.ID, release string, except id.ID, states ...string) (bool, error) {
	test, args := bindStates(`EXISTS (SELECT 1 FROM albums WHERE mb_release_id = ?2 AND id != ?3
			AND collection_id IN (SELECT id FROM shelves))
		OR EXISTS (SELECT 1 FROM submissions WHERE mb_release_id = ?2
			AND state IN (STATES) AND collection_id IN (SELECT id FROM shelves))`, []any{collection, release, except}, states)
	var held bool
	err := h.QueryRow(ctx, `WITH home AS (SELECT id AS collection_id, intake_route FROM collections WHERE id = ?1),
		`+shelves+`
		SELECT `+test, args...).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("read whether the release is held: %w", err)
	}
	return held, nil
}
