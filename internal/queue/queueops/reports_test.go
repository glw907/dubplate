package queueops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// minute is one in Unix microseconds.
const minute = 60_000_000

// shelf adds a private collection of owner's.
func (f *fixture) shelf(t *testing.T, name string, owner identity.UserID) id.ID {
	t.Helper()
	coll := id.New()
	f.write(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES (?, ?, ?, ?, 'private', 'server')`,
		coll, name, []byte(name), owner)
	return coll
}

// library is the main route's collection.
func (f *fixture) library(t *testing.T) id.ID {
	t.Helper()
	var coll id.ID
	if err := f.h.QueryRow(t.Context(), `SELECT id FROM collections WHERE intake_route = 'default'`).Scan(&coll); err != nil {
		t.Fatal(err)
	}
	return coll
}

// A testAlbum is an album in the fixture's store with its four tracks.
type testAlbum struct {
	id     id.ID
	tracks []ops.AlbumTrack
}

// album has adder add an album to coll, from 1976 with a cover, at
// testNow, its tracks "One" and "Two" on each of two discs.
func (f *fixture) album(t *testing.T, coll id.ID, adder identity.UserID, artist, title string) testAlbum {
	t.Helper()
	added := testAlbum{id: id.New()}
	sub := id.New()
	f.write(t, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', 'vinyl', 1, 0, 1, 1)`, sub, adder, coll)
	year := 1976
	a := catalog.Album{ID: added.id, Collection: coll, Submission: sub, User: adder, Source: "vinyl",
		AlbumKey: append(added.id[:], added.id[:]...), RelDir: added.id.String(), Title: title, Artist: artist,
		TitleSortKey: strings.ToLower(title), ArtistSortKey: strings.ToLower(artist), Year: &year, DiscTotal: 2,
		CoverHash: bytes.Repeat([]byte{0xab}, 32), Artists: []catalog.Credit{{Name: artist, SortKey: strings.ToLower(artist)}}}
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		if err := catalog.AddAlbum(ctx, tx, a, testNow); err != nil {
			return err
		}
		// The last track goes in first, so insertion order does not pass.
		for _, n := range []ops.AlbumTrack{{Disc: 2, Number: 2, Title: "Two"}, {Disc: 2, Number: 1, Title: "One"},
			{Disc: 1, Number: 2, Title: "Two"}, {Disc: 1, Number: 1, Title: "One"}} {
			n.TrackID = id.New()
			added.tracks = append([]ops.AlbumTrack{n}, added.tracks...)
			if err := catalog.AddTrack(ctx, tx, a, catalog.Track{ID: n.TrackID, RelPath: n.TrackID.String(), Disc: n.Disc, Track: n.Number,
				Title: n.Title, Artist: artist, TitleSortKey: strings.ToLower(n.Title), AudioKey: n.TrackID[:],
				FileHash: append(n.TrackID[:], n.TrackID[:]...), Size: 1, SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 1}); err != nil {
				return err
			}
		}
		return nil
	})
	return added
}

func actor(user identity.UserID) identity.Actor {
	return identity.NetworkActor(identity.Identity{
		Address: "caller@example.invalid", UserID: user, Username: "caller", Channel: identity.ChannelCookie,
	}, time.UnixMicro(testNow), "192.0.2.1")
}

func (f *fixture) report(t *testing.T, by identity.UserID, req ops.ReportProblemRequest) id.ID {
	t.Helper()
	got, err := f.s.ReportProblem(t.Context(), actor(by), req)
	if err != nil {
		t.Fatalf("ReportProblem(%+v): %v", req, err)
	}
	return got.ReportID
}

func (f *fixture) myReports(t *testing.T, user identity.UserID) []ops.MyReport {
	t.Helper()
	got, err := f.s.ListMyReports(t.Context(), actor(user), ops.ListMyReportsRequest{})
	if err != nil {
		t.Fatalf("ListMyReports: %v", err)
	}
	return got.Reports
}

func (f *fixture) at(at int64) { f.s.now = func() time.Time { return time.UnixMicro(at) } }

