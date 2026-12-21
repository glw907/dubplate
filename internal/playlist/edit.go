package playlist

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ErrIndex reports an index to remove that names no song the caller
// sees in the playlist.
var ErrIndex = errors.New("no song the member sees in the playlist is at that index")

// maxComment bounds a playlist's comment, in runes: a longer one is cut,
// never refused.
const maxComment = 1000

// Seen reports which of tracks the caller can see. Only the catalog
// knows that, so the caller of an edit supplies it, and the edit calls
// it inside its transaction with the songs the playlist holds there.
type Seen func(ctx context.Context, tracks []id.ID) (map[id.ID]bool, error)

// An Edit is one change to a playlist, applied whole or not at all.
// Name, Comment, and Public are the owner's to change: an editor's edit
// that sets one to a value other than the current one returns
// [ErrNotOwner], and the same value is no change. An empty Name, once
// cleaned, keeps the current name.
type Edit struct {
	Name, Comment *string
	Public        *bool
	// Remove holds indexes into the songs the caller sees, in stored
	// order, each read against that order before any change.
	Remove []int
	// Add holds songs appended after the last, in order. The caller
	// checks they can see each.
	Add []id.ID
}

// Update applies e to the playlist, its songs as the caller sees them
// through canSee, and moves its changed time. It returns [ErrNotFound]
// for a playlist the caller cannot see or a song to add they cannot see
// at the write, [ErrNotEditor] for one they may
// not change, [ErrNotOwner] for an editor's change to a field only the
// owner sets, and [ErrIndex] for an index out of range.
func (s *Service) Update(ctx context.Context, caller identity.UserID, playlist id.ID, e Edit, canSee Seen) error {
	err := s.edit(ctx, caller, playlist, e, e.Add, canSee, func(tracks []id.ID, visible []bool) ([]id.ID, error) {
		var shown []int
		for i, v := range visible {
			if v {
				shown = append(shown, i)
			}
		}
		gone := make(map[int]bool, len(e.Remove))
		for _, i := range e.Remove {
			if i < 0 || i >= len(shown) {
				return nil, ErrIndex
			}
			gone[shown[i]] = true
		}
		next := make([]id.ID, 0, len(tracks)+len(e.Add))
		for i, t := range tracks {
			if !gone[i] {
				next = append(next, t)
			}
		}
		return append(next, e.Add...), nil
	})
	if err != nil {
		return fmt.Errorf("update playlist %s: %w", playlist, err)
	}
	return nil
}

// Replace makes tracks the whole list of songs the caller sees in the
// playlist, and renames it to name when name is not empty once cleaned.
// A song the caller cannot see keeps its place: tracks fill the places
// of the songs the caller sees, in order, and any left over follow the
// last song. The caller checks they can see each of tracks. It returns
// the errors [Service.Update] does but [ErrIndex].
func (s *Service) Replace(ctx context.Context, caller identity.UserID, playlist id.ID, name string, tracks []id.ID, canSee Seen) error {
	err := s.edit(ctx, caller, playlist, Edit{Name: &name}, tracks, canSee, func(stored []id.ID, visible []bool) ([]id.ID, error) {
		next, k := make([]id.ID, 0, len(stored)+len(tracks)), 0
		for i, t := range stored {
			switch {
			case !visible[i]:
				next = append(next, t)
			case k < len(tracks):
				next = append(next, tracks[k])
				k++
			}
		}
		return append(next, tracks[k:]...), nil
	})
	if err != nil {
		return fmt.Errorf("replace playlist %s: %w", playlist, err)
	}
	return nil
}

// edit checks, inside one write, that the caller may make e and can see
// each of added, then sets e's fields and the songs songs returns. songs
// takes the stored tracks and, for each, whether the caller sees it. An
// edit that changes nothing writes nothing, so changed stays.
func (s *Service) edit(ctx context.Context, caller identity.UserID, playlist id.ID, e Edit, added []id.ID, canSee Seen,
	songs func(stored []id.ID, visible []bool) ([]id.ID, error)) error {
	return s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		h, err := headerOf(ctx, tx, caller, playlist)
		if err != nil {
			return err
		}
		if h.role == reader {
			return ErrNotEditor
		}
		next := h.apply(e)
		if h.role != owner && next != h {
			return ErrNotOwner
		}
		stored, err := storedTracks(ctx, tx, playlist)
		if err != nil {
			return err
		}
		known, err := canSee(ctx, slices.Concat(stored, added))
		if err != nil {
			return err
		}
		for _, t := range added {
			if !known[t] {
				return ErrNotFound
			}
		}
		visible := make([]bool, len(stored))
		for i, t := range stored {
			visible[i] = known[t]
		}
		tracks, err := songs(stored, visible)
		if err != nil {
			return err
		}
		same := slices.Equal(tracks, stored)
		if same && next == h {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE playlists SET name = ?, comment = ?, public = ?, changed_at = ? WHERE id = ?`,
			next.name, next.comment, next.public, s.cfg.Now().UnixMicro(), playlist); err != nil {
			return err
		}
		if same {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM playlist_entries WHERE playlist_id = ?`, playlist); err != nil {
			return err
		}
		return insertEntries(ctx, tx, playlist, tracks)
	})
}

func storedTracks(ctx context.Context, tx *store.Tx, playlist id.ID) ([]id.ID, error) {
	rows, err := tx.Query(ctx, `SELECT track_id FROM playlist_entries WHERE playlist_id = ? ORDER BY position`, playlist)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tracks []id.ID
	for rows.Next() {
		var t id.ID
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tracks = append(tracks, t)
	}
	return tracks, rows.Close()
}

// apply returns h with e's fields set.
func (h header) apply(e Edit) header {
	if e.Name != nil {
		if name := clean(*e.Name, maxName); name != "" {
			h.name = name
		}
	}
	if e.Comment != nil {
		h.comment = clean(*e.Comment, maxComment)
	}
	if e.Public != nil {
		h.public = *e.Public
	}
	return h
}
