package intake

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/store"
)

// newTestService returns a store with one live admin and a seam over the
// test submissions writer, so its clock is fixed and its free-space
// read answers plentyFree.
func newTestService(t *testing.T) (*store.Handle, *Service) {
	t.Helper()
	h, s := newTestSubmissions(t)
	in := &Intake{cfg: Config{Settings: Settings{windows: func(context.Context) (windows, error) { return testWindows, nil }}}}
	return h, &Service{in: in, subs: s, limits: func(context.Context) (limits, error) { return testLimits(), nil }}
}

// actorOf is the network actor a verified session for uploader builds.
func actorOf(uploader identity.UserID) identity.Actor {
	return identity.NetworkActor(identity.Identity{
		Address: "member@example.invalid", UserID: uploader, Username: "member",
		Channel: identity.ChannelCookie,
	}, time.UnixMicro(testNow), "192.0.2.1")
}

// albumRequest is a create request for a loose-files album of n tracks.
func albumRequest(n int) ops.CreateSubmissionRequest {
	req := ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "vinyl"}
	for i := range n {
		req.Files = append(req.Files, ops.ManifestFile{Path: fmt.Sprintf("%02d.flac", i+1), Size: 100})
	}
	return req
}

func mustCreateVia(t *testing.T, seam *Service, uploader identity.UserID, req ops.CreateSubmissionRequest) ops.CreateSubmissionResponse {
	t.Helper()
	resp, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)
	if err != nil {
		t.Fatalf("CreateSubmission: %v", err)
	}
	return resp
}

// opsError returns err as the *ops.Error the wire answers from, and
// fails the test when it is not one.
func opsError(t *testing.T, err error) *ops.Error {
	t.Helper()
	e, ok := errors.AsType[*ops.Error](err)
	if !ok {
		t.Fatalf("error = %v, want an *ops.Error", err)
	}
	return e
}

func TestServiceCreateTakesTheCallerFromTheActor(t *testing.T) {
	h, seam := newTestService(t)
	ann, bo := member(t, h), member(t, h)

	resp := mustCreateVia(t, seam, ann, albumRequest(2))

	if resp.SubmissionID.IsZero() {
		t.Fatal("submission id is the zero id")
	}
	var uploader, collection []byte
	var state string
	if err := h.QueryRow(deadline(t), `SELECT user_id, collection_id, state FROM submissions WHERE id = ?`, resp.SubmissionID[:]).Scan(&uploader, &collection, &state); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(uploader, ann[:]) || bytes.Equal(uploader, bo[:]) {
		t.Errorf("uploader = %x, want the actor's %x", uploader, ann[:])
	}
	if state != "uploading" {
		t.Errorf("state = %q, want uploading", state)
	}
	var routeCollection []byte
	if err := h.QueryRow(deadline(t), `SELECT id FROM collections WHERE intake_route = 'default'`).Scan(&routeCollection); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(collection, routeCollection) {
		t.Errorf("collection = %x, want the route collection %x", collection, routeCollection)
	}
	if len(resp.Files) != 2 || resp.Files[0].Path != "01.flac" || resp.Files[1].Path != "02.flac" {
		t.Fatalf("files = %+v, want 01.flac and 02.flac", resp.Files)
	}
	for _, f := range resp.Files {
		if f.FileID.IsZero() {
			t.Fatalf("file %s id is the zero id", f.Path)
		}
		var role string
		if err := h.QueryRow(deadline(t), `SELECT role FROM submission_files WHERE id = ? AND submission_id = ?`, f.FileID[:], resp.SubmissionID[:]).Scan(&role); err != nil {
			t.Errorf("file %s: %v", f.Path, err)
		}
		if role != "audio" {
			t.Errorf("file %s role = %q, want audio", f.Path, role)
		}
	}
}

func TestServiceCreateStoresEachSource(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	override(t, h, uploader, nil, nil, 100)
	for _, source := range []string{"bought", "cd", "vinyl", "free_download", "own_recording", "gift", "other"} {
		t.Run(source, func(t *testing.T) {
			req := albumRequest(1)
			req.Source = source
			resp := mustCreateVia(t, seam, uploader, req)
			got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
			if err != nil {
				t.Fatal(err)
			}
			if got.Source != source {
				t.Errorf("source = %q, want %q", got.Source, source)
			}
		})
	}
}

