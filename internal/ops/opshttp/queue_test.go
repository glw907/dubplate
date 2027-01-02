package opshttp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// testRelease is a MusicBrainz release id.
const testRelease = "1f0a7f7e-7d0c-4f0e-9a39-3d3a4c1b2e55"

func (f *fakeSubmissions) AskAdmin(_ context.Context, actor identity.Actor, req ops.AskAdminRequest) (ops.AskAdminResponse, error) {
	return answer[ops.AskAdminResponse](f.answers, &f.calls, ops.OpAskAdmin, actor, req)
}

func (f *fakeSubmissions) NameRelease(_ context.Context, actor identity.Actor, req ops.NameReleaseRequest) (ops.NameReleaseResponse, error) {
	return answer[ops.NameReleaseResponse](f.answers, &f.calls, ops.OpNameRelease, actor, req)
}

func (f *fakeSubmissions) DecideAsk(_ context.Context, actor identity.Actor, req ops.DecideAskRequest) (ops.DecideAskResponse, error) {
	return answer[ops.DecideAskResponse](f.answers, &f.calls, ops.OpDecideAsk, actor, req)
}

// A fakeQueue is the queue seam's counterpart to fakeAdmin. It also
// records the privilege each call was granted.
type fakeQueue struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
	granted []ops.Privilege
}

func (f *fakeQueue) ListWaiting(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.ListWaitingRequest) (ops.ListWaitingResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.ListWaitingResponse](f.answers, &f.calls, ops.OpListWaiting, actor, req)
}

func (f *fakeQueue) FindAlbums(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.FindAlbumsRequest) (ops.FindAlbumsResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.FindAlbumsResponse](f.answers, &f.calls, ops.OpFindAlbums, actor, req)
}

func (f *fakeQueue) ReportProblem(_ context.Context, actor identity.Actor, req ops.ReportProblemRequest) (ops.ReportProblemResponse, error) {
	return answer[ops.ReportProblemResponse](f.answers, &f.calls, ops.OpReportProblem, actor, req)
}

func (f *fakeQueue) ListMyReports(_ context.Context, actor identity.Actor, req ops.ListMyReportsRequest) (ops.ListMyReportsResponse, error) {
	return answer[ops.ListMyReportsResponse](f.answers, &f.calls, ops.OpListMyReports, actor, req)
}

func (f *fakeQueue) AnswerReport(_ context.Context, actor identity.Actor, req ops.AnswerReportRequest) (ops.AnswerReportResponse, error) {
	return answer[ops.AnswerReportResponse](f.answers, &f.calls, ops.OpAnswerReport, actor, req)
}

func (f *fakeQueue) DismissReport(_ context.Context, actor identity.Actor, req ops.DismissReportRequest) (ops.DismissReportResponse, error) {
	return answer[ops.DismissReportResponse](f.answers, &f.calls, ops.OpDismissReport, actor, req)
}

// A fakeRepairs is the repair seam's counterpart to fakeAdmin.
type fakeRepairs struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakeRepairs) ChangeRelease(_ context.Context, actor identity.Actor, req ops.ChangeReleaseRequest) (ops.ChangeReleaseResponse, error) {
	return answer[ops.ChangeReleaseResponse](f.answers, &f.calls, ops.OpChangeRelease, actor, req)
}

func (f *fakeRepairs) MoveAlbum(_ context.Context, actor identity.Actor, req ops.MoveAlbumRequest) (ops.MoveAlbumResponse, error) {
	return answer[ops.MoveAlbumResponse](f.answers, &f.calls, ops.OpMoveAlbum, actor, req)
}

func (f *fakeRepairs) RetryStopped(_ context.Context, actor identity.Actor, req ops.RetryStoppedRequest) (ops.RetryStoppedResponse, error) {
	return answer[ops.RetryStoppedResponse](f.answers, &f.calls, ops.OpRetryStopped, actor, req)
}

func (f *fakeRepairs) DropStopped(_ context.Context, actor identity.Actor, req ops.DropStoppedRequest) (ops.DropStoppedResponse, error) {
	return answer[ops.DropStoppedResponse](f.answers, &f.calls, ops.OpDropStopped, actor, req)
}

