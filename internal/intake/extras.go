package intake

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The most an answer lists of the extras one album left behind, as paths
// and as the bytes they hold together. A member lists every upload at
// once, and a crafted ZIP can carry half a megabyte of names.
const (
	maxDroppedNames = 100
	maxDroppedBytes = 4096
)

// droppedExtra is the condition on submission_files f that picks an
// admitted album's dropped extras. Admission records a place for every
// extra it keeps, so one that passed the gate and has none was dropped.
const droppedExtra = `f.role = '` + string(roleExtra) + `' AND f.verdict IS NULL AND f.built_path IS NULL`

// An outcome is what admission made of one submission: what the library
// added for it, the first paths of the extras an album left behind, and
// how many it left in all.
type outcome struct {
	added        *ops.SubmissionAdded
	dropped      []string
	droppedCount int
}

// in returns the outcome a submission read in state st answers, which
// is empty for any but an admitted one. A caller reads the state before
// the outcome, and admission can land between the two.
func (o outcome) in(st state) outcome {
	if st != stateAdmitted {
		return outcome{}
	}
	return o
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

	type droppedCount struct {
		sub id.ID
		n   int
	}
	// The CROSS JOIN makes SQLite start from the submissions: left to
	// choose, it reads every member's file rows.
	counts, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (droppedCount, error) {
		var d droppedCount
		err := rows.Scan(&d.sub, &d.n)
		return d, err
	}, `SELECT s.id, count(*) FROM submissions s CROSS JOIN submission_files f ON f.submission_id = s.id
		WHERE `+where+` AND s.verdict_unit = 'album' AND `+droppedExtra+` GROUP BY s.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("count the extras admission dropped: %w", err)
	}
	for _, d := range counts {
		o := out[d.sub]
		o.droppedCount = d.n
		if o.dropped, err = s.droppedNames(ctx, d.sub); err != nil {
			return nil, fmt.Errorf("read the extras admission dropped: %w", err)
		}
		out[d.sub] = o
	}
	return out, nil
}

// droppedNames returns the first paths of the extras admission dropped
// from album sub, in order, up to the last one that keeps the list within
// maxDroppedNames and maxDroppedBytes. A path past maxDroppedBytes by
// itself is never read out of the database.
func (s *Service) droppedNames(ctx context.Context, sub id.ID) ([]string, error) {
	rows, err := s.subs.store.Query(ctx, `SELECT CASE WHEN length(f.rel_path) <= ? THEN f.rel_path END
		FROM submission_files f WHERE f.submission_id = ? AND `+droppedExtra+`
		ORDER BY f.rel_path LIMIT ?`, maxDroppedBytes, sub, maxDroppedNames)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var names []string
	size := 0
	for rows.Next() {
		var rel []byte
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		size += len(rel)
		if rel == nil || size > maxDroppedBytes {
			return names, nil
		}
		names = append(names, validUTF8(string(rel)))
	}
	return names, rows.Err()
}