func TestServiceCreateRefusals(t *testing.T) {
	tests := []struct {
		name       string
		edit       func(*ops.CreateSubmissionRequest)
		wantSub    []reject.Code
		wantFiles  []string
		wantFileBy reject.Code
	}{
		{"source absent", func(r *ops.CreateSubmissionRequest) { r.Source = "" }, []reject.Code{reject.MissingSource}, nil, ""},
		{"source unknown", func(r *ops.CreateSubmissionRequest) { r.Source = "found" }, []reject.Code{reject.MissingSource}, nil, ""},
		{"no files", func(r *ops.CreateSubmissionRequest) { r.Files = nil }, []reject.Code{reject.NoAudio}, nil, ""},
		{"every failing path is listed", func(r *ops.CreateSubmissionRequest) {
			r.Files = []ops.ManifestFile{
				{Path: "../a.flac", Size: 1}, {Path: "ok.flac", Size: 1}, {Path: "/b.flac", Size: 1},
				{Path: "a/b/c/d/e/f/g/h/i.flac", Size: 1}, {Path: "x\\y.flac", Size: 1},
			}
		}, nil, []string{"../a.flac", "/b.flac", "a/b/c/d/e/f/g/h/i.flac", "x\\y.flac"}, ""},
		{"a format outside the allowlist", func(r *ops.CreateSubmissionRequest) {
			r.Files = append(r.Files, ops.ManifestFile{Path: "03.mp3", Size: 1})
		}, nil, []string{"03.mp3"}, reject.BadExtension},
		{"an album over the size cap", func(r *ops.CreateSubmissionRequest) {
			r.Files = r.Files[:1]
			r.Files[0].Size = 1 << 41
		}, []reject.Code{reject.TooLarge}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			req := albumRequest(2)
			tt.edit(&req)

			_, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)

			e := opsError(t, err)
			if e.Code != ops.CodeInvalidRequest || e.Detail != "" {
				t.Fatalf("error = %+v, want invalid_request with no detail", e)
			}
			if e.Rejects == nil || e.Rejects.Submission == nil || e.Rejects.Files == nil {
				t.Fatalf("rejects = %+v, want both lists present, empty when nothing fails", e.Rejects)
			}
			var gotSub []reject.Code
			for _, r := range e.Rejects.Submission {
				gotSub = append(gotSub, r.Code)
			}
			if !slices.Equal(gotSub, tt.wantSub) {
				t.Errorf("submission reasons = %v, want %v", gotSub, tt.wantSub)
			}
			var gotFiles []string
			for _, f := range e.Rejects.Files {
				gotFiles = append(gotFiles, f.Path)
				if tt.wantFileBy != "" && f.Reason.Code != tt.wantFileBy {
					t.Errorf("file %q reason = %q, want %q", f.Path, f.Reason.Code, tt.wantFileBy)
				}
			}
			if !slices.Equal(gotFiles, tt.wantFiles) {
				t.Errorf("failing paths = %q, want %q", gotFiles, tt.wantFiles)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("a refused create wrote %d submissions", n)
			}
		})
	}
}

func TestServiceCreateStoreURL(t *testing.T) {
	long := "https://example.com/" + strings.Repeat("a", maxStoreURL-len("https://example.com/"))
	tests := []struct {
		name string
		url  string
		ok   bool
	}{
		{"absent", "", true},
		{"https with a host", "https://store.example/album?x=1", true},
		{"exactly 2048 bytes", long, true},
		{"2049 bytes", long + "a", false},
		{"http", "http://store.example/album", false},
		{"no scheme", "store.example/album", false},
		{"host-less", "https:///album", false},
		{"port only", "https://:443/album", false},
		{"relative", "/album", false},
		{"ftp", "ftp://store.example/album", false},
		{"not a URL", "https://store example/%zz", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			req := albumRequest(1)
			req.StoreURL = tt.url

			resp, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)

			if tt.ok {
				if err != nil {
					t.Fatalf("CreateSubmission: %v", err)
				}
				if resp.SubmissionID.IsZero() {
					t.Error("no submission id")
				}
				return
			}
			e := opsError(t, err)
			if e.Code != ops.CodeInvalidRequest || e.Detail != ops.DetailStoreURL {
				t.Errorf("error = %+v, want invalid_request with detail store_url", e)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("a refused create wrote %d submissions", n)
			}
		})
	}
}

