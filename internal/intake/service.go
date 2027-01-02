package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// maxStoreURL and maxSourceNote are the longest store URL and source
// note a submission keeps, in bytes.
const (
	maxStoreURL   = 2048
	maxSourceNote = 2048
)

// A Service is the submission and repair operations over the store. It
// implements [ops.Submissions] and [ops.Repairs], taking the caller only
// from the actor. [Intake.Service] builds it over the intake's one
// writer.
type Service struct {
	in     *Intake
	subs   *submissions
	limits settings.Reader[limits]
}

var (
	_ ops.Submissions = (*Service)(nil)
	_ ops.Repairs     = (*Service)(nil)
)

// CreateSubmission implements [ops.Submissions].
func (s *Service) CreateSubmission(ctx context.Context, actor identity.Actor, req ops.CreateSubmissionRequest) (ops.CreateSubmissionResponse, error) {
	unit, container := gate.Unit(req.VerdictUnit), gate.Container(req.Container)
	switch {
	case unit != gate.UnitAlbum && unit != gate.UnitTrack:
		return ops.CreateSubmissionResponse{}, ops.NewError(ops.CodeInvalidRequest, `verdict_unit must be "album" or "track"`)
	case container != gate.ContainerFiles && container != gate.ContainerZip:
		return ops.CreateSubmissionResponse{}, ops.NewError(ops.CodeInvalidRequest, `container must be "files" or "zip"`)
	case !validStoreURL(req.StoreURL):
		return ops.CreateSubmissionResponse{}, ops.NewError(ops.CodeInvalidRequest,
			fmt.Sprintf("store_url must be an absolute https URL with a host, at most %d bytes", maxStoreURL)).
			WithDetail(ops.DetailStoreURL)
	case len(req.SourceNote) > maxSourceNote:
		return ops.CreateSubmissionResponse{}, ops.NewError(ops.CodeInvalidRequest,
			fmt.Sprintf("source_note must be at most %d bytes", maxSourceNote))
	}
	n, err := createNames(req, unit, container)
	if err != nil {
		return ops.CreateSubmissionResponse{}, err
	}
	lim, err := s.limits(ctx)
	if err != nil {
		return ops.CreateSubmissionResponse{}, fmt.Errorf("read intake limits: %w", err)
	}
	// A manifest past the file count is refused for that alone before
	// create waits on the write lock, so an oversized manifest costs the
	// lock nothing. One within the count is checked whole under the lock.
	if len(req.Files) > lim.policy.MaxFiles {
		return ops.CreateSubmissionResponse{}, createError(&manifestError{rejects: gate.Rejects{
			Submission: []reject.Reason{reject.Of(reject.TooManyFiles)},
		}})
	}

	n.manifest = gate.Manifest{Unit: unit, Container: container, Source: req.Source}
	for _, f := range req.Files {
		n.manifest.Files = append(n.manifest.Files, gate.ManifestFile{Path: f.Path, Size: f.Size})
	}
	n.sourceNote, n.storeURL = req.SourceNote, req.StoreURL
	c, err := s.subs.create(ctx, actor.UserID(), n, lim)
	if err != nil {
		return ops.CreateSubmissionResponse{}, createError(err)
	}

	resp := ops.CreateSubmissionResponse{SubmissionID: c.id, Files: make([]ops.CreatedFile, 0, len(c.files))}
	for _, f := range c.files {
		resp.Files = append(resp.Files, ops.CreatedFile{Path: f.path, FileID: f.id})
	}
	return resp, nil
}

