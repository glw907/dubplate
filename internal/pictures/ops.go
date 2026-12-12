package pictures

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// decodeWait bounds how long an operation waits for the process's one
// decode slot before it answers busy.
const decodeWait = 10 * time.Second

// minUploadSide is the shortest side a member's image may have.
const minUploadSide = 500

// sourceUpload names a picture a member uploaded as its source.
const sourceUpload = "upload"

// pictureSelect are the columns scanPicture reads, from a picture row
// r joined to its picture p.
const pictureSelect = `SELECT r.id, r.user_id, r.state, r.source, r.credit, r.license, r.source_url, p.hash`

// A Service answers the picture operations, [ops.Pictures], over a
// [Store].
type Service struct {
	store    *Store
	subs     ops.Submissions
	staging  string
	log      *slog.Logger
	wait     time.Duration
	searches chan struct{}
}

// Service returns the picture operations over s. subs is intake's
// submission operations, which tell a member's own submission that is
// not yet accepted from another member's. staging is intake's staging
// directory, where an accepted album's files stay for the files source
// to read.
func (s *Store) Service(subs ops.Submissions, staging string, log *slog.Logger) *Service {
	return &Service{store: s, subs: subs, staging: staging, log: log, wait: decodeWait,
		searches: make(chan struct{}, maxSearches)}
}

// A pictureRow is a cover or artist photo row with its picture's hash,
// nil while it has none. owner is the member of its first carrier, nil
// for a row no member brought in.
type pictureRow struct {
	id                                id.ID
	owner                             *identity.UserID
	state                             string
	source, credit, license, sourceAt *string
	hash                              []byte
}

// scanPicture reads pictureSelect into r, then any columns after them
// into extra.
func scanPicture(sc interface{ Scan(...any) error }, r *pictureRow, extra ...any) error {
	return sc.Scan(append([]any{&r.id, &r.owner, &r.state, &r.source, &r.credit, &r.license, &r.sourceAt, &r.hash}, extra...)...)
}

// picture projects r for a caller, admin or the member actor.
func (r pictureRow) picture(admin bool, actor identity.UserID) (ops.Picture, error) {
	p := ops.Picture{Source: r.source, Credit: r.credit, License: r.license, SourceURL: r.sourceAt,
		CanChange: canChange(admin, actor, r.owner)}
	switch {
	case r.hash != nil:
		p.State, p.Hash = ops.PictureFound, new(hex.EncodeToString(r.hash))
	case r.state == stateNone:
		p.State = ops.PictureNone
	case r.state == statePending:
		p.State = ops.PictureLooking
	default:
		return ops.Picture{}, fmt.Errorf("picture row %s holds state %q with no picture", r.id, r.state)
	}
	return p, nil
}

// A subject is an accepted submission the caller may name.
type subject struct {
	id      id.ID
	release string
	album   bool
}

// accepted reads sub from intake's accepted submissions, or nil when it
// is not accepted.
func (v *Service) accepted(ctx context.Context, sub id.ID) (*intake.AcceptedSubmission, error) {
	accepted, err := intake.AcceptedSubmissions(ctx, v.store.h, func(x id.ID) bool { return x == sub })
	if err != nil || len(accepted) == 0 {
		return nil, err
	}
	return &accepted[0], nil
}

// subject resolves sub for actor. A member names only their own
// submission, and any other answers not_found; an admin names any. This
// is whether the caller may see the submission at all, and canChange
// still decides each of its pictures. A submission not yet accepted
// answers conflict, once intake's service has shown the caller holds it.
func (v *Service) subject(ctx context.Context, actor identity.Actor, admin bool, sub id.ID) (subject, error) {
	a, err := v.accepted(ctx, sub)
	if err != nil {
		return subject{}, err
	}
	if a == nil {
		if _, err := v.subs.GetSubmission(ctx, actor, ops.GetSubmissionRequest{SubmissionID: sub}); err != nil {
			return subject{}, err
		}
		return subject{}, ops.NewError(ops.CodeConflict, "the submission is not in the library yet")
	}
	if !admin && a.Uploader != actor.UserID() {
		return subject{}, ops.NewError(ops.CodeNotFound, "no such submission")
	}
	albums, err := intake.AcceptedAlbums(ctx, v.store.h, "", func(x id.ID, _ string) bool { return x == sub })
	if err != nil {
		return subject{}, err
	}
	return subject{id: sub, release: a.ReleaseID, album: len(albums) == 1}, nil
}

