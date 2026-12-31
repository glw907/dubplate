package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// requestOf declares one file per data as req's files, named 01.flac,
// 02.flac, and so on, or the one archive music.zip when req's container
// is zip.
func requestOf(req ops.CreateSubmissionRequest, data ...[]byte) ops.CreateSubmissionRequest {
	req.Files = nil
	for i, d := range data {
		path := fmt.Sprintf("%02d.flac", i+1)
		if req.Container == "zip" {
			path = "music.zip"
		}
		req.Files = append(req.Files, ops.ManifestFile{Path: path, Size: int64(len(d))})
	}
	return req
}

// checkedVia creates req for uploader through seam, stages data as its
// uploads in manifest order, receives each, and runs the check, which
// leaves the submission wherever its verdict moves it.
func (f *intakeFixture) checkedVia(t *testing.T, seam *Service, uploader identity.UserID, req ops.CreateSubmissionRequest, data ...[]byte) id.ID {
	t.Helper()
	resp := mustCreateVia(t, seam, uploader, req)
	c := createdSubmission{id: resp.SubmissionID}
	for i, file := range resp.Files {
		f.stageUpload(t, file.FileID, data[i])
		c.files = append(c.files, createdFile{id: file.FileID, path: file.Path})
	}
	receiveAll(t, f.s, c)
	f.in.check(deadline(t), c.id)
	return c.id
}

// enteredOf is a submission's stored entered names and year.
func enteredOf(t *testing.T, f *intakeFixture, sub id.ID) (artist, album sql.NullString, year sql.NullInt64) {
	t.Helper()
	if err := f.h.QueryRow(deadline(t), `SELECT entered_artist, entered_album, entered_year FROM submissions WHERE id = ?`,
		sub).Scan(&artist, &album, &year); err != nil {
		t.Fatal(err)
	}
	return artist, album, year
}

// unlistedAlbum is a create request for an album on the unlisted route
// under the given names.
func unlistedAlbum(artist, album string) ops.CreateSubmissionRequest {
	return ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "bought",
		Route: "unlisted", EnteredArtist: artist, EnteredAlbum: album}
}

// TestCreateUnlisted: an album created on the unlisted route lands in
// "Unlisted music" under the entered names and goes from a passing
// check straight to accepted, so MusicBrainz is never asked, even for
// files whose tags name a release. A route that isn't one, a route on
// separate tracks, and an unlisted album missing a name are refused
// with nothing created.
//
// Mutation: the verdict moves an unlisted album to matching.
// Mutation: create puts an unlisted album on the main route.
// Mutation: create refuses no route but "" and "unlisted" on any unit.
// Mutation: create takes an unlisted album with no artist.
func TestCreateUnlisted(t *testing.T) {
	containers(t, func(t *testing.T, zip bool) {
		fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{strongRelease}})
		f, _ := probeFixture(t, fake)
		seam := f.in.Service()
		m := member(t, f.h)
		data := strongAlbum(t)
		req := unlistedAlbum("Probe Artist", "Probe Album")
		if zip {
			data = [][]byte{zipOfMembers(t, zipMember{"01.flac", data[0]}, zipMember{"02.flac", data[1]})}
			req.Container = "zip"
		}
		req.EnteredYear = new(1994)

		sub := f.checkedVia(t, seam, m, requestOf(req, data...), data...)
		f.in.probe(deadline(t), sub)

		if got := eventsOf(t, f.h, sub); !slices.Equal(got, []string{"uploading", "checking", "accepted"}) {
			t.Errorf("events = %q, want uploading, checking, accepted", got)
		}
		if got := collectionNameOf(t, f.h, sub); got != "Unlisted music" {
			t.Errorf("collection = %q, want Unlisted music", got)
		}
		if got := fake.requests(); len(got) != 0 {
			t.Errorf("MusicBrainz requests = %q, want none", got)
		}
		artist, album, year := enteredOf(t, f, sub)
		if artist.String != "Probe Artist" || album.String != "Probe Album" || year.Int64 != 1994 {
			t.Errorf("entered = %v, %v, %v; want Probe Artist, Probe Album, 1994", artist, album, year)
		}
		got, err := seam.GetSubmission(deadline(t), actorOf(m), ops.GetSubmissionRequest{SubmissionID: sub})
		if err != nil {
			t.Fatal(err)
		}
		if got.Route != "unlisted" || got.State != "accepted" {
			t.Errorf("route %q state %q, want unlisted and accepted", got.Route, got.State)
		}
		assertStatesMatchEvents(t, f.h)
	})

	refusals := []struct {
		name   string
		req    ops.CreateSubmissionRequest
		detail ops.Detail
	}{
		{"a route that isn't one", ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "bought",
			Route: "elsewhere", EnteredArtist: "A", EnteredAlbum: "B"}, ""},
		{"a route on separate tracks", ops.CreateSubmissionRequest{VerdictUnit: "track", Container: "files", Source: "bought",
			Route: "unlisted"}, ""},
		{"an unlisted album with no artist", unlistedAlbum("", "Album"), ops.DetailBlankEnteredArtist},
		{"an unlisted album with a blank artist", unlistedAlbum("  ", "Album"), ops.DetailBlankEnteredArtist},
		{"an unlisted album with no title", unlistedAlbum("Artist", ""), ops.DetailBlankEnteredAlbum},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)
			req := tt.req
			req.Files = []ops.ManifestFile{{Path: "01.flac", Size: 100, EnteredArtist: "A", EnteredTitle: "T"}}

			_, err := seam.CreateSubmission(deadline(t), actorOf(member(t, h)), req)

			if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != tt.detail {
				t.Errorf("code %q detail %q, want invalid_request and %q", e.Code, e.Detail, tt.detail)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("%d submissions after a refusal, want 0", n)
			}
		})
	}
}

