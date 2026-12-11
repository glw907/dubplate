package pictures

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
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

// pictureColumns are the columns scanPicture reads, from a picture row
// r joined to its picture p.
const pictureColumns = `SELECT r.id, r.user_id, r.state, r.source, r.credit, r.license, r.source_url, p.hash`

// A Service answers the picture operations, [ops.Pictures], over a
// [Store].
type Service struct {
	store *Store
	subs  ops.Submissions
	wait  time.Duration
}

// Service returns the picture operations over s. subs is intake's
// submission operations, which tell a member's own submission that is
// not yet accepted from another member's.
func (s *Store) Service(subs ops.Submissions) *Service {
	return &Service{store: s, subs: subs, wait: decodeWait}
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

// scanPicture reads pictureColumns into r, then any columns after them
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

// subject resolves sub for actor. A member names only their own
// submission, and any other answers not_found; an admin names any. A
// submission not yet accepted answers conflict, once intake's service
// has shown the caller holds it.
func (v *Service) subject(ctx context.Context, actor identity.Actor, admin bool, sub id.ID) (subject, error) {
	h := v.store.h
	accepted, err := intake.AcceptedSubmissions(ctx, h, func(x id.ID) bool { return x == sub })
	if err != nil {
		return subject{}, err
	}
	if len(accepted) == 0 {
		if _, err := v.subs.GetSubmission(ctx, actor, ops.GetSubmissionRequest{SubmissionID: sub}); err != nil {
			return subject{}, err
		}
		return subject{}, ops.NewError(ops.CodeConflict, "the submission is not in the library yet")
	}
	a := accepted[0]
	if !admin && a.Uploader != actor.UserID() {
		return subject{}, ops.NewError(ops.CodeNotFound, "no such submission")
	}
	albums, err := intake.AcceptedAlbums(ctx, h, "", func(x id.ID, _ string) bool { return x == sub })
	if err != nil {
		return subject{}, err
	}
	return subject{id: sub, release: a.ReleaseID, album: len(albums) == 1}, nil
}

// cover reads the cover row of the album submission sub, matched to
// release or unlisted when release is empty, or nil when the fill has
// written none yet.
func (v *Service) cover(ctx context.Context, release string, sub id.ID) (*pictureRow, error) {
	query, key := pictureColumns+` FROM covers r LEFT JOIN pictures p ON p.id = r.picture_id WHERE r.mb_release_id = ?`, any(release)
	if release == "" {
		query, key = pictureColumns+` FROM covers r LEFT JOIN pictures p ON p.id = r.picture_id WHERE r.unlisted_submission_id = ?`, sub
	}
	var r pictureRow
	err := scanPicture(v.store.h.QueryRow(ctx, query, key), &r)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read cover of %s: %w", sub, err)
	}
	return &r, nil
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
	resp := ops.GetSubmissionPicturesResponse{Cover: ops.Picture{State: ops.PictureNone}, Artists: []ops.ArtistPicture{}}
	if sub.album {
		row, err := v.cover(ctx, sub.release, sub.id)
		switch {
		case err != nil:
			return ops.GetSubmissionPicturesResponse{}, err
		case row == nil:
			resp.Cover = ops.Picture{State: ops.PictureLooking}
		default:
			if resp.Cover, err = row.picture(admin, caller); err != nil {
				return ops.GetSubmissionPicturesResponse{}, err
			}
		}
	}

	artists, err := store.QueryAll(ctx, v.store.h, func(rows *sql.Rows) (artistPicture, error) {
		var a artistPicture
		return a, scanPicture(rows, &a.pictureRow, &a.name, &a.carrier)
	}, pictureColumns+`, r.name, r.submission_id FROM artist_photos r JOIN artist_carriers c ON c.artist_photo_id = r.id
		LEFT JOIN pictures p ON p.id = r.picture_id WHERE c.submission_id = ? ORDER BY c.rowid`, sub.id)
	if err != nil {
		return ops.GetSubmissionPicturesResponse{}, fmt.Errorf("read the artists of %s: %w", sub.id, err)
	}
	for _, a := range artists {
		p, err := a.picture(admin, caller)
		if err != nil {
			return ops.GetSubmissionPicturesResponse{}, err
		}
		if p.State == ops.PictureNone {
			if p, err = v.fallback(ctx, p, a.carrier); err != nil {
				return ops.GetSubmissionPicturesResponse{}, err
			}
		}
		resp.Artists = append(resp.Artists, ops.ArtistPicture{
			ArtistID: a.id, Name: a.name, New: a.carrier == sub.id, State: p.State, Hash: p.Hash,
			Source: p.Source, Credit: p.Credit, License: p.License, SourceURL: p.SourceURL, CanChange: p.CanChange,
		})
	}
	return resp, nil
}