// refused checks that err refuses with code and detail, and returns the
// earlier decision it names, if any.
func refused(t *testing.T, what string, err error, code ops.Code, detail ops.Detail) *ops.Decided {
	t.Helper()
	var got *ops.Error
	if !errors.As(err, &got) || got.Code != code || got.Detail != detail {
		t.Fatalf("%s answers %v, want %s with detail %q", what, err, code, detail)
	}
	return got.Decided
}

// abCover is the wire form of the cover hash every test album has.
var abCover = "abababababababababababababababababababababababababababababababab"

// Mutations: no-repeat-check opens a second report of one kind, and
// others-reports-listed lists every member's.
func TestReportProblem(t *testing.T) {
	f := newFixture(t)
	dan := f.person(t, "Dan", "dan.member", false)
	rosa := f.person(t, "Rosa", "rosa.admin", true)
	album := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape")
	other := f.album(t, f.library(t), f.june, "Augustus Pablo", "East of the River Nile")
	hidden := f.album(t, f.shelf(t, "Shelf", dan), dan, "Lee Perry", "Hidden")
	track4 := album.tracks[3]

	audio := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, TrackID: &track4.TrackID, Kind: "audio", Note: " It skips.\n"})
	shown := ops.ReportedAlbum{AlbumID: album.id, Title: "Super Ape", Artist: "The Upsetters", CoverHash: &abCover}
	open := ops.MyReport{ReportID: audio, Kind: "audio", Album: shown, Track: &track4, ReportedAt: store.TimeFromMicros(testNow), Outcome: "open", Note: "It skips."}
	if got := f.myReports(t, f.mara); !reflect.DeepEqual(got, []ops.MyReport{open}) {
		t.Errorf("the reporter lists %+v, want %+v", got, open)
	}
	for name, user := range map[string]identity.UserID{"a member": dan, "an admin": f.june} {
		if got := f.myReports(t, user); got == nil || len(got) != 0 {
			t.Errorf("%s who reported nothing lists %+v, want an empty list", name, got)
		}
	}

	unknown := id.New()
	for _, tt := range []struct {
		name   string
		req    ops.ReportProblemRequest
		code   ops.Code
		detail ops.Detail
	}{
		{"the same kind again", ops.ReportProblemRequest{AlbumID: album.id, Kind: "audio"}, ops.CodeConflict, ops.DetailAlreadyReported},
		{"an unknown album", ops.ReportProblemRequest{AlbumID: unknown, Kind: "audio"}, ops.CodeNotFound, ops.DetailAlbumGone},
		{"a hidden album", ops.ReportProblemRequest{AlbumID: hidden.id, Kind: "audio"}, ops.CodeNotFound, ops.DetailAlbumGone},
		{"a hidden album and its track", ops.ReportProblemRequest{AlbumID: hidden.id, TrackID: &hidden.tracks[0].TrackID, Kind: "audio"},
			ops.CodeNotFound, ops.DetailAlbumGone},
		{"a track of another album", ops.ReportProblemRequest{AlbumID: album.id, TrackID: &other.tracks[0].TrackID, Kind: "names"}, ops.CodeInvalidRequest, ""},
		{"a hidden album's track", ops.ReportProblemRequest{AlbumID: album.id, TrackID: &hidden.tracks[0].TrackID, Kind: "names"}, ops.CodeInvalidRequest, ""},
		{"an unknown kind", ops.ReportProblemRequest{AlbumID: album.id, Kind: "loud"}, ops.CodeInvalidRequest, ""},
		{"no kind", ops.ReportProblemRequest{AlbumID: album.id}, ops.CodeInvalidRequest, ""},
		{"a long note", ops.ReportProblemRequest{AlbumID: album.id, Kind: "names", Note: strings.Repeat("é", 1001)}, ops.CodeInvalidRequest, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.s.ReportProblem(t.Context(), actor(f.mara), tt.req)
			refused(t, tt.name, err, tt.code, tt.detail)
		})
	}
	if got := f.myReports(t, f.mara); len(got) != 1 {
		t.Errorf("after the refusals the reporter lists %d reports, want 1", len(got))
	}

	f.at(testNow + minute)
	cover := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "cover"})
	f.report(t, dan, ops.ReportProblemRequest{AlbumID: album.id, Kind: "audio"})

	answer := strings.Repeat("é", 998) + "\nx"
	f.at(testNow + 2*minute)
	if _, err := f.s.AnswerReport(t.Context(), actor(f.june), ops.AnswerReportRequest{ReportID: audio, Note: answer}); err != nil {
		t.Fatalf("AnswerReport: %v", err)
	}
	if _, err := f.s.DismissReport(t.Context(), actor(f.june), ops.DismissReportRequest{ReportID: cover}); err != nil {
		t.Fatalf("DismissReport: %v", err)
	}
	closed := store.TimeFromMicros(testNow + 2*minute)
	answered, dismissed := open, ops.MyReport{ReportID: cover, Kind: "cover", Album: shown, ReportedAt: store.TimeFromMicros(testNow + minute),
		Outcome: "dismissed", By: "June", ClosedAt: &closed}
	answered.Outcome, answered.By, answered.ClosedAt, answered.Answer = "answered", "June", &closed, answer
	got := f.myReports(t, f.mara)
	if want := []ops.MyReport{dismissed, answered}; !reflect.DeepEqual(got, want) {
		t.Errorf("after both close the reporter lists\n%+v, want\n%+v", got, want)
	}
	if body, err := json.Marshal(got); err != nil || strings.Contains(string(body), "june.admin") {
		t.Errorf("the list holds the admin's username (%v): %s", err, body)
	}

	_, err := f.s.AnswerReport(t.Context(), actor(rosa), ops.AnswerReportRequest{ReportID: audio, Note: "Fixed."})
	if got := refused(t, "a second answer", err, ops.CodeConflict, ""); got == nil || *got != (ops.Decided{By: "June", Outcome: "answered"}) {
		t.Errorf("a second answer names %+v, want June answered", got)
	}
	_, err = f.s.DismissReport(t.Context(), actor(rosa), ops.DismissReportRequest{ReportID: cover})
	if got := refused(t, "a second dismissal", err, ops.CodeConflict, ""); got == nil || *got != (ops.Decided{By: "June", Outcome: "dismissed"}) {
		t.Errorf("a second dismissal names %+v, want June dismissed", got)
	}

	onHidden := f.report(t, dan, ops.ReportProblemRequest{AlbumID: hidden.id, Kind: "names"})
	ask := f.ask(t, "The Upsetters", "Dubplates", "", testNow)
	var askID id.ID
	if err := f.h.QueryRow(t.Context(), `SELECT id FROM queue_items WHERE submission_id = ?`, ask).Scan(&askID); err != nil {
		t.Fatal(err)
	}
	for name, report := range map[string]id.ID{"an unknown report": unknown, "a report on a hidden album": onHidden, "an ask": askID} {
		_, err := f.s.AnswerReport(t.Context(), actor(f.june), ops.AnswerReportRequest{ReportID: report, Note: "Fixed."})
		refused(t, "an answer of "+name, err, ops.CodeNotFound, "")
		_, err = f.s.DismissReport(t.Context(), actor(f.june), ops.DismissReportRequest{ReportID: report})
		refused(t, "a dismissal of "+name, err, ops.CodeNotFound, "")
	}
	if got := f.myReports(t, dan); len(got) != 2 || got[0].Outcome != "open" || got[1].Outcome != "open" {
		t.Errorf("dan's reports = %+v, want two still open", got)
	}

	f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "audio"})
}