// createNames checks create's route and every name it carries, and
// returns them as the request create takes, with no manifest yet. An
// album takes the unlisted route only when it names it, and then needs
// an artist and an album. Each loose music file of separate tracks
// needs an artist and a title: a ZIP's one file is the archive, and any
// other file is refused as an extra. Names that total more than
// [maxEnteredNamesBytes] are refused with no detail, after any fault in
// one name.
func createNames(req ops.CreateSubmissionRequest, unit gate.Unit, container gate.Container) (submissionRequest, error) {
	var n submissionRequest
	switch req.Route {
	case "":
	case string(routeUnlisted):
		if unit != gate.UnitAlbum {
			return n, ops.NewError(ops.CodeInvalidRequest, `only an album names route "unlisted"`)
		}
		n.route = routeUnlisted
	default:
		return n, ops.NewError(ops.CodeInvalidRequest, `route must be "" or "unlisted"`)
	}
	var err error
	if n.entered, err = checkEntered(req.EnteredArtist, req.EnteredAlbum, req.EnteredYear, req.EnteredKind, n.route == routeUnlisted); err != nil {
		return n, err
	}
	total := len(n.entered.artist) + len(n.entered.album)
	n.files = make([]fileNames, len(req.Files))
	for i, f := range req.Files {
		track := unit == gate.UnitTrack && container == gate.ContainerFiles && gate.IsAudio(f.Path)
		if n.files[i].artist, err = artistField.check(f.EnteredArtist, track); err != nil {
			return n, err
		}
		if n.files[i].title, err = titleField.check(f.EnteredTitle, track); err != nil {
			return n, err
		}
		total += len(n.files[i].artist) + len(n.files[i].title)
	}
	if total > maxEnteredNamesBytes {
		return n, ops.NewError(ops.CodeInvalidRequest,
			fmt.Sprintf("the entered names must total at most %d bytes", maxEnteredNamesBytes))
	}
	return n, nil
}

// checkEntered checks an album's entered names, year, and kind, requiring
// both names when required, and returns the names trimmed of surrounding
// space.
func checkEntered(artist, album string, year *int, kind string, required bool) (entered, error) {
	form := entered{year: year, kind: kind}
	var err error
	if form.artist, err = artistField.check(artist, required); err != nil {
		return entered{}, err
	}
	if form.album, err = albumField.check(album, required); err != nil {
		return entered{}, err
	}
	if year != nil && (*year < 1000 || *year > 9999) {
		return entered{}, ops.NewError(ops.CodeInvalidRequest, "entered_year must be from 1000 to 9999").
			WithDetail(ops.DetailEnteredYear)
	}
	if kind != "" && !slices.Contains(enteredKinds, kind) {
		return entered{}, ops.NewError(ops.CodeInvalidRequest, "entered_kind must be one of "+strings.Join(enteredKinds, ", "))
	}
	return form, nil
}

// validStoreURL reports whether raw is empty, which stores nothing, or
// an absolute https URL with a host within [maxStoreURL] bytes. The
// prefix is checked byte for byte, as the store's CHECK means it:
// url.Parse lower-cases the scheme, and the CHECK's LIKE ignores case.
func validStoreURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= maxStoreURL && strings.HasPrefix(raw, "https://") && u.Hostname() != ""
}

// createError maps what create returns to the wire: a client's malformed
// manifest, its refusals with their reasons, a busy store, or the error
// unchanged for a server fault.
func createError(err error) error {
	var manifest *manifestError
	var limit *limitError
	switch {
	case errors.Is(err, gate.ErrMalformedManifest):
		return ops.NewError(ops.CodeInvalidRequest, err.Error()).WithDetail(ops.DetailManifest)
	case errors.Is(err, gate.ErrExtraInTracks):
		return ops.NewError(ops.CodeInvalidRequest, err.Error()).WithDetail(ops.DetailExtra)
	case errors.As(err, &manifest):
		rejects := ops.Rejects{Submission: manifest.rejects.Submission, Files: make([]ops.FileReason, 0, len(manifest.rejects.Files))}
		if rejects.Submission == nil {
			rejects.Submission = []reject.Reason{}
		}
		for _, f := range manifest.rejects.Files {
			rejects.Files = append(rejects.Files, ops.FileReason{Path: validUTF8(f.Path), Reason: f.Reason})
		}
		return ops.NewError(ops.CodeInvalidRequest, "the manifest was refused").WithRejects(rejects)
	case errors.As(err, &limit):
		reason := reject.Of(limit.code)
		rejects := ops.Rejects{Submission: []reject.Reason{reason}, Files: []ops.FileReason{}}
		if limit.code == reject.CouldNotCheck {
			return fmt.Errorf("%w: %w", ops.NewError(ops.CodeUnavailable, reason.Friendly).WithRejects(rejects), limit.err)
		}
		return ops.NewError(ops.CodeConflict, reason.Friendly).WithRejects(rejects)
	}
	return writeFault(err)
}