// fallback is p, an artist with no photo, shown with the cover of
// carrier, the album that first carried the artist, when that cover has
// a picture.
func (v *Service) fallback(ctx context.Context, p ops.Picture, carrier id.ID) (ops.Picture, error) {
	accepted, err := intake.AcceptedSubmissions(ctx, v.store.h, func(x id.ID) bool { return x == carrier })
	if err != nil || len(accepted) == 0 {
		return p, err
	}
	row, err := v.cover(ctx, accepted[0].ReleaseID, carrier)
	if err != nil || row == nil || row.hash == nil {
		return p, err
	}
	p.State, p.Hash = ops.PictureFallback, new(hex.EncodeToString(row.hash))
	return p, nil
}

// A target is the row an upload changes: a cover's, or else an
// artist photo's.
type target struct {
	cover bool
	row   pictureRow
}

// target resolves the row req names for actor: a cover by its album's
// submission, or a photo by its artist.
func (v *Service) target(ctx context.Context, actor identity.Actor, admin bool, req ops.UploadPictureRequest) (target, error) {
	switch {
	case req.Kind == "cover" && req.SubmissionID != nil && req.ArtistID == nil:
		sub, err := v.subject(ctx, actor, admin, *req.SubmissionID)
		if err != nil {
			return target{}, err
		}
		if !sub.album {
			return target{}, ops.NewError(ops.CodeConflict, "separate tracks have no cover")
		}
		row, err := v.cover(ctx, sub.release, sub.id)
		switch {
		case err != nil:
			return target{}, err
		case row == nil:
			return target{}, ops.NewError(ops.CodeConflict, "the library has not looked for this album's cover yet")
		}
		return target{cover: true, row: *row}, nil
	case req.Kind == "photo" && req.ArtistID != nil && req.SubmissionID == nil:
		var r pictureRow
		err := scanPicture(v.store.h.QueryRow(ctx, pictureColumns+` FROM artist_photos r LEFT JOIN pictures p ON p.id = r.picture_id
			WHERE r.id = ?`, *req.ArtistID), &r)
		if errors.Is(err, sql.ErrNoRows) {
			return target{}, ops.NewError(ops.CodeNotFound, "no such artist")
		}
		if err != nil {
			return target{}, fmt.Errorf("read artist %s: %w", *req.ArtistID, err)
		}
		return target{row: r}, nil
	}
	return target{}, ops.NewError(ops.CodeInvalidRequest, "a cover names its submission_id and a photo its artist_id")
}

// UploadPicture implements [ops.Pictures].
func (v *Service) UploadPicture(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.UploadPictureRequest) (ops.UploadPictureResponse, error) {
	admin, caller := granted == ops.PrivilegeAdmin, actor.UserID()
	t, err := v.target(ctx, actor, admin, req)
	if err != nil {
		return ops.UploadPictureResponse{}, err
	}
	if !canChange(admin, caller, t.row.owner) {
		return ops.UploadPictureResponse{}, ops.NewError(ops.CodeForbidden, "only the member who brought it in, or an admin, may change this picture")
	}
	n, err := v.normalizeUpload(ctx, req.Image)
	if err != nil {
		return ops.UploadPictureResponse{}, err
	}
	if err := v.setPicture(ctx, t, n); err != nil {
		return ops.UploadPictureResponse{}, err
	}
	t.row.state, t.row.hash = stateFound, n.hash[:]
	t.row.source, t.row.credit, t.row.license, t.row.sourceAt = new(sourceUpload), nil, nil, nil
	p, err := t.row.picture(admin, caller)
	return ops.UploadPictureResponse{Picture: p}, err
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
	waitCtx, cancel := context.WithTimeout(ctx, v.wait)
	defer cancel()
	n, err := normalize(waitCtx, data)
	switch {
	case err == nil:
		return n, nil
	case ctx.Err() != nil:
		return normalized{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return normalized{}, ops.NewError(ops.CodeUnavailable, "another picture is being processed; try again").WithDetail(ops.DetailBusy)
	case errors.Is(err, errTooManyBytes), errors.Is(err, errTooManyPixels):
		return normalized{}, refusal(ops.DetailPictureTooLarge, err.Error())
	case errors.Is(err, errTooComplex):
		return normalized{}, refusal(ops.DetailPictureTooComplex, err.Error())
	case errors.Is(err, errFormat), errors.Is(err, errDamaged):
		return normalized{}, refusal(ops.DetailPictureFormat, err.Error())
	}
	return normalized{}, err
}

// refusal is an image the server can't take.
func refusal(detail ops.Detail, reason string) error {
	return ops.NewError(ops.CodeInvalidRequest, reason).WithDetail(detail)
}

// setPicture stores n and makes it t's picture, with the uploader as
// its source and no credit, in one write. The file is written first, so
// no row names a missing one.
func (v *Service) setPicture(ctx context.Context, t target, n normalized) error {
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
		args := []any{pid, stateFound, sourceUpload, v.store.now().UnixMicro(), t.row.id}
		if t.cover {
			_, err = tx.Exec(ctx, `UPDATE covers SET picture_id = ?, state = ?, source = ?, credit = NULL, license = NULL,
				source_url = NULL, updated_at = ? WHERE id = ?`, args...)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE artist_photos SET picture_id = ?, state = ?, source = ?, credit = NULL, license = NULL,
			source_url = NULL, updated_at = ? WHERE id = ?`, args...)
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
