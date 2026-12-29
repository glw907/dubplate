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
		VALUES (?, ?, 'cover', ?, 'waiting', ?, ?)
		ON CONFLICT (album_id) WHERE state IN ('waiting', 'building', 'open') DO NOTHING`, id.New(), album, cover, at, at)
	if err != nil {
		return fmt.Errorf("queue a cover repair: %w", err)
	}
	return nil
}

// A Repair is one repair's journal entry (record 0097) with the album it
// rebuilds, as the library holds it.
type Repair struct {
	ID, Album, Submission id.ID
	Artist, Title         string
	// Release is the MusicBrainz release the album has once the repair is
	// done, empty for none.
	Release string
	// Candidate is the release a release repair applies, as the JSON the
	// repair was queued with, and empty for any other repair.
	Candidate string
	// RequestedAt is when the repair was queued, in Unix microseconds.
	RequestedAt int64
	// DiscTotal and Level are the album's own, which a new release leaves
	// as they are where it names none.
	DiscTotal int
	Level     Level
	// Root is the directory of the album's collection under the library,
	// and Dir the album's under Root.
	Root, Dir string
	// Moves is set for a move to another collection. Collection is the one
	// the album belongs to once the repair is done, and FinalRoot its
	// directory under the library: for any other repair, the album's own.
	Moves      bool
	Collection id.ID
	FinalRoot  string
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
	// Disc, Number, and Level are the row's position and loudness.
	Disc, Number int
	Level        Level
}

// NextRepair returns the oldest waiting repair that is none of except,
// and false when none waits or while another repair is open, since the
// journal holds one open entry.
func NextRepair(ctx context.Context, h *store.Handle, except ...id.ID) (Repair, bool, error) {
	args := make([]any, len(except))
	for i, repair := range except {
		args[i] = repair
	}
	r, ok, err := findRepair(ctx, h, `r.state = 'waiting' AND r.kind IN ('cover', 'move', 'release')
		AND r.id NOT IN (`+strings.TrimPrefix(strings.Repeat(", ?", len(except)), ", ")+`)
		AND NOT EXISTS (SELECT 1 FROM album_repairs WHERE state = 'open')`, args...)
	if err != nil {
		return Repair{}, false, fmt.Errorf("read the next repair: %w", err)
	}
	return r.Repair, ok, nil
}

// repairTracks lists the tracks of album, whose directory is dir.
func repairTracks(ctx context.Context, h *store.Handle, album id.ID, dir string) ([]RepairTrack, error) {
	tracks, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (RepairTrack, error) {
		var t RepairTrack
		var rel []byte
		err := rows.Scan(&t.ID, &rel, &t.Hash, &t.Disc, &t.Number, &t.Level.Loudness, &t.Level.TruePeak)
		t.Name = strings.TrimPrefix(string(rel), dir+"/")
		return t, err
	}, `SELECT id, rel_path, file_hash, disc, track, loudness, true_peak FROM tracks WHERE album_id = ? ORDER BY rel_path`, album)
	if err != nil {
		return nil, fmt.Errorf("list its tracks: %w", err)
	}
	return tracks, nil
}

// An UnfinishedRepair is the open journal entry: a repair whose build was
// whole, cut short before its write committed. Its Dir is the album's
// directory when the entry opened.
type UnfinishedRepair struct {
	Repair
	// Final is the build's place under FinalRoot, which may be the album's
	// directory.
	Final string
	// Files is every file the build holds.
	Files []RepairFile
	// BuiltCover is the SHA-256 of the cover.jpg the library wrote among
	// them, nil when it wrote none.
	BuiltCover []byte
}

// FindOpenRepair returns the open repair, and false when none is open.
func FindOpenRepair(ctx context.Context, h *store.Handle) (UnfinishedRepair, bool, error) {
	r, ok, err := findRepair(ctx, h, `r.state = 'open'`)
	if err != nil {
		return UnfinishedRepair{}, false, fmt.Errorf("read the open repair: %w", err)
	}
	return r, ok, nil
}

// findRepair returns the oldest repair that where selects, and false for
// none. Only an open one has a journal, so any other has its album's
// directory as Dir and neither a Final nor Files.
func findRepair(ctx context.Context, h *store.Handle, where string, args ...any) (UnfinishedRepair, bool, error) {
	var r UnfinishedRepair
	var root, dir, finalRoot, final, files []byte
	err := h.QueryRow(ctx, `SELECT r.id, a.id, a.submission_id, a.artist, a.title,
			CASE r.kind WHEN 'release' THEN json_extract(r.release_candidate, '$.release_id') ELSE coalesce(a.mb_release_id, '') END,
			coalesce(r.release_candidate, ''), r.requested_at, a.disc_total, a.loudness, a.true_peak, c.root_path, a.cover_hash,
			coalesce(r.from_dir, a.rel_dir), r.kind = 'move', t.id, t.root_path, r.final_dir, r.built, r.cover_hash
		FROM album_repairs r JOIN albums a ON a.id = r.album_id JOIN collections c ON c.id = a.collection_id
			JOIN collections t ON t.id = coalesce(r.to_collection_id, a.collection_id)
		WHERE `+where+` ORDER BY r.requested_at, r.rowid LIMIT 1`, args...).
		Scan(&r.ID, &r.Album, &r.Submission, &r.Artist, &r.Title, &r.Release,
			&r.Candidate, &r.RequestedAt, &r.DiscTotal, &r.Level.Loudness, &r.Level.TruePeak, &root, &r.CoverHash,
			&dir, &r.Moves, &r.Collection, &finalRoot, &final, &files, &r.BuiltCover)
	if errors.Is(err, sql.ErrNoRows) {
		return UnfinishedRepair{}, false, nil
	}
	if err != nil {
		return UnfinishedRepair{}, false, err
	}
	r.Root, r.Dir, r.FinalRoot, r.Final = string(root), string(dir), string(finalRoot), string(final)
	if files != nil {
		if err := json.Unmarshal(files, &r.Files); err != nil {
			return UnfinishedRepair{}, false, fmt.Errorf("the files of %s: %w", r.ID, err)
		}
	}
	if r.Tracks, err = repairTracks(ctx, h, r.Album, r.Dir); err != nil {
		return UnfinishedRepair{}, false, err
	}
	return r, true, nil
}

// BuildingRepairs lists the repairs whose build has started and is not
// whole.
func BuildingRepairs(ctx context.Context, h *store.Handle) ([]id.ID, error) {
	repairs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (id.ID, error) {
		var repair id.ID
		return repair, rows.Scan(&repair)
	}, `SELECT id FROM album_repairs WHERE state = 'building'`)
	if err != nil {
		return nil, fmt.Errorf("list the building repairs: %w", err)
	}
	return repairs, nil
}

// RequeueRepair returns building or open repair to waiting in tx, with
// nothing of its build on record. It keeps its place in the queue.
func RequeueRepair(ctx context.Context, tx *store.Tx, repair id.ID, at int64) error {
	return changeRepair(ctx, tx, repair, "requeue", `UPDATE album_repairs
		SET state = 'waiting', from_dir = NULL, build_dir = NULL, final_dir = NULL, built = NULL,
			files_total = 0, files_done = 0, at = ?
		WHERE id = ? AND state IN ('building', 'open')`, at, repair)
}

// RenumberRepair gives waiting repair the id to in tx. It keeps its place
// in the queue.
func RenumberRepair(ctx context.Context, tx *store.Tx, repair, to id.ID) error {
	return changeRepair(ctx, tx, repair, "renumber",
		`UPDATE album_repairs SET id = ? WHERE id = ? AND state = 'waiting'`, to, repair)
}

// RepairClosed reports whether repair ended, done or refused. One the
// journal doesn't hold has not.
func RepairClosed(ctx context.Context, h *store.Handle, repair id.ID) (bool, error) {
	var closed bool
	err := h.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM album_repairs
		WHERE id = ? AND state IN ('done', 'refused'))`, repair).Scan(&closed)
	if err != nil {
		return false, fmt.Errorf("read the state of repair %s: %w", repair, err)
	}
	return closed, nil
}