// writeFault maps a write the store could not take. A busy store is the
// caller's to retry; any other error is the server failing and answers
// internal.
func writeFault(err error) error {
	if errors.Is(err, store.ErrWriteBusy) || errors.Is(err, context.DeadlineExceeded) {
		return ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	}
	return err
}

// ListSubmissions implements [ops.Submissions].
func (s *Service) ListSubmissions(ctx context.Context, actor identity.Actor, _ ops.ListSubmissionsRequest) (ops.ListSubmissionsResponse, error) {
	uploader := actor.UserID()
	hold, err := s.in.Hold(ctx)
	if err != nil {
		return ops.ListSubmissionsResponse{}, fmt.Errorf("read the hold: %w", err)
	}
	list, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (ops.SubmissionSummary, error) {
		var createdAt, updatedAt int64
		var candidate sql.NullString
		var named namedColumn
		var ask askColumn
		var sum ops.SubmissionSummary
		if err := rows.Scan(&sum.SubmissionID, &sum.State, &sum.VerdictUnit, &createdAt, &updatedAt,
			&sum.Artist, &sum.Album, &sum.Route, &sum.EnteredKind, &sum.TrackCount, &candidate,
			&named.id, &named.release, &sum.NamedDropped,
			&ask.openedAt, &ask.note, &ask.outcome, &ask.by, &ask.answer, &ask.closedAt, &sum.NotAddedBy); err != nil {
			return sum, err
		}
		sum.CreatedAt, sum.UpdatedAt = store.TimeFromMicros(createdAt), store.TimeFromMicros(updatedAt)
		sum.ExpiresAt, sum.Ask = expiresAt(sum.State, sum.UpdatedAt, hold), ask.read()
		missing, err := missingTracks(candidate)
		if err != nil {
			return sum, err
		}
		sum.MissingCount = len(missing)
		sum.NamedRelease, err = named.read()
		return sum, err
	}, `SELECT s.id, s.state, s.verdict_unit, s.created_at, s.updated_at, `+shownColumns+`, coalesce(s.entered_kind, ''), `+countColumns+`, `+namedColumns+`, `+askColumns+`, `+notAddedByColumn+`
		FROM submissions s JOIN collections c ON c.id = s.collection_id`+askJoin+`
		WHERE s.user_id = ? ORDER BY s.created_at DESC, s.id DESC`, uploader)
	if err != nil {
		return ops.ListSubmissionsResponse{}, fmt.Errorf("list submissions: %w", err)
	}
	outcomes, err := s.outcomes(ctx, `s.user_id = ?`, uploader)
	if err != nil {
		return ops.ListSubmissionsResponse{}, err
	}
	for i := range list {
		sum := &list[i]
		o := outcomes[sum.SubmissionID].in(state(sum.State))
		sum.Added, sum.DroppedExtras, sum.DroppedCount = o.added, o.dropped, o.droppedCount
	}
	return ops.ListSubmissionsResponse{Submissions: list}, nil
}

// notAddedByColumn selects the display name of the admin who dropped a
// submission's stopped album, whose id only that drop leaves on the
// rejected event, or "".
const notAddedByColumn = `coalesce((SELECT a.display_name FROM submission_events e JOIN users a ON a.id = unhex(e.detail)
		WHERE e.submission_id = s.id AND e.kind = '` + string(stateRejected) + `'), '')`

// trackCountColumn counts a submission's audio files that no check
// refused.
const trackCountColumn = `(SELECT count(*) FROM submission_files f WHERE f.submission_id = s.id
		AND f.role = '` + string(roleAudio) + `' AND f.verdict IS NULL)`