func TestServiceCreateClientFaults(t *testing.T) {
	tests := []struct {
		name       string
		edit       func(*ops.CreateSubmissionRequest)
		wantDetail ops.Detail
	}{
		{"a separate-tracks manifest naming a scan", func(r *ops.CreateSubmissionRequest) {
			r.VerdictUnit = "track"
			for i := range r.Files {
				r.Files[i].EnteredArtist, r.Files[i].EnteredTitle = "Artist", "Title"
			}
			r.Files = append(r.Files, ops.ManifestFile{Path: "scan.jpg", Size: 5})
		}, ops.DetailExtra},
		{"a duplicate path", func(r *ops.CreateSubmissionRequest) {
			r.Files = append(r.Files, ops.ManifestFile{Path: "01.flac", Size: 5})
		}, ops.DetailManifest},
		{"a negative size", func(r *ops.CreateSubmissionRequest) { r.Files[0].Size = -1 }, ops.DetailManifest},
		{"an unknown verdict unit", func(r *ops.CreateSubmissionRequest) { r.VerdictUnit = "disc" }, ""},
		{"an empty verdict unit", func(r *ops.CreateSubmissionRequest) { r.VerdictUnit = "" }, ""},
		{"an unknown container", func(r *ops.CreateSubmissionRequest) { r.Container = "tar" }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			req := albumRequest(2)
			tt.edit(&req)

			_, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)

			e := opsError(t, err)
			if e.Code != ops.CodeInvalidRequest || e.Detail != tt.wantDetail || e.Rejects != nil {
				t.Errorf("error = %+v, want invalid_request, detail %q, no rejects", e, tt.wantDetail)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("a refused create wrote %d submissions", n)
			}
		})
	}
}

func TestServiceAZipTracksSubmissionIsAccepted(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	resp := mustCreateVia(t, seam, uploader, ops.CreateSubmissionRequest{
		VerdictUnit: "track", Container: "zip", Source: "cd",
		Files: []ops.ManifestFile{{Path: "music.zip", Size: 500}},
	})
	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}
	if got.VerdictUnit != "track" || got.Container != "zip" || len(got.Files) != 1 || got.Files[0].Path != "music.zip" {
		t.Errorf("submission = %+v, want a one-archive separate-tracks submission", got)
	}
}

func TestServiceCreateLimitRefusals(t *testing.T) {
	tests := []struct {
		name     string
		arrange  func(t *testing.T, h *store.Handle, s *Service, uploader identity.UserID)
		wantCode ops.Code
		want     reject.Code
	}{
		{"uploads off", func(t *testing.T, h *store.Handle, _ *Service, u identity.UserID) { override(t, h, u, nil, 0, nil) },
			ops.CodeConflict, reject.UploadsOff},
		{"too many sessions", func(t *testing.T, h *store.Handle, _ *Service, u identity.UserID) { override(t, h, u, nil, nil, 1) },
			ops.CodeConflict, reject.TooManySessions},
		{"over quota", func(t *testing.T, h *store.Handle, _ *Service, u identity.UserID) { override(t, h, u, 150, nil, nil) },
			ops.CodeConflict, reject.OverQuota},
		{"no space", func(_ *testing.T, _ *store.Handle, s *Service, _ identity.UserID) {
			s.subs.freeBytes = func(string) (uint64, error) { return 10, nil }
			s.limits = func(context.Context) (limits, error) {
				l := testLimits()
				l.freeSpaceFloor = 1000
				return l, nil
			}
		}, ops.CodeConflict, reject.NoSpace},
		{"free space unreadable", func(_ *testing.T, _ *store.Handle, s *Service, _ identity.UserID) {
			s.subs.freeBytes = func(string) (uint64, error) { return 0, errors.New("statfs: input/output error") }
		}, ops.CodeUnavailable, reject.CouldNotCheck},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			if tt.name == "too many sessions" {
				mustCreateVia(t, seam, uploader, albumRequest(1))
			}
			tt.arrange(t, h, seam, uploader)
			before := countSubmissions(t, h)

			_, err := seam.CreateSubmission(deadline(t), actorOf(uploader), albumRequest(2))

			e := opsError(t, err)
			if e.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", e.Code, tt.wantCode)
			}
			if e.Rejects == nil || len(e.Rejects.Submission) != 1 || e.Rejects.Submission[0].Code != tt.want || e.Rejects.Files == nil || len(e.Rejects.Files) != 0 {
				t.Errorf("rejects = %+v, want exactly the %s reason and an empty file list", e.Rejects, tt.want)
			}
			if n := countSubmissions(t, h); n != before {
				t.Errorf("a refused create wrote %d submissions", n-before)
			}
		})
	}
}