// queueSuccesses configures every queue operation to succeed, its lists
// holding one entry with every field and one with the fewest.
func queueSuccesses() map[ops.Op]fakeAnswer {
	album := ops.ReportedAlbum{AlbumID: testID, Title: "Super Ape", Artist: "Lee Perry", CoverHash: new(testHash)}
	bare := ops.ReportedAlbum{AlbumID: testID, Title: "Mile High", Artist: "The Pines"}
	track := ops.AlbumTrack{TrackID: testID, Disc: 1, Number: 3, Title: "Dread Lion"}
	return map[ops.Op]fakeAnswer{
		ops.OpListWaiting: {resp: ops.ListWaitingResponse{
			HoldDays: 7,
			Asks: []ops.WaitingAsk{
				{SubmissionID: testID, Who: "Mara", AskedAt: annAnchor, Note: "A radio session.", Artist: "The Pines", Album: "Live 1998", TrackCount: 11,
					EnteredArtist: "The Pines", EnteredAlbum: "Live 1998", EnteredYear: new(1998), EnteredKind: "live",
					Closest: []ops.ClosestRelease{{ReleaseID: testRelease, Artist: "The Pines", Album: "Live"}}, DroppedBy: "June"},
				{SubmissionID: testID, Who: "Mara", AskedAt: annAnchor, Closest: []ops.ClosestRelease{}},
			},
			Reports: []ops.WaitingReport{
				{ReportID: testID, Who: "Mara", ReportedAt: annAnchor, Kind: "audio", Album: album, Track: &track, Note: "Skips."},
				{ReportID: testID, Who: "Mara", ReportedAt: annAnchor, Kind: "cover", Album: bare},
			},
			Stopped: []ops.StoppedAlbum{{SubmissionID: testID, Who: "Mara", Artist: "The Pines", Album: "Mile High", StoppedAt: annAnchor, Cause: "changed"}},
			Settled: &ops.SettledAsk{Artist: "The Pines", Album: "Live 1998", Outcome: "cancelled", Who: "Mara"},
		}},
		ops.OpFindAlbums: {resp: ops.FindAlbumsResponse{
			Albums: []ops.FoundAlbum{
				{AlbumID: testID, Title: "Super Ape", Artist: "Lee Perry", CoverHash: new(testHash), Year: new(1976), Tracks: []ops.AlbumTrack{track},
					Collection: &ops.SubmissionLibrary{CollectionID: testID, Name: "Library"}, AddedBy: "Mara", AddedAt: new(annAnchor),
					Release: testSubmission.NamedRelease,
					Repair:  &ops.AlbumRepair{Done: new(0), Total: new(13)}},
				{AlbumID: testID, Title: "Mile High", Artist: "The Pines", Tracks: []ops.AlbumTrack{track}, Repair: &ops.AlbumRepair{FailedAt: new(annAnchor)}},
				{AlbumID: testID, Title: "Live 1998", Artist: "The Pines", Tracks: []ops.AlbumTrack{track}},
			},
			Collections: []ops.RouteCollection{{CollectionID: testID, Name: "Library"}, {CollectionID: testID, Route: "unlisted", Name: "Unlisted music"}},
		}},
		ops.OpReportProblem: {resp: ops.ReportProblemResponse{ReportID: testID}},
		ops.OpListMyReports: {resp: ops.ListMyReportsResponse{Reports: []ops.MyReport{
			{ReportID: testID, Kind: "names", Album: album, Track: &track, ReportedAt: annAnchor, Outcome: "answered", By: "June", ClosedAt: new(annAnchor), Answer: "Fixed.", Note: "The title is wrong."},
			{ReportID: testID, Kind: "other", Album: bare, ReportedAt: annAnchor, Outcome: "open"},
		}}},
		ops.OpAnswerReport:  {resp: ops.AnswerReportResponse{}},
		ops.OpDismissReport: {resp: ops.DismissReportResponse{}},
	}
}

// repairSuccesses configures every repair operation to succeed.
func repairSuccesses() map[ops.Op]fakeAnswer {
	return map[ops.Op]fakeAnswer{
		ops.OpChangeRelease: {resp: ops.ChangeReleaseResponse{}},
		ops.OpMoveAlbum:     {resp: ops.MoveAlbumResponse{}},
		ops.OpRetryStopped:  {resp: ops.RetryStoppedResponse{}},
		ops.OpDropStopped:   {resp: ops.DropStoppedResponse{}},
	}
}

// schemaFields returns the names of schema's properties, sorted, with
// those of the object at each step of path, through an array's items,
// when path names one.
func schemaFields(t *testing.T, d *document, schema string, path ...string) []string {
	t.Helper()
	ref := d.doc.Components.Schemas[schema]
	if ref == nil {
		t.Fatalf("document has no schema %s", schema)
	}
	for _, step := range path {
		ref = ref.Value.Properties[step]
		if ref == nil {
			t.Fatalf("schema %s has no property %v", schema, path)
		}
		if ref.Value.Items != nil {
			ref = ref.Value.Items
		}
	}
	return slices.Sorted(maps.Keys(ref.Value.Properties))
}

