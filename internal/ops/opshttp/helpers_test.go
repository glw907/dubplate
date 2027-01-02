package opshttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/reject"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/store"
)

// testHandle is a well-formed record id: 32 lowercase hex characters.
// testID holds the same 16 bytes, written out by hand.
const testHandle = "0123456789abcdef0123456789abcdef"

var testID = id.ID{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}

// ann is the verified member the admitting verifiers answer with.
var ann = identity.Identity{
	Address:  "ann@example.com",
	UserID:   identity.UserID{0x01},
	Username: "ann",
	Channel:  identity.ChannelCookie,
}

// annWire is ann's network actor's wire form, written out rather than
// read back from identity.NetworkActor: member: and the hex of ann's UserID.
const annWire = "member:01000000000000000000000000000000"

// annAnchor is the instant every test session was anchored.
var annAnchor = time.Date(2026, 10, 11, 9, 30, 0, 0, time.UTC)

// A fakeCall is one call a fake seam received.
type fakeCall struct {
	op    ops.Op
	actor identity.Actor
	req   any
}

// A fakeAnswer is what a fake seam answers one operation with.
type fakeAnswer struct {
	resp any
	err  error
}

// A fakeAdmin records every call and the actor it received. It answers
// only an operation it was configured for; any other call fails, so an
// unexpected dispatch can never read as a success.
type fakeAdmin struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

// A fakeSubmissions is the submission seam's counterpart to fakeAdmin.
type fakeSubmissions struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

// A fakePictures is the picture seam's counterpart to fakeAdmin. It
// also records the privilege each call was granted.
type fakePictures struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
	granted []ops.Privilege
}

// A fakeAppPasswords is the app password seam's counterpart to
// fakeAdmin.
type fakeAppPasswords struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakeAppPasswords) CreateAppPassword(_ context.Context, actor identity.Actor, req ops.CreateAppPasswordRequest) (ops.CreateAppPasswordResponse, error) {
	return answer[ops.CreateAppPasswordResponse](f.answers, &f.calls, ops.OpCreateAppPassword, actor, req)
}

func (f *fakeAppPasswords) ListMyAppPasswords(_ context.Context, actor identity.Actor, req ops.ListMyAppPasswordsRequest) (ops.ListMyAppPasswordsResponse, error) {
	return answer[ops.ListMyAppPasswordsResponse](f.answers, &f.calls, ops.OpListMyAppPasswords, actor, req)
}

func (f *fakeAppPasswords) RemoveMyAppPassword(_ context.Context, actor identity.Actor, req ops.RemoveMyAppPasswordRequest) (ops.RemoveMyAppPasswordResponse, error) {
	return answer[ops.RemoveMyAppPasswordResponse](f.answers, &f.calls, ops.OpRemoveMyAppPassword, actor, req)
}

func (f *fakeAppPasswords) ListAppPasswords(_ context.Context, actor identity.Actor, req ops.ListAppPasswordsRequest) (ops.ListAppPasswordsResponse, error) {
	return answer[ops.ListAppPasswordsResponse](f.answers, &f.calls, ops.OpListAppPasswords, actor, req)
}

func (f *fakeAppPasswords) RemoveAppPassword(_ context.Context, actor identity.Actor, req ops.RemoveAppPasswordRequest) (ops.RemoveAppPasswordResponse, error) {
	return answer[ops.RemoveAppPasswordResponse](f.answers, &f.calls, ops.OpRemoveAppPassword, actor, req)
}

func (f *fakeAppPasswords) SetAppPasswordCap(_ context.Context, actor identity.Actor, req ops.SetAppPasswordCapRequest) (ops.SetAppPasswordCapResponse, error) {
	return answer[ops.SetAppPasswordCapResponse](f.answers, &f.calls, ops.OpSetAppPasswordCap, actor, req)
}

