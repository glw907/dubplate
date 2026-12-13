package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The picture operations.
const (
	OpGetSubmissionPictures Op = "get_submission_pictures"
	OpUploadPicture         Op = "upload_picture"
	OpSearchPictures        Op = "search_pictures"
	OpSetPicture            Op = "set_picture"
)

// The values a [Picture]'s State takes.
const (
	// PictureLooking is a picture the library has not looked for yet.
	PictureLooking = "looking"
	// PictureFound is a picture the library holds.
	PictureFound = "found"
	// PictureFallback is an artist with no photo, shown with the cover
	// of the album that first carried it.
	PictureFallback = "fallback"
	// PictureNone is a picture the library looked for and has none of.
	PictureNone = "none"
)

// A Picture is an album's cover as a row shows it. Hash is the stored
// picture's SHA-256 in lowercase hex, the name it is served under, and
// nil while State is looking or none. Source, Credit, License, and
// SourceURL say where the picture came from, each nil when unknown.
// CanChange says whether the caller may change it.
type Picture struct {
	State     string  `json:"state"`
	Hash      *string `json:"hash"`
	Source    *string `json:"source"`
	Credit    *string `json:"credit"`
	License   *string `json:"license"`
	SourceURL *string `json:"source_url"`
	CanChange bool    `json:"can_change"`
}

// An ArtistPicture is one artist's photo as a row shows it, with the
// fields of a [Picture]. ArtistID names the artist to
// [Pictures.UploadPicture], and New says this submission was the first
// accepted upload to carry the artist. On a fallback, Hash is the cover
// the artist is shown with.
type ArtistPicture struct {
	ArtistID  id.ID   `json:"artist_id"`
	Name      string  `json:"name"`
	New       bool    `json:"new"`
	State     string  `json:"state"`
	Hash      *string `json:"hash"`
	Source    *string `json:"source"`
	Credit    *string `json:"credit"`
	License   *string `json:"license"`
	SourceURL *string `json:"source_url"`
	CanChange bool    `json:"can_change"`
}

// A GetSubmissionPicturesRequest names the submission whose pictures
// [Pictures.GetSubmissionPictures] reads.
type GetSubmissionPicturesRequest GetSubmissionRequest

// A GetSubmissionPicturesResponse carries an accepted submission's
// cover and the photo of each artist it carries, in the order its
// credits name them. A separate-tracks submission's cover is none.
type GetSubmissionPicturesResponse struct {
	Cover   Picture         `json:"cover"`
	Artists []ArtistPicture `json:"artists"`
}

// An UploadPictureRequest sets a picture from an image the member
// sends. Kind is "cover", which names its album by SubmissionID, or
// "photo", which names its artist by ArtistID. Image is the image's
// bytes, base64 on the wire.
type UploadPictureRequest struct {
	Kind         string `json:"kind"`
	SubmissionID *id.ID `json:"submission_id,omitempty"`
	ArtistID     *id.ID `json:"artist_id,omitempty"`
	Image        []byte `json:"image"`
}

// An UploadPictureResponse carries the picture as it now stands.
type UploadPictureResponse struct {
	Picture Picture `json:"picture"`
}

// A SearchPicturesRequest asks one source for pictures of the target
// it names as an [UploadPictureRequest] does: Kind "cover" by
// SubmissionID, or "photo" by ArtistID. Source is the settings name of a
// source turned on for Kind.
type SearchPicturesRequest struct {
	Kind         string `json:"kind"`
	SubmissionID *id.ID `json:"submission_id,omitempty"`
	ArtistID     *id.ID `json:"artist_id,omitempty"`
	Source       string `json:"source"`
}

// A Candidate is one picture a search found, held for the member who
// searched until they pick it or it expires. CandidateID names it to
// [Pictures.SetPicture] and to the candidates route. Width and Height
// are the picture's size as it would be stored. Credit and License are
// nil when the source gave none. InUse says it is the picture the row
// shows now, and Fallback that it is the cover of the album that first
// carried the artist.
type Candidate struct {
	CandidateID string  `json:"candidate_id"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Credit      *string `json:"credit"`
	License     *string `json:"license"`
	InUse       bool    `json:"in_use"`
	Fallback    bool    `json:"fallback"`
}

// A SearchPicturesResponse carries a search's candidates, an empty list
// when the source found none.
type SearchPicturesResponse struct {
	Candidates []Candidate `json:"candidates"`
}

// A SetPictureRequest makes a candidate from the caller's own search
// the picture of the target it names, as a [SearchPicturesRequest]
// names one.
type SetPictureRequest struct {
	Kind         string `json:"kind"`
	SubmissionID *id.ID `json:"submission_id,omitempty"`
	ArtistID     *id.ID `json:"artist_id,omitempty"`
	CandidateID  string `json:"candidate_id"`
}

// A SetPictureResponse carries the picture as it now stands.
type SetPictureResponse struct {
	Picture Picture `json:"picture"`
}

// Pictures is what a caller reaches the picture operations through.
// Each takes the privilege the caller's session holds, since an admin
// may change any picture and a member only one whose row names them
// (record 0066). A member names only their own submission: another
// member's answers [CodeNotFound], as with [Submissions]. A picture the
// caller may not change answers [CodeForbidden].
type Pictures interface {
	// GetSubmissionPictures reads an accepted submission's cover and
	// artist photos. A submission not yet accepted answers
	// [CodeConflict].
	GetSubmissionPictures(ctx context.Context, actor identity.Actor, granted Privilege, req GetSubmissionPicturesRequest) (GetSubmissionPicturesResponse, error)

	// UploadPicture checks the image, stores it re-encoded, and makes
	// it the picture, in one write. An image the server can't take
	// answers [CodeInvalidRequest] with a picture [Detail]; a decode
	// that can't start within the operation's wait answers
	// [CodeUnavailable] with [DetailBusy].
	UploadPicture(ctx context.Context, actor identity.Actor, granted Privilege, req UploadPictureRequest) (UploadPictureResponse, error)

	// SearchPictures asks one source for candidates and holds each,
	// re-encoded, for the caller alone; it stores nothing. A source not
	// turned on for the kind answers [CodeInvalidRequest], and a source
	// that does not answer cleanly [CodeUnavailable].
	SearchPictures(ctx context.Context, actor identity.Actor, granted Privilege, req SearchPicturesRequest) (SearchPicturesResponse, error)

	// SetPicture stores a candidate from the caller's own search and
	// makes it the picture, in one write. A candidate that is gone,
	// another member's, or found for another target answers
	// [CodeNotFound].
	SetPicture(ctx context.Context, actor identity.Actor, granted Privilege, req SetPictureRequest) (SetPictureResponse, error)
}
