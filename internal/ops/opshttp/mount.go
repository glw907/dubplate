package opshttp

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/serve"
)

// A Verifier admits one request to the mount. It reads whatever
// credential the request carries, may set a refreshed credential on w,
// and answers the actor the call proceeds as and the privilege that
// actor holds. A refused credential wraps [ops.CodeUnauthenticated],
// which the mount answers 401 unauthenticated; any other verifier error
// is the server failing and answers 500. A verifier logs its own
// failures: the mount never writes an error's text, which may name a
// member.
type Verifier func(w http.ResponseWriter, r *http.Request) (identity.Actor, ops.Privilege, error)

// A route serves one operation to a caller the mount's verifier
// admitted.
type route func(w http.ResponseWriter, r *http.Request, actor identity.Actor, granted ops.Privilege)

// A mount serves each operation as POST <prefix>/api/v1/<name>. It
// dispatches by exact path itself rather than through [http.ServeMux],
// whose method-mismatch and not-found answers are plain text, so that
// every answer carries the JSON error shape.
type mount struct {
	base   string
	verify Verifier
	log    *slog.Logger
	routes map[ops.Op]route
	// gates bounds each operation bodySlots names.
	gates map[ops.Op]*bodyGate
}

// NewMount returns the handler for the cookie mount's subtree api,
// which the serve shell hands the full path, prefix included. It cuts
// <prefix>/api/v1/ itself rather than through [http.StripPrefix], whose
// mismatch answer is plain text, and answers every other path under api
// with a JSON not_found before it verifies anyone: the document is
// public, so the order reveals nothing, and the owned prefix ends here
// whatever a later route does.
//
// Every operation runs as the actor verify admits and never as a field
// of the request. prefix is the shell's owned prefix. NewMount fails on
// a nil admin, submissions, pictures, app passwords, app password
// admin, volume, playlist, caller, album note, queue, repair, or
// genre implementation, verifier, or logger, and on the zero Prefix.
func NewMount(admin ops.Admin, subs ops.Submissions, pics ops.Pictures, passwords ops.AppPasswords, passwordAdmin ops.AppPasswordAdmin,
	volume ops.Volume, playlists ops.Playlists, me ops.Me, albumNotes ops.AlbumNotes, queue ops.Queue, repairs ops.Repairs,
	genres ops.Genres, prefix serve.Prefix, verify Verifier, log *slog.Logger) (http.Handler, error) {
	switch {
	case verify == nil:
		return nil, errors.New("verifier is nil")
	case prefix == serve.Prefix{}:
		return nil, errors.New("prefix is the zero Prefix")
	case log == nil:
		return nil, errors.New("logger is nil")
	case admin == nil:
		return nil, errors.New("admin operations are nil")
	case subs == nil:
		return nil, errors.New("submission operations are nil")
	case pics == nil:
		return nil, errors.New("picture operations are nil")
	case passwords == nil:
		return nil, errors.New("app password operations are nil")
	case passwordAdmin == nil:
		return nil, errors.New("app password admin operations are nil")
	case volume == nil:
		return nil, errors.New("volume operations are nil")
	case playlists == nil:
		return nil, errors.New("playlist operations are nil")
	case me == nil:
		return nil, errors.New("caller operations are nil")
	case albumNotes == nil:
		return nil, errors.New("album note operations are nil")
	case queue == nil:
		return nil, errors.New("queue operations are nil")
	case repairs == nil:
		return nil, errors.New("repair operations are nil")
	case genres == nil:
		return nil, errors.New("genre operations are nil")
	}
	m := &mount{base: prefix.String() + "/api/v1/", verify: verify, log: log, routes: map[ops.Op]route{}, gates: map[ops.Op]*bodyGate{}}
	for op, n := range bodySlots {
		m.gates[op] = newBodyGate(n)
	}
	handle(m, ops.OpListMembers, admin.ListMembers)
	handle(m, ops.OpAddMember, admin.AddMember)
	handle(m, ops.OpRemoveMember, admin.RemoveMember)
	handle(m, ops.OpDemoteMember, admin.DemoteMember)
	handle(m, ops.OpListSettings, admin.ListSettings)
	handle(m, ops.OpSetSetting, admin.SetSetting)
	handle(m, ops.OpResetSetting, admin.ResetSetting)
	handle(m, ops.OpListSourceTokens, admin.ListSourceTokens)
	handle(m, ops.OpSetSourceToken, admin.SetSourceToken)
	handle(m, ops.OpClearSourceToken, admin.ClearSourceToken)

	handle(m, ops.OpCreateSubmission, subs.CreateSubmission)
	handle(m, ops.OpListSubmissions, subs.ListSubmissions)
	handle(m, ops.OpGetSubmission, subs.GetSubmission)
	handle(m, ops.OpRetrySubmission, subs.RetrySubmission)
	handle(m, ops.OpRouteUnlisted, subs.RouteUnlisted)
	handle(m, ops.OpCancelSubmission, subs.CancelSubmission)
	handle(m, ops.OpAskAdmin, subs.AskAdmin)
	handle(m, ops.OpNameRelease, subs.NameRelease)
	handle(m, ops.OpDecideAsk, subs.DecideAsk)

	handleGranted(m, ops.OpGetSubmissionPictures, pics.GetSubmissionPictures)
	handleGranted(m, ops.OpUploadPicture, pics.UploadPicture)
	handleGranted(m, ops.OpSearchPictures, pics.SearchPictures)
	handleGranted(m, ops.OpSetPicture, pics.SetPicture)

	handle(m, ops.OpCreateAppPassword, passwords.CreateAppPassword)
	handle(m, ops.OpListMyAppPasswords, passwords.ListMyAppPasswords)
	handle(m, ops.OpRemoveMyAppPassword, passwords.RemoveMyAppPassword)
	handle(m, ops.OpListAppPasswords, passwordAdmin.ListAppPasswords)
	handle(m, ops.OpRemoveAppPassword, passwordAdmin.RemoveAppPassword)
	handle(m, ops.OpSetAppPasswordCap, passwordAdmin.SetAppPasswordCap)

	handle(m, ops.OpServedVolume, volume.ServedVolume)

	handle(m, ops.OpListPlaylists, playlists.ListPlaylists)
	handle(m, ops.OpSetPlaylistEditors, playlists.SetPlaylistEditors)
	handle(m, ops.OpLeavePlaylist, playlists.LeavePlaylist)

	handleGranted(m, ops.OpGetMe, me.GetMe)
	handleGranted(m, ops.OpListMyAlbums, albumNotes.ListMyAlbums)
	handleGranted(m, ops.OpSetAlbumNote, albumNotes.SetAlbumNote)

	handleGranted(m, ops.OpListWaiting, queue.ListWaiting)
	handleGranted(m, ops.OpFindAlbums, queue.FindAlbums)
	handle(m, ops.OpReportProblem, queue.ReportProblem)
	handle(m, ops.OpListMyReports, queue.ListMyReports)
	handle(m, ops.OpAnswerReport, queue.AnswerReport)
	handle(m, ops.OpDismissReport, queue.DismissReport)

	handle(m, ops.OpChangeRelease, repairs.ChangeRelease)
	handle(m, ops.OpMoveAlbum, repairs.MoveAlbum)
	handle(m, ops.OpRetryStopped, repairs.RetryStopped)
	handle(m, ops.OpDropStopped, repairs.DropStopped)

	handle(m, ops.OpListGenres, genres.ListGenres)
	handle(m, ops.OpAddGenre, genres.AddGenre)
	handle(m, ops.OpSetStyleTicked, genres.SetStyleTicked)
	return m, nil
}