// MoveAlbum records in tx that album belongs to collection coll, at dir
// under its root. The caller then runs RetagTrack for each of its
// tracks: a track names its album's collection, so until the last one
// follows, tx holds rows whose keys don't match and can't commit.
func MoveAlbum(ctx context.Context, tx *store.Tx, album, coll id.ID, dir string) error {
	if _, err := tx.Exec(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return fmt.Errorf("defer the key checks of a move: %w", err)
	}
	if err := updateOne(ctx, tx, `UPDATE albums SET collection_id = ?, rel_dir = ? WHERE id = ?`, coll, []byte(dir), album); err != nil {
		return fmt.Errorf("move album %s: %w", album, err)
	}
	return nil
}

// DirHeld reports whether an album other than album lies at dir, or
// under it, in collection coll.
func DirHeld(ctx context.Context, h *store.Handle, coll, album id.ID, dir string) (bool, error) {
	under := []byte(dir + "/")
	var held bool
	err := h.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM albums
		WHERE collection_id = ? AND id != ? AND (rel_dir = ? OR CAST(substr(rel_dir, 1, ?) AS BLOB) = ?))`,
		coll, album, []byte(dir), len(under), under).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("look for an album at %s: %w", dir, err)
	}
	return held, nil
}

// StartRepair marks waiting repair as building files files, with the
// cover hashing to cover, which may have changed since it was queued. A
// move writes no cover, and its cover is nil.
func StartRepair(ctx context.Context, tx *store.Tx, repair id.ID, cover []byte, files int, at int64) error {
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
// commits: the album's directory from under its collection's root, its
// place final under the root of the collection it ends in, the build
// directory under staging, and every file the build holds.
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
