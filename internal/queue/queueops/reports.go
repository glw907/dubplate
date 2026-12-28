package queueops

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

const (
	maxFound   = 8
	maxReports = 100
	// writeWait bounds each write, the wait for the store's one writer
	// included.
	writeWait = 10 * time.Second
)

// FindAlbums implements [ops.Queue].
func (s *Service) FindAlbums(ctx context.Context, actor identity.Actor, granted ops.Privilege, req ops.FindAlbumsRequest) (ops.FindAlbumsResponse, error) {
	text := strings.TrimSpace(req.Q)
	if (text == "") == (req.AlbumID == nil) {
		return ops.FindAlbumsResponse{}, ops.NewError(ops.CodeInvalidRequest, "exactly one of q and album_id is needed")
	}
	viewer, err := catalog.ViewerOf(ctx, s.h, actor.UserID())
	if err != nil {
		return ops.FindAlbumsResponse{}, err
	}
	var found []catalog.FoundAlbum
	if req.AlbumID != nil {
		found, err = catalog.FindAlbum(ctx, s.h, viewer, *req.AlbumID)
	} else {
		found, err = catalog.FindAlbums(ctx, s.h, viewer, text, maxFound)
	}
	if err != nil {
		return ops.FindAlbumsResponse{}, err
	}
	admin := granted == ops.PrivilegeAdmin
	if admin {
		if err := catalog.ReadRepairs(ctx, s.h, found); err != nil {
			return ops.FindAlbumsResponse{}, err
		}
	}
	answer := ops.FindAlbumsResponse{Albums: make([]ops.FoundAlbum, len(found))}
	for i, a := range found {
		answer.Albums[i] = foundAlbum(a, admin)
	}
	if !admin {
		return answer, nil
	}
	routed, err := catalog.RoutedCollections(ctx, s.h)
	if err != nil {
		return ops.FindAlbumsResponse{}, err
	}
	for _, c := range routed {
		route := string(c.Route)
		if c.Route == catalog.RouteDefault {
			route = ""
		}
		answer.Collections = append(answer.Collections, ops.RouteCollection{CollectionID: c.ID, Route: route, Name: c.Name})
	}
	return answer, nil
}

func foundAlbum(a catalog.FoundAlbum, admin bool) ops.FoundAlbum {
	shown := ops.FoundAlbum{AlbumID: a.ID, Title: a.Title, Artist: a.Artist, CoverHash: coverHash(a.Cover), Year: a.Year,
		Tracks: make([]ops.AlbumTrack, len(a.Tracks))}
	for i, t := range a.Tracks {
		shown.Tracks[i] = ops.AlbumTrack{TrackID: t.ID, Disc: t.Disc, Number: t.Track, Title: t.Title}
	}
	if admin {
		shown.Collection = &ops.SubmissionLibrary{CollectionID: a.Collection, Name: a.CollectionName}
		shown.AddedBy = a.AdderName
		shown.AddedAt = &a.Admitted
	}
	if r := a.Release; r != nil {
		shown.Release = &ops.Release{ReleaseID: r.ID, Title: r.Title, Label: r.Label, Year: r.Year, Country: r.Country}
	}
	if r := a.Repair; r != nil {
		shown.Repair = &ops.AlbumRepair{FailedAt: r.FailedAt}
		if r.FailedAt == nil {
			shown.Repair.Done, shown.Repair.Total = &r.Done, &r.Total
		}
	}
	return shown
}

// coverHash is a cover's hash as an answer carries it.
func coverHash(cover []byte) *string {
	if cover == nil {
		return nil
	}
	return new(hex.EncodeToString(cover))
}

var (
	errNotMember  = errors.New("the caller is no longer a member")
	errOtherAlbum = errors.New("the track is not one of the album's")
)

// ReportProblem implements [ops.Queue].
func (s *Service) ReportProblem(ctx context.Context, actor identity.Actor, req ops.ReportProblemRequest) (ops.ReportProblemResponse, error) {
	note, err := queue.CleanNote(req.Note)
	if err != nil {
		return ops.ReportProblemResponse{}, refusal(err)
	}
	caller := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.h, caller)
	if err != nil {
		return ops.ReportProblemResponse{}, err
	}
	var opened ops.ReportProblemResponse
	err = s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		live, err := member.IsLive(ctx, tx, caller)
		if err != nil {
			return err
		}
		if !live {
			return errNotMember
		}
		if _, err := catalog.AlbumAdderIn(ctx, tx, viewer, req.AlbumID); err != nil {
			return err
		}
		if err := checkTrack(ctx, tx, req.AlbumID, req.TrackID); err != nil {
			return err
		}
		opened.ReportID, err = queue.OpenReport(ctx, tx,
			queue.Report{User: caller, Album: req.AlbumID, Track: req.TrackID, Kind: req.Kind, Note: note}, s.now().UnixMicro())
		return err
	})
	return opened, err
}

