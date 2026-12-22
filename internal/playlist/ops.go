package playlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ErrNotMember reports an editor list that names someone who cannot be
// an editor of the playlist: an id no live member has, or the owner's.
var ErrNotMember = errors.New("an editor must be another member")

// Editable returns every playlist whose songs the caller may change, by
// name: the ones they own, and the ones that name them and whose owner
// is not removed.
func (s *Service) Editable(ctx context.Context, caller identity.UserID) ([]Playlist, error) {
	list, err := s.read(ctx, `(p.user_id = ? OR (u.tombstoned_at IS NULL AND EXISTS (SELECT 1 FROM playlist_collaborators pc
		WHERE pc.playlist_id = p.id AND pc.user_id = ?)))`, caller, caller)
	if err != nil {
		return nil, fmt.Errorf("list the playlists a member may edit: %w", err)
	}
	return list, nil
}

// Editors returns the members each of owner's playlists names. A
// playlist that names no one has no key.
func (s *Service) Editors(ctx context.Context, owner identity.UserID) (map[id.ID][]identity.UserID, error) {
	type grant struct {
		playlist id.ID
		editor   identity.UserID
	}
	grants, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (grant, error) {
		var g grant
		return g, rows.Scan(&g.playlist, &g.editor)
	}, `SELECT pc.playlist_id, pc.user_id FROM playlist_collaborators pc JOIN playlists p ON p.id = pc.playlist_id
		WHERE p.user_id = ?`, owner)
	if err != nil {
		return nil, fmt.Errorf("list playlist editors: %w", err)
	}
	editors := map[id.ID][]identity.UserID{}
	for _, g := range grants {
		editors[g.playlist] = append(editors[g.playlist], g.editor)
	}
	return editors, nil
}

// SetEditors makes editors the whole list of members the caller's
// playlist names, a repeated id counting once. It returns [ErrNotFound]
// for a playlist the caller cannot see, [ErrNotOwner] for one they can
// see but do not own, and [ErrNotMember] when any of editors is not
// another live member. A refusal changes nothing. The playlist's changed
// time stays: it is the version of what a music app shows, and an app
// shows no editors.
func (s *Service) SetEditors(ctx context.Context, caller identity.UserID, playlist id.ID, editors []identity.UserID) error {
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		h, err := headerOf(ctx, tx, caller, playlist)
		if err != nil {
			return err
		}
		if h.role != owner {
			return ErrNotOwner
		}
		if _, err := tx.Exec(ctx, `DELETE FROM playlist_collaborators WHERE playlist_id = ?`, playlist); err != nil {
			return err
		}
		now := s.cfg.Now().UnixMicro()
		for _, e := range editors {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND id != ? AND tombstoned_at IS NULL)`,
				e, caller).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotMember
			}
			if _, err := tx.Exec(ctx, `INSERT INTO playlist_collaborators (id, playlist_id, user_id, added_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (playlist_id, user_id) DO NOTHING`, id.New(), playlist, e, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set the editors of playlist %s: %w", playlist, err)
	}
	return nil
}

// Leave removes the caller from the members the playlist names. It
// returns [ErrNotFound] for a playlist the caller cannot see and
// [ErrNotEditor] for one that does not name them, their own included.
func (s *Service) Leave(ctx context.Context, caller identity.UserID, playlist id.ID) error {
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		h, err := headerOf(ctx, tx, caller, playlist)
		if err != nil {
			return err
		}
		if h.role != editor {
			return ErrNotEditor
		}
		_, err = tx.Exec(ctx, `DELETE FROM playlist_collaborators WHERE playlist_id = ? AND user_id = ?`, playlist, caller)
		return err
	})
	if err != nil {
		return fmt.Errorf("leave playlist %s: %w", playlist, err)
	}
	return nil
}

// EndGrants removes, inside tx, member from every playlist that names
// them. The roster calls it as it removes the member, so a re-add never
// revives a grant another member made (record 0091).
func EndGrants(ctx context.Context, tx *store.Tx, member identity.UserID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM playlist_collaborators WHERE user_id = ?`, member); err != nil {
		return fmt.Errorf("end the member's playlist grants: %w", err)
	}
	return nil
}