// fileNamesOf is each file's stored entered names, by path.
func fileNamesOf(t *testing.T, f *intakeFixture, sub id.ID) map[string][2]string {
	t.Helper()
	rows, err := f.h.Query(deadline(t), `SELECT rel_path, coalesce(entered_artist, ''), coalesce(entered_title, '')
		FROM submission_files WHERE submission_id = ?`, sub)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string][2]string{}
	for rows.Next() {
		var path []byte
		var artist, title string
		if err := rows.Scan(&path, &artist, &title); err != nil {
			t.Fatal(err)
		}
		out[string(path)] = [2]string{artist, title}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// tracksNamed is a separate-tracks request of two files, each named.
func tracksNamed(names ...[2]string) ops.CreateSubmissionRequest {
	req := ops.CreateSubmissionRequest{VerdictUnit: "track", Container: "files", Source: "bought"}
	for i, n := range names {
		req.Files = append(req.Files, ops.ManifestFile{Path: fmt.Sprintf("%02d.flac", i+1), Size: 100,
			EnteredArtist: n[0], EnteredTitle: n[1]})
	}
	return req
}

// TestCreateTracksNames: each file of a separate-tracks submission
// carries its artist and title into its row, and get_submission reads
// them back. A file missing either is refused under its field's detail,
// with nothing created.
//
// Mutation: create stores no file's names.
// Mutation: create takes a track with no title.
// Mutation: create takes a track with no artist.
func TestCreateTracksNames(t *testing.T) {
	t.Run("named tracks", func(t *testing.T) {
		f := newIntakeFixture(t)
		seam := f.in.Service()
		m := member(t, f.h)
		data := twoTrackAlbum(t)
		req := tracksNamed([2]string{"Ann", "First Song"}, [2]string{"Bo", "Second Song"})
		req.Files[0].Size, req.Files[1].Size = int64(len(data[0])), int64(len(data[1]))

		sub := f.checkedVia(t, seam, m, req, data...)

		want := map[string][2]string{"01.flac": {"Ann", "First Song"}, "02.flac": {"Bo", "Second Song"}}
		if got := fileNamesOf(t, f, sub); !reflect.DeepEqual(got, want) {
			t.Errorf("stored names = %v, want %v", got, want)
		}
		got, err := seam.GetSubmission(deadline(t), actorOf(m), ops.GetSubmissionRequest{SubmissionID: sub})
		if err != nil {
			t.Fatal(err)
		}
		if got.State != "accepted" || got.Route != "unlisted" || len(got.Files) != 2 {
			t.Fatalf("state %q route %q files %d, want accepted, unlisted, 2", got.State, got.Route, len(got.Files))
		}
		if a, b := got.Files[0], got.Files[1]; a.EnteredArtist != "Ann" || a.EnteredTitle != "First Song" ||
			b.EnteredArtist != "Bo" || b.EnteredTitle != "Second Song" {
			t.Errorf("files = %+v", got.Files)
		}
	})

	refusals := []struct {
		name   string
		req    ops.CreateSubmissionRequest
		detail ops.Detail
	}{
		{"one title missing", tracksNamed([2]string{"Ann", "First Song"}, [2]string{"Bo", ""}), ops.DetailBlankEnteredTitle},
		{"one title blank", tracksNamed([2]string{"Ann", " "}, [2]string{"Bo", "Second Song"}), ops.DetailBlankEnteredTitle},
		{"one artist missing", tracksNamed([2]string{"", "First Song"}, [2]string{"Bo", "Second Song"}), ops.DetailBlankEnteredArtist},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			h, seam := newTestService(t)

			_, err := seam.CreateSubmission(deadline(t), actorOf(member(t, h)), tt.req)

			if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != tt.detail {
				t.Errorf("code %q detail %q, want invalid_request and %q", e.Code, e.Detail, tt.detail)
			}
			if n := countSubmissions(t, h); n != 0 {
				t.Errorf("%d submissions after a refusal, want 0", n)
			}
		})
	}
}