func checkTrack(ctx context.Context, tx *store.Tx, album id.ID, track *id.ID) error {
	if track == nil {
		return nil
	}
	var on bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ? AND album_id = ?)`, *track, album).Scan(&on); err != nil {
		return fmt.Errorf("read the reported track: %w", err)
	}
	if !on {
		return errOtherAlbum
	}
	return nil
}

// reportColumns select what [scanReported] reads from a query with
// reportJoins. The CROSS JOIN is there for the reason
// [queue.CountWaiting] gives.
const (
	reportColumns = `i.id, i.report_kind, i.opened_at, a.id, a.title, a.artist, a.cover_hash,
		t.id, coalesce(t.disc, 0), coalesce(t.track, 0), coalesce(t.title, '')`
	reportJoins = ` FROM queue_items i CROSS JOIN albums a ON a.id = i.album_id LEFT JOIN tracks t ON t.id = i.track_id`
)

// A reported is what a report's two readers, its reporter and an admin,
// both read.
type reported struct {
	id    id.ID
	kind  string
	at    time.Time
	album ops.ReportedAlbum
	track *ops.AlbumTrack
}

// scanReported reads a row of reportColumns, then the columns after them
// into more.
func scanReported(rows *sql.Rows, more ...any) (reported, error) {
	var r reported
	var opened int64
	var cover []byte
	var track *id.ID
	var on ops.AlbumTrack
	if err := rows.Scan(append([]any{&r.id, &r.kind, &opened, &r.album.AlbumID, &r.album.Title, &r.album.Artist, &cover,
		&track, &on.Disc, &on.Number, &on.Title}, more...)...); err != nil {
		return reported{}, err
	}
	r.at = store.TimeFromMicros(opened)
	r.album.CoverHash = coverHash(cover)
	if track != nil {
		on.TrackID = *track
		r.track = &on
	}
	return r, nil
}

// ListMyReports implements [ops.Queue].
func (s *Service) ListMyReports(ctx context.Context, actor identity.Actor, _ ops.ListMyReportsRequest) (ops.ListMyReportsResponse, error) {
	caller := actor.UserID()
	viewer, err := catalog.ViewerOf(ctx, s.h, caller)
	if err != nil {
		return ops.ListMyReportsResponse{}, err
	}
	reports, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (ops.MyReport, error) {
		var mine ops.MyReport
		var closed *int64
		r, err := scanReported(rows, &mine.Outcome, &mine.By, &closed, &mine.Answer)
		if err != nil {
			return ops.MyReport{}, err
		}
		mine.ReportID, mine.Kind, mine.Album, mine.Track, mine.ReportedAt = r.id, r.kind, r.album, r.track, r.at
		if closed != nil {
			at := store.TimeFromMicros(*closed)
			mine.ClosedAt = &at
		}
		return mine, nil
	}, `SELECT `+reportColumns+`, coalesce(i.outcome, 'open'), coalesce(d.display_name, ''), i.closed_at, coalesce(i.answer, '')`+
		reportJoins+` LEFT JOIN users d ON d.id = i.decided_by
		WHERE i.kind = 'report' AND i.user_id = ? AND `+catalog.VisibleAlbum+`
		ORDER BY i.opened_at DESC, i.id DESC LIMIT ?`, caller, string(viewer), maxReports)
	if err != nil {
		return ops.ListMyReportsResponse{}, fmt.Errorf("list the caller's reports: %w", err)
	}
	return ops.ListMyReportsResponse{Reports: reports}, nil
}

// waitingReports lists the reports that wait for admin, the oldest
// first.
func (s *Service) waitingReports(ctx context.Context, admin identity.UserID) ([]ops.WaitingReport, error) {
	viewer, err := catalog.ViewerOf(ctx, s.h, admin)
	if err != nil {
		return nil, err
	}
	reports, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (ops.WaitingReport, error) {
		var w ops.WaitingReport
		r, err := scanReported(rows, &w.Who, &w.Note)
		if err != nil {
			return ops.WaitingReport{}, err
		}
		w.ReportID, w.Kind, w.Album, w.Track, w.ReportedAt = r.id, r.kind, r.album, r.track, r.at
		return w, nil
	}, `SELECT `+reportColumns+`, u.display_name, coalesce(i.note, '')`+reportJoins+` JOIN users u ON u.id = i.user_id
		WHERE `+queue.ReportWaits+` ORDER BY i.opened_at, i.id`, string(viewer))
	if err != nil {
		return nil, fmt.Errorf("list the reports that wait: %w", err)
	}
	return reports, nil
}

// AnswerReport implements [ops.Queue].
func (s *Service) AnswerReport(ctx context.Context, actor identity.Actor, req ops.AnswerReportRequest) (ops.AnswerReportResponse, error) {
	answer, err := queue.CleanNote(req.Note)
	if err != nil {
		return ops.AnswerReportResponse{}, refusal(err)
	}
	if !strings.ContainsFunc(answer, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }) {
		return ops.AnswerReportResponse{}, ops.NewError(ops.CodeInvalidRequest, "note must say something to the reporter")
	}
	return ops.AnswerReportResponse{}, s.closeReport(ctx, actor.UserID(), req.ReportID, queue.ReportAnswered, answer)
}

// DismissReport implements [ops.Queue].
func (s *Service) DismissReport(ctx context.Context, actor identity.Actor, req ops.DismissReportRequest) (ops.DismissReportResponse, error) {
	answer, err := queue.CleanNote(req.Note)
	if err != nil {
		return ops.DismissReportResponse{}, refusal(err)
	}
	return ops.DismissReportResponse{}, s.closeReport(ctx, actor.UserID(), req.ReportID, queue.ReportDismissed, answer)
}

// closeReport closes report as admin decided. The write can wait for
// another one that demotes the admin or closes the report, so both are
// read under the write lock.
func (s *Service) closeReport(ctx context.Context, admin identity.UserID, report id.ID, outcome queue.ReportOutcome, answer string) error {
	viewer, err := catalog.ViewerOf(ctx, s.h, admin)
	if err != nil {
		return err
	}
	return s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := member.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		var decided ops.Decided
		err := tx.QueryRow(ctx, `SELECT coalesce(i.outcome, ''), coalesce(d.display_name, '')
			FROM queue_items i JOIN albums a ON a.id = i.album_id LEFT JOIN users d ON d.id = i.decided_by
			WHERE i.id = ? AND i.kind = 'report' AND `+catalog.VisibleAlbum, report, string(viewer)).Scan(&decided.Outcome, &decided.By)
		if errors.Is(err, sql.ErrNoRows) {
			return ops.NewError(ops.CodeNotFound, "no report you can see has that report_id")
		}
		if err != nil {
			return fmt.Errorf("read the report: %w", err)
		}
		if decided.Outcome != "" {
			closed := ops.NewError(ops.CodeConflict, "an admin already closed this report")
			closed.Decided = &decided
			return closed
		}
		return queue.CloseReport(ctx, tx, report, admin, outcome, answer, s.now().UnixMicro())
	})
}

// write runs fn under the store's write lock and maps its failure to
// the answer.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return refusal(s.h.Update(ctx, fn))
}

// refusal maps a failed write to its answer, wrapped around err so the
// log keeps the cause. An error no case names is returned as it is.
func refusal(err error) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, queue.ErrNoteTooLong):
		answer = ops.NewError(ops.CodeInvalidRequest, fmt.Sprintf("note must be at most %d characters", queue.MaxNote))
	case errors.Is(err, queue.ErrReportKind):
		answer = ops.NewError(ops.CodeInvalidRequest, queue.ErrReportKind.Error())
	case errors.Is(err, errOtherAlbum):
		answer = ops.NewError(ops.CodeInvalidRequest, "track_id names no track of the album")
	case errors.Is(err, catalog.ErrNotFound):
		answer = ops.NewError(ops.CodeNotFound, "no album you can see has that album_id").WithDetail(ops.DetailAlbumGone)
	case errors.Is(err, queue.ErrReported):
		answer = ops.NewError(ops.CodeConflict, "you already reported this").WithDetail(ops.DetailAlreadyReported)
	case errors.Is(err, errNotMember):
		answer = ops.NewError(ops.CodeForbidden, "only a member can report a problem")
	case errors.Is(err, member.ErrActorNotAdmin):
		answer = ops.NewError(ops.CodeForbidden, "only an admin can close a report")
	case errors.Is(err, store.ErrWriteBusy), errors.Is(err, context.DeadlineExceeded):
		answer = ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
