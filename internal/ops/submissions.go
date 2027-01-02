package ops

import (
	"context"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/reject"
)

// The submission operations.
const (
	OpCreateSubmission Op = "create_submission"
	OpListSubmissions  Op = "list_submissions"
	OpGetSubmission    Op = "get_submission"
	OpRetrySubmission  Op = "retry_submission"
	OpRouteUnlisted    Op = "route_unlisted"
	OpCancelSubmission Op = "cancel_submission"
	OpAskAdmin         Op = "ask_admin"
	OpNameRelease      Op = "name_release"
	OpDecideAsk        Op = "decide_ask"
)

// A ManifestFile is one file a member declares when creating a
// submission.
//
// EnteredArtist and EnteredTitle are the names the member gives the
// file. Every file of a "track" submission needs both, and an album's
// file may carry them as hints.
type ManifestFile struct {
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	EnteredArtist string `json:"entered_artist,omitempty"`
	EnteredTitle  string `json:"entered_title,omitempty"`
}

// A CreateSubmissionRequest declares a submission before any byte is
// sent. It carries no uploader, collection, state, reservation, or
// role: the server derives each, so a body naming one decodes to this
// request without it.
type CreateSubmissionRequest struct {
	// VerdictUnit is "album" or "track".
	VerdictUnit string `json:"verdict_unit"`
	// Container is "files" or "zip".
	Container string         `json:"container"`
	Files     []ManifestFile `json:"files"`
	// Source is where the music came from, one of the answers the gate
	// accepts.
	Source     string `json:"source"`
	SourceNote string `json:"source_note,omitempty"`
	StoreURL   string `json:"store_url,omitempty"`
	// Route is "" for the main route or "unlisted" for "Unlisted music",
	// and only an album names it: separate tracks always take the
	// unlisted route.
	Route string `json:"route,omitempty"`
	// EnteredArtist, EnteredAlbum, and EnteredYear are the member's names
	// for an album. The unlisted route requires the first two, and the
	// main route takes them as hints. EnteredYear is nil when the member
	// gives none.
	EnteredArtist string `json:"entered_artist,omitempty"`
	EnteredAlbum  string `json:"entered_album,omitempty"`
	EnteredYear   *int   `json:"entered_year,omitempty"`
	// EnteredKind is the kind of album the member says it is, any kind but
	// "song", and empty when the member gives none. Only an album with no
	// release takes it, and one with none given is an "album". Separate
	// tracks are songs whatever it holds.
	EnteredKind string `json:"entered_kind,omitempty"`
}

// A CreatedFile is the id a declared file uploads under.
type CreatedFile struct {
	Path   string `json:"path"`
	FileID id.ID  `json:"file_id"`
}

// A CreateSubmissionResponse names the submission created and the id
// each declared file uploads under.
type CreateSubmissionResponse struct {
	SubmissionID id.ID         `json:"submission_id"`
	Files        []CreatedFile `json:"files"`
}

// A ListSubmissionsRequest lists the caller's submissions. It carries
// no fields.
type ListSubmissionsRequest struct{}