// A namePlace is one place a member enters a name: it sends name there
// through the seam, and reads back what was stored when the seam took
// it.
type namePlace struct {
	name        string
	long, wrong ops.Detail
	send        func(t *testing.T, seam *Service, uploader identity.UserID, name string) (stored func() string, err error)
}

// storedColumn reads one column of submission sub's row, or of its
// first file's row when file is set.
func storedColumn(t *testing.T, seam *Service, sub id.ID, column string, file bool) func() string {
	return func() string {
		t.Helper()
		q := `SELECT ` + column + ` FROM submissions WHERE id = ?`
		if file {
			q = `SELECT ` + column + ` FROM submission_files WHERE submission_id = ? ORDER BY rel_path LIMIT 1`
		}
		var v sql.NullString
		if err := seam.subs.store.QueryRow(deadline(t), q, sub).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v.String
	}
}

// createField sends a name through create_submission, set on req by
// set, and reads it back from column.
func createField(req ops.CreateSubmissionRequest, set func(*ops.CreateSubmissionRequest, string), column string, file bool) func(*testing.T, *Service, identity.UserID, string) (func() string, error) {
	return func(t *testing.T, seam *Service, uploader identity.UserID, name string) (func() string, error) {
		r := req
		r.Files = slices.Clone(req.Files)
		set(&r, name)
		resp, err := seam.CreateSubmission(deadline(t), actorOf(uploader), r)
		if err != nil {
			return nil, err
		}
		return storedColumn(t, seam, resp.SubmissionID, column, file), nil
	}
}

// routeField sends a name through route_unlisted, from a pushed-back
// album, and reads it back from column.
func routeField(set func(*ops.RouteUnlistedRequest, string), column string) func(*testing.T, *Service, identity.UserID, string) (func() string, error) {
	return func(t *testing.T, seam *Service, uploader identity.UserID, name string) (func() string, error) {
		c := inState(t, seam.subs, uploader, statePushedBack, 10)
		req := ops.RouteUnlistedRequest{SubmissionID: c.id, EnteredArtist: "Artist", EnteredAlbum: "Album"}
		set(&req, name)
		if _, err := seam.RouteUnlisted(deadline(t), actorOf(uploader), req); err != nil {
			return nil, err
		}
		return storedColumn(t, seam, c.id, column, false), nil
	}
}