// cover reads the cover row of the album submission sub, matched to
// release or unlisted when release is empty, or nil when the fill has
// written none yet.
func (v *Service) cover(ctx context.Context, release string, sub id.ID) (*pictureRow, error) {
	where, arg := `r.mb_release_id = ?`, any(release)
	if release == "" {
		where, arg = `r.unlisted_submission_id = ?`, sub
	}
	var r pictureRow
	err := scanPicture(v.store.h.QueryRow(ctx, pictureSelect+` FROM covers r LEFT JOIN pictures p ON p.id = r.picture_id WHERE `+where, arg), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read cover of %s: %w", sub, err)
	}
	return &r, nil
}

// coverPicture is sub's cover as the caller sees it, with its picture's
// hash, nil while it has none: none for separate tracks, which have no
// cover, and looking until the fill writes the album's row.
func (v *Service) coverPicture(ctx context.Context, sub subject, admin bool, caller identity.UserID) (ops.Picture, []byte, error) {
	if !sub.album {
		return ops.Picture{State: ops.PictureNone}, nil, nil
	}
	row, err := v.cover(ctx, sub.release, sub.id)
	if err != nil {
		return ops.Picture{}, nil, err
	}
	if row == nil {
		return ops.Picture{State: ops.PictureLooking}, nil, nil
	}
	p, err := row.picture(admin, caller)
	return p, row.hash, err
}

// An artistPicture is an artist photo row with the name the row carries and
// the submission that first carried it.
type artistPicture struct {
	pictureRow
	name    string
	carrier id.ID
}

// GetSubmissionPictures implements [ops.Pictures].
func (v *Service) GetSubmissionPictures(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.GetSubmissionPicturesRequest) (ops.GetSubmissionPicturesResponse, error) {
	admin, caller := granted == ops.PrivilegeAdmin, actor.UserID()
	sub, err := v.subject(ctx, actor, admin, req.SubmissionID)
	if err != nil {
		return ops.GetSubmissionPicturesResponse{}, err
	}
	cover, coverHash, err := v.coverPicture(ctx, sub, admin, caller)
	if err != nil {
		return ops.GetSubmissionPicturesResponse{}, err
	}
	artists, err := store.QueryAll(ctx, v.store.h, func(rows *sql.Rows) (artistPicture, error) {
		var a artistPicture
		return a, scanPicture(rows, &a.pictureRow, &a.name, &a.carrier)
	}, pictureSelect+`, r.name, r.submission_id FROM artist_photos r JOIN artist_carriers c ON c.artist_photo_id = r.id
		LEFT JOIN pictures p ON p.id = r.picture_id WHERE c.submission_id = ? ORDER BY c.rowid`, sub.id)
	if err != nil {
		return ops.GetSubmissionPicturesResponse{}, fmt.Errorf("read the artists of %s: %w", sub.id, err)
	}
	// Each carrier's cover is read once, and this submission's is the
	// one already read above.
	carrierCovers := map[id.ID][]byte{sub.id: coverHash}
	resp := ops.GetSubmissionPicturesResponse{Cover: cover, Artists: make([]ops.ArtistPicture, 0, len(artists))}
	for _, a := range artists {
		p, err := a.picture(admin, caller)
		if err != nil {
			return ops.GetSubmissionPicturesResponse{}, err
		}
		if p.State == ops.PictureNone {
			hash, seen := carrierCovers[a.carrier]
			if !seen {
				if hash, err = v.carrierCover(ctx, a.carrier); err != nil {
					return ops.GetSubmissionPicturesResponse{}, err
				}
				carrierCovers[a.carrier] = hash
			}
			if hash != nil {
				p.State, p.Hash = ops.PictureFallback, new(hex.EncodeToString(hash))
			}
		}
		resp.Artists = append(resp.Artists, ops.ArtistPicture{
			ArtistID: a.id, Name: a.name, New: a.carrier == sub.id, State: p.State, Hash: p.Hash,
			Source: p.Source, Credit: p.Credit, License: p.License, SourceURL: p.SourceURL, CanChange: p.CanChange,
		})
	}
	return resp, nil
}