// appPasswordSuccesses configures every app password operation to
// succeed, with one app password never used and one used.
func appPasswordSuccesses() map[ops.Op]fakeAnswer {
	fresh := ops.AppPassword{AppPasswordID: testID, Name: "Amperfy on my phone", CreatedAt: annAnchor, Readable: true}
	used := ops.AppPassword{AppPasswordID: testID, Name: "Feishin", CreatedAt: annAnchor, LastUsedAt: new(annAnchor)}
	return map[ops.Op]fakeAnswer{
		ops.OpCreateAppPassword:   {resp: ops.CreateAppPasswordResponse{AppPassword: fresh, Password: "fakefakefakefakefakefake", Username: "ann"}},
		ops.OpListMyAppPasswords:  {resp: ops.ListMyAppPasswordsResponse{AppPasswords: []ops.AppPassword{fresh, used}, Cap: 10}},
		ops.OpRemoveMyAppPassword: {resp: ops.RemoveMyAppPasswordResponse{}},
		ops.OpListAppPasswords: {resp: ops.ListAppPasswordsResponse{AddressesCounted: true, AppPasswords: []ops.MemberAppPassword{
			{AppPasswordID: testID, Name: "Amperfy on my phone", UserID: testID, Username: "ann", DisplayName: "Ann", CreatedAt: annAnchor, Readable: true, Addresses: new(0)},
			{AppPasswordID: testID, Name: "Feishin", UserID: testID, Username: "ann", DisplayName: "Ann", CreatedAt: annAnchor, LastUsedAt: new(annAnchor), Addresses: new(3)},
		}}},
		ops.OpRemoveAppPassword: {resp: ops.RemoveAppPasswordResponse{}},
		ops.OpSetAppPasswordCap: {resp: ops.SetAppPasswordCapResponse{}},
	}
}

// A fakeVolume is the volume seam's counterpart to fakeAdmin.
type fakeVolume struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakeVolume) ServedVolume(_ context.Context, actor identity.Actor, req ops.ServedVolumeRequest) (ops.ServedVolumeResponse, error) {
	return answer[ops.ServedVolumeResponse](f.answers, &f.calls, ops.OpServedVolume, actor, req)
}

// volumeSuccesses configures served_volume to succeed with one app
// password's row.
func volumeSuccesses() map[ops.Op]fakeAnswer {
	return map[ops.Op]fakeAnswer{
		ops.OpServedVolume: {resp: ops.ServedVolumeResponse{WeekStreams: 12, Rows: []ops.VolumeRow{
			{UserID: testID, Username: "ann", DisplayName: "Ann", AppPasswordID: new(testID), AppPasswordName: "Feishin", Bytes: 20_000_000, Tracks: 2},
		}}},
	}
}

// A fakePlaylists is the playlist seam's counterpart to fakeAdmin.
type fakePlaylists struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakePlaylists) ListPlaylists(_ context.Context, actor identity.Actor, req ops.ListPlaylistsRequest) (ops.ListPlaylistsResponse, error) {
	return answer[ops.ListPlaylistsResponse](f.answers, &f.calls, ops.OpListPlaylists, actor, req)
}

func (f *fakePlaylists) SetPlaylistEditors(_ context.Context, actor identity.Actor, req ops.SetPlaylistEditorsRequest) (ops.SetPlaylistEditorsResponse, error) {
	return answer[ops.SetPlaylistEditorsResponse](f.answers, &f.calls, ops.OpSetPlaylistEditors, actor, req)
}

func (f *fakePlaylists) LeavePlaylist(_ context.Context, actor identity.Actor, req ops.LeavePlaylistRequest) (ops.LeavePlaylistResponse, error) {
	return answer[ops.LeavePlaylistResponse](f.answers, &f.calls, ops.OpLeavePlaylist, actor, req)
}

// playlistSuccesses configures every playlist operation to succeed, the
// list with one playlist of each kind.
func playlistSuccesses() map[ops.Op]fakeAnswer {
	bo := ops.OtherMember{UserID: testID, DisplayName: "Bo"}
	return map[ops.Op]fakeAnswer{
		ops.OpListPlaylists: {resp: ops.ListPlaylistsResponse{
			Yours: []ops.OwnPlaylist{{PlaylistID: testID, Name: "Sunday dub", SongCount: 12, Duration: 2400,
				CoverHashes: []string{testHash}, Owned: true, Editors: []ops.OtherMember{bo}}},
			Shared:  []ops.SharedPlaylist{{PlaylistID: testID, Name: "Rocksteady", CoverHashes: []string{}, OwnerDisplayName: "Bo"}},
			Members: []ops.OtherMember{bo},
		}},
		ops.OpSetPlaylistEditors: {resp: ops.SetPlaylistEditorsResponse{}},
		ops.OpLeavePlaylist:      {resp: ops.LeavePlaylistResponse{}},
	}
}