// countColumns select a submission's track count and, for an accepted
// album, the stored match [missingTracks] reads.
const countColumns = trackCountColumn + `,
	CASE WHEN s.state = '` + string(stateAccepted) + `' THEN s.match_candidate END`

// missingTracks returns the tracks of candidate's stored release that no
// pair names, in the release's order. A NULL candidate, or one that
// stores no release, as an unlisted or a pushed-back album's does, has
// none. One that does not parse is an error, so a damaged row never
// reads as a complete album.
func missingTracks(candidate sql.NullString) ([]ops.MissingTrack, error) {
	if !candidate.Valid {
		return nil, nil
	}
	var mc matchCandidate
	if err := json.Unmarshal([]byte(candidate.String), &mc); err != nil {
		return nil, fmt.Errorf("read stored match: %w", err)
	}
	if mc.Release == nil {
		return nil, nil
	}
	paired := make(map[int]bool, len(mc.Pairs))
	for _, p := range mc.Pairs {
		paired[p.Track] = true
	}
	var missing []ops.MissingTrack
	for i, t := range mc.Release.Tracks {
		// A pregap track sits at position 0, which the gate never
		// passes, so no upload could hold it.
		if !paired[i+1] && t.Track > 0 {
			missing = append(missing, ops.MissingTrack{Disc: t.Disc, Position: t.Track, Title: t.Title, Length: t.Length})
		}
	}
	return missing, nil
}

// GetSubmission implements [ops.Submissions].
func (s *Service) GetSubmission(ctx context.Context, actor identity.Actor, req ops.GetSubmissionRequest) (ops.GetSubmissionResponse, error) {
	if err := namesSubmission(req.SubmissionID); err != nil {
		return ops.GetSubmissionResponse{}, err
	}
	return s.status(ctx, actor.UserID(), req.SubmissionID)
}

// RetrySubmission implements [ops.Submissions].
func (s *Service) RetrySubmission(ctx context.Context, actor identity.Actor, req ops.RetrySubmissionRequest) (ops.RetrySubmissionResponse, error) {
	status, err := s.act(ctx, actor.UserID(), req.SubmissionID, s.subs.retry)
	return ops.RetrySubmissionResponse(status), err
}

// RouteUnlisted implements [ops.Submissions].
func (s *Service) RouteUnlisted(ctx context.Context, actor identity.Actor, req ops.RouteUnlistedRequest) (ops.RouteUnlistedResponse, error) {
	form, err := checkEntered(req.EnteredArtist, req.EnteredAlbum, req.EnteredYear, req.EnteredKind, true)
	if err != nil {
		return ops.RouteUnlistedResponse{}, err
	}
	status, err := s.act(ctx, actor.UserID(), req.SubmissionID,
		func(ctx context.Context, uploader identity.UserID, sub id.ID) error {
			return s.subs.routeUnlisted(ctx, uploader, sub, form)
		})
	return ops.RouteUnlistedResponse(status), err
}

// CancelSubmission implements [ops.Submissions].
func (s *Service) CancelSubmission(ctx context.Context, actor identity.Actor, req ops.CancelSubmissionRequest) (ops.CancelSubmissionResponse, error) {
	status, err := s.act(ctx, actor.UserID(), req.SubmissionID, s.subs.cancel)
	return ops.CancelSubmissionResponse(status), err
}

// act runs one of the uploader's actions on submission sub and answers
// the submission as it stands afterwards.
func (s *Service) act(ctx context.Context, uploader identity.UserID, sub id.ID,
	action func(ctx context.Context, uploader identity.UserID, sub id.ID) error) (ops.GetSubmissionResponse, error) {
	if err := namesSubmission(sub); err != nil {
		return ops.GetSubmissionResponse{}, err
	}
	if err := action(ctx, uploader, sub); err != nil {
		return ops.GetSubmissionResponse{}, actionError(err)
	}
	return s.status(ctx, uploader, sub)
}