// carrierCover is the hash of the cover of carrier, the album that
// first carried an artist, which the artist is shown with while it has
// no photo, or nil when that cover has no picture.
func (v *Service) carrierCover(ctx context.Context, carrier id.ID) ([]byte, error) {
	a, err := v.accepted(ctx, carrier)
	if err != nil || a == nil {
		return nil, err
	}
	row, err := v.cover(ctx, a.ReleaseID, carrier)
	if err != nil || row == nil {
		return nil, err
	}
	return row.hash, nil
}

// A changeTarget is the row an operation changes: a cover's, with the
// album it belongs to, or else an artist photo's, with the artist's
// name, its stored links, and the submission that first carried it.
type changeTarget struct {
	cover   bool
	row     pictureRow
	sub     subject
	name    string
	links   sql.NullString
	carrier id.ID
}

// key is the row t changes, as a candidate names it.
func (t changeTarget) key() rowKey { return rowKey{cover: t.cover, row: t.row.id} }

// kind is what t's row holds: a cover or a photo.
func (t changeTarget) kind() kind {
	if t.cover {
		return kindCover
	}
	return kindPhoto
}

// target resolves the row a request names for actor: a cover by its
// album's submission, or a photo by its artist.
func (v *Service) target(ctx context.Context, actor identity.Actor, admin bool, kind string, subID, artistID *id.ID) (changeTarget, error) {
	switch {
	case kind == "cover" && subID != nil && artistID == nil:
		sub, err := v.subject(ctx, actor, admin, *subID)
		if err != nil {
			return changeTarget{}, err
		}
		if !sub.album {
			return changeTarget{}, ops.NewError(ops.CodeConflict, "separate tracks have no cover")
		}
		row, err := v.cover(ctx, sub.release, sub.id)
		if err != nil {
			return changeTarget{}, err
		}
		if row == nil {
			return changeTarget{}, ops.NewError(ops.CodeConflict, "the library has not looked for this album's cover yet")
		}
		return changeTarget{cover: true, row: *row, sub: sub}, nil
	case kind == "photo" && artistID != nil && subID == nil:
		var t changeTarget
		err := scanPicture(v.store.h.QueryRow(ctx, pictureSelect+`, r.name, r.links, r.submission_id
			FROM artist_photos r LEFT JOIN pictures p ON p.id = r.picture_id WHERE r.id = ?`, *artistID),
			&t.row, &t.name, &t.links, &t.carrier)
		if errors.Is(err, sql.ErrNoRows) {
			return changeTarget{}, ops.NewError(ops.CodeNotFound, "no such artist")
		}
		if err != nil {
			return changeTarget{}, fmt.Errorf("read artist %s: %w", *artistID, err)
		}
		return t, nil
	}
	return changeTarget{}, ops.NewError(ops.CodeInvalidRequest, "a cover names its submission_id and a photo its artist_id")
}

// UploadPicture implements [ops.Pictures].
func (v *Service) UploadPicture(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.UploadPictureRequest) (ops.UploadPictureResponse, error) {
	admin := granted == ops.PrivilegeAdmin
	t, err := v.changeable(ctx, actor, admin, req.Kind, req.SubmissionID, req.ArtistID)
	if err != nil {
		return ops.UploadPictureResponse{}, err
	}
	n, err := v.normalizeUpload(ctx, req.Image)
	if err != nil {
		return ops.UploadPictureResponse{}, err
	}
	if err := v.setPicture(ctx, t, n, sourceUpload, cleaned{}); err != nil {
		return ops.UploadPictureResponse{}, err
	}
	return ops.UploadPictureResponse{Picture: ops.Picture{State: ops.PictureFound, Hash: new(hex.EncodeToString(n.hash[:])),
		Source: new(sourceUpload), CanChange: true}}, nil
}