// A fakeNotes is fakeAdmin's counterpart for the caller seam and the
// album note seam.
type fakeNotes struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakeNotes) GetMe(_ context.Context, actor identity.Actor, _ ops.Privilege, req ops.GetMeRequest) (ops.GetMeResponse, error) {
	return answer[ops.GetMeResponse](f.answers, &f.calls, ops.OpGetMe, actor, req)
}

func (f *fakeNotes) ListMyAlbums(_ context.Context, actor identity.Actor, _ ops.Privilege, req ops.ListMyAlbumsRequest) (ops.ListMyAlbumsResponse, error) {
	return answer[ops.ListMyAlbumsResponse](f.answers, &f.calls, ops.OpListMyAlbums, actor, req)
}

func (f *fakeNotes) SetAlbumNote(_ context.Context, actor identity.Actor, _ ops.Privilege, req ops.SetAlbumNoteRequest) (ops.SetAlbumNoteResponse, error) {
	return answer[ops.SetAlbumNoteResponse](f.answers, &f.calls, ops.OpSetAlbumNote, actor, req)
}

// noteSuccesses configures get_me and every album note operation to
// succeed, the list with one album holding every field and one holding
// the fewest.
func noteSuccesses() map[ops.Op]fakeAnswer {
	return map[ops.Op]fakeAnswer{
		ops.OpGetMe: {resp: ops.GetMeResponse{DisplayName: "Ann", Admin: true}},
		ops.OpListMyAlbums: {resp: ops.ListMyAlbumsResponse{Total: 2, Albums: []ops.NotedAlbum{
			{AlbumID: testID, Title: "Super Ape", Artist: "Lee Perry", CoverHash: new(testHash), AddedAt: annAnchor, Source: "vinyl",
				Note: "Quiet pressing.", Yours: true, AdderDisplayName: new("Ann")},
			{AlbumID: testID, Title: "Blackboard Jungle", Artist: "Lee Perry", AddedAt: annAnchor, Source: "folder_admit"},
		}}},
		ops.OpSetAlbumNote: {resp: ops.SetAlbumNoteResponse{}},
	}
}

func answer[T any](answers map[ops.Op]fakeAnswer, calls *[]fakeCall, op ops.Op, actor identity.Actor, req any) (T, error) {
	*calls = append(*calls, fakeCall{op: op, actor: actor, req: req})
	var zero T
	a, ok := answers[op]
	if !ok {
		return zero, fmt.Errorf("fake seam: %s not configured", op)
	}
	if a.err != nil {
		return zero, a.err
	}
	resp, ok := a.resp.(T)
	if !ok {
		return zero, fmt.Errorf("fake seam: %s configured with %T", op, a.resp)
	}
	return resp, nil
}

func (f *fakeAdmin) ListMembers(_ context.Context, actor identity.Actor, req ops.ListMembersRequest) (ops.ListMembersResponse, error) {
	return answer[ops.ListMembersResponse](f.answers, &f.calls, ops.OpListMembers, actor, req)
}

func (f *fakeAdmin) AddMember(_ context.Context, actor identity.Actor, req ops.AddMemberRequest) (ops.AddMemberResponse, error) {
	return answer[ops.AddMemberResponse](f.answers, &f.calls, ops.OpAddMember, actor, req)
}

func (f *fakeAdmin) RemoveMember(_ context.Context, actor identity.Actor, req ops.RemoveMemberRequest) (ops.RemoveMemberResponse, error) {
	return answer[ops.RemoveMemberResponse](f.answers, &f.calls, ops.OpRemoveMember, actor, req)
}

func (f *fakeAdmin) DemoteMember(_ context.Context, actor identity.Actor, req ops.DemoteMemberRequest) (ops.DemoteMemberResponse, error) {
	return answer[ops.DemoteMemberResponse](f.answers, &f.calls, ops.OpDemoteMember, actor, req)
}

func (f *fakeAdmin) ListSettings(_ context.Context, actor identity.Actor, req ops.ListSettingsRequest) (ops.ListSettingsResponse, error) {
	return answer[ops.ListSettingsResponse](f.answers, &f.calls, ops.OpListSettings, actor, req)
}