func TestServiceLimitsFailureIsNotAVerdict(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	seam.limits = func(context.Context) (limits, error) { return limits{}, errors.New("setting unreadable") }

	_, err := seam.CreateSubmission(deadline(t), actorOf(uploader), albumRequest(1))

	if err == nil {
		t.Fatal("CreateSubmission with unreadable limits succeeded")
	}
	if _, isOps := errors.AsType[*ops.Error](err); isOps {
		t.Errorf("error = %v, want one that answers internal, never a coded refusal", err)
	}
}

func TestServiceBusyStoreIsRetryable(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()

	_, err := seam.CreateSubmission(ctx, actorOf(uploader), albumRequest(1))

	e := opsError(t, err)
	if e.Code != ops.CodeUnavailable || e.Detail != ops.DetailBusy {
		t.Errorf("error = %+v, want unavailable with detail busy", e)
	}
}

// twoMembers returns a seam over two members with one submission each,
// the first member and both submissions' ids.
func twoMembers(t *testing.T) (h *store.Handle, seam *Service, ann identity.UserID, annsID, bosID id.ID) {
	t.Helper()
	h, seam = newTestService(t)
	ann, bo := member(t, h), member(t, h)
	annsID = mustCreateVia(t, seam, ann, albumRequest(1)).SubmissionID
	bosID = mustCreateVia(t, seam, bo, albumRequest(1)).SubmissionID
	return h, seam, ann, annsID, bosID
}

func TestServiceAnotherMembersIdIsAnUnknownId(t *testing.T) {
	h, seam, ann, annsID, bosID := twoMembers(t)
	unknown := mustParseID(t, "ffffffffffffffffffffffffffffffff")
	ctx := deadline(t)
	actor := actorOf(ann)
	calls := map[string]func(sub id.ID) error{
		"get": func(sub id.ID) error {
			_, err := seam.GetSubmission(ctx, actor, ops.GetSubmissionRequest{SubmissionID: sub})
			return err
		},
		"retry": func(sub id.ID) error {
			_, err := seam.RetrySubmission(ctx, actor, ops.RetrySubmissionRequest{SubmissionID: sub})
			return err
		},
		"cancel": func(sub id.ID) error {
			_, err := seam.CancelSubmission(ctx, actor, ops.CancelSubmissionRequest{SubmissionID: sub})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			other, missing := opsError(t, call(bosID)), opsError(t, call(unknown))
			if other.Code != ops.CodeNotFound {
				t.Fatalf("another member's id answered %q, want not_found", other.Code)
			}
			if !reflect.DeepEqual(other, missing) {
				t.Errorf("another member's id answered %+v, an unknown id %+v: the bodies must be identical", other, missing)
			}
		})
	}

	if got := stateOf(t, h, bosID); got != "uploading" {
		t.Errorf("another member's submission is %q after the refused cancel, want uploading", got)
	}
	if _, err := seam.GetSubmission(ctx, actor, ops.GetSubmissionRequest{SubmissionID: annsID}); err != nil {
		t.Errorf("the caller's own submission: %v", err)
	}
}

// mustParseID returns the id wire spells, failing the test when it
// spells none.
func mustParseID(t *testing.T, wire string) id.ID {
	t.Helper()
	v, err := id.Parse(wire)
	if err != nil {
		t.Fatalf("id.Parse(%q): %v", wire, err)
	}
	return v
}

// TestServiceZeroIdIsInvalid holds the one id the seam refuses by
// value: a malformed id never reaches it, since the JSON decoder
// refuses that upstream.
func TestServiceZeroIdIsInvalid(t *testing.T) {
	_, seam, ann, _, _ := twoMembers(t)
	_, err := seam.GetSubmission(deadline(t), actorOf(ann), ops.GetSubmissionRequest{SubmissionID: id.ID{}})
	if e := opsError(t, err); e.Code != ops.CodeInvalidRequest {
		t.Errorf("code = %q, want invalid_request", e.Code)
	}
}