// actionError maps a refused action to the wire. The submission is the
// caller's own whenever it is found, so naming that its state forbids
// the action leaks nothing.
func actionError(err error) error {
	switch {
	case errors.Is(err, errNotFound):
		return notFound()
	case errors.Is(err, errWrongState):
		return ops.NewError(ops.CodeConflict, "the submission is not in a state this action applies to")
	}
	return writeFault(err)
}

// notFound is the one answer for an unknown id and another member's.
func notFound() error { return ops.NewError(ops.CodeNotFound, "no such submission") }

// namesSubmission refuses the zero id, which no submission holds. The
// decoder has already refused any text that does not spell an id, and
// it leaves an absent or null submission_id as the zero id.
func namesSubmission(sub id.ID) error {
	if sub.IsZero() {
		return ops.NewError(ops.CodeInvalidRequest, "submission_id is missing or names no submission")
	}
	return nil
}

// status reads submission sub as uploader's. Another member's submission
// reads as one that does not exist.
func (s *Service) status(ctx context.Context, uploader identity.UserID, sub id.ID) (ops.GetSubmissionResponse, error) {
	var out ops.GetSubmissionResponse
	var coll id.ID
	var createdAt, updatedAt int64
	var candidate sql.NullString
	var named namedColumn
	var ask askColumn
	err := s.subs.store.QueryRow(ctx, `SELECT s.state, s.verdict_unit, s.container, s.source, s.collection_id,
		s.created_at, s.updated_at, `+shownColumns+`, coalesce(s.entered_kind, ''), `+countColumns+`, `+namedColumns+`, `+askColumns+`, `+notAddedByColumn+`
		FROM submissions s JOIN collections c ON c.id = s.collection_id`+askJoin+`
		WHERE s.id = ? AND s.user_id = ?`, sub, uploader).
		Scan(&out.State, &out.VerdictUnit, &out.Container, &out.Source, &coll, &createdAt, &updatedAt,
			&out.Artist, &out.Album, &out.Route, &out.EnteredKind, &out.TrackCount, &candidate,
			&named.id, &named.release, &out.NamedDropped,
			&ask.openedAt, &ask.note, &ask.outcome, &ask.by, &ask.answer, &ask.closedAt, &out.NotAddedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return out, notFound()
	}
	if err != nil {
		return out, fmt.Errorf("read submission: %w", err)
	}
	if out.MissingTracks, err = missingTracks(candidate); err != nil {
		return out, err
	}
	out.MissingCount = len(out.MissingTracks)
	if out.NamedRelease, err = named.read(); err != nil {
		return out, err
	}
	out.SubmissionID, out.CreatedAt, out.UpdatedAt = sub, store.TimeFromMicros(createdAt), store.TimeFromMicros(updatedAt)
	hold, err := s.in.Hold(ctx)
	if err != nil {
		return out, fmt.Errorf("read the hold: %w", err)
	}
	out.ExpiresAt, out.Ask = expiresAt(out.State, out.UpdatedAt, hold), ask.read()
	outcomes, err := s.outcomes(ctx, `s.id = ? AND s.user_id = ?`, sub, uploader)
	if err != nil {
		return out, err
	}
	o := outcomes[sub].in(state(out.State))
	out.Added, out.DroppedExtras, out.DroppedCount = o.added, o.dropped, o.droppedCount

	reasons := &reasonReader{svc: s, collection: coll}
	if out.Events, err = s.events(ctx, sub, reasons); err != nil {
		return out, err
	}

	files, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (storedFile, error) {
		var f storedFile
		var path []byte
		if err := rows.Scan(&f.FileID, &path, &f.Size, &f.Received, &f.verdict, &f.EnteredArtist, &f.EnteredTitle); err != nil {
			return f, err
		}
		f.Path = validUTF8(string(path))
		return f, nil
	}, `SELECT id, rel_path, size, received_at IS NOT NULL, verdict, coalesce(entered_artist, ''),
		coalesce(entered_title, '') FROM submission_files WHERE submission_id = ? ORDER BY rel_path`, sub)
	if err != nil {
		return out, fmt.Errorf("read submission files: %w", err)
	}
	out.Files = make([]ops.SubmissionFile, 0, len(files))
	for _, f := range files {
		if f.verdict.Valid {
			r, err := reasons.read(ctx, f.verdict.String)
			if err != nil {
				return out, err
			}
			f.Reason = &r
		}
		out.Files = append(out.Files, f.SubmissionFile)
	}

	warnings, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (storedWarning, error) {
		var w storedWarning
		var subject []byte
		if err := rows.Scan(&w.code, &subject); err != nil {
			return w, err
		}
		if subject != nil {
			name := validUTF8(string(subject))
			w.Subject = &name
		}
		return w, nil
	}, `SELECT code, subject FROM submission_warnings WHERE submission_id = ? ORDER BY at, subject IS NOT NULL, code, subject`, sub)
	if err != nil {
		return out, fmt.Errorf("read submission warnings: %w", err)
	}
	out.Warnings = make([]ops.SubmissionWarning, 0, len(warnings))
	for _, w := range warnings {
		if w.Reason, err = reasons.read(ctx, w.code); err != nil {
			return out, err
		}
		out.Warnings = append(out.Warnings, w.SubmissionWarning)
	}
	return out, nil
}