func (f *fakeAdmin) SetSetting(_ context.Context, actor identity.Actor, req ops.SetSettingRequest) (ops.SetSettingResponse, error) {
	return answer[ops.SetSettingResponse](f.answers, &f.calls, ops.OpSetSetting, actor, req)
}

func (f *fakeAdmin) ResetSetting(_ context.Context, actor identity.Actor, req ops.ResetSettingRequest) (ops.ResetSettingResponse, error) {
	return answer[ops.ResetSettingResponse](f.answers, &f.calls, ops.OpResetSetting, actor, req)
}

func (f *fakeAdmin) ListSourceTokens(_ context.Context, actor identity.Actor, req ops.ListSourceTokensRequest) (ops.ListSourceTokensResponse, error) {
	return answer[ops.ListSourceTokensResponse](f.answers, &f.calls, ops.OpListSourceTokens, actor, req)
}

func (f *fakeAdmin) SetSourceToken(_ context.Context, actor identity.Actor, req ops.SetSourceTokenRequest) (ops.SetSourceTokenResponse, error) {
	return answer[ops.SetSourceTokenResponse](f.answers, &f.calls, ops.OpSetSourceToken, actor, req)
}

func (f *fakeAdmin) ClearSourceToken(_ context.Context, actor identity.Actor, req ops.ClearSourceTokenRequest) (ops.ClearSourceTokenResponse, error) {
	return answer[ops.ClearSourceTokenResponse](f.answers, &f.calls, ops.OpClearSourceToken, actor, req)
}

func (f *fakeSubmissions) CreateSubmission(_ context.Context, actor identity.Actor, req ops.CreateSubmissionRequest) (ops.CreateSubmissionResponse, error) {
	return answer[ops.CreateSubmissionResponse](f.answers, &f.calls, ops.OpCreateSubmission, actor, req)
}

func (f *fakeSubmissions) ListSubmissions(_ context.Context, actor identity.Actor, req ops.ListSubmissionsRequest) (ops.ListSubmissionsResponse, error) {
	return answer[ops.ListSubmissionsResponse](f.answers, &f.calls, ops.OpListSubmissions, actor, req)
}

func (f *fakeSubmissions) GetSubmission(_ context.Context, actor identity.Actor, req ops.GetSubmissionRequest) (ops.GetSubmissionResponse, error) {
	return answer[ops.GetSubmissionResponse](f.answers, &f.calls, ops.OpGetSubmission, actor, req)
}

func (f *fakeSubmissions) RetrySubmission(_ context.Context, actor identity.Actor, req ops.RetrySubmissionRequest) (ops.RetrySubmissionResponse, error) {
	return answer[ops.RetrySubmissionResponse](f.answers, &f.calls, ops.OpRetrySubmission, actor, req)
}

func (f *fakeSubmissions) RouteUnlisted(_ context.Context, actor identity.Actor, req ops.RouteUnlistedRequest) (ops.RouteUnlistedResponse, error) {
	return answer[ops.RouteUnlistedResponse](f.answers, &f.calls, ops.OpRouteUnlisted, actor, req)
}

func (f *fakeSubmissions) CancelSubmission(_ context.Context, actor identity.Actor, req ops.CancelSubmissionRequest) (ops.CancelSubmissionResponse, error) {
	return answer[ops.CancelSubmissionResponse](f.answers, &f.calls, ops.OpCancelSubmission, actor, req)
}

func (f *fakePictures) GetSubmissionPictures(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.GetSubmissionPicturesRequest) (ops.GetSubmissionPicturesResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.GetSubmissionPicturesResponse](f.answers, &f.calls, ops.OpGetSubmissionPictures, actor, req)
}

func (f *fakePictures) UploadPicture(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.UploadPictureRequest) (ops.UploadPictureResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.UploadPictureResponse](f.answers, &f.calls, ops.OpUploadPicture, actor, req)
}

func (f *fakePictures) SearchPictures(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.SearchPicturesRequest) (ops.SearchPicturesResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.SearchPicturesResponse](f.answers, &f.calls, ops.OpSearchPictures, actor, req)
}

func (f *fakePictures) SetPicture(_ context.Context, actor identity.Actor, granted ops.Privilege, req ops.SetPictureRequest) (ops.SetPictureResponse, error) {
	f.granted = append(f.granted, granted)
	return answer[ops.SetPictureResponse](f.answers, &f.calls, ops.OpSetPicture, actor, req)
}