func TestServiceListsOnlyTheCallersNewestFirst(t *testing.T) {
	h, seam := newTestService(t)
	ann, bo := member(t, h), member(t, h)
	override(t, h, ann, nil, nil, 10)
	clock := int64(testNow)
	seam.subs.now = func() time.Time { clock += 1000; return time.UnixMicro(clock) }

	first := mustCreateVia(t, seam, ann, albumRequest(1)).SubmissionID
	mustCreateVia(t, seam, bo, albumRequest(1))
	second := mustCreateVia(t, seam, ann, albumRequest(1)).SubmissionID

	got, err := seam.ListSubmissions(deadline(t), actorOf(ann), ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []id.ID
	for _, s := range got.Submissions {
		ids = append(ids, s.SubmissionID)
		if s.State != "uploading" || s.VerdictUnit != "album" || s.CreatedAt.IsZero() || s.UpdatedAt.IsZero() {
			t.Errorf("row = %+v, want an uploading album with its times", s)
		}
	}
	if !slices.Equal(ids, []id.ID{second, first}) {
		t.Errorf("listed %v, want the caller's two, newest %s first", ids, second)
	}

	empty, err := seam.ListSubmissions(deadline(t), actorOf(member(t, h)), ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Submissions == nil || len(empty.Submissions) != 0 {
		t.Errorf("a member with no uploads listed %#v, want an empty non-nil list", empty.Submissions)
	}
}

// A wording is the four strings a reason carries on the wire.
type wording struct{ code, label, friendly, nextStep string }

func equalWording(r *reject.Reason, w wording) bool {
	return r != nil && r.Code == reject.Code(w.code) && r.Label == w.label && r.Friendly == w.friendly && r.NextStep == w.nextStep
}

// TestServiceGetRendersEveryReasonAsItsWording holds that each reason a
// submission carries reaches the wire as the four strings the reject set
// holds, written out here from internal/reject's text.
func TestServiceGetRendersEveryReasonAsItsWording(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	req := albumRequest(3)
	resp := mustCreateVia(t, seam, uploader, req)
	if err := seam.subs.receive(deadline(t), resp.Files[0].FileID); err != nil {
		t.Fatal(err)
	}
	for _, f := range resp.Files[1:] {
		if err := seam.subs.receive(deadline(t), f.FileID); err != nil {
			t.Fatal(err)
		}
	}
	v := verdict{to: stateRejected, reason: string(reject.IncompleteAlbum), warnings: []gate.FileReason{
		{Reason: reject.Of(reject.NoCoverArt)},
		{Path: "scan.jpg", Reason: reject.Of(reject.ExtrasDropped)},
	}}
	for i, f := range resp.Files {
		fv := fileVerdict{id: f.FileID}
		switch i {
		case 0:
			fv.result.Code = reject.Corrupt
		case 1:
			fv.result.Code = reject.BelowCDQuality
		}
		v.files = append(v.files, fv)
	}
	if err := seam.subs.commitVerdict(deadline(t), resp.SubmissionID, v); err != nil {
		t.Fatal(err)
	}

	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}

	corrupt := wording{"corrupt", "damaged during upload",
		"This file was damaged during the upload. Uploading it again usually fixes this.",
		"Upload it again from the original file."}
	belowCD := wording{"below_cd_quality", "below CD quality",
		"This FLAC is below CD quality.", "Get a CD-quality or better FLAC and upload that instead."}
	incomplete := wording{"incomplete_album", "album incomplete",
		"This album's track numbers skip or don't match its track count, so it looks incomplete.",
		"Find the missing tracks and upload the whole album together."}
	noCover := wording{"no_cover_art", "no cover",
		"This album has no cover picture.",
		"You can add it without a cover, or cancel, add a cover picture to the files, and upload it again."}
	extras := wording{"extras_dropped", "extras left out",
		"When you upload separate tracks, only the music files are added, so the other files in the .zip file were left out.",
		"If you wanted them kept, upload the whole album instead."}

	if got.State != "rejected" {
		t.Errorf("state = %q, want rejected", got.State)
	}
	if len(got.Files) != 3 {
		t.Fatalf("files = %d, want 3", len(got.Files))
	}
	if !equalWording(got.Files[0].Reason, corrupt) ||
		!equalWording(got.Files[1].Reason, belowCD) || got.Files[2].Reason != nil {
		t.Errorf("verdicts = %+v, %+v, %+v; want corrupt, below_cd_quality, and null for the pass", got.Files[0].Reason, got.Files[1].Reason, got.Files[2].Reason)
	}
	for _, f := range got.Files {
		if !f.Received {
			t.Errorf("file %s received = false, want true", f.Path)
		}
	}
	if n := len(got.Events); n != 3 || got.Events[0].Kind != "uploading" || got.Events[1].Kind != "checking" || got.Events[2].Kind != "rejected" {
		t.Fatalf("events = %+v, want uploading, checking, rejected in order", got.Events)
	}
	if last := got.Events[2]; !equalWording(last.Reason, incomplete) {
		t.Errorf("rejected event = %+v, want the incomplete_album reason and its wording", last)
	}
	if got.Events[0].Reason != nil {
		t.Errorf("uploading event = %+v, want no reason", got.Events[0])
	}
	if len(got.Warnings) != 2 {
		t.Fatalf("warnings = %+v, want 2", got.Warnings)
	}
	if w := got.Warnings[0]; !equalWording(&w.Reason, noCover) || w.Subject != nil {
		t.Errorf("completeness warning = %+v, want no_cover_art with a null subject", w)
	}
	if w := got.Warnings[1]; !equalWording(&w.Reason, extras) || w.Subject == nil || *w.Subject != "scan.jpg" {
		t.Errorf("extras warning = %+v, want extras_dropped naming scan.jpg", w)
	}
}

func TestServiceBadExtensionNamesTheEffectiveAllowlist(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	seam.limits = func(context.Context) (limits, error) {
		l := testLimits()
		l.policy.Allowlist = []string{"flac", "mp3"}
		return l, nil
	}
	resp := mustCreateVia(t, seam, uploader, albumRequest(1))
	if err := seam.subs.receive(deadline(t), resp.Files[0].FileID); err != nil {
		t.Fatal(err)
	}
	v := verdict{to: stateRejected, files: []fileVerdict{{id: resp.Files[0].FileID}}}
	v.files[0].result.Code = reject.BadExtension
	if err := seam.subs.commitVerdict(deadline(t), resp.SubmissionID, v); err != nil {
		t.Fatal(err)
	}

	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}

	want := wording{"bad_extension", "wrong format",
		"This isn't one of the formats this library accepts (FLAC or MP3).",
		"Get a copy in one of these formats and upload that instead."}
	if v := got.Files[0].Reason; !equalWording(v, want) {
		t.Errorf("verdict = %+v, want %+v", v, want)
	}
}

