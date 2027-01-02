package ops

import (
	"context"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The decision queue operations: what waits for an admin, and the
// problems members report with albums in the library.
const (
	OpListWaiting   Op = "list_waiting"
	OpFindAlbums    Op = "find_albums"
	OpReportProblem Op = "report_problem"
	OpListMyReports Op = "list_my_reports"
	OpAnswerReport  Op = "answer_report"
	OpDismissReport Op = "dismiss_report"
)

// A ListWaitingRequest asks for the queue. SubmissionID, when set, is
// the ask a link named, so that one no longer waiting is answered as
// settled.
type ListWaitingRequest struct {
	SubmissionID *id.ID `json:"submission_id,omitempty"`
}

// A ListWaitingResponse is what waits for the caller to decide, each
// list oldest first and empty for a caller who decides nothing.
//
// HoldDays is how long an upload is held for a decision, rounded up to
// whole days. Stopped is for an admin only and holds at most one album,
// since a stopped album holds back every one behind it. Settled is for an
// admin only too, and nil unless the request named an ask that no longer
// waits.
type ListWaitingResponse struct {
	HoldDays int             `json:"hold_days"`
	Asks     []WaitingAsk    `json:"asks"`
	Reports  []WaitingReport `json:"reports"`
	Stopped  []StoppedAlbum  `json:"stopped"`
	Settled  *SettledAsk     `json:"settled,omitempty"`
}

// A WaitingAsk is an upload whose member asked an admin to place it. Who
// is the member's display name, and Note is empty when they wrote none.
//
// Artist and Album are the names a [SubmissionSummary] gives the upload.
// EnteredArtist and EnteredAlbum are the ones the member entered, empty
// when they entered none, and EnteredKind is the kind of album they said it
// is, empty likewise. Closest are the releases the matcher found
// nearest, the best first. DroppedBy is the display name of the admin
// whose named release the matcher could not take, and empty otherwise.
type WaitingAsk struct {
	SubmissionID  id.ID            `json:"submission_id"`
	Who           string           `json:"who"`
	AskedAt       time.Time        `json:"asked_at"`
	Note          string           `json:"note"`
	Artist        string           `json:"artist"`
	Album         string           `json:"album"`
	TrackCount    int              `json:"track_count,omitempty"`
	EnteredArtist string           `json:"entered_artist"`
	EnteredAlbum  string           `json:"entered_album"`
	EnteredYear   *int             `json:"entered_year,omitempty"`
	EnteredKind   string           `json:"entered_kind,omitempty"`
	Closest       []ClosestRelease `json:"closest"`
	DroppedBy     string           `json:"dropped_by,omitempty"`
}

// A ClosestRelease is a MusicBrainz release an upload was compared with.
type ClosestRelease struct {
	ReleaseID string `json:"release_id"`
	Artist    string `json:"artist"`
	Album     string `json:"album"`
}

// A WaitingReport is an open problem report. Who is the reporter's
// display name, Track is nil when the report is about the whole album,
// and Note is empty when they wrote none.
type WaitingReport struct {
	ReportID   id.ID         `json:"report_id"`
	Who        string        `json:"who"`
	ReportedAt time.Time     `json:"reported_at"`
	Kind       string        `json:"kind"`
	Album      ReportedAlbum `json:"album"`
	Track      *AlbumTrack   `json:"track,omitempty"`
	Note       string        `json:"note"`
}

// A ReportedAlbum is the album a report is about. CoverHash is nil when
// it has no cover.
type ReportedAlbum struct {
	AlbumID   id.ID   `json:"album_id"`
	Title     string  `json:"title"`
	Artist    string  `json:"artist"`
	CoverHash *string `json:"cover_hash"`
}

// An AlbumTrack is one track of an album in the library. Number counts
// within the disc.
type AlbumTrack struct {
	TrackID id.ID  `json:"track_id"`
	Disc    int    `json:"disc"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
}

// A StoppedAlbum is an accepted album the library could not take in. Who
// is its uploader's display name. Cause is "changed" when its files
// changed on disk, "held" when the library gained the same music
// meanwhile, and "other" for anything else.
type StoppedAlbum struct {
	SubmissionID id.ID     `json:"submission_id"`
	Who          string    `json:"who"`
	Artist       string    `json:"artist"`
	Album        string    `json:"album"`
	StoppedAt    time.Time `json:"stopped_at"`
	Cause        string    `json:"cause"`
}

// A SettledAsk is how an ask stopped waiting. Outcome is "release",
// "unlisted", "back", "reject", "cancelled", or "gone", the last for an
// upload whose files are gone. By is the display name of the admin who
// decided it, and Who that of the member who cancelled it; each is empty
// for any other outcome.
type SettledAsk struct {
	Artist  string `json:"artist"`
	Album   string `json:"album"`
	Outcome string `json:"outcome"`
	By      string `json:"by,omitempty"`
	Who     string `json:"who,omitempty"`
}

// A FindAlbumsRequest names albums by Q, words of an artist or title, or
// one album by AlbumID. It holds exactly one of the two.
type FindAlbumsRequest struct {
	Q       string `json:"q,omitempty"`
	AlbumID *id.ID `json:"album_id,omitempty"`
}

// A FindAlbumsResponse carries at most 8 albums. Collections, which only
// an admin is answered, are the two an album can move between.
type FindAlbumsResponse struct {
	Albums      []FoundAlbum      `json:"albums"`
	Collections []RouteCollection `json:"collections,omitempty"`
}

// A FoundAlbum is one album the caller can see, with its tracks in
// order. Year is nil when it has none.
//
// The rest answer an admin only. AddedBy is the adder's display name,
// Release is nil for an album with no MusicBrainz release, and Repair is
// nil unless one is unfinished or the last one failed.
type FoundAlbum struct {
	AlbumID    id.ID              `json:"album_id"`
	Title      string             `json:"title"`
	Artist     string             `json:"artist"`
	CoverHash  *string            `json:"cover_hash"`
	Year       *int               `json:"year,omitempty"`
	Tracks     []AlbumTrack       `json:"tracks"`
	Collection *SubmissionLibrary `json:"collection,omitempty"`
	AddedBy    string             `json:"added_by,omitempty"`
	AddedAt    *time.Time         `json:"added_at,omitempty"`
	Release    *Release           `json:"release,omitempty"`
	Repair     *AlbumRepair       `json:"repair,omitempty"`
}

// A RouteCollection is a collection uploads land in. Route is "" for the
// main route's and "unlisted" for "Unlisted music".
type RouteCollection struct {
	CollectionID id.ID  `json:"collection_id"`
	Route        string `json:"route"`
	Name         string `json:"name"`
}

// An AlbumRepair is an album's latest repair: how many of its Total
// files are Done while it is unfinished, or only when it failed. They
// are pointers so that 0 files done reaches the wire.
type AlbumRepair struct {
	Done     *int       `json:"done,omitempty"`
	Total    *int       `json:"total,omitempty"`
	FailedAt *time.Time `json:"failed_at,omitempty"`
}

// A ReportProblemRequest says what is wrong with an album, or with
// TrackID alone when it is set. Kind is "names", "audio", "cover",
// "missing", or "other".
type ReportProblemRequest struct {
	AlbumID id.ID  `json:"album_id"`
	TrackID *id.ID `json:"track_id,omitempty"`
	Kind    string `json:"kind"`
	Note    string `json:"note,omitempty"`
}

// A ReportProblemResponse names the report opened.
type ReportProblemResponse struct {
	ReportID id.ID `json:"report_id"`
}

// A ListMyReportsRequest lists the caller's reports. It carries no
// fields.
type ListMyReportsRequest struct{}

// A ListMyReportsResponse carries the caller's reports, newest first and
// at most 100.
type ListMyReportsResponse struct {
	Reports []MyReport `json:"reports"`
}

// A MyReport is one of the caller's reports. Outcome is "open",
// "answered", or "dismissed". By, the deciding admin's display name, and
// ClosedAt are absent while it is open, and Answer when the admin wrote
// none. Note is the caller's own, absent when they wrote none.
type MyReport struct {
	ReportID   id.ID         `json:"report_id"`
	Kind       string        `json:"kind"`
	Album      ReportedAlbum `json:"album"`
	Track      *AlbumTrack   `json:"track,omitempty"`
	ReportedAt time.Time     `json:"reported_at"`
	Outcome    string        `json:"outcome"`
	By         string        `json:"by,omitempty"`
	ClosedAt   *time.Time    `json:"closed_at,omitempty"`
	Answer     string        `json:"answer,omitempty"`
	Note       string        `json:"note,omitempty"`
}

// An AnswerReportRequest closes a report with Note as its answer.
type AnswerReportRequest struct {
	ReportID id.ID  `json:"report_id"`
	Note     string `json:"note"`
}

// An AnswerReportResponse acknowledges an answer. It carries no fields.
type AnswerReportResponse struct{}

// A DismissReportRequest closes a report nothing was done about. Note
// may be empty.
type DismissReportRequest struct {
	ReportID id.ID  `json:"report_id"`
	Note     string `json:"note,omitempty"`
}

// A DismissReportResponse acknowledges a dismissal. It carries no
// fields.
type DismissReportResponse struct{}

// A Queue is what a caller reaches the decision queue through. Every
// person is named by display name, never by username or address. A note
// or an answer holds at most 1,000 characters, and a longer one answers
// [CodeInvalidRequest].
type Queue interface {
	// ListWaiting lists what waits for the caller to decide. granted is
	// the privilege the caller's session holds.
	ListWaiting(ctx context.Context, actor identity.Actor, granted Privilege, req ListWaitingRequest) (ListWaitingResponse, error)

	// FindAlbums finds albums the caller can see. granted, the privilege
	// the caller's session holds, decides whether an admin's fields are
	// answered.
	FindAlbums(ctx context.Context, actor identity.Actor, granted Privilege, req FindAlbumsRequest) (FindAlbumsResponse, error)

	// ReportProblem opens a report. An album the caller cannot see
	// answers [CodeNotFound] with [DetailAlbumGone], and a second open
	// report of one kind on one album [CodeConflict] with
	// [DetailAlreadyReported].
	ReportProblem(ctx context.Context, actor identity.Actor, req ReportProblemRequest) (ReportProblemResponse, error)

	// ListMyReports lists the caller's reports.
	ListMyReports(ctx context.Context, actor identity.Actor, req ListMyReportsRequest) (ListMyReportsResponse, error)

	// AnswerReport closes a report with an answer its reporter reads. One
	// already closed answers [CodeConflict] with [Error.Decided].
	AnswerReport(ctx context.Context, actor identity.Actor, req AnswerReportRequest) (AnswerReportResponse, error)

	// DismissReport closes a report with no change. One already closed
	// answers as AnswerReport's does.
	DismissReport(ctx context.Context, actor identity.Actor, req DismissReportRequest) (DismissReportResponse, error)
}