// testCandidate is a candidate's id, as crypto/rand.Text spells one.
const testCandidate = "MZXW6YTBOI5GKZLMNFXGOZLSMQ"

// testHash is a stored picture's name: a SHA-256 in lowercase hex.
const testHash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

// pictureSuccesses configures every picture operation to succeed, with
// one of each picture state.
func pictureSuccesses() map[ops.Op]fakeAnswer {
	found := ops.Picture{State: ops.PictureFound, Hash: new(testHash), Source: new("upload"), CanChange: true}
	return map[ops.Op]fakeAnswer{
		ops.OpGetSubmissionPictures: {resp: ops.GetSubmissionPicturesResponse{
			Cover: found,
			Artists: []ops.ArtistPicture{
				{ArtistID: testID, Name: "Millie Small", New: true, State: ops.PictureFallback, Hash: new(testHash), CanChange: true},
				{ArtistID: testID, Name: "Joe Higgs", State: ops.PictureFound, Hash: new(testHash), Source: new("wikimedia_commons"),
					Credit: new("A. Photographer"), License: new("CC BY-SA 4.0"), SourceURL: new("https://commons.wikimedia.org/wiki/File:J.jpg")},
				{ArtistID: testID, Name: "Prince Far I", State: ops.PictureLooking},
			},
		}},
		ops.OpUploadPicture: {resp: ops.UploadPictureResponse{Picture: found}},
		ops.OpSearchPictures: {resp: ops.SearchPicturesResponse{Candidates: []ops.Candidate{
			{CandidateID: testCandidate, Width: 1200, Height: 1200, Credit: new("A. Photographer"), License: new("CC BY-SA 4.0")},
			{CandidateID: testCandidate, Width: 800, Height: 800, InUse: true, Fallback: true},
		}}},
		ops.OpSetPicture: {resp: ops.SetPictureResponse{Picture: found}},
	}
}

// testSubmission is a submission status every fixture's get, retry, and
// cancel answers with, carrying one of each reason-bearing field.
var testSubmission = ops.GetSubmissionResponse{
	SubmissionID: testID,
	State:        "rejected",
	VerdictUnit:  "album",
	EnteredKind:  "live",
	Container:    "files",
	Source:       "vinyl",
	CreatedAt:    annAnchor,
	UpdatedAt:    annAnchor,
	Events: []ops.SubmissionEvent{
		{At: annAnchor, Kind: "uploading"},
		{At: annAnchor, Kind: "rejected", Reason: new(reject.Of(reject.Corrupt))},
	},
	Files: []ops.SubmissionFile{
		{FileID: testID, Path: "a/1.flac", Size: 10, Received: true, Reason: new(reject.Of(reject.Corrupt))},
		{FileID: testID, Path: "a/2.flac", Size: 10, Received: false},
	},
	Warnings: []ops.SubmissionWarning{
		{Reason: reject.Of(reject.ExtrasDropped), Subject: new("scan.jpg")},
		{Reason: reject.Of(reject.NoCoverArt)},
	},
	ExpiresAt:    new(annAnchor),
	NamedRelease: &ops.Release{ReleaseID: testRelease, Title: "Super Ape", Label: "Upsetter", Year: 1976, Country: "JM"},
	NamedDropped: true,
	Ask:          &testAsk,
	NotAddedBy:   "June",
}

// testAsk is a decided ask with every field.
var testAsk = ops.SubmissionAsk{AskedAt: annAnchor, Note: "A radio session.", Outcome: "back", By: "June", Answer: "Add the year.", DecidedAt: new(annAnchor)}

