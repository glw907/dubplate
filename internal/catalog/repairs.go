package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A CoverCandidate is an admitted album that may take a cover repair.
type CoverCandidate struct {
	Album, Submission id.ID
	Release           string
	// CoverHash is the SHA-256 of the cover its files carry, nil for
	// none.
	CoverHash []byte
	// Refused is the cover the album's latest cover repair would have
	// written, when that repair closed refused, and nil otherwise.
	Refused []byte
}

// CoverCandidates lists the albums with no unfinished repair, the first
// admitted first. A separate track is none: its directory is shared, and
// it carries no cover.
func CoverCandidates(ctx context.Context, h *store.Handle) ([]CoverCandidate, error) {
	albums, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (CoverCandidate, error) {
		var c CoverCandidate
		return c, rows.Scan(&c.Album, &c.Submission, &c.Release, &c.CoverHash, &c.Refused)
	}, `SELECT a.id, a.submission_id, coalesce(a.mb_release_id, ''), a.cover_hash,
		(SELECT CASE r.state WHEN 'refused' THEN r.cover_hash END FROM album_repairs r
			WHERE r.album_id = a.id AND r.kind = 'cover' ORDER BY r.requested_at DESC, r.rowid DESC LIMIT 1)
		FROM albums a WHERE a.unit = 'album' AND NOT EXISTS (SELECT 1 FROM album_repairs r
			WHERE r.album_id = a.id AND r.state IN ('waiting', 'building', 'open'))
		ORDER BY a.rowid`)
	if err != nil {
		return nil, fmt.Errorf("list the albums a cover repair may take: %w", err)
	}
	return albums, nil
}

// QueueCoverRepair records in tx a waiting repair that gives album the
// cover hashing to cover. An album with an unfinished repair takes no
// other, and keeps the one it has.
func QueueCoverRepair(ctx context.Context, tx *store.Tx, album id.ID, cover []byte, at int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO album_repairs (id, album_id, kind, cover_hash, state, requested_at, at)
		SELECT ?1, ?2, 'cover', ?3, 'waiting', ?4, ?4 WHERE NOT EXISTS (SELECT 1 FROM album_repairs
			WHERE album_id = ?2 AND state IN ('waiting', 'building', 'open'))`, id.New(), album, cover, at)
	if err != nil {
		return fmt.Errorf("queue a cover repair: %w", err)
	}
	return nil
}

// A Repair is one repair's journal entry (record 0097) with the album it
// rebuilds, as the library holds it.
type Repair struct {
	ID, Album, Submission id.ID
	Release               string
	// Root is the collection's directory under the library, and Dir the
	// album's under Root.
	Root, Dir string
	// CoverHash is the SHA-256 of the cover the album's files carry, nil
	// for none.
	CoverHash []byte
	Tracks    []RepairTrack
}

// A RepairTrack is one track of the album a repair rebuilds: its file's
// path under the album's directory, and the SHA-256 its row records.
type RepairTrack struct {
	ID   id.ID
	Name string
	Hash []byte
}

// NextCoverRepair returns the oldest waiting cover repair, and false
// when none waits or while another repair is open, since the journal
// holds one open entry.
func NextCoverRepair(ctx context.Context, h *store.Handle) (Repair, bool, error) {
	var r Repair
	var root, dir []byte
	err := h.QueryRow(ctx, `SELECT r.id, a.id, a.submission_id, coalesce(a.mb_release_id, ''), c.root_path, a.rel_dir, a.cover_hash
		FROM album_repairs r JOIN albums a ON a.id = r.album_id JOIN collections c ON c.id = a.collection_id
		WHERE r.state = 'waiting' AND r.kind = 'cover' AND NOT EXISTS (SELECT 1 FROM album_repairs WHERE state = 'open')
		ORDER BY r.requested_at, r.rowid LIMIT 1`).
		Scan(&r.ID, &r.Album, &r.Submission, &r.Release, &root, &dir, &r.CoverHash)
	if errors.Is(err, sql.ErrNoRows) {
		return Repair{}, false, nil
	}
	if err != nil {
		return Repair{}, false, fmt.Errorf("read the next repair: %w", err)
	}
	r.Root, r.Dir = string(root), string(dir)
	r.Tracks, err = store.QueryAll(ctx, h, func(rows *sql.Rows) (RepairTrack, error) {
		var t RepairTrack
		var rel []byte
		err := rows.Scan(&t.ID, &rel, &t.Hash)
		t.Name = strings.TrimPrefix(string(rel), r.Dir+"/")
		return t, err
	}, `SELECT id, rel_path, file_hash FROM tracks WHERE album_id = ? ORDER BY rel_path`, r.Album)
	if err != nil {
		return Repair{}, false, fmt.Errorf("read the tracks of a repair: %w", err)
	}
	return r, true, nil
}

// StartCoverRepair marks waiting repair as building files files, with
// the cover hashing to cover, which may have changed since it was
// queued.
func StartCoverRepair(ctx context.Context, tx *store.Tx, repair id.ID, cover []byte, files int, at int64) error {
	return changeRepair(ctx, tx, repair, "start", `UPDATE album_repairs
		SET state = 'building', cover_hash = ?, files_total = ?, files_done = 0, at = ?
		WHERE id = ? AND state = 'waiting'`, cover, files, at, repair)
}

// CountRepairFile records that building repair has written one file more.
func CountRepairFile(ctx context.Context, tx *store.Tx, repair id.ID) error {
	return changeRepair(ctx, tx, repair, "count a file of", `UPDATE album_repairs SET files_done = files_done + 1
		WHERE id = ? AND state = 'building'`, repair)
}

// A RepairFile is one file of a repair's build as the journal records
// it. Its path under the build is bytes, since a member's file name may
// not be UTF-8, which a JSON string can't hold.
type RepairFile struct {
	Path []byte `json:"path"`
	Size int64  `json:"size"`
	Hash []byte `json:"hash"`
}

// OpenRepair records building repair as open, from here until its rename
// commits: the album's directory from and its place final, both under
// the collection's root, the build directory under staging, and every
// file the build holds.
func OpenRepair(ctx context.Context, tx *store.Tx, repair id.ID, from, build, final string, files []RepairFile, at int64) error {
	built, err := json.Marshal(files)
	if err != nil {
		return fmt.Errorf("write a repair's files: %w", err)
	}
	return changeRepair(ctx, tx, repair, "open", `UPDATE album_repairs
		SET state = 'open', from_dir = ?, build_dir = ?, final_dir = ?, built = ?, at = ?
		WHERE id = ? AND state = 'building'`, []byte(from), []byte(build), []byte(final), string(built), at, repair)
}

// CloseRepair ends unfinished repair in tx: done when the album was
// rebuilt, refused when it was left as it was.
func CloseRepair(ctx context.Context, tx *store.Tx, repair id.ID, done bool, at int64) error {
	st := "refused"
	if done {
		st = "done"
	}
	return changeRepair(ctx, tx, repair, "close", `UPDATE album_repairs SET state = ?, at = ?
		WHERE id = ? AND state IN ('waiting', 'building', 'open')`, st, at, repair)
}

// changeRepair runs one update of repair's row, which must meet it.
func changeRepair(ctx context.Context, tx *store.Tx, repair id.ID, what, query string, args ...any) error {
	if err := updateOne(ctx, tx, query, args...); err != nil {
		return fmt.Errorf("%s repair %s: %w", what, repair, err)
	}
	return nil
}

// updateOne runs an update that must change exactly one row.
func updateOne(ctx context.Context, tx *store.Tx, query string, args ...any) error {
	res, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("changed %d rows, want 1", n)
	}
	return nil
}