// TestCreateRefusesEnteredNames: in every place a member enters a name,
// at create and at route_unlisted, a control character or a bidi
// control anywhere in it, or a name past 512 bytes, is refused under
// that field's detail, and a name of 512 bytes or one holding U+00E9 is
// stored as sent.
//
// Mutation: the name check lets a bidi control through.
// Mutation: the name check lets a C1 control through.
// Mutation: the name check runs at create but not at route_unlisted.
// Mutation: a file's title is checked under the artist's details.
// Mutation: the name check counts runes, not bytes.
func TestCreateRefusesEnteredNames(t *testing.T) {
	unlisted := unlistedAlbum("Artist", "Album")
	unlisted.Files = []ops.ManifestFile{{Path: "01.flac", Size: 100}}
	hinted := ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "bought",
		Files: []ops.ManifestFile{{Path: "01.flac", Size: 100}}}
	track := tracksNamed([2]string{"Artist", "Title"})
	fields := []namePlace{
		{name: "create's entered_artist", long: ops.DetailLongEnteredArtist, wrong: ops.DetailInvalidEnteredArtist,
			send: createField(unlisted, func(r *ops.CreateSubmissionRequest, n string) { r.EnteredArtist = n }, "entered_artist", false)},
		{name: "create's entered_album", long: ops.DetailLongEnteredAlbum, wrong: ops.DetailInvalidEnteredAlbum,
			send: createField(unlisted, func(r *ops.CreateSubmissionRequest, n string) { r.EnteredAlbum = n }, "entered_album", false)},
		{name: "a main-route album's artist hint", long: ops.DetailLongEnteredArtist, wrong: ops.DetailInvalidEnteredArtist,
			send: createField(hinted, func(r *ops.CreateSubmissionRequest, n string) { r.EnteredArtist = n }, "entered_artist", false)},
		{name: "a main-route album's title hint", long: ops.DetailLongEnteredAlbum, wrong: ops.DetailInvalidEnteredAlbum,
			send: createField(hinted, func(r *ops.CreateSubmissionRequest, n string) { r.EnteredAlbum = n }, "entered_album", false)},
		{name: "a track's entered_artist", long: ops.DetailLongEnteredArtist, wrong: ops.DetailInvalidEnteredArtist,
			send: createField(track, func(r *ops.CreateSubmissionRequest, n string) { r.Files[0].EnteredArtist = n }, "entered_artist", true)},
		{name: "a track's entered_title", long: ops.DetailLongEnteredTitle, wrong: ops.DetailInvalidEnteredTitle,
			send: createField(track, func(r *ops.CreateSubmissionRequest, n string) { r.Files[0].EnteredTitle = n }, "entered_title", true)},
		{name: "route_unlisted's entered_artist", long: ops.DetailLongEnteredArtist, wrong: ops.DetailInvalidEnteredArtist,
			send: routeField(func(r *ops.RouteUnlistedRequest, n string) { r.EnteredArtist = n }, "entered_artist")},
		{name: "route_unlisted's entered_album", long: ops.DetailLongEnteredAlbum, wrong: ops.DetailInvalidEnteredAlbum,
			send: routeField(func(r *ops.RouteUnlistedRequest, n string) { r.EnteredAlbum = n }, "entered_album")},
	}
	refused := []struct{ name, value string }{
		{"a tab", "Art\tist"},
		{"a line feed", "Art\nist"},
		{"U+007F", "Art\u007fist"},
		{"U+0085", "Art\u0085ist"},
		{"U+061C", "Art\u061cist"},
		{"U+200E", "Art\u200eist"},
		{"U+200F", "Art\u200fist"},
		{"U+202E", "Art\u202eist"},
		{"U+2066", "Art\u2066ist"},
		{"U+2069", "Art\u2069ist"},
	}
	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			for _, tt := range refused {
				t.Run(tt.name, func(t *testing.T) {
					h, seam := newTestService(t)
					_, err := field.send(t, seam, member(t, h), tt.value)
					if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != field.wrong {
						t.Errorf("code %q detail %q, want invalid_request and %q", e.Code, e.Detail, field.wrong)
					}
				})
			}
			t.Run("513 bytes", func(t *testing.T) {
				h, seam := newTestService(t)
				_, err := field.send(t, seam, member(t, h), strings.Repeat("é", 256)+"a")
				if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != field.long {
					t.Errorf("code %q detail %q, want invalid_request and %q", e.Code, e.Detail, field.long)
				}
			})
			for _, name := range []string{strings.Repeat("é", 256), "Beyoncé"} {
				t.Run(strconv.Itoa(len(name))+" bytes taken", func(t *testing.T) {
					h, seam := newTestService(t)
					stored, err := field.send(t, seam, member(t, h), name)
					if err != nil {
						t.Fatalf("send %q: %v", name, err)
					}
					if got := stored(); got != name {
						t.Errorf("stored %q, want %q", got, name)
					}
				})
			}
		})
	}
}

// namesOf is submission sub's names as get_submission and
// list_submissions both read them.
func namesOf(t *testing.T, seam *Service, uploader identity.UserID, sub id.ID) [3]string {
	t.Helper()
	got, err := seam.GetSubmission(deadline(t), actorOf(uploader), ops.GetSubmissionRequest{SubmissionID: sub})
	if err != nil {
		t.Fatal(err)
	}
	list, err := seam.ListSubmissions(deadline(t), actorOf(uploader), ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Submissions, func(s ops.SubmissionSummary) bool { return s.SubmissionID == sub })
	if i < 0 {
		t.Fatalf("list_submissions lacks %s", sub)
	}
	row := list.Submissions[i]
	if row.Artist != got.Artist || row.Album != got.Album || row.Route != got.Route {
		t.Errorf("list reads %q, %q, %q; get reads %q, %q, %q", row.Artist, row.Album, row.Route, got.Artist, got.Album, got.Route)
	}
	return [3]string{got.Artist, got.Album, got.Route}
}