// submissionSuccesses configures every submission operation to succeed.
func submissionSuccesses() map[ops.Op]fakeAnswer {
	return map[ops.Op]fakeAnswer{
		ops.OpCreateSubmission: {resp: ops.CreateSubmissionResponse{SubmissionID: testID, Files: []ops.CreatedFile{{Path: "a/1.flac", FileID: testID}}}},
		ops.OpListSubmissions: {resp: ops.ListSubmissionsResponse{Submissions: []ops.SubmissionSummary{
			{SubmissionID: testID, State: "uploading", VerdictUnit: "album", CreatedAt: annAnchor, UpdatedAt: annAnchor},
			{SubmissionID: testID, State: "asked", VerdictUnit: "album", Ask: &ops.SubmissionAsk{AskedAt: annAnchor}, CreatedAt: annAnchor, UpdatedAt: annAnchor},
			{SubmissionID: testID, State: "pushed_back", VerdictUnit: "album", ExpiresAt: new(annAnchor),
				NamedRelease: &ops.Release{ReleaseID: testRelease}, NamedDropped: true, Ask: &testAsk, NotAddedBy: "June",
				CreatedAt: annAnchor, UpdatedAt: annAnchor}}}},
		ops.OpAskAdmin:         {resp: ops.AskAdminResponse{}},
		ops.OpNameRelease:      {resp: ops.NameReleaseResponse{}},
		ops.OpDecideAsk:        {resp: ops.DecideAskResponse{}},
		ops.OpGetSubmission:    {resp: testSubmission},
		ops.OpRetrySubmission:  {resp: ops.RetrySubmissionResponse(testSubmission)},
		ops.OpRouteUnlisted:    {resp: ops.RouteUnlistedResponse(testSubmission)},
		ops.OpCancelSubmission: {resp: ops.CancelSubmissionResponse(testSubmission)},
	}
}

// adminSuccesses configures every admin operation to succeed.
func adminSuccesses() map[ops.Op]fakeAnswer {
	return map[ops.Op]fakeAnswer{
		ops.OpListMembers:  {resp: ops.ListMembersResponse{Members: []ops.Member{{UserID: testID, Address: "ann@example.com", Username: "ann", Admin: true}}}},
		ops.OpAddMember:    {resp: ops.AddMemberResponse{Member: ops.Member{UserID: testID, Address: "bo@example.com", Username: "bo"}}},
		ops.OpRemoveMember: {resp: ops.RemoveMemberResponse{}},
		ops.OpDemoteMember: {resp: ops.DemoteMemberResponse{}},
		ops.OpListSettings: {resp: ops.ListSettingsResponse{Settings: []ops.SettingEntry{{Key: "DUBPLATE_REAUTH_WINDOW", Home: "store", Description: "d", Apply: "next_operation", Sensitivity: "sensitive"}}}},
		ops.OpSetSetting:   {resp: ops.SetSettingResponse{Key: "DUBPLATE_REAUTH_WINDOW", Apply: "next_operation", Source: "admin"}},
		ops.OpResetSetting: {resp: ops.ResetSettingResponse{Key: "DUBPLATE_REAUTH_WINDOW", Apply: "next_operation", Source: "env_seed"}},

		ops.OpListSourceTokens: {resp: ops.ListSourceTokensResponse{Fresh: true, Tokens: []ops.SourceToken{{Source: "discogs", Set: true}}}},
		ops.OpSetSourceToken:   {resp: ops.SetSourceTokenResponse{Source: "discogs", Set: true}},
		ops.OpClearSourceToken: {resp: ops.ClearSourceTokenResponse{Source: "discogs", Set: false}},
	}
}

// mountPrefix is the owned prefix every test mount serves under.
const mountPrefix = "/dub"

// testPrefix returns mountPrefix as the shell's [serve.Prefix].
func testPrefix(t *testing.T) serve.Prefix {
	t.Helper()
	prefix, err := serve.ParsePrefix([]string{"DUBPLATE_SERVE_PREFIX=" + mountPrefix})
	if err != nil {
		t.Fatalf("serve.ParsePrefix: %v", err)
	}
	return prefix
}

// grant is a verifier admitting every request as who's network actor,
// granted p.
func grant(who identity.Identity, p ops.Privilege) Verifier {
	return func(http.ResponseWriter, *http.Request) (identity.Actor, ops.Privilege, error) {
		return identity.NetworkActor(who, annAnchor, "192.0.2.1"), p, nil
	}
}

// seededStore opens a new store holding the rows seed writes.
func seededStore(t *testing.T, seed func(context.Context, *store.Tx) error) *store.Handle {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := h.Update(ctx, seed); err != nil {
		t.Fatalf("seed the store: %v", err)
	}
	return h
}

// memberMounts holds, by member, a mount that admits every request as
// that member.
type memberMounts map[string]http.Handler