// The session's privilege is read before the write waits its turn, so
// a caller removed or demoted since then writes nothing.
func TestReportWritesReadTheRosterAgain(t *testing.T) {
	f := newFixture(t)
	album := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape")
	report := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "audio"})
	f.write(t, `UPDATE users SET admin = 0 WHERE id = ?`, f.june)
	f.write(t, `UPDATE users SET tombstoned_at = 2 WHERE id = ?`, f.mara)

	_, err := f.s.AnswerReport(t.Context(), actor(f.june), ops.AnswerReportRequest{ReportID: report, Note: "Fixed."})
	refused(t, "a demoted admin's answer", err, ops.CodeForbidden, "")
	_, err = f.s.DismissReport(t.Context(), actor(f.june), ops.DismissReportRequest{ReportID: report})
	refused(t, "a demoted admin's dismissal", err, ops.CodeForbidden, "")
	_, err = f.s.ReportProblem(t.Context(), actor(f.mara), ops.ReportProblemRequest{AlbumID: album.id, Kind: "cover"})
	refused(t, "a removed member's report", err, ops.CodeForbidden, "")
	if got := f.myReports(t, f.mara); len(got) != 1 || got[0].Outcome != "open" {
		t.Errorf("the reports = %+v, want the first, still open", got)
	}
}