// TestSubmissionNames: every reader names an upload by the release once
// it has one, and by the entered names before then, which are the
// member's hints or, where it gave none, the tags the probe read.
//
// Mutation: a reader shows the entered names over the release's.
// Mutation: the probe overwrites a hint with the tags' names.
// Mutation: the probe fills nothing when it pushes an album back.
// Mutation: the reader answers route "" for "Unlisted music".
func TestSubmissionNames(t *testing.T) {
	hints := func(req ops.CreateSubmissionRequest) ops.CreateSubmissionRequest {
		req.EnteredArtist, req.EnteredAlbum = "Hint Artist", "Hint Album"
		return req
	}
	albumReq := ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "bought"}
	tests := []struct {
		name   string
		req    ops.CreateSubmissionRequest
		tracks func(*testing.T) [][]byte
		zip    bool
		probe  bool
		state  string
		want   [3]string
	}{
		{name: "an uploading album with hints", req: hints(albumReq), tracks: weakAlbum, state: "uploading",
			want: [3]string{"Hint Artist", "Hint Album", ""}},
		{name: "a pushed-back album with hints", req: hints(albumReq), tracks: weakAlbum, probe: true, state: "pushed_back",
			want: [3]string{"Hint Artist", "Hint Album", ""}},
		{name: "a ZIP with no hints, pushed back", req: albumReq, tracks: weakAlbum, zip: true, probe: true, state: "pushed_back",
			want: [3]string{"Someone Else", "Another Record", ""}},
		{name: "a matched album whose hints differ", req: hints(albumReq), tracks: strongAlbum, probe: true, state: "accepted",
			want: [3]string{"Probe Artist", "Probe Album", ""}},
		{name: "an unlisted album", req: unlistedAlbum("Unlisted Artist", "Unlisted Album"), tracks: weakAlbum,
			probe: true, state: "accepted", want: [3]string{"Unlisted Artist", "Unlisted Album", "unlisted"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
			f, _ := probeFixture(t, fake)
			seam := f.in.Service()
			m := member(t, f.h)
			data := tt.tracks(t)
			req := tt.req
			if tt.zip {
				data = [][]byte{zipOfMembers(t, zipMember{"01.flac", data[0]}, zipMember{"02.flac", data[1]})}
				req.Container = "zip"
			}
			req = requestOf(req, data...)

			var sub id.ID
			if tt.state == "uploading" {
				sub = mustCreateVia(t, seam, m, req).SubmissionID
			} else {
				sub = f.checkedVia(t, seam, m, req, data...)
			}
			if tt.probe {
				f.in.probe(deadline(t), sub)
			}

			if got := stateOf(t, f.h, sub); got != tt.state {
				t.Fatalf("state = %q (%s), want %q", got, eventKinds(t, f.h, sub), tt.state)
			}
			if got := namesOf(t, seam, m, sub); got != tt.want {
				t.Errorf("names = %q, want %q", got, tt.want)
			}
		})
	}
}