// post sends op as who and returns the status and the body.
func (m memberMounts) post(who string, op ops.Op, body string) (int, string) {
	req := httptest.NewRequest(http.MethodPost, mountPrefix+"/api/v1/"+string(op), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	m[who].ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

// admitAnn admits every request as ann, granted admin.
func admitAnn() Verifier {
	return grant(ann, ops.PrivilegeAdmin)
}

// A fixture is a mount over fake seams and a verifier that counts its
// calls, with its log captured. Each seam answers every operation with
// a success until a test sets its answers.
type fixture struct {
	m        *mount
	admin    *fakeAdmin
	subs     *fakeSubmissions
	pics     *fakePictures
	pass     *fakeAppPasswords
	vol      *fakeVolume
	lists    *fakePlaylists
	notes    *fakeNotes
	queue    *fakeQueue
	repairs  *fakeRepairs
	genres   *fakeGenres
	verified int
	log      *bytes.Buffer
}

// newFixture builds a mount whose verifier answers decide.
func newFixture(t *testing.T, decide Verifier) *fixture {
	t.Helper()
	f := &fixture{
		admin:   &fakeAdmin{answers: adminSuccesses()},
		subs:    &fakeSubmissions{answers: submissionSuccesses()},
		pics:    &fakePictures{answers: pictureSuccesses()},
		pass:    &fakeAppPasswords{answers: appPasswordSuccesses()},
		vol:     &fakeVolume{answers: volumeSuccesses()},
		lists:   &fakePlaylists{answers: playlistSuccesses()},
		notes:   &fakeNotes{answers: noteSuccesses()},
		queue:   &fakeQueue{answers: queueSuccesses()},
		repairs: &fakeRepairs{answers: repairSuccesses()},
		genres:  &fakeGenres{answers: genreSuccesses()},
		log:     &bytes.Buffer{},
	}
	verify := func(w http.ResponseWriter, r *http.Request) (identity.Actor, ops.Privilege, error) {
		f.verified++
		return decide(w, r)
	}
	h, err := NewMount(f.admin, f.subs, f.pics, f.pass, f.pass, f.vol, f.lists, f.notes, f.notes, f.queue, f.repairs, f.genres, testPrefix(t), verify, slog.New(slog.NewTextHandler(f.log, nil)))
	if err != nil {
		t.Fatalf("NewMount: %v", err)
	}
	m, ok := h.(*mount)
	if !ok {
		t.Fatalf("NewMount returned %T, want *mount", h)
	}
	f.m = m
	return f
}

// operationCalls is the number of calls the seams under f have
// received.
func operationCalls(f *fixture) int {
	return len(f.admin.calls) + len(f.subs.calls) + len(f.pics.calls) + len(f.pass.calls) + len(f.vol.calls) + len(f.lists.calls) + len(f.notes.calls) +
		len(f.queue.calls) + len(f.repairs.calls) + len(f.genres.calls)
}

// do sends one request to target, which follows the mount's v1 base
// as written; an empty contentType sends no Content-Type header at all.
func (f *fixture) do(method, target, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, mountPrefix+"/api/v1"+target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	f.m.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) post(op ops.Op, body string) *httptest.ResponseRecorder {
	return f.do(http.MethodPost, "/"+string(op), "application/json", body)
}

// send sends one JSON request to path, the whole path the mount sees.
func (f *fixture) send(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/x", strings.NewReader(body))
	req.URL.Path = path
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.m.ServeHTTP(rec, req)
	return rec
}

// errorAnswer decodes rec's JSON error body, failing t when the body is
// not exactly that shape or the answer may be cached.
func errorAnswer(t *testing.T, rec *httptest.ResponseRecorder) (code ops.Code, reason string, hasReason bool) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	var body map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	detail, ok := body["error"]
	if !ok || len(body) != 1 {
		t.Fatalf("error body %q: want one key, error", rec.Body.String())
	}
	reason, hasReason = detail["reason"]
	return ops.Code(detail["code"]), reason, hasReason
}

// errorDetailOf reads the optional error.detail of rec's JSON error
// body, and whether the key is present.
func errorDetailOf(t *testing.T, rec *httptest.ResponseRecorder) (detail string, present bool) {
	t.Helper()
	var body map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	detail, present = body["error"]["detail"]
	return detail, present
}

// paddedObject returns a JSON object of exactly n bytes: one unknown
// key whose string value fills the rest.
func paddedObject(n int) string {
	const frame = `{"pad":""}`
	return `{"pad":"` + strings.Repeat("x", n-len(frame)) + `"}`
}
