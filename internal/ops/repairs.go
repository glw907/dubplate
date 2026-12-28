package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The repair operations: an admin's changes to an album in the library,
// and to one that stopped on its way in.
const (
	OpChangeRelease Op = "change_release"
	OpMoveAlbum     Op = "move_album"
	OpRetryStopped  Op = "retry_stopped"
	OpDropStopped   Op = "drop_stopped"
)

// A ChangeReleaseRequest makes Release, a MusicBrainz release's address
// or id, the album's release. ReportID, when set, is the report the
// change answers.
type ChangeReleaseRequest struct {
	AlbumID  id.ID  `json:"album_id"`
	Release  string `json:"release"`
	ReportID *id.ID `json:"report_id,omitempty"`
}

// A ChangeReleaseResponse acknowledges a started repair. It carries no
// fields.
type ChangeReleaseResponse struct{}

// A MoveAlbumRequest moves an album to one of the two collections
// uploads land in. ReportID, when set, is the report the move answers.
type MoveAlbumRequest struct {
	AlbumID      id.ID  `json:"album_id"`
	CollectionID id.ID  `json:"collection_id"`
	ReportID     *id.ID `json:"report_id,omitempty"`
}

// A MoveAlbumResponse acknowledges a started repair. It carries no
// fields.
type MoveAlbumResponse struct{}

// A RetryStoppedRequest names the stopped album
// [Repairs.RetryStopped] tries again.
type RetryStoppedRequest GetSubmissionRequest

// A RetryStoppedResponse acknowledges a retry. It carries no fields.
type RetryStoppedResponse struct{}

// A DropStoppedRequest names the stopped album [Repairs.DropStopped]
// deletes.
type DropStoppedRequest GetSubmissionRequest

// A DropStoppedResponse acknowledges a drop. It carries no fields.
type DropStoppedResponse struct{}

// A Repairs is what an admin reaches the repair operations through. An
// album the admin cannot see answers [CodeNotFound], as an unknown one
// does.
type Repairs interface {
	// ChangeRelease rewrites an album's files under another release. It
	// needs a recent sign-in, and answers [CodeConflict] with
	// [DetailAlbumBusy] while an earlier repair is unfinished. A release
	// that cannot be used is refused as [Submissions.NameRelease] refuses
	// it, except that one with the right track count is never too weak.
	ChangeRelease(ctx context.Context, actor identity.Actor, req ChangeReleaseRequest) (ChangeReleaseResponse, error)

	// MoveAlbum moves an album's files to another collection. It needs a
	// recent sign-in, and answers a busy album as ChangeRelease does.
	MoveAlbum(ctx context.Context, actor identity.Actor, req MoveAlbumRequest) (MoveAlbumResponse, error)

	// RetryStopped tries a stopped album again. A submission that is not
	// stopped answers [CodeConflict] with [DetailNotWaiting].
	RetryStopped(ctx context.Context, actor identity.Actor, req RetryStoppedRequest) (RetryStoppedResponse, error)

	// DropStopped deletes a stopped album's files and ends its
	// submission. It needs a recent sign-in.
	DropStopped(ctx context.Context, actor identity.Actor, req DropStoppedRequest) (DropStoppedResponse, error)
}