// The credits a stored candidate carries, in match_candidate's shape.
type storedCreditsJSON struct {
	Barcode string `json:"barcode"`
	Artists []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"artists"`
	DiscogsIDs []string `json:"discogs_ids"`
}

// researchReleaseJSON is the research's recorded release lookup
// ("Fixture bodies") with what a served body carries beside it: each
// relation's target-type, the release's status, and the track's
// recording.
const researchReleaseJSON = `{"id":"76df3287-6cda-33eb-8e9a-044b5e15ffdd","title":"Dummy","status":"Official","barcode":"042282855329",
"artist-credit":[{"name":"Portishead","joinphrase":"","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}],
"media":[{"position":1,"tracks":[{"position":1,"title":"Mysterons","artist-credit":[{"name":"Portishead","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}],
"recording":{"id":"rec-1","title":"Mysterons","artist-credit":[{"name":"Portishead","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}]}}]}],
"release-group":{"id":"rg-1"},
"relations":[{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/581216"}},
{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/6654135"}}]}`

const (
	researchReleaseID    = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"
	compilationReleaseID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

// compilationReleaseJSON is a various-artists release of 14 tracks by
// 13 artists, the seventh on the first and last tracks.
func compilationReleaseJSON() string {
	const va = `[{"name":"Various Artists","joinphrase":"","artist":{"id":"89ad4ac3-39f7-470e-963a-56509c546377","name":"Various Artists"}}]`
	tracks := make([]string, 14)
	for i := range tracks {
		credit := fmt.Sprintf(`[{"name":%q,"joinphrase":"","artist":{"id":"00000000-0000-4000-8000-0000000000%02d","name":%q}}]`,
			compilationArtistOf(i), compilationArtistNumber(i), compilationArtistOf(i))
		tracks[i] = fmt.Sprintf(`{"position":%d,"title":"Song %d","artist-credit":%s,
			"recording":{"id":"rec-%d","title":"Song %d","artist-credit":%s}}`, i+1, i+1, credit, i+1, i+1, credit)
	}
	return fmt.Sprintf(`{"id":%q,"title":"Hits","status":"Official","barcode":"5099902894225","artist-credit":%s,
		"media":[{"position":1,"tracks":[%s]}],"release-group":{"id":"rg-2"},
		"relations":[{"target-type":"url","type":"discogs","url":{"resource":"https://www.discogs.com/release/2"}}]}`,
		compilationReleaseID, va, strings.Join(tracks, ","))
}

// compilationArtistNumber is the artist of the compilation's track i,
// counted from zero: track 14 is the first track's artist again.
func compilationArtistNumber(i int) int {
	if i == 13 {
		return 1
	}
	return i + 1
}

func compilationArtistOf(i int) string { return "Artist " + strconv.Itoa(compilationArtistNumber(i)) }

// compilationAlbum is the compilation's 14 files, tagged to its release.
func compilationAlbum(t *testing.T) [][]byte {
	t.Helper()
	var out [][]byte
	for i := range 14 {
		spec := cdTrack(uint64(i+1), i+1)
		spec.tags = append(spec.tags, [2]string{"ARTIST", compilationArtistOf(i)}, [2]string{"ALBUMARTIST", "Various Artists"},
			[2]string{"ALBUM", "Hits"}, [2]string{"TITLE", "Song " + strconv.Itoa(i+1)}, [2]string{"COMPILATION", "1"},
			[2]string{"MUSICBRAINZ_ALBUMID", compilationReleaseID})
		out = append(out, spec.encode(t))
	}
	return out
}

// researchAlbum is the research release's one file.
func researchAlbum(t *testing.T) [][]byte {
	t.Helper()
	spec := cdTrack(1, 1)
	spec.tags = append(spec.tags, [2]string{"ARTIST", "Portishead"}, [2]string{"ALBUM", "Dummy"},
		[2]string{"TITLE", "Mysterons"}, [2]string{"MUSICBRAINZ_ALBUMID", researchReleaseID})
	return [][]byte{spec.encode(t)}
}

// TestProbeStoresTheCredits: a strong match stores its release's
// credits under match_candidate's credits, from the one lookup the
// match made, beside the release's names.
//
// Mutation: the probe stores no credits.
// Mutation: the candidate keeps no release names.
// Mutation: AlbumForID looks the release up a second time for its credits.
func TestProbeStoresTheCredits(t *testing.T) {
	type artist = struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	tests := []struct {
		name      string
		releaseID string
		release   string
		tracks    func(*testing.T) [][]byte
		artist    string
		album     string
		want      storedCreditsJSON
	}{
		{name: "the research release", releaseID: researchReleaseID, release: researchReleaseJSON, tracks: researchAlbum,
			artist: "Portishead", album: "Dummy",
			want: storedCreditsJSON{Barcode: "042282855329",
				Artists:    []artist{{"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", "Portishead"}},
				DiscogsIDs: []string{"581216", "6654135"}}},
		{name: "a 14-artist compilation", releaseID: compilationReleaseID, release: compilationReleaseJSON(), tracks: compilationAlbum,
			artist: "Various Artists", album: "Hits",
			want: storedCreditsJSON{Barcode: "5099902894225", DiscogsIDs: []string{"2"}, Artists: []artist{
				{"89ad4ac3-39f7-470e-963a-56509c546377", "Various Artists"},
				{"00000000-0000-4000-8000-000000000001", "Artist 1"},
				{"00000000-0000-4000-8000-000000000002", "Artist 2"},
				{"00000000-0000-4000-8000-000000000003", "Artist 3"},
				{"00000000-0000-4000-8000-000000000004", "Artist 4"},
				{"00000000-0000-4000-8000-000000000005", "Artist 5"},
				{"00000000-0000-4000-8000-000000000006", "Artist 6"},
				{"00000000-0000-4000-8000-000000000007", "Artist 7"},
				{"00000000-0000-4000-8000-000000000008", "Artist 8"},
				{"00000000-0000-4000-8000-000000000009", "Artist 9"},
				{"00000000-0000-4000-8000-000000000010", "Artist 10"},
				{"00000000-0000-4000-8000-000000000011", "Artist 11"},
				{"00000000-0000-4000-8000-000000000012", "Artist 12"},
				{"00000000-0000-4000-8000-000000000013", "Artist 13"},
			}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newMBFake(t, &mbFake{releases: map[string]string{
				tt.releaseID:  tt.release,
				strongRelease: releaseJSON(strongRelease, "Probe Artist", "Probe Album", "Track One", "Track Two"),
			}})
			f, _ := probeFixture(t, fake)
			data := tt.tracks(t)
			c := f.checkingWith(t, member(t, f.h), albumOf(data...), data...)
			f.in.check(deadline(t), c.id)

			f.in.probe(deadline(t), c.id)

			if got := stateOf(t, f.h, c.id); got != "accepted" {
				t.Fatalf("state = %q, want accepted", got)
			}
			if got, want := fake.requests(), []string{"/ws/2/release/" + tt.releaseID}; !slices.Equal(got, want) {
				t.Errorf("requests = %q, want %q", got, want)
			}
			var mc struct {
				ReleaseID string             `json:"release_id"`
				Artist    string             `json:"artist"`
				Album     string             `json:"album"`
				Credits   *storedCreditsJSON `json:"credits"`
			}
			if err := json.Unmarshal([]byte(matchOf(t, f, c.id).candidate.String), &mc); err != nil {
				t.Fatal(err)
			}
			if mc.ReleaseID != tt.releaseID || mc.Artist != tt.artist || mc.Album != tt.album {
				t.Errorf("candidate = %q by %q, %q; want %q by %q, %q", mc.Album, mc.Artist, mc.ReleaseID, tt.album, tt.artist, tt.releaseID)
			}
			if mc.Credits == nil || !reflect.DeepEqual(*mc.Credits, tt.want) {
				t.Errorf("credits = %+v\nwant %+v", mc.Credits, tt.want)
			}
		})
	}
}

// TestProbeCleansTheReleaseNames: MusicBrainz's names are stored with
// every control and bidi control taken out and cut to 512 bytes on a
// rune boundary, for the candidate and for each credited artist.
//
// Mutation: candidateOf stores the release's names as MusicBrainz sent them.
// Mutation: storedCreditsOf stores each artist's name as MusicBrainz sent it.
func TestProbeCleansTheReleaseNames(t *testing.T) {
	fake := newMBFake(t, &mbFake{search: []string{weakRelease}, releases: map[string]string{
		weakRelease: releaseJSON(weakRelease, "Probe\u202e Art\u0085ist", strings.Repeat("é", 300), "Track One", "Track Two"),
	}})
	f, _ := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, weakAlbum(t))

	f.in.probe(deadline(t), sub)

	var mc struct {
		Artist string `json:"artist"`
		Album  string `json:"album"`
	}
	if err := json.Unmarshal([]byte(matchOf(t, f, sub).candidate.String), &mc); err != nil {
		t.Fatal(err)
	}
	if mc.Artist != "Probe Artist" || mc.Album != strings.Repeat("é", 256) {
		t.Errorf("candidate names = %q, %q; want %q and 256 é", mc.Artist, mc.Album, "Probe Artist")
	}

	got := storedCreditsOf(musicbrainz.Credits{Artists: []musicbrainz.CreditedArtist{
		{ID: "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", Name: "Port\u2066is\u200fhead\n"},
	}})
	if len(got.Artists) != 1 || got.Artists[0].Name != "Portishead" {
		t.Errorf("credited artists = %+v, want Portishead", got.Artists)
	}
}

// TestProbeLeavesABadTagUnfilled: a pushed-back album with no hints
// takes no tag holding a bidi control or past 512 bytes as its name.
//
// Mutation: the probe fills a name from a tag without checking it.
func TestProbeLeavesABadTagUnfilled(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
	f, _ := probeFixture(t, fake)
	seam := f.in.Service()
	m := member(t, f.h)
	data := taggedAlbum(t, "Some\u202eone", strings.Repeat("a", 513))
	req := requestOf(ops.CreateSubmissionRequest{VerdictUnit: "album", Container: "files", Source: "bought"}, data...)
	sub := f.checkedVia(t, seam, m, req, data...)

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "pushed_back" {
		t.Fatalf("state = %q, want pushed_back", got)
	}
	if got := namesOf(t, seam, m, sub); got != [3]string{"", "", ""} {
		t.Errorf("names = %q, want none", got)
	}
}

// TestCreateUnlistedRefusesATwin: an album created on the unlisted route
// still meets accept, so a second copy of one already in "Unlisted music"
// is rejected as already_in_library.
//
// Mutation: the verdict's move to accepted skips accept.
func TestCreateUnlistedRefusesATwin(t *testing.T) {
	f := newIntakeFixture(t)
	seam := f.in.Service()
	m := member(t, f.h)
	data := twoTrackAlbum(t)
	req := requestOf(unlistedAlbum("Artist", "Album"), data...)

	first := f.checkedVia(t, seam, m, req, data...)
	second := f.checkedVia(t, seam, m, req, data...)

	if got := stateOf(t, f.h, first); got != "accepted" {
		t.Fatalf("first state = %q, want accepted", got)
	}
	if got := stateOf(t, f.h, second); got != "rejected" {
		t.Fatalf("second state = %q, want rejected", got)
	}
	if _, reason := lastEvent(t, f.h, second); reason != "already_in_library" {
		t.Errorf("reason = %q, want already_in_library", reason)
	}
}

// TestEnteredNamesTotalIsBounded: the names one create carries, the
// album's two and each file's two, may total 524,288 bytes once trimmed.
// One byte more is refused with no detail and nothing stored.
//
// Mutation: no-sum, create takes names of any total.
// Mutation: off-by-one, create refuses a total at the limit.
// Mutation: the total leaves out one of the four names.
// Mutation: the total counts the space around a name.
func TestEnteredNamesTotalIsBounded(t *testing.T) {
	full := strings.Repeat("é", 256)
	names := func(files int, last ...[2]string) ops.CreateSubmissionRequest {
		return tracksNamed(append(slices.Repeat([][2]string{{full, full}}, files), last...)...)
	}
	underAlbum := func(req ops.CreateSubmissionRequest) ops.CreateSubmissionRequest {
		req.EnteredArtist, req.EnteredAlbum = full, full
		return req
	}
	padded := func(req ops.CreateSubmissionRequest) ops.CreateSubmissionRequest {
		req.EnteredAlbum += " "
		req.Files[0].EnteredTitle = "\t" + req.Files[0].EnteredTitle
		return req
	}
	tests := []struct {
		name     string
		req      ops.CreateSubmissionRequest
		maxFiles int
		total    int // of the trimmed names, in bytes
		refused  bool
	}{
		{name: "file ceiling", req: names(2000), maxFiles: 2000, total: 2_048_000, refused: true},
		{name: "at the limit", req: underAlbum(names(511)), maxFiles: 2000, total: 524_288},
		{name: "at the limit in padded names", req: padded(underAlbum(names(511))), maxFiles: 2000, total: 524_288},
		{name: "one byte over", req: underAlbum(names(510, [2]string{full, full[:510]}, [2]string{"a", "bc"})),
			maxFiles: 2000, total: 524_289, refused: true},
		{name: "default file count", req: names(500), maxFiles: 500, total: 512_000},
		{name: "default file count under an album's names", req: underAlbum(names(500)), maxFiles: 500, total: 513_024},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			total := len(strings.TrimSpace(tt.req.EnteredArtist)) + len(strings.TrimSpace(tt.req.EnteredAlbum))
			for _, f := range tt.req.Files {
				total += len(strings.TrimSpace(f.EnteredArtist)) + len(strings.TrimSpace(f.EnteredTitle))
			}
			if total != tt.total {
				t.Fatalf("the names total %d bytes, want %d", total, tt.total)
			}
			h, seam := newTestService(t)
			lim := testLimits()
			lim.policy.MaxFiles = tt.maxFiles
			seam.limits = func(context.Context) (limits, error) { return lim, nil }

			_, err := seam.CreateSubmission(deadline(t), actorOf(member(t, h)), tt.req)

			wantStored := 1
			if tt.refused {
				wantStored = 0
				if err == nil {
					t.Error("CreateSubmission took names past the limit")
				} else if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != "" || e.Rejects != nil {
					t.Errorf("error = %+v, want invalid_request, no detail, no rejects", e)
				}
			} else if err != nil {
				t.Errorf("CreateSubmission: %v", err)
			}
			if n := countSubmissions(t, h); n != wantStored {
				t.Errorf("create stored %d submissions, want %d", n, wantStored)
			}
		})
	}
}