func TestServiceRendersANonUTF8PathWithTheReplacementCharacter(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	req := albumRequest(1)
	req.Files[0].Path = "caf\xe9.flac"
	resp := mustCreateVia(t, seam, uploader, req)

	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Files[0].Path != "caf�.flac" {
		t.Errorf("path = %q, want %q", got.Files[0].Path, "caf�.flac")
	}
}

// TestServiceAVerdictItCannotRenderIsNotAPass holds that a stored verdict
// outside the reject set fails the read rather than showing as a file
// that passed.
func TestServiceAVerdictItCannotRenderIsNotAPass(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	resp := mustCreateVia(t, seam, uploader, albumRequest(1))
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submission_files SET verdict = 'no-such-code'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	_, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})

	if err == nil {
		t.Fatal("GetSubmission rendered an unknown stored verdict")
	}
	if _, isOps := errors.AsType[*ops.Error](err); isOps {
		t.Errorf("error = %v, want a server fault that answers internal", err)
	}
}

// TestServiceActionsFromEveryState is AC 26's table: each of retry,
// route_unlisted, and cancel against each journey state, the one move the
// design's transition table gives it, or conflict, with the answer
// carrying the submission as it then stands. Each move is written here
// as a literal, never read from the code's transitions.
func TestServiceActionsFromEveryState(t *testing.T) {
	moves := map[string]map[state]state{
		"retry": {
			stateCheckUnfinished:  stateChecking,
			statePushedBack:       stateMatching,
			stateMatchUnavailable: stateMatching,
		},
		"route_unlisted": {
			statePushedBack: stateAccepted,
		},
		"cancel": {
			stateUploading:        stateCancelled,
			stateCheckUnfinished:  stateCancelled,
			statePushedBack:       stateCancelled,
			stateAsked:            stateCancelled,
			stateMatchUnavailable: stateCancelled,
		},
	}
	for action, table := range moves {
		for _, from := range states {
			t.Run(action+" from "+string(from), func(t *testing.T) {
				h, seam := newTestService(t)
				uploader := member(t, h)
				c := inState(t, seam.subs, uploader, from, 10, 20)
				wire := id.ID(c.id)

				var gotState string
				var err error
				switch action {
				case "retry":
					var resp ops.RetrySubmissionResponse
					resp, err = seam.RetrySubmission(deadline(t), actorOf(uploader), ops.RetrySubmissionRequest{SubmissionID: wire})
					gotState = resp.State
				case "route_unlisted":
					var resp ops.RouteUnlistedResponse
					resp, err = seam.RouteUnlisted(deadline(t), actorOf(uploader), ops.RouteUnlistedRequest{
						SubmissionID: wire, EnteredArtist: "Artist", EnteredAlbum: "Album"})
					gotState = resp.State
				default:
					var resp ops.CancelSubmissionResponse
					resp, err = seam.CancelSubmission(deadline(t), actorOf(uploader), ops.CancelSubmissionRequest{SubmissionID: wire})
					gotState = resp.State
				}

				to, moves := table[from]
				if !moves {
					if e := opsError(t, err); e.Code != ops.CodeConflict {
						t.Fatalf("code = %q, want conflict", e.Code)
					}
					if got := stateOf(t, h, c.id); got != string(from) {
						t.Errorf("state = %q after a refused %s, want %q", got, action, from)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s: %v", action, err)
				}
				if gotState != string(to) || stateOf(t, h, c.id) != string(to) {
					t.Errorf("answer state %q, stored %q, want %q", gotState, stateOf(t, h, c.id), to)
				}
				assertStatesMatchEvents(t, h)
			})
		}
	}
}

// TestServiceEventReasonNamesTheFormats proves an event's bad_extension
// reason renders through the submission's effective allowlist, as a
// file's verdict does, and never as the FLAC-only wording.
func TestServiceEventReasonNamesTheFormats(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	seam.limits = func(context.Context) (limits, error) {
		l := testLimits()
		l.policy.Allowlist = []string{"flac", "wav"}
		return l, nil
	}
	resp := mustCreateVia(t, seam, uploader, albumRequest(1))
	if err := seam.subs.receive(deadline(t), resp.Files[0].FileID); err != nil {
		t.Fatal(err)
	}
	if err := seam.subs.commitVerdict(deadline(t), resp.SubmissionID, verdict{to: stateRejected, reason: "bad_extension"}); err != nil {
		t.Fatal(err)
	}

	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: resp.SubmissionID})
	if err != nil {
		t.Fatal(err)
	}

	last := got.Events[len(got.Events)-1]
	if last.Kind != "rejected" {
		t.Fatalf("last event kind = %q, want rejected", last.Kind)
	}
	want := wording{"bad_extension", "wrong format",
		"This isn't one of the formats this library accepts (FLAC or WAV).",
		"Get a copy in one of these formats and upload that instead."}
	if !equalWording(last.Reason, want) {
		t.Errorf("event reason = %+v, want %+v", last.Reason, want)
	}
}

