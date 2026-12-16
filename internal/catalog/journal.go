package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A Move is one admission's journal entry (record 0073): the build
// directory under staging that the admit transaction renames to the
// final directory under the collection's root.
type Move struct {
	ID, Submission, Collection id.ID
	BuildDir, FinalDir         string
}

// OpenMove records m as open in tx, at at. The journal holds at most one
// open entry, so a second refuses.
func OpenMove(ctx context.Context, tx *store.Tx, m Move, at int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO admission_moves (id, submission_id, collection_id, build_dir, final_dir, state, at)
		VALUES (?, ?, ?, ?, ?, 'open', ?)`, m.ID, m.Submission, m.Collection, []byte(m.BuildDir), []byte(m.FinalDir), at)
	if err != nil {
		return fmt.Errorf("open admission journal entry: %w", err)
	}
	return nil
}

// CloseMove ends open entry move in tx: done when the album entered the
// library, refused when it did not.
func CloseMove(ctx context.Context, tx *store.Tx, move id.ID, done bool) error {
	st := "refused"
	if done {
		st = "done"
	}
	res, err := tx.Exec(ctx, `UPDATE admission_moves SET state = ? WHERE id = ? AND state = 'open'`, st, move)
	if err != nil {
		return fmt.Errorf("close admission journal entry: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("close admission journal entry %s: %d open rows (%v)", move, n, err)
	}
	return nil
}

// OpenMoves returns the journal entries left open: none, or the one an
// admission that stopped between its plan and its commit left.
func OpenMoves(ctx context.Context, h *store.Handle) ([]Move, error) {
	moves, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Move, error) {
		var m Move
		var build, final []byte
		err := rows.Scan(&m.ID, &m.Submission, &m.Collection, &build, &final)
		m.BuildDir, m.FinalDir = string(build), string(final)
		return m, err
	}, `SELECT id, submission_id, collection_id, build_dir, final_dir FROM admission_moves WHERE state = 'open' ORDER BY at, id`)
	if err != nil {
		return nil, fmt.Errorf("read the admission journal: %w", err)
	}
	return moves, nil
}