// TestQueueOperations proves each decision queue operation is mounted
// under its privilege, reaches one method of its seam with the fields
// the request carries, and is in the document with its fields.
func TestQueueOperations(t *testing.T) {
	const h = testHandle
	d := loadDocument(t, false)
	for _, tt := range []struct {
		op        ops.Op
		adminOnly bool
		body      string
		want      any
		request   []string
		answer    []string
	}{
		{ops.OpAskAdmin, false, `{"submission_id":"` + h + `","note":"A radio session."}`,
			ops.AskAdminRequest{SubmissionID: testID, Note: "A radio session."},
			[]string{"note", "submission_id"}, nil},
		{ops.OpNameRelease, false, `{"submission_id":"` + h + `","release":"` + testRelease + `"}`,
			ops.NameReleaseRequest{SubmissionID: testID, Release: testRelease},
			[]string{"release", "submission_id"}, nil},
		{ops.OpDecideAsk, true, `{"submission_id":"` + h + `","move":"unlisted","release":"r","artist":"The Pines","album":"Live 1998","year":1998,"entered_kind":"live","note":"n"}`,
			ops.DecideAskRequest{SubmissionID: testID, Move: "unlisted", Release: "r", Artist: "The Pines", Album: "Live 1998", Year: new(1998), EnteredKind: "live", Note: "n"},
			[]string{"album", "artist", "entered_kind", "move", "note", "release", "submission_id", "year"}, nil},
		{ops.OpListWaiting, false, `{"submission_id":"` + h + `"}`,
			ops.ListWaitingRequest{SubmissionID: new(testID)},
			[]string{"submission_id"}, []string{"asks", "hold_days", "reports", "settled", "stopped"}},
		{ops.OpFindAlbums, false, `{"q":"pines","album_id":"` + h + `"}`,
			ops.FindAlbumsRequest{Q: "pines", AlbumID: new(testID)},
			[]string{"album_id", "q"}, []string{"albums", "collections"}},
		{ops.OpReportProblem, false, `{"album_id":"` + h + `","track_id":"` + h + `","kind":"audio","note":"Skips."}`,
			ops.ReportProblemRequest{AlbumID: testID, TrackID: new(testID), Kind: "audio", Note: "Skips."},
			[]string{"album_id", "kind", "note", "track_id"}, []string{"report_id"}},
		{ops.OpListMyReports, false, `{}`, ops.ListMyReportsRequest{}, nil, []string{"reports"}},
		{ops.OpAnswerReport, true, `{"report_id":"` + h + `","note":"Fixed."}`,
			ops.AnswerReportRequest{ReportID: testID, Note: "Fixed."},
			[]string{"note", "report_id"}, nil},
		{ops.OpDismissReport, true, `{"report_id":"` + h + `","note":"It is meant to."}`,
			ops.DismissReportRequest{ReportID: testID, Note: "It is meant to."},
			[]string{"note", "report_id"}, nil},
		{ops.OpChangeRelease, true, `{"album_id":"` + h + `","release":"` + testRelease + `","report_id":"` + h + `"}`,
			ops.ChangeReleaseRequest{AlbumID: testID, Release: testRelease, ReportID: new(testID)},
			[]string{"album_id", "release", "report_id"}, nil},
		{ops.OpMoveAlbum, true, `{"album_id":"` + h + `","collection_id":"` + h + `","report_id":"` + h + `"}`,
			ops.MoveAlbumRequest{AlbumID: testID, CollectionID: testID, ReportID: new(testID)},
			[]string{"album_id", "collection_id", "report_id"}, nil},
		{ops.OpRetryStopped, true, `{"submission_id":"` + h + `"}`, ops.RetryStoppedRequest{SubmissionID: testID},
			[]string{"submission_id"}, nil},
		{ops.OpDropStopped, true, `{"submission_id":"` + h + `"}`, ops.DropStoppedRequest{SubmissionID: testID},
			[]string{"submission_id"}, nil},
	} {
		t.Run(string(tt.op), func(t *testing.T) {
			for _, granted := range []ops.Privilege{ops.PrivilegeMember, ops.PrivilegeAdmin} {
				f := newFixture(t, grant(ann, granted))
				rec := f.post(tt.op, tt.body)
				if tt.adminOnly && granted == ops.PrivilegeMember {
					if code, _, _ := errorAnswer(t, rec); rec.Code != http.StatusForbidden || code != ops.CodeForbidden {
						t.Errorf("a member's call = %d %s, want 403 forbidden", rec.Code, rec.Body)
					}
					if n := operationCalls(f); n != 0 {
						t.Errorf("a member's call reached %d seam methods, want 0", n)
					}
					continue
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("the %s's call = %d %s, want 200", granted, rec.Code, rec.Body)
				}
				calls := slices.Concat(f.subs.calls, f.queue.calls, f.repairs.calls)
				if len(calls) != 1 || operationCalls(f) != 1 {
					t.Fatalf("the %s's call reached %d seam methods, want 1", granted, operationCalls(f))
				}
				if got := calls[0]; got.op != tt.op || got.actor.String() != annWire || !reflect.DeepEqual(got.req, tt.want) {
					t.Errorf("the seam received %+v, want %s as ann with %+v", got, tt.op, tt.want)
				}
				if tt.op == ops.OpListWaiting || tt.op == ops.OpFindAlbums {
					if !slices.Equal(f.queue.granted, []ops.Privilege{granted}) {
						t.Errorf("the seam was granted %v, want %v", f.queue.granted, granted)
					}
				}
			}

			op := d.operation(t, tt.op)
			for _, side := range []struct {
				name    string
				content openapi3.Content
				want    []string
			}{
				{"request", op.RequestBody.Value.Content, tt.request},
				{"answer", op.Responses.Status(http.StatusOK).Value.Content, tt.answer},
			} {
				got := slices.Sorted(maps.Keys(side.content["application/json"].Schema.Value.Properties))
				if !slices.Equal(got, side.want) {
					t.Errorf("the document's %s has fields %v, want %v", side.name, got, side.want)
				}
			}
		})
	}

	for _, tt := range []struct {
		schema string
		path   []string
		want   []string
	}{
		{"ListWaitingResponse", []string{"asks"}, []string{"album", "artist", "asked_at", "closest", "dropped_by", "entered_album", "entered_artist", "entered_kind", "entered_year", "note", "submission_id", "track_count", "who"}},
		{"ListWaitingResponse", []string{"asks", "closest"}, []string{"album", "artist", "release_id"}},
		{"ListWaitingResponse", []string{"reports"}, []string{"album", "kind", "note", "report_id", "reported_at", "track", "who"}},
		{"ListWaitingResponse", []string{"reports", "album"}, []string{"album_id", "artist", "cover_hash", "title"}},
		{"ListWaitingResponse", []string{"reports", "track"}, []string{"disc", "number", "title", "track_id"}},
		{"ListWaitingResponse", []string{"stopped"}, []string{"album", "artist", "cause", "stopped_at", "submission_id", "who"}},
		{"ListWaitingResponse", []string{"settled"}, []string{"album", "artist", "by", "outcome", "who"}},
		{"FindAlbumsResponse", []string{"albums"}, []string{"added_at", "added_by", "album_id", "artist", "collection", "cover_hash", "release", "repair", "title", "tracks", "year"}},
		{"FindAlbumsResponse", []string{"albums", "tracks"}, []string{"disc", "number", "title", "track_id"}},
		{"FindAlbumsResponse", []string{"albums", "collection"}, []string{"collection_id", "name"}},
		{"FindAlbumsResponse", []string{"albums", "release"}, []string{"country", "label", "release_id", "title", "year"}},
		{"FindAlbumsResponse", []string{"albums", "repair"}, []string{"done", "failed_at", "total"}},
		{"FindAlbumsResponse", []string{"collections"}, []string{"collection_id", "name", "route"}},
		{"ListMyReportsResponse", []string{"reports"}, []string{"album", "answer", "by", "closed_at", "kind", "note", "outcome", "report_id", "reported_at", "track"}},
		{"SubmissionSummary", []string{"named_release"}, []string{"country", "label", "release_id", "title", "year"}},
		{"SubmissionResponse", []string{"named_release"}, []string{"country", "label", "release_id", "title", "year"}},
		{"SubmissionSummary", []string{"ask"}, []string{"answer", "asked_at", "by", "decided_at", "note", "outcome"}},
		{"SubmissionResponse", []string{"ask"}, []string{"answer", "asked_at", "by", "decided_at", "note", "outcome"}},
	} {
		if got := schemaFields(t, d, tt.schema, tt.path...); !slices.Equal(got, tt.want) {
			t.Errorf("schema %s %v has fields %v, want %v", tt.schema, tt.path, got, tt.want)
		}
	}
	for schema, want := range map[string][]string{
		"SubmissionSummary":  {"expires_at", "named_dropped", "not_added_by"},
		"SubmissionResponse": {"expires_at", "named_dropped", "not_added_by"},
		"GetMeResponse":      {"waiting"},
	} {
		got := schemaFields(t, d, schema)
		for _, name := range want {
			if !slices.Contains(got, name) {
				t.Errorf("schema %s has fields %v, want %q among them", schema, got, name)
			}
		}
	}
}