// TestServiceCreateRefusesAnUppercaseScheme proves Go's check agrees
// byte for byte with the store's CHECK, which takes only a URL that
// begins "https://": url.Parse lower-cases the scheme it reads, so a
// parsed check alone admits "HTTPS://".
func TestServiceCreateRefusesAnUppercaseScheme(t *testing.T) {
	tests := []struct {
		url string
		ok  bool
	}{
		{"https://store.example/album", true},
		{"HTTPS://store.example/album", false},
		{"Https://store.example/album", false},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			req := albumRequest(1)
			req.StoreURL = tt.url

			_, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)

			if tt.ok {
				if err != nil {
					t.Fatalf("CreateSubmission: %v", err)
				}
				return
			}
			e := opsError(t, err)
			if e.Code != ops.CodeInvalidRequest || e.Detail != ops.DetailStoreURL {
				t.Errorf("error = %+v, want invalid_request with detail store_url", e)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("a refused create wrote %d submissions", n)
			}
		})
	}
}

// TestServiceCreateRefusesALongSourceNote proves a source note past
// 2,048 bytes is refused before anything is written, and one at the
// bound is kept whole.
func TestServiceCreateRefusesALongSourceNote(t *testing.T) {
	tests := []struct {
		name string
		size int
		ok   bool
	}{
		{"2048 bytes", 2048, true},
		{"2049 bytes", 2049, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			uploader := member(t, h)
			req := albumRequest(1)
			req.SourceNote = strings.Repeat("n", tt.size)

			resp, err := seam.CreateSubmission(deadline(t), actorOf(uploader), req)

			if tt.ok {
				if err != nil {
					t.Fatalf("CreateSubmission: %v", err)
				}
				var note string
				if err := h.QueryRow(deadline(t), `SELECT source_note FROM submissions WHERE id = ?`, resp.SubmissionID[:]).Scan(&note); err != nil {
					t.Fatal(err)
				}
				if len(note) != tt.size {
					t.Errorf("stored note is %d bytes, want %d", len(note), tt.size)
				}
				return
			}
			if e := opsError(t, err); e.Code != ops.CodeInvalidRequest {
				t.Errorf("code = %q, want invalid_request", e.Code)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("a refused create wrote %d submissions", n)
			}
		})
	}
}

