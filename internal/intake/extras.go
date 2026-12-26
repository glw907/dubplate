package intake

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// An outcome is what admission made of one submission: what the library
// added for it, and the paths of the extras an album left behind.
type outcome struct {
	added   *ops.SubmissionAdded
	dropped []string
}

// in returns the outcome a submission read in state st answers, which
// only an admitted one has. A caller reads the state before the outcome,
// and admission can land between the two.
func (o outcome) in(st state) (*ops.SubmissionAdded, []string) {
	if st != stateAdmitted {
		return nil, nil
	}
	return o.added, o.dropped
}

// outcomes reads the outcome of each admitted submission that where, a
// condition over submissions s, picks with args. Its caller reads each
// through in.
func (s *Service) outcomes(ctx context.Context, where string, args ...any) (map[id.ID]outcome, error) {
	where += ` AND s.state = '` + string(stateAdmitted) + `'`
	type addedRow struct {
		sub id.ID
		ops.SubmissionAdded
	}
	// Separate tracks have an album row for each song, all admitted at
	// once. SQLite takes the other columns from the row min() picked.
	added, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (addedRow, error) {
		var a addedRow
		var album id.ID
		var whole bool
		var at int64
		err := rows.Scan(&a.sub, &album, &whole, &at, &a.Library.CollectionID, &a.Library.Name)
		a.AddedAt = store.TimeFromMicros(at)
		if whole {
			a.AlbumID = &album
		}
		return a, err
	}, `SELECT s.id, a.id, a.unit = 'album', min(a.admitted_at), c.id, c.name
		FROM submissions s JOIN albums a ON a.submission_id = s.id JOIN collections c ON c.id = a.collection_id
		WHERE `+where+` GROUP BY s.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read what the library added: %w", err)
	}
	out := make(map[id.ID]outcome, len(added))
	for i := range added {
		out[added[i].sub] = outcome{added: &added[i].SubmissionAdded}
	}

	type droppedRow struct {
		sub  id.ID
		path string
	}
	// Admission records a place for every extra it keeps, so one that
	// passed the gate and has none was dropped. The CROSS JOIN makes
	// SQLite start from the submissions: left to choose, it reads every
	// member's file rows.
	dropped, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (droppedRow, error) {
		var d droppedRow
		var rel []byte
		err := rows.Scan(&d.sub, &rel)
		d.path = validUTF8(string(rel))
		return d, err
	}, `SELECT s.id, f.rel_path FROM submissions s CROSS JOIN submission_files f ON f.submission_id = s.id
		WHERE `+where+` AND s.verdict_unit = 'album' AND f.role = '`+string(roleExtra)+`'
			AND f.verdict IS NULL AND f.built_path IS NULL
		ORDER BY s.id, f.rel_path`, args...)
	if err != nil {
		return nil, fmt.Errorf("read the extras admission dropped: %w", err)
	}
	for _, d := range dropped {
		o := out[d.sub]
		o.dropped = append(o.dropped, d.path)
		out[d.sub] = o
	}
	return out, nil
}