// events reads submission sub's events in order, their reasons through
// reasons.
func (s *Service) events(ctx context.Context, sub id.ID, reasons *reasonReader) ([]ops.SubmissionEvent, error) {
	events, err := store.QueryAll(ctx, s.subs.store, func(rows *sql.Rows) (storedEvent, error) {
		var at int64
		var ev storedEvent
		if err := rows.Scan(&at, &ev.Kind, &ev.reason); err != nil {
			return ev, err
		}
		ev.At = store.TimeFromMicros(at)
		return ev, nil
	}, `SELECT at, kind, reason FROM submission_events WHERE submission_id = ? ORDER BY seq`, sub)
	if err != nil {
		return nil, fmt.Errorf("read submission events: %w", err)
	}
	out := make([]ops.SubmissionEvent, 0, len(events))
	for _, ev := range events {
		// The column carries no CHECK, so a text that names no code is
		// an event with no reason rather than an error.
		if _, ok := reject.Lookup(reject.Code(ev.reason.String)); ok {
			r, err := reasons.read(ctx, ev.reason.String)
			if err != nil {
				return nil, err
			}
			ev.Reason = &r
		}
		out = append(out, ev.SubmissionEvent)
	}
	return out, nil
}

// storedEvent, storedFile, and storedWarning carry a row's stored code
// beside the wire value, which is rendered once the query's rows are
// closed.
type storedEvent struct {
	ops.SubmissionEvent
	reason sql.NullString
}

type storedFile struct {
	ops.SubmissionFile
	verdict sql.NullString
}

type storedWarning struct {
	ops.SubmissionWarning
	code string
}

// A reasonReader renders the reject codes stored for one submission. The
// format a bad_extension verdict names is the submission's effective
// allowlist, read the first time one is rendered.
type reasonReader struct {
	svc        *Service
	collection id.ID
	allowlist  []string
}

func (r *reasonReader) read(ctx context.Context, code string) (reject.Reason, error) {
	reason, ok := reject.Lookup(reject.Code(code))
	if !ok {
		// A stored verdict this build cannot render must not read as a
		// pass.
		return reject.Reason{}, fmt.Errorf("stored reject code %q is outside the reject set", code)
	}
	if reason.Code != reject.BadExtension {
		return reason, nil
	}
	if r.allowlist == nil {
		lim, err := r.svc.limits(ctx)
		if err != nil {
			return reject.Reason{}, fmt.Errorf("read intake limits: %w", err)
		}
		r.allowlist, err = effectiveAllowlist(r.svc.subs.store.QueryRow(ctx, collectionAllowlist, r.collection), lim.policy.Allowlist)
		if err != nil {
			return reject.Reason{}, err
		}
	}
	return reject.BadExtensionFor(r.allowlist), nil
}

// validUTF8 renders a stored path or name that need not be UTF-8.
func validUTF8(s string) string { return strings.ToValidUTF8(s, "�") }