// TestServiceCreateRefusesTooManyFilesUnlocked proves a manifest past
// MaxFiles is refused before create waits on the write lock: the test
// holds the lock for the whole call, so a refusal that reached the
// store would wait out its deadline and answer busy instead.
func TestServiceCreateRefusesTooManyFilesUnlocked(t *testing.T) {
	h, seam := newTestService(t)
	uploader := member(t, h)
	maxFiles := testLimits().policy.MaxFiles

	held, release := make(chan struct{}), make(chan struct{})
	lockCtx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- h.Update(lockCtx, func(context.Context, *store.Tx) error {
			close(held)
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case err := <-done:
		t.Fatalf("the write ended before it held the lock: %v", err)
	}

	ctx, cancelCall := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancelCall()
	_, err := seam.CreateSubmission(ctx, actorOf(uploader), albumRequest(maxFiles+1))
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("holding write: %v", err)
	}

	e := opsError(t, err)
	if e.Code != ops.CodeInvalidRequest {
		t.Fatalf("code = %q, want invalid_request", e.Code)
	}
	if e.Rejects == nil || len(e.Rejects.Submission) != 1 || e.Rejects.Submission[0].Code != reject.TooManyFiles ||
		e.Rejects.Files == nil || len(e.Rejects.Files) != 0 {
		t.Errorf("rejects = %+v, want too_many_files alone and an empty file list", e.Rejects)
	}
	if n := countSubmissions(t, h); n != 0 {
		t.Errorf("a refused create wrote %d submissions", n)
	}
}

// TestMissingTracks reads the missing tracks from each state a stored
// match can be in: none stored, one with no release, a damaged one, and
// a two-disc release with a pregap whose second track on each disc no
// file matched.
//
// Mutation: missingTracks counts a pair's track as missing.
func TestMissingTracks(t *testing.T) {
	two := `{"release_id": "r", "pairs": [{"item": 0, "track": 2}, {"item": 1, "track": 4}],
		"release": {"tracks": [
			{"title": "Hidden", "disc": 1, "track": 0, "length": 5},
			{"title": "One", "disc": 1, "track": 1, "length": 60},
			{"title": "Two", "disc": 1, "track": 2, "length": 61.5},
			{"title": "Three", "disc": 2, "track": 1},
			{"title": "Four", "disc": 2, "track": 2, "length": 63}]}}`
	tests := []struct {
		name      string
		candidate sql.NullString
		want      []ops.MissingTrack
		wantErr   bool
	}{
		{"no stored match", sql.NullString{}, nil, false},
		{"a match with no release", sql.NullString{Valid: true, String: `{"release_id": "r", "pairs": []}`}, nil, false},
		{"a damaged match", sql.NullString{Valid: true, String: `{"release_id": `}, nil, true},
		{"two discs, one track missing on each", sql.NullString{Valid: true, String: two}, []ops.MissingTrack{
			{Disc: 1, Position: 2, Title: "Two", Length: 61.5},
			{Disc: 2, Position: 2, Title: "Four", Length: 63},
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := missingTracks(tt.candidate)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want an error %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("missingTracks = %+v, want %+v", got, tt.want)
			}
		})
	}
}