// normalizeUpload checks a member's image and returns it re-encoded,
// waiting at most v.wait for the decode slot. A size the image's header
// declares under minUploadSide is refused before any decode.
func (v *Service) normalizeUpload(ctx context.Context, data []byte) (normalized, error) {
	if len(data) <= maxBytes {
		if c, ok := codecs[http.DetectContentType(data)]; ok {
			if cfg, err := c.config(bytes.NewReader(data)); err == nil && (cfg.Width < minUploadSide || cfg.Height < minUploadSide) {
				return normalized{}, refusal(ops.DetailPictureTooSmall, "the image is under 500 x 500 px")
			}
		}
	}
	n, err := v.normalize(ctx, data)
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, ops.CodeUnavailable), ctx.Err() != nil:
		return normalized{}, err
	case errors.Is(err, errTooManyBytes):
		return normalized{}, refusal(ops.DetailPictureTooLarge, errTooManyBytes.Error())
	// A member reads the file's size in megabytes, so a picture of too
	// many pixels is worded as one too large to process, beside the one
	// whose decode would cost too much.
	case errors.Is(err, errTooManyPixels), errors.Is(err, errTooComplex):
		return normalized{}, refusal(ops.DetailPictureTooComplex, "image is too large to process")
	// The reason is fixed, so no decoder's text reaches the member.
	case errors.Is(err, errFormat), errors.Is(err, errDamaged):
		return normalized{}, refusal(ops.DetailPictureFormat, "not a JPEG, PNG, or WebP image that can be read")
	}
	return normalized{}, err
}

// normalize re-encodes data, waiting at most v.wait for the decode slot,
// past which it answers unavailable with detail busy. It returns ctx's
// error when ctx ends, and normalize's refusal otherwise.
func (v *Service) normalize(ctx context.Context, data []byte) (normalized, error) {
	waitCtx, cancel := context.WithTimeout(ctx, v.wait)
	defer cancel()
	n, err := normalize(waitCtx, data)
	switch {
	case err == nil:
		return n, nil
	case ctx.Err() != nil:
		return normalized{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return normalized{}, busy("another picture is being processed; try again")
	}
	return normalized{}, err
}

// busy is an operation that could not start within its wait.
func busy(reason string) error {
	return ops.NewError(ops.CodeUnavailable, reason).WithDetail(ops.DetailBusy)
}

// changeable resolves the row a request names, as target does, and
// refuses a caller who may not change its picture.
func (v *Service) changeable(ctx context.Context, actor identity.Actor, admin bool, kind string, subID, artistID *id.ID) (changeTarget, error) {
	t, err := v.target(ctx, actor, admin, kind, subID, artistID)
	if err != nil {
		return changeTarget{}, err
	}
	if !canChange(admin, actor.UserID(), t.row.owner) {
		return changeTarget{}, ops.NewError(ops.CodeForbidden, "only the member who brought it in, or an admin, may change this picture")
	}
	return t, nil
}

// refusal is an image the server can't take.
func refusal(detail ops.Detail, reason string) error {
	return ops.NewError(ops.CodeInvalidRequest, reason).WithDetail(detail)
}

// cleaned is a picture's credit, license, and page, each already passed
// through cleanText or cleanURL, and each empty when unknown.
type cleaned struct {
	credit, license, page string
}

// setPicture stores n and makes it t's picture, with source and c as
// its source, credit, license, and page, in one write. The file is
// written first, so no row names a missing one.
func (v *Service) setPicture(ctx context.Context, t changeTarget, n normalized, source string, c cleaned) error {
	if err := v.store.writeFile(n); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	err := v.store.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		pid, err := v.store.insertPicture(ctx, tx, n)
		if err != nil {
			return err
		}
		args := []any{pid, stateFound, source, nullIfEmpty(c.credit), nullIfEmpty(c.license), nullIfEmpty(c.page),
			v.store.now().UnixMicro(), t.row.id}
		if t.cover {
			_, err = tx.Exec(ctx, `UPDATE covers SET picture_id = ?, state = ?, source = ?, credit = ?, license = ?,
				source_url = ?, updated_at = ? WHERE id = ?`, args...)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE artist_photos SET picture_id = ?, state = ?, source = ?, credit = ?, license = ?,
			source_url = ?, updated_at = ? WHERE id = ?`, args...)
		return err
	})
	if errors.Is(err, store.ErrWriteBusy) || errors.Is(err, context.DeadlineExceeded) {
		return ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	}
	if err != nil {
		return fmt.Errorf("set the picture of row %s: %w", t.row.id, err)
	}
	return nil
}
