package intake

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"path/filepath"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// An AcceptedAlbum is an album submission in state accepted or
// admitted, with the kept files a cover can come from: under staging
// while it waits, and in the library once admitted.
type AcceptedAlbum struct {
	Submission id.ID
	// Uploader is the member who brought the submission in, and the zero
	// id for a folder-admit run's, which no member brought in: its
	// picture rows carry none, so only an admin changes them (record
	// 0074).
	Uploader identity.UserID
	// ReleaseID is the MusicBrainz release the album has: the one it
	// matched, or one an admin gave it since. It is empty for an album
	// with none.
	ReleaseID string
	// Barcode and DiscogsIDs are that release's barcode and Discogs
	// release ids, as they were stored with it, and empty when none were.
	// They are MusicBrainz's text.
	Barcode    string
	DiscogsIDs []string
	// Extras are the kept extra files, in rel_path order.
	Extras []StagedFile
	// Audio is the staged path of the first kept audio file in rel_path
	// order, or empty when none is kept.
	Audio string
}

// A StagedFile is one kept file of a submission: the path the member
// gave it and where it sits under staging.
type StagedFile struct {
	Name string
	Path string
}

// uploaderColumn reads a submission s's uploader as Uploader holds it:
// the zero id for a folder-admit run's row.
const uploaderColumn = `CASE WHEN s.job_id IS NULL THEN s.user_id ELSE zeroblob(16) END`

// acceptedOrder orders a query's submissions s by the instant each
// reached accepted, so every reader agrees on which upload came first
// (record 0066). It takes stateAccepted as its one argument.
const acceptedOrder = `ORDER BY (SELECT min(e.at) FROM submission_events e WHERE e.submission_id = s.id AND e.kind = ?), s.id`

// releaseColumns reads the release a submission s's album has and the
// stored match that describes it, each empty for none, from a query that
// also holds changedRelease: the release its last finished change of
// release gave it, or else the one the upload matched.
const releaseColumns = `coalesce(json_extract(d.release_candidate, '$.release_id'), s.mb_release_id, ''),
	coalesce(d.release_candidate, s.match_candidate, '')`

// changedRelease joins to each submission s the last finished change of
// its album's release, as d. The bare release_candidate is the one of the
// row that holds the maximum.
const changedRelease = ` LEFT JOIN (SELECT a.submission_id, r.release_candidate, max(r.requested_at)
		FROM album_repairs r JOIN albums a ON a.id = r.album_id
		WHERE r.kind = 'release' AND r.state = 'done' GROUP BY a.submission_id) d ON d.submission_id = s.id `

// AcceptedAlbums returns each accepted or admitted album submission h
// holds, in the order the albums reached accepted, with its files' paths
// under staging, or in the library for one admitted. want sees each
// album's submission and release id first, and an album it refuses is left
// out before its files are read.
func AcceptedAlbums(ctx context.Context, h *store.Handle, staging string, want func(sub id.ID, releaseID string) bool) ([]AcceptedAlbum, error) {
	return albumsWith(ctx, h, staging, want, `SELECT s.id, `+uploaderColumn+`, s.container, `+releaseColumns+`
		FROM submissions s`+changedRelease+`
		WHERE s.state IN (?, ?) AND s.verdict_unit = ? `+acceptedOrder,
		stateAccepted, stateAdmitted, gate.UnitAlbum, stateAccepted)
}

// ReleaseRepairAlbums returns each album h holds that waits for another
// release, under that release, in the order the admins asked. Once the
// repair is done, [AcceptedAlbums] lists the album under it. Their files
// are the library's, and want works as it does there.
func ReleaseRepairAlbums(ctx context.Context, h *store.Handle, staging string, want func(sub id.ID, releaseID string) bool) ([]AcceptedAlbum, error) {
	return albumsWith(ctx, h, staging, want, `SELECT s.id, `+uploaderColumn+`, s.container,
			json_extract(r.release_candidate, '$.release_id'), r.release_candidate
		FROM album_repairs r JOIN albums a ON a.id = r.album_id JOIN submissions s ON s.id = a.submission_id
		WHERE r.kind = 'release' AND r.state IN ('waiting', 'building', 'open')
		ORDER BY r.requested_at, r.rowid`)
}

// albumsWith returns the albums want takes of those query selects, each
// row a submission, its uploader, the upload's container, a release id,
// and the stored match the release's other ids are read from.
func albumsWith(ctx context.Context, h *store.Handle, staging string, want func(sub id.ID, releaseID string) bool,
	query string, args ...any) ([]AcceptedAlbum, error) {
	type row struct {
		album     AcceptedAlbum
		container gate.Container
		candidate string
	}
	rows, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.album.Submission, &r.album.Uploader, &r.container, &r.album.ReleaseID, &r.candidate)
	}, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read accepted albums: %w", err)
	}
	var albums []AcceptedAlbum
	for _, r := range rows {
		if !want(r.album.Submission, r.album.ReleaseID) {
			continue
		}
		if r.album.ReleaseID != "" {
			r.album.Barcode, r.album.DiscogsIDs = releaseIDsIn(r.candidate)
		}
		a, err := withFiles(ctx, h, staging, r.album, r.container)
		if err != nil {
			return nil, err
		}
		albums = append(albums, a)
	}
	return albums, nil
}

// withFiles fills a's extras and first audio file from its kept files:
// where admission built each one, once it has, and otherwise where it is
// staged, as a tus upload or a member of its extracted archive.
func withFiles(ctx context.Context, h *store.Handle, staging string, a AcceptedAlbum, container gate.Container) (AcceptedAlbum, error) {
	type file struct {
		id    id.ID
		rel   []byte
		role  role
		built []byte
	}
	files, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (file, error) {
		var f file
		return f, rows.Scan(&f.id, &f.rel, &f.role, &f.built)
	}, `SELECT id, rel_path, role, built_path FROM submission_files
		WHERE submission_id = ? AND role IN (?, ?) AND verdict IS NULL ORDER BY rel_path`,
		a.Submission, roleAudio, roleExtra)
	if err != nil {
		return a, fmt.Errorf("read files of accepted album %s: %w", a.Submission, err)
	}
	for _, f := range files {
		name := uploadName(f.id)
		if container == gate.ContainerZip {
			name = path.Join(extractDir(a.Submission), f.id.String())
		}
		staged := filepath.Join(staging, filepath.FromSlash(name))
		if f.built != nil {
			staged = string(f.built)
		}
		switch {
		case f.role == roleExtra:
			a.Extras = append(a.Extras, StagedFile{Name: string(f.rel), Path: staged})
		case a.Audio == "":
			a.Audio = staged
		}
	}
	return a, nil
}