// Mutation: hidden-album-listed names an album its reporter can no
// longer see.
func TestListMyReportsLeavesOutAHiddenAlbum(t *testing.T) {
	f := newFixture(t)
	library := f.library(t)
	album := f.album(t, library, f.june, "The Upsetters", "Super Ape")
	f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "audio"})
	if got := f.myReports(t, f.mara); len(got) != 1 {
		t.Fatalf("the reporter lists %d reports, want 1", len(got))
	}
	f.write(t, `UPDATE collections SET visibility = 'private' WHERE id = ?`, library)
	if got := f.myReports(t, f.mara); len(got) != 0 {
		t.Errorf("with the album hidden the reporter lists %+v, want none", got)
	}
}

func (f *fixture) find(t *testing.T, user identity.UserID, p ops.Privilege, req ops.FindAlbumsRequest) ops.FindAlbumsResponse {
	t.Helper()
	got, err := f.s.FindAlbums(t.Context(), actor(user), p, req)
	if err != nil {
		t.Fatalf("FindAlbums(%+v): %v", req, err)
	}
	return got
}

// Mutation: member-reads-adder answers a member an admin's fields.
func TestFindAlbums(t *testing.T) {
	f := newFixture(t)
	dan := f.person(t, "Dan", "dan.member", false)
	library, unlisted := f.library(t), id.New()
	f.write(t, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer, intake_route)
		VALUES (?, 'Unlisted music', ?, ?, 'group', 'server', 'unlisted')`, unlisted, []byte("unlisted"), f.june)
	ape := f.album(t, library, dan, "Lee Perry", "Super Ape")
	f.write(t, `UPDATE albums SET year = NULL, cover_hash = NULL WHERE id = ?`, f.album(t, unlisted, f.mara, "Unknown", "Dubplate").id)
	hidden := f.album(t, f.shelf(t, "Shelf", dan), dan, "Lee Perry", "Super Ape Returns")
	for n := range 30 {
		f.album(t, library, f.june, "Various", fmt.Sprintf("Volume %02d", n))
	}

	year, added := 1976, store.TimeFromMicros(testNow)
	forMember := ops.FoundAlbum{AlbumID: ape.id, Title: "Super Ape", Artist: "Lee Perry", CoverHash: &abCover, Year: &year, Tracks: ape.tracks}
	forAdmin := forMember
	forAdmin.Collection = &ops.SubmissionLibrary{CollectionID: library, Name: "Library"}
	forAdmin.AddedBy, forAdmin.AddedAt = "Dan", &added
	routes := []ops.RouteCollection{{CollectionID: library, Route: "", Name: "Library"}, {CollectionID: unlisted, Route: "unlisted", Name: "Unlisted music"}}
	member := ops.FindAlbumsResponse{Albums: []ops.FoundAlbum{forMember}}
	admin := ops.FindAlbumsResponse{Albums: []ops.FoundAlbum{forAdmin}, Collections: routes}
	for _, tt := range []struct {
		name string
		p    ops.Privilege
		req  ops.FindAlbumsRequest
		want ops.FindAlbumsResponse
	}{
		{"a member by title", ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "super ape"}, member},
		{"a member by artist", ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "perry"}, member},
		{"a member by id", ops.PrivilegeMember, ops.FindAlbumsRequest{AlbumID: &ape.id}, member},
		{"a member by a hidden id", ops.PrivilegeMember, ops.FindAlbumsRequest{AlbumID: &hidden.id}, ops.FindAlbumsResponse{Albums: []ops.FoundAlbum{}}},
		{"an admin by title", ops.PrivilegeAdmin, ops.FindAlbumsRequest{Q: "super ape"}, admin},
		{"an admin by artist", ops.PrivilegeAdmin, ops.FindAlbumsRequest{Q: "perry"}, admin},
		{"an admin by id", ops.PrivilegeAdmin, ops.FindAlbumsRequest{AlbumID: &ape.id}, admin},
		{"an admin by a hidden id", ops.PrivilegeAdmin, ops.FindAlbumsRequest{AlbumID: &hidden.id},
			ops.FindAlbumsResponse{Albums: []ops.FoundAlbum{}, Collections: routes}},
		{"text with nothing to match", ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "\x00"}, ops.FindAlbumsResponse{Albums: []ops.FoundAlbum{}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := f.mara
			if tt.p == ops.PrivilegeAdmin {
				user = f.june
			}
			if got := f.find(t, user, tt.p, tt.req); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("find_albums answers\n%+v, want\n%+v", got, tt.want)
			}
		})
	}

	if got := f.find(t, f.mara, ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "dubplate"}).Albums; len(got) != 1 || got[0].Year != nil || got[0].CoverHash != nil {
		t.Errorf("an album with no year and no cover = %+v, want both nil", got)
	}
	body, err := json.Marshal(f.find(t, f.mara, ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "super ape"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"collection", "added_by", "added_at", "Dan"} {
		if strings.Contains(string(body), field) {
			t.Errorf("a member's answer holds %q: %s", field, body)
		}
	}

	volumes := f.find(t, f.mara, ops.PrivilegeMember, ops.FindAlbumsRequest{Q: "volume"}).Albums
	titles := make([]string, len(volumes))
	for i, a := range volumes {
		titles[i] = a.Title
		if len(a.Tracks) != 4 {
			t.Errorf("%s has %d tracks, want 4", a.Title, len(a.Tracks))
		}
	}
	if want := []string{"Volume 00", "Volume 01", "Volume 02", "Volume 03", "Volume 04", "Volume 05", "Volume 06", "Volume 07"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("30 matches answer %v, want %v", titles, want)
	}

	for name, req := range map[string]ops.FindAlbumsRequest{
		"both": {Q: "super ape", AlbumID: &ape.id}, "neither": {}, "a blank q": {Q: " \t"},
	} {
		_, err := f.s.FindAlbums(t.Context(), actor(f.mara), ops.PrivilegeMember, req)
		refused(t, name, err, ops.CodeInvalidRequest, "")
	}
}

// A repairRow is an album_repairs row a test inserts. Kind "release"
// carries candidate, and "move" goes to the album's own collection.
type repairRow struct {
	kind, state string
	done, total int
	requested   int64
	at          int64
	candidate   string
}

func (f *fixture) repair(t *testing.T, album id.ID, r repairRow) {
	t.Helper()
	var by, candidate, cover any
	switch r.kind {
	case "release":
		by, candidate = f.june, r.candidate
	case "move":
		by = f.june
	case "cover":
		cover = bytes.Repeat([]byte{0xcd}, 32)
	}
	// The schema holds an open repair to its folders and what it built.
	var from, build, final, built any
	if r.state == "open" {
		from, build, final, built = []byte("library/from"), []byte("library/build"), []byte("library/final"), `{}`
	}
	f.write(t, `INSERT INTO album_repairs (id, album_id, kind, requested_by, to_collection_id, release_candidate, cover_hash,
			state, from_dir, build_dir, final_dir, built, files_done, files_total, requested_at, at)
		SELECT ?, a.id, ?, ?, CASE WHEN ? = 'move' THEN a.collection_id END, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM albums a WHERE a.id = ?`,
		id.New(), r.kind, by, r.kind, candidate, cover, r.state, from, build, final, built, r.done, r.total, r.requested, r.at, album)
}

// matched stores candidate as the match of album's upload, and release
// as the album's release, NULL when empty.
func (f *fixture) matched(t *testing.T, album id.ID, release, candidate string) {
	t.Helper()
	f.write(t, `UPDATE albums SET mb_release_id = nullif(?, '') WHERE id = ?`, release, album)
	f.write(t, `UPDATE submissions SET match_candidate = ? WHERE id = (SELECT submission_id FROM albums WHERE id = ?)`, candidate, album)
}

// Mutations: no-progress leaves an unfinished repair out, failure-hidden
// leaves a refused one out, and member-reads-repair answers a member
// the repair and the release.
func TestFindAlbumsRepair(t *testing.T) {
	const (
		oldID     = "0b5e1f4a-9d0c-4f0e-8a51-6f0f5d1c7a01"
		newID     = "5c2d7e90-31ab-4c77-b6de-2e9a4410fb02"
		oldStored = `{"release_id":"` + oldID + `","artist":"The Upsetters","album":"Super Ape","distance":0.02,"penalties":{},"pairs":[],
			"release":{"album":"Super Ape","label":"Island Records","year":1976,"country":"GB","tracks":[]}}`
		newStored = `{"release_id":"` + newID + `","artist":"The Upsetters","album":"Scratch the Super Ape","distance":0.01,"penalties":{},"pairs":[],
			"release":{"album":"Scratch the \u202eSuper Ape","label":"Up\u0007setter","year":1977,"country":"JM","tracks":[]}}`
		oldShown = `{"release_id":"` + oldID + `","title":"Super Ape","label":"Island Records","year":1976,"country":"GB"}`
		newShown = `{"release_id":"` + newID + `","title":"Scratch the Super Ape","label":"Upsetter","year":1977,"country":"JM"}`
	)
	failed := `{"failed_at":"` + time.UnixMicro(testNow+minute).UTC().Format(time.RFC3339Nano) + `"}`
	building := repairRow{kind: "move", state: "building", done: 3, total: 13, requested: testNow, at: testNow}
	refusedMove := repairRow{kind: "move", state: "refused", done: 3, total: 13, requested: testNow, at: testNow + minute}
	later := func(r repairRow) repairRow {
		r.requested, r.at = testNow+2*minute, testNow+3*minute
		return r
	}
	for _, tt := range []struct {
		name               string
		release, candidate string
		repairs            []repairRow
		wantRepair         string
		wantRelease        string
	}{
		{name: "no repair", release: oldID, candidate: oldStored, wantRelease: oldShown},
		{name: "a repair at 3 of 13", release: oldID, candidate: oldStored, repairs: []repairRow{building},
			wantRepair: `{"done":3,"total":13}`, wantRelease: oldShown},
		{name: "a repair not started", release: oldID, candidate: oldStored, repairs: []repairRow{{kind: "cover", state: "waiting", requested: testNow, at: testNow}},
			wantRepair: `{"done":0,"total":0}`, wantRelease: oldShown},
		{name: "an open cover", release: oldID, candidate: oldStored,
			repairs:    []repairRow{{kind: "cover", state: "open", done: 12, total: 13, requested: testNow, at: testNow}},
			wantRepair: `{"done":12,"total":13}`, wantRelease: oldShown},
		{name: "a done move", release: oldID, candidate: oldStored,
			repairs: []repairRow{{kind: "move", state: "done", done: 13, total: 13, requested: testNow, at: testNow}}, wantRelease: oldShown},
		{name: "a refused move", release: oldID, candidate: oldStored, repairs: []repairRow{refusedMove}, wantRepair: failed, wantRelease: oldShown},
		// The later repair goes in first, so insertion order does not pass.
		{name: "a refused move and a later done one", release: oldID, candidate: oldStored,
			repairs: []repairRow{later(repairRow{kind: "move", state: "done"}), refusedMove}, wantRelease: oldShown},
		{name: "a refused move and a later one under way", release: oldID, candidate: oldStored,
			repairs: []repairRow{refusedMove, later(building)}, wantRepair: `{"done":3,"total":13}`, wantRelease: oldShown},
		{name: "a refused move and a later done cover", release: oldID, candidate: oldStored,
			repairs: []repairRow{refusedMove, later(repairRow{kind: "cover", state: "done"})}, wantRepair: failed, wantRelease: oldShown},
		{name: "a refused cover", release: oldID, candidate: oldStored,
			repairs: []repairRow{{kind: "cover", state: "refused", requested: testNow, at: testNow}}, wantRelease: oldShown},
		{name: "a refused release", release: oldID, candidate: oldStored,
			repairs:    []repairRow{{kind: "release", state: "refused", candidate: newStored, requested: testNow, at: testNow + minute}},
			wantRepair: failed, wantRelease: oldShown},
		{name: "a done release", release: newID, candidate: oldStored,
			repairs: []repairRow{{kind: "release", state: "done", candidate: newStored, requested: testNow, at: testNow}}, wantRelease: newShown},
		{name: "two done releases", release: newID, candidate: oldStored,
			repairs: []repairRow{later(repairRow{kind: "release", state: "done", candidate: newStored}),
				{kind: "release", state: "done", candidate: oldStored, requested: testNow, at: testNow}}, wantRelease: newShown},
		{name: "an unlisted album with a near match", candidate: oldStored},
		{name: "a match that does not decode", release: oldID, candidate: `{"release_id":`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			album := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape")
			f.matched(t, album.id, tt.release, tt.candidate)
			for _, r := range tt.repairs {
				f.repair(t, album.id, r)
			}
			// A second album's repair and release stay its own.
			other := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape Dub")
			f.repair(t, other.id, repairRow{kind: "cover", state: "building", done: 1, total: 2, requested: testNow + 9*minute, at: testNow})

			for _, by := range []struct {
				name string
				user identity.UserID
				p    ops.Privilege
			}{{"an admin", f.june, ops.PrivilegeAdmin}, {"a member", f.mara, ops.PrivilegeMember}} {
				wantRepair, wantRelease, wantOther := tt.wantRepair, tt.wantRelease, `{"done":1,"total":2}`
				if by.p == ops.PrivilegeMember {
					wantRepair, wantRelease, wantOther = "", "", ""
				}
				rows := map[id.ID]map[string]json.RawMessage{}
				for _, a := range f.find(t, by.user, by.p, ops.FindAlbumsRequest{Q: "super ape"}).Albums {
					body, err := json.Marshal(a)
					if err != nil {
						t.Fatal(err)
					}
					row := map[string]json.RawMessage{}
					if err := json.Unmarshal(body, &row); err != nil {
						t.Fatal(err)
					}
					rows[a.AlbumID] = row
				}
				if len(rows) != 2 {
					t.Fatalf("%s finds %d albums, want 2", by.name, len(rows))
				}
				if got := string(rows[album.id]["repair"]); got != wantRepair {
					t.Errorf("%s reads repair %q, want %q", by.name, got, wantRepair)
				}
				if got := string(rows[album.id]["release"]); got != wantRelease {
					t.Errorf("%s reads release %q, want %q", by.name, got, wantRelease)
				}
				if got := string(rows[other.id]["repair"]); got != wantOther {
					t.Errorf("%s reads the other album's repair %q, want %q", by.name, got, wantOther)
				}
				if got, ok := rows[other.id]["release"]; ok {
					t.Errorf("%s reads the other album's release %s, want none", by.name, got)
				}
			}
		})
	}
}

func TestReportsWaiting(t *testing.T) {
	f := newFixture(t)
	dan := f.person(t, "Dan", "dan.member", false)
	album := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape")
	bare := f.album(t, f.library(t), f.june, "Augustus Pablo", "East of the River Nile")
	f.write(t, `UPDATE albums SET cover_hash = NULL WHERE id = ?`, bare.id)
	hidden := f.album(t, f.shelf(t, "Shelf", dan), dan, "Lee Perry", "Hidden")

	// Opened out of order, so insertion order does not pass.
	f.at(testNow + 3*minute)
	last := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "missing"})
	f.at(testNow + minute)
	first := f.report(t, dan, ops.ReportProblemRequest{AlbumID: album.id, TrackID: &album.tracks[3].TrackID, Kind: "audio", Note: "It skips."})
	f.at(testNow + 2*minute)
	second := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: bare.id, Kind: "cover"})
	f.report(t, dan, ops.ReportProblemRequest{AlbumID: hidden.id, Kind: "names"})
	closed := f.report(t, f.mara, ops.ReportProblemRequest{AlbumID: album.id, Kind: "other"})
	if _, err := f.s.DismissReport(t.Context(), actor(f.june), ops.DismissReportRequest{ReportID: closed}); err != nil {
		t.Fatalf("DismissReport: %v", err)
	}
	// A removed member's report still waits for an admin.
	f.write(t, `UPDATE users SET tombstoned_at = 2 WHERE id = ?`, dan)

	at := func(minutes int64) time.Time { return store.TimeFromMicros(testNow + minutes*minute) }
	ape := ops.ReportedAlbum{AlbumID: album.id, Title: "Super Ape", Artist: "The Upsetters", CoverHash: &abCover}
	want := []ops.WaitingReport{
		{ReportID: first, Who: "Dan", ReportedAt: at(1), Kind: "audio", Album: ape, Track: &album.tracks[3], Note: "It skips."},
		{ReportID: second, Who: "Mara", ReportedAt: at(2), Kind: "cover",
			Album: ops.ReportedAlbum{AlbumID: bare.id, Title: "East of the River Nile", Artist: "Augustus Pablo"}},
		{ReportID: last, Who: "Mara", ReportedAt: at(3), Kind: "missing", Album: ape},
	}
	got := f.list(t, ops.PrivilegeAdmin, nil).Reports
	if !reflect.DeepEqual(got, want) {
		t.Errorf("list_waiting's reports are\n%+v, want\n%+v", got, want)
	}
	if member := f.list(t, ops.PrivilegeMember, nil).Reports; member == nil || len(member) != 0 {
		t.Errorf("a member's reports = %+v, want an empty list", member)
	}

	for name, note := range map[string]string{"no": "", "a blank": " \n\t", "an unseen": "\u200b\u2060", "a long": strings.Repeat("é", 1001)} {
		_, err := f.s.AnswerReport(t.Context(), actor(f.june), ops.AnswerReportRequest{ReportID: first, Note: note})
		refused(t, "an answer with "+name+" note", err, ops.CodeInvalidRequest, "")
	}
	_, err := f.s.DismissReport(t.Context(), actor(f.june), ops.DismissReportRequest{ReportID: first, Note: strings.Repeat("é", 1001)})
	refused(t, "a dismissal with a long note", err, ops.CodeInvalidRequest, "")
	if got := f.list(t, ops.PrivilegeAdmin, nil).Reports; !reflect.DeepEqual(got, want) {
		t.Errorf("after the refusals the reports are\n%+v, want\n%+v", got, want)
	}
}

// A member reads the 100 newest of their reports.
func TestListMyReportsBound(t *testing.T) {
	f := newFixture(t)
	album := f.album(t, f.library(t), f.june, "The Upsetters", "Super Ape")
	f.update(t, func(ctx context.Context, tx *store.Tx) error {
		for n := range 101 {
			if _, err := tx.Exec(ctx, `INSERT INTO queue_items (id, kind, user_id, album_id, report_kind, opened_at, closed_at, outcome, decided_by)
				VALUES (?, 'report', ?, ?, 'other', ?, ?, 'dismissed', ?)`, id.New(), f.mara, album.id, testNow+n, testNow+n, f.june); err != nil {
				return err
			}
		}
		return nil
	})
	got := f.myReports(t, f.mara)
	if len(got) != 100 || !got[0].ReportedAt.Equal(time.UnixMicro(testNow+100)) || !got[99].ReportedAt.Equal(time.UnixMicro(testNow+1)) {
		t.Errorf("101 reports list %d, want the 100 newest, newest first", len(got))
	}
}