// handle registers op's route on m, for an operation whose answer does
// not turn on the privilege the caller holds.
func handle[Req, Resp any](m *mount, op ops.Op, call func(context.Context, identity.Actor, Req) (Resp, error)) {
	handleGranted(m, op, func(ctx context.Context, actor identity.Actor, _ ops.Privilege, req Req) (Resp, error) {
		return call(ctx, actor, req)
	})
}

// handleGranted registers op's route on m. The route admits the caller
// before it reads the body, so a caller without op's privilege learns
// nothing from the body's shape, takes a place at op's gate when
// bodySlots bounds it, then decodes a Req, calls the
// operation as the verified actor with the privilege the verifier
// granted, and answers the result. It panics on an op [ops.PrivilegeOf]
// does not know, which no request can cause.
func handleGranted[Req, Resp any](m *mount, op ops.Op, call func(context.Context, identity.Actor, ops.Privilege, Req) (Resp, error)) {
	required, ok := ops.PrivilegeOf(op)
	if !ok {
		panic("opshttp: operation " + string(op) + " has no privilege")
	}
	gate := m.gates[op]
	m.routes[op] = func(w http.ResponseWriter, r *http.Request, actor identity.Actor, granted ops.Privilege) {
		if err := admit(op, required, actor, granted); err != nil {
			m.respond(w, op, nil, err)
			return
		}
		if gate != nil {
			release, ok := gate.take(actor.UserID())
			if !ok {
				m.respond(w, op, nil, ops.NewError(ops.CodeUnavailable, "too many uploads at once; try again").WithDetail(ops.DetailBusy))
				return
			}
			defer release()
		}
		var req Req
		if !decode(w, r, &req, bodyCap(op)) {
			return
		}
		resp, err := call(r.Context(), actor, granted, req)
		m.respond(w, op, resp, err)
	}
}

func (m *mount) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, m.base)
	if !ok {
		writeError(w, ops.CodeNotFound, "no such operation")
		return
	}
	actor, granted, err := m.verify(w, r)
	switch {
	case errors.Is(err, ops.CodeUnauthenticated):
		writeError(w, ops.CodeUnauthenticated, "no valid session")
		return
	case err != nil:
		m.log.Error("api session verification failed")
		writeError(w, ops.CodeInternal, "")
		return
	}
	fn, known := m.routes[ops.Op(name)]
	if !known {
		writeError(w, ops.CodeNotFound, "no such operation")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeErrorBody(w, http.StatusMethodNotAllowed, wireError{Code: ops.CodeInvalidRequest, Reason: "method must be POST"})
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		writeError(w, ops.CodeInvalidRequest, "a query string is not accepted")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, ops.CodeInvalidRequest, "content type must be application/json")
		return
	}
	fn(w, r, actor, granted)
}