// TestQueueErrorFields proves the typed fields a decision queue refusal
// carries reach the wire, each on its error alone, in a body the
// document accepts.
func TestQueueErrorFields(t *testing.T) {
	d := loadDocument(t, true)
	for _, tt := range []struct {
		name   string
		err    *ops.Error
		status int
		want   string
	}{
		{"track count", &ops.Error{Code: ops.CodeInvalidRequest, Reason: "the counts differ", Tracks: &ops.TrackCounts{Release: 12, Upload: 11}},
			http.StatusBadRequest, `{"error":{"code":"invalid_request","reason":"the counts differ","tracks":{"release":12,"upload":11}}}`},
		{"decided", &ops.Error{Code: ops.CodeConflict, Reason: "already decided", Decided: &ops.Decided{By: "June", Outcome: "unlisted"}},
			http.StatusConflict, `{"error":{"code":"conflict","reason":"already decided","decided":{"by":"June","outcome":"unlisted"}}}`},
		{"cancelled", &ops.Error{Code: ops.CodeConflict, Reason: "no longer waiting", Detail: ops.DetailNotWaiting, Closed: &ops.Closed{Outcome: "cancelled", Who: "Mara"}},
			http.StatusConflict, `{"error":{"code":"conflict","reason":"no longer waiting","detail":"not_waiting","closed":{"outcome":"cancelled","who":"Mara"}}}`},
		{"gone", &ops.Error{Code: ops.CodeConflict, Reason: "no longer waiting", Detail: ops.DetailNotWaiting, Closed: &ops.Closed{Outcome: "gone"}},
			http.StatusConflict, `{"error":{"code":"conflict","reason":"no longer waiting","detail":"not_waiting","closed":{"outcome":"gone"}}}`},
		{"weak release", ops.NewError(ops.CodeInvalidRequest, "the release is a weak match").WithDetail(ops.DetailReleaseWeak),
			http.StatusBadRequest, `{"error":{"code":"invalid_request","reason":"the release is a weak match","detail":"release_weak"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := exchange(t, ops.OpDecideAsk, `{"submission_id":"`+testHandle+`","move":"back","note":"n"}`, tt.err)
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if got := rec.Body.String(); got != tt.want {
				t.Errorf("body = %s\nwant   %s", got, tt.want)
			}
			if err := d.checkResponse(t.Context(), ops.OpDecideAsk, rec); err != nil {
				t.Errorf("the answer fails the document: %v", err)
			}
		})
	}
}

// TestQueueNoteBodyCaps proves each admin or report operation that
// carries a note reads a body of 64 KiB and refuses one a byte longer.
func TestQueueNoteBodyCaps(t *testing.T) {
	for _, op := range []ops.Op{ops.OpDecideAsk, ops.OpReportProblem, ops.OpAnswerReport, ops.OpDismissReport} {
		t.Run(string(op), func(t *testing.T) {
			f := newFixture(t, grant(ann, ops.PrivilegeAdmin))
			if rec := f.post(op, paddedObject(64<<10)); rec.Code != http.StatusOK {
				t.Errorf("a body of 64 KiB: status = %d, want 200; body %.200q", rec.Code, rec.Body)
			}
			if rec := f.post(op, paddedObject(64<<10+1)); rec.Code != http.StatusBadRequest {
				t.Errorf("a body a byte over 64 KiB: status = %d, want 400; body %.200q", rec.Code, rec.Body)
			}
		})
	}
}

// TestQueueAnswerShapes pins the parts of an answer whose absence means
// something: a repair with no file done yet, an album in no repair, and
// a caller who decides nothing.
func TestQueueAnswerShapes(t *testing.T) {
	for _, tt := range []struct {
		name string
		v    any
		want string
	}{
		{"repair just started", ops.AlbumRepair{Done: new(0), Total: new(13)}, `{"done":0,"total":13}`},
		{"repair failed", ops.AlbumRepair{FailedAt: new(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))}, `{"failed_at":"2026-12-01T09:00:00Z"}`},
		{"an admin with nothing waiting", ops.GetMeResponse{DisplayName: "June", Admin: true, Waiting: new(0)}, `{"display_name":"June","admin":true,"waiting":0}`},
		{"a member", ops.GetMeResponse{DisplayName: "Mara"}, `{"display_name":"Mara","admin":false}`},
	} {
		got, err := json.Marshal(tt.v)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if string(got) != tt.want {
			t.Errorf("%s = %s, want %s", tt.name, got, tt.want)
		}
	}
}