// A SubmissionSummary is one row of the caller's list. Artist and Album
// are the matched release's names once the album has a release, and
// otherwise the names the member entered or the probe read from the
// files' tags. Route is "" for the main route and "unlisted" for
// "Unlisted music". State is the submission's place in its journey;
// admitted, its last for an album that entered the library, follows
// accepted.
//
// TrackCount is how many audio files the submission holds that no check
// refused. MissingCount is how many tracks of an accepted album's
// release no file matched, and 0 for any other submission, so an
// accepted album holds TrackCount of TrackCount+MissingCount tracks.
// Either is absent from the wire when it is 0, as a v1 client that
// predates them reads it.
//
// EnteredKind is the kind of album the member or an admin said the upload
// is, and empty when neither gave one.
//
// Added is what the library made of an admitted submission, and nil for
// any other or once the library holds none of it. DroppedCount is how
// many files an admitted album was sent with that the library does not
// keep. DroppedExtras are the first of their paths, in order: the list
// stops at 100 paths or 4,096 bytes of them, so it was cut when it holds
// fewer than DroppedCount. Either is absent when it is empty.
//
// ExpiresAt is when a submission in check_unfinished, pushed_back, or
// match_unavailable expires, and nil in any other state. NamedRelease is
// the release a person named for the upload, once it is being checked or
// was found. NamedDropped says the matcher could not take the release
// the member named. Ask is the member's latest ask for an admin's help.
// NotAddedBy is the display name of the admin who dropped the album
// after it stopped on its way into the library.
type SubmissionSummary struct {
	SubmissionID  id.ID            `json:"submission_id"`
	State         string           `json:"state"`
	VerdictUnit   string           `json:"verdict_unit"`
	Artist        string           `json:"artist"`
	Album         string           `json:"album"`
	Route         string           `json:"route"`
	EnteredKind   string           `json:"entered_kind,omitempty"`
	TrackCount    int              `json:"track_count,omitempty"`
	MissingCount  int              `json:"missing_count,omitempty"`
	Added         *SubmissionAdded `json:"added,omitempty"`
	DroppedExtras []string         `json:"dropped_extras,omitempty"`
	DroppedCount  int              `json:"dropped_count,omitempty"`
	ExpiresAt     *time.Time       `json:"expires_at,omitempty"`
	NamedRelease  *Release         `json:"named_release,omitempty"`
	NamedDropped  bool             `json:"named_dropped,omitempty"`
	Ask           *SubmissionAsk   `json:"ask,omitempty"`
	NotAddedBy    string           `json:"not_added_by,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// A Release is a MusicBrainz release. ReleaseID is its MusicBrainz id,
// and a part the release lacks is absent.
type Release struct {
	ReleaseID string `json:"release_id"`
	Title     string `json:"title,omitempty"`
	Label     string `json:"label,omitempty"`
	Year      int    `json:"year,omitempty"`
	Country   string `json:"country,omitempty"`
}

// A SubmissionAsk is a member's ask for an admin's help with an upload.
// Note is empty when they wrote none. Outcome and DecidedAt are absent
// while it waits, By, the deciding admin's display name, when no admin
// decided it, and Answer when they wrote none.
type SubmissionAsk struct {
	AskedAt   time.Time  `json:"asked_at"`
	Note      string     `json:"note"`
	Outcome   string     `json:"outcome,omitempty"`
	By        string     `json:"by,omitempty"`
	Answer    string     `json:"answer,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}

// A SubmissionAdded says when the library took a submission in and where
// it lies. AlbumID is nil for separate tracks, which become an album
// each.
type SubmissionAdded struct {
	AddedAt time.Time         `json:"added_at"`
	Library SubmissionLibrary `json:"library"`
	AlbumID *id.ID            `json:"album_id,omitempty"`
}

// A SubmissionLibrary is the collection that holds a submission's music,
// with the name its members see.
type SubmissionLibrary struct {
	CollectionID id.ID  `json:"collection_id"`
	Name         string `json:"name"`
}

// A MissingTrack is one track of an accepted album's release that no
// uploaded file matched. Disc and Position are 1-based, Position
// counting within the disc, and Length is in seconds, 0 when the
// release gives none.
type MissingTrack struct {
	Disc     int     `json:"disc"`
	Position int     `json:"position"`
	Title    string  `json:"title"`
	Length   float64 `json:"length"`
}

// A ListSubmissionsResponse carries the caller's submissions, newest
// first.
type ListSubmissionsResponse struct {
	Submissions []SubmissionSummary `json:"submissions"`
}

// A GetSubmissionRequest names the submission
// [Submissions.GetSubmission] reads.
type GetSubmissionRequest struct {
	SubmissionID id.ID `json:"submission_id"`
}

// A SubmissionEvent is one entry of a submission's journey. Reason is
// nil for an event that carries no reject code.
type SubmissionEvent struct {
	At     time.Time      `json:"at"`
	Kind   string         `json:"kind"`
	Reason *reject.Reason `json:"reason,omitempty"`
}

// A SubmissionFile is one file's progress and the reason it was
// refused. Reason is nil for a file that passed or has no answer yet.
//
// EnteredArtist and EnteredTitle are the names the member gave the
// file, empty when it gave none.
type SubmissionFile struct {
	FileID        id.ID          `json:"file_id"`
	Path          string         `json:"path"`
	Size          int64          `json:"size"`
	Received      bool           `json:"received"`
	Reason        *reject.Reason `json:"reason"`
	EnteredArtist string         `json:"entered_artist"`
	EnteredTitle  string         `json:"entered_title"`
}

// A SubmissionWarning is a reason that never blocks. Subject is the
// member name an extras warning names, and nil for a completeness one.
type SubmissionWarning struct {
	Reason  reject.Reason `json:"reason"`
	Subject *string       `json:"subject"`
}

// A GetSubmissionResponse carries one of the caller's submissions with
// its journey, its files, and its warnings. A path or name that is not
// valid UTF-8 is rendered with the replacement character. Artist,
// Album, Route, and every other field [SubmissionSummary] has read as its
// do. MissingTracks lists the MissingCount tracks in the release's order,
// and is absent when there are none.
type GetSubmissionResponse struct {
	SubmissionID  id.ID               `json:"submission_id"`
	State         string              `json:"state"`
	VerdictUnit   string              `json:"verdict_unit"`
	Artist        string              `json:"artist"`
	Album         string              `json:"album"`
	Route         string              `json:"route"`
	EnteredKind   string              `json:"entered_kind,omitempty"`
	Container     string              `json:"container"`
	Source        string              `json:"source"`
	TrackCount    int                 `json:"track_count,omitempty"`
	MissingCount  int                 `json:"missing_count,omitempty"`
	MissingTracks []MissingTrack      `json:"missing_tracks,omitempty"`
	Added         *SubmissionAdded    `json:"added,omitempty"`
	DroppedExtras []string            `json:"dropped_extras,omitempty"`
	DroppedCount  int                 `json:"dropped_count,omitempty"`
	ExpiresAt     *time.Time          `json:"expires_at,omitempty"`
	NamedRelease  *Release            `json:"named_release,omitempty"`
	NamedDropped  bool                `json:"named_dropped,omitempty"`
	Ask           *SubmissionAsk      `json:"ask,omitempty"`
	NotAddedBy    string              `json:"not_added_by,omitempty"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
	Events        []SubmissionEvent   `json:"events"`
	Files         []SubmissionFile    `json:"files"`
	Warnings      []SubmissionWarning `json:"warnings"`
}

// A RetrySubmissionRequest names the submission
// [Submissions.RetrySubmission] sends back to its check.
type RetrySubmissionRequest GetSubmissionRequest

// A RetrySubmissionResponse carries the submission after the retry.
type RetrySubmissionResponse GetSubmissionResponse

// A RouteUnlistedRequest names the pushed-back album
// [Submissions.RouteUnlisted] sends to "Unlisted music", with the names
// the member enters for it. EnteredYear is nil and EnteredKind empty when
// the member gives none, and EnteredKind is read as
// [CreateSubmissionRequest]'s is.
type RouteUnlistedRequest struct {
	SubmissionID  id.ID  `json:"submission_id"`
	EnteredArtist string `json:"entered_artist"`
	EnteredAlbum  string `json:"entered_album"`
	EnteredYear   *int   `json:"entered_year,omitempty"`
	EnteredKind   string `json:"entered_kind,omitempty"`
}

// A RouteUnlistedResponse carries the submission after the route.
type RouteUnlistedResponse GetSubmissionResponse

// A CancelSubmissionRequest names the submission
// [Submissions.CancelSubmission] ends.
type CancelSubmissionRequest GetSubmissionRequest

// A CancelSubmissionResponse carries the submission after the cancel.
type CancelSubmissionResponse GetSubmissionResponse

// An AskAdminRequest hands a pushed-back album to an admin. Note is what
// the member tells them, at most 1,000 characters, and may be empty.
type AskAdminRequest struct {
	SubmissionID id.ID  `json:"submission_id"`
	Note         string `json:"note,omitempty"`
}

// An AskAdminResponse acknowledges an ask. It carries no fields.
type AskAdminResponse struct{}

// A NameReleaseRequest names the MusicBrainz release an album is, by
// the release's address or its id.
type NameReleaseRequest struct {
	SubmissionID id.ID  `json:"submission_id"`
	Release      string `json:"release"`
}

// A NameReleaseResponse acknowledges a release that is being checked. It
// carries no fields.
type NameReleaseResponse struct{}

// A DecideAskRequest is an admin's decision on an ask. Move is
// "release", which reads Release as [NameReleaseRequest] does;
// "unlisted", which reads Artist, Album, Year, and EnteredKind as
// [RouteUnlistedRequest] reads its own; or "back" or "reject", which need
// a Note of at most 1,000 characters for the member. Year is nil and
// EnteredKind empty when the admin gives none.
type DecideAskRequest struct {
	SubmissionID id.ID  `json:"submission_id"`
	Move         string `json:"move"`
	Release      string `json:"release,omitempty"`
	Artist       string `json:"artist,omitempty"`
	Album        string `json:"album,omitempty"`
	Year         *int   `json:"year,omitempty"`
	EnteredKind  string `json:"entered_kind,omitempty"`
	Note         string `json:"note,omitempty"`
}

// A DecideAskResponse acknowledges a decision. It carries no fields.
type DecideAskResponse struct{}

// A Submissions is what a caller reaches the submission operations
// through, beside [Admin]. Each but DecideAsk, an admin's, is a member's
// own: the caller is the actor's UserID, and an id that is another
// member's answers as an unknown one, [CodeNotFound].
// An action the submission's state does not allow answers [CodeConflict].
type Submissions interface {
	// CreateSubmission checks the manifest and the member's limits and
	// reserves the space. A refusal carries [Error.Rejects].
	CreateSubmission(ctx context.Context, actor identity.Actor, req CreateSubmissionRequest) (CreateSubmissionResponse, error)

	// ListSubmissions lists the actor's submissions, newest first.
	ListSubmissions(ctx context.Context, actor identity.Actor, req ListSubmissionsRequest) (ListSubmissionsResponse, error)

	// GetSubmission reads one of the actor's submissions.
	GetSubmission(ctx context.Context, actor identity.Actor, req GetSubmissionRequest) (GetSubmissionResponse, error)

	// RetrySubmission moves a submission whose check could not run back
	// to checking, and an album MusicBrainz could not place or did not
	// answer for back to matching.
	RetrySubmission(ctx context.Context, actor identity.Actor, req RetrySubmissionRequest) (RetrySubmissionResponse, error)

	// RouteUnlisted accepts a pushed-back album into "Unlisted music"
	// under the names the member enters, with no second upload, unless
	// that collection already holds it. A bad name answers
	// [CodeInvalidRequest] with the field's [Detail].
	RouteUnlisted(ctx context.Context, actor identity.Actor, req RouteUnlistedRequest) (RouteUnlistedResponse, error)

	// CancelSubmission ends a submission that is uploading, whose check
	// could not run, or that waits on the member or on an admin after its
	// match.
	CancelSubmission(ctx context.Context, actor identity.Actor, req CancelSubmissionRequest) (CancelSubmissionResponse, error)

	// AskAdmin hands a pushed-back album to the admins to decide.
	AskAdmin(ctx context.Context, actor identity.Actor, req AskAdminRequest) (AskAdminResponse, error)

	// NameRelease checks a pushed-back album against the release the
	// member names. A string that names no release, a release MusicBrainz
	// does not have, and one that does not fit the files each answer
	// [CodeInvalidRequest], with a [Detail] or [Error.Tracks]. A release
	// the library holds answers [CodeConflict] with [DetailReleaseHeld].
	NameRelease(ctx context.Context, actor identity.Actor, req NameReleaseRequest) (NameReleaseResponse, error)

	// DecideAsk settles any member's ask. Rejecting needs a recent
	// sign-in. A release is checked as NameRelease checks one, except that
	// one with the right track count is never too weak. An ask that no
	// longer waits answers [CodeConflict] with [Error.Decided] or
	// [Error.Closed].
	DecideAsk(ctx context.Context, actor identity.Actor, req DecideAskRequest) (DecideAskResponse, error)
}
