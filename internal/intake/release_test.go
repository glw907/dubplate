package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The releases the named-release tests serve beside strongRelease and
// weakRelease.
const (
	dubplatesRelease = "3f2a9c1e-7b4d-4e8a-9c3f-5d1b8e6a7c20"
	twelveRelease    = "c0c0c0c0-1212-4c0c-8c0c-c0c0c0c0c0c0"
	heldRelease      = "d1d1d1d1-aaaa-4d1d-8d1d-d1d1d1d1d1d1"
	unknownRelease   = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
)

const (
	dubplatesArtist = "The Upsetters"
	dubplatesAlbum  = "Black Ark Dubplates, Vol. 2"
)

var dubplatesTitles = []string{
	"Blackboard Jungle Dub", "Dub Revolution", "Bucky Skank", "Cloak and Dagger", "Kentucky Skank", "Rejoice in Skank",
	"Jungle Lion", "Iron Gate", "Bird in Hand", "Sipple Dub", "Vibrate On",
}

var otherTitles = []string{
	"Zion Express", "Quiet Harbour", "Morning Paper", "Lantern Street", "Copper Kettle", "Winter Coat",
	"Paper Boats", "Old Ferry", "Salt Marsh", "Garden Wall", "Last Tram",
}

// datedRelease is releaseJSON with the label, date, country, and track
// lengths a real release carries. Its release group came out in 1975, so
// a reader that took the group's year for the release's would show.
func datedRelease(releaseID, artist, album string, lengthMS int, titles ...string) string {
	return strings.NewReplacer(
		`"status": "Official"`, `"status": "Official", "date": "2019-05-17", "country": "GB",
			"label-info": [{"catalog-number": "PSLP 100", "label": {"id": "label-1", "name": "Pressure Sounds"}}]`,
		`"id": "rg-1"`, `"id": "rg-1", "first-release-date": "1975"`,
		`"number":`, fmt.Sprintf(`"length": %d, "number":`, lengthMS),
		`"video": false`, fmt.Sprintf(`"video": false, "length": %d`, lengthMS),
	).Replace(releaseJSON(releaseID, artist, album, titles...))
}

// dubplatesReleases are the releases the fake serves: the upload's own
// under three ids, one with a track more, and one of other music.
func dubplatesReleases() map[string]string {
	const fileMS = 372 // cdTrack's 16384 samples at 44.1 kHz
	return map[string]string{
		dubplatesRelease: datedRelease(dubplatesRelease, dubplatesArtist, dubplatesAlbum, fileMS, dubplatesTitles...),
		strongRelease:    datedRelease(strongRelease, dubplatesArtist, dubplatesAlbum, fileMS, dubplatesTitles...),
		heldRelease:      datedRelease(heldRelease, dubplatesArtist, dubplatesAlbum, fileMS, dubplatesTitles...),
		twelveRelease: datedRelease(twelveRelease, dubplatesArtist, dubplatesAlbum, fileMS,
			append(slices.Clone(dubplatesTitles), "Bonus Version")...),
		weakRelease: datedRelease(weakRelease, "The Harbour Quartet", "Songs for Rain", 240_000, otherTitles...),
	}
}

func dubplatesTracks(t *testing.T) [][]byte {
	t.Helper()
	out := make([][]byte, len(dubplatesTitles))
	for i, title := range dubplatesTitles {
		spec := cdTrack(uint64(i+1), i+1)
		spec.tags = append(spec.tags, [2]string{"ARTIST", dubplatesArtist}, [2]string{"ALBUM", dubplatesAlbum}, [2]string{"TITLE", title})
		out[i] = spec.encode(t)
	}
	return out
}

// serveFrom points f's probes and release checks at fake.
func (f *intakeFixture) serveFrom(t *testing.T, fake *mbFake) {
	t.Helper()
	f.in.cfg.Probe.Client = fake.client(t)
}

// pushedBackAlbum is uploader's 11-track album, probed while a search
// finds only the release of other music, so it holds that one as its
// closest and waits on the member.
func (f *intakeFixture) pushedBackAlbum(t *testing.T, uploader identity.UserID, tracks [][]byte) id.ID {
	t.Helper()
	f.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases(), search: []string{weakRelease}}))
	sub := f.matchingAlbum(t, uploader, false, tracks)
	f.in.probe(deadline(t), sub)
	if got := stateOf(t, f.h, sub); got != "pushed_back" {
		t.Fatalf("fixture state %q (%s), want pushed_back", got, eventKinds(t, f.h, sub))
	}
	if got := closestOf(t, f, sub); !slices.Equal(got, []string{weakRelease}) {
		t.Fatalf("fixture closest = %q, want the release of other music", got)
	}
	return sub
}

func closestOf(t *testing.T, f *intakeFixture, sub id.ID) []string {
	t.Helper()
	var ids []string
	var stored struct {
		Closest []struct {
			ReleaseID string `json:"release_id"`
		} `json:"closest"`
	}
	if m := matchOf(t, f, sub); m.candidate.Valid {
		if err := json.Unmarshal([]byte(m.candidate.String), &stored); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range stored.Closest {
		ids = append(ids, c.ReleaseID)
	}
	return ids
}

// submissionRows is every submission and every event, as text.
func submissionRows(t *testing.T, h *store.Handle) []string {
	t.Helper()
	return append(rowsOf(t, h, "submissions"), rowsOf(t, h, "submission_events")...)
}

func requestColumns(t *testing.T, h *store.Handle, sub id.ID) (releaseID, release sql.NullString) {
	t.Helper()
	if err := h.QueryRow(deadline(t), `SELECT requested_release_id, requested_release FROM submissions WHERE id = ?`, sub).
		Scan(&releaseID, &release); err != nil {
		t.Fatal(err)
	}
	return releaseID, release
}

// forceState moves sub to st from wherever it is.
func forceState(t *testing.T, h *store.Handle, sub id.ID, st state) {
	t.Helper()
	from := state(stateOf(t, h, sub))
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		return move(ctx, tx, sub, testNow, st, "", from)
	}); err != nil {
		t.Fatalf("move to %s: %v", st, err)
	}
}

// holdInLibrary gives the Library an admitted album of release.
func holdInLibrary(t *testing.T, h *store.Handle, uploader identity.UserID, release string) {
	t.Helper()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		sub := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
			source, declared_bytes, reserved_bytes, created_at, updated_at)
			SELECT ?, ?, id, 'album', 'files', 'admitted', 'own_recording', 1, 0, 1, 1
			FROM collections WHERE intake_route = 'default'`, sub, uploader); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO submission_events (id, submission_id, seq, at, kind)
			VALUES (?, ?, 1, 1, 'admitted')`, id.New(), sub); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key,
			mb_release_id, rel_dir, title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
			SELECT ?, id, ?, 'album', ?, 'own_recording', zeroblob(32), ?, CAST('Held/Album' AS BLOB), 'Album', 'Held',
				'album', 'held', 1, 1 FROM collections WHERE intake_route = 'default'`, id.New(), sub, uploader, release)
		return err
	})
	if err != nil {
		t.Fatalf("plant a held album: %v", err)
	}
}

func nameRelease(t *testing.T, f *intakeFixture, uploader identity.UserID, sub id.ID, paste string) error {
	t.Helper()
	_, err := f.in.Service().NameRelease(deadline(t), actorOf(uploader), ops.NameReleaseRequest{SubmissionID: sub, Release: paste})
	return err
}

// namedAnswers are what get_submission and list_submissions answer of
// sub's named release, which must agree.
func namedAnswers(t *testing.T, f *intakeFixture, uploader identity.UserID, sub id.ID) (*ops.Release, bool) {
	t.Helper()
	svc, actor := f.in.Service(), actorOf(uploader)
	got, err := svc.GetSubmission(deadline(t), actor, ops.GetSubmissionRequest{SubmissionID: sub})
	if err != nil {
		t.Fatalf("GetSubmission: %v", err)
	}
	list, err := svc.ListSubmissions(deadline(t), actor, ops.ListSubmissionsRequest{})
	if err != nil {
		t.Fatalf("ListSubmissions: %v", err)
	}
	i := slices.IndexFunc(list.Submissions, func(s ops.SubmissionSummary) bool { return s.SubmissionID == sub })
	if i < 0 {
		t.Fatalf("list_submissions leaves out %s", sub)
	}
	listed := list.Submissions[i]
	if got.NamedDropped != listed.NamedDropped {
		t.Errorf("named_dropped: get %v, list %v", got.NamedDropped, listed.NamedDropped)
	}
	if (got.NamedRelease == nil) != (listed.NamedRelease == nil) ||
		got.NamedRelease != nil && *got.NamedRelease != *listed.NamedRelease {
		t.Errorf("named_release: get %+v, list %+v", got.NamedRelease, listed.NamedRelease)
	}
	return got.NamedRelease, got.NamedDropped
}

// Mutations: count-unchecked skips the track count, and score-unchecked
// takes a release the matcher would push back.
func TestNameRelease(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	june := member(t, f.h)
	tracks := dubplatesTracks(t)
	sub := f.pushedBackAlbum(t, june, tracks)
	holdInLibrary(t, f.h, june, heldRelease)
	inState := func(st state) func(t *testing.T) id.ID {
		return func(t *testing.T) id.ID {
			other := f.pushedBackAlbum(t, june, tracks)
			forceState(t, f.h, other, st)
			return other
		}
	}

	tests := []struct {
		name  string
		paste string
		// fake answers in place of the one serving every release.
		fake *mbFake
		// upload is the album named, june's pushed-back one when nil.
		upload func(t *testing.T) id.ID
		code   ops.Code
		detail ops.Detail
		tracks *ops.TrackCounts
	}{
		{name: "not a release link", paste: "https://musicbrainz.org/artist/" + dubplatesRelease,
			code: ops.CodeInvalidRequest, detail: ops.DetailNotAReleaseLink},
		{name: "an unknown id", paste: unknownRelease, code: ops.CodeInvalidRequest, detail: ops.DetailNoSuchRelease},
		{name: "a server answering 503", paste: dubplatesRelease, fake: &mbFake{status: http.StatusServiceUnavailable},
			code: ops.CodeUnavailable, detail: ops.DetailMusicBrainzUnreachable},
		{name: "a server that never answers", paste: dubplatesRelease, fake: &mbFake{silent: true},
			code: ops.CodeUnavailable, detail: ops.DetailMusicBrainzUnreachable},
		{name: "an answer whose id is no release id", paste: dubplatesRelease, fake: &mbFake{releases: map[string]string{
			dubplatesRelease: strings.Replace(dubplatesReleases()[dubplatesRelease], dubplatesRelease, "not-a-release-id-but-36-characters-x", 1)}},
			code: ops.CodeUnavailable, detail: ops.DetailMusicBrainzUnreachable},
		{name: "a release Library holds", paste: heldRelease, code: ops.CodeConflict, detail: ops.DetailReleaseHeld},
		{name: "12 tracks on 11 files", paste: twelveRelease, code: ops.CodeInvalidRequest,
			tracks: &ops.TrackCounts{Release: 12, Upload: 11}},
		{name: "other titles and lengths", paste: weakRelease, code: ops.CodeInvalidRequest, detail: ops.DetailReleaseWeak},
		// A release the check refuses shows the first read, and not only
		// the write, turns another member away.
		{name: "another member's upload", paste: twelveRelease,
			upload: func(t *testing.T) id.ID { return f.pushedBackAlbum(t, member(t, f.h), tracks) }, code: ops.CodeNotFound},
		{name: "matching", paste: dubplatesRelease, upload: inState(stateMatching),
			code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "match_unavailable", paste: dubplatesRelease, upload: inState(stateMatchUnavailable),
			code: ops.CodeConflict, detail: ops.DetailNotWaiting},
		{name: "check_unfinished", paste: dubplatesRelease, upload: inState(stateCheckUnfinished),
			code: ops.CodeConflict, detail: ops.DetailNotWaiting},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			named := sub
			if tt.upload != nil {
				named = tt.upload(t)
			}
			fake := tt.fake
			if fake == nil {
				fake = &mbFake{releases: dubplatesReleases()}
			}
			f.serveFrom(t, newMBFake(t, fake))
			f.in.cfg.Probe.Deadline = time.Minute
			if fake.silent {
				f.in.cfg.Probe.Deadline = 50 * time.Millisecond
			}
			before := submissionRows(t, f.h)

			e := opsError(t, nameRelease(t, f, june, named, tt.paste))
			if e.Code != tt.code || e.Detail != tt.detail {
				t.Errorf("answered %q %q (%s), want %q %q", e.Code, e.Detail, e.Reason, tt.code, tt.detail)
			}
			switch {
			case (e.Tracks == nil) != (tt.tracks == nil):
				t.Errorf("tracks = %+v, want %+v", e.Tracks, tt.tracks)
			case tt.tracks != nil && *e.Tracks != *tt.tracks:
				t.Errorf("tracks = %+v, want %+v", *e.Tracks, *tt.tracks)
			}
			if after := submissionRows(t, f.h); !slices.Equal(after, before) {
				t.Errorf("a refusal changed the upload's row:\nbefore %v\nafter  %v", before, after)
			}
		})
	}

	t.Run("the right release", func(t *testing.T) {
		fake := newMBFake(t, &mbFake{releases: dubplatesReleases(), search: []string{weakRelease}})
		f.serveFrom(t, fake)
		f.in.cfg.Probe.Deadline = time.Minute
		if err := nameRelease(t, f, june, sub, "https://musicbrainz.org/release/"+dubplatesRelease); err != nil {
			t.Fatalf("NameRelease: %v", err)
		}
		if got := stateOf(t, f.h, sub); got != "matching" {
			t.Errorf("state = %q, want matching", got)
		}
		if got, _ := requestColumns(t, f.h, sub); got.String != dubplatesRelease {
			t.Errorf("requested_release_id = %q, want %q", got.String, dubplatesRelease)
		}
		want := ops.Release{ReleaseID: dubplatesRelease, Title: "Black Ark Dubplates, Vol. 2", Label: "Pressure Sounds", Year: 2019, Country: "GB"}
		if got, dropped := namedAnswers(t, f, june, sub); got == nil || *got != want || dropped {
			t.Errorf("named_release = %+v, named_dropped %v, want %+v and false", got, dropped, want)
		}

		f.in.probe(deadline(t), sub)
		if got := stateOf(t, f.h, sub); got != "accepted" {
			t.Errorf("after the probe, state = %q (%s), want accepted", got, eventKinds(t, f.h, sub))
		}
		if got := matchOf(t, f, sub).releaseID.String; got != dubplatesRelease {
			t.Errorf("accepted as %q, want %q", got, dubplatesRelease)
		}
		if got, dropped := namedAnswers(t, f, june, sub); got == nil || *got != want || dropped {
			t.Errorf("once accepted, named_release = %+v, named_dropped %v, want %+v and false", got, dropped, want)
		}
		if slices.ContainsFunc(fake.requests(), func(p string) bool { return p == "/ws/2/release" }) {
			t.Error("the probe searched, want only the named release looked up")
		}
	})
}

// Mutation: any-host takes a link to any host.
func TestReleaseFromPaste(t *testing.T) {
	const want = "9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14"
	tests := []struct {
		name, paste string
		ok          bool
	}{
		{"a bare id", "9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", true},
		{"a release link", "https://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", true},
		{"the beta host", "https://beta.musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", true},
		{"a trailing path", "https://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14/discids", true},
		{"a fragment", "https://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14#disc1", true},
		{"capitals and spaces around", " 9F5AD2C4-1B7E-4C3D-8A6F-2E0B5D9C7A14\n", true},
		{"a short artist path", "musicbrainz.org/artist/9f5ad2c4", false},
		{"an artist link", "https://musicbrainz.org/artist/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"a release group link", "https://musicbrainz.org/release-group/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"31 hex digits", "https://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a1", false},
		{"33 hex digits", "https://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a144", false},
		{"another host", "https://example.com/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"a host that ends alike", "https://notmusicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"a user before another host", "https://musicbrainz.org@example.com/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"http", "http://musicbrainz.org/release/9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a14", false},
		{"a bad character", "9f5ad2c4-1b7e-4c3d-8a6f-2e0b5d9c7a1g", false},
		{"no hyphens", "9f5ad2c41b7e4c3d8a6f2e0b5d9c7a14", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := releaseFromPaste(tt.paste)
			if tt.ok {
				if err != nil || got != want {
					t.Errorf("releaseFromPaste(%q) = %q, %v, want %q", tt.paste, got, err, want)
				}
				return
			}
			if e := opsError(t, err); e.Code != ops.CodeInvalidRequest || e.Detail != ops.DetailNotAReleaseLink {
				t.Errorf("releaseFromPaste(%q) = %q, %q %q, want invalid_request not_a_release_link", tt.paste, got, e.Code, e.Detail)
			}
		})
	}
}

// Mutation: request-kept leaves the request columns set on the drop.
func TestNamedReleaseDropped(t *testing.T) {
	tests := []struct {
		name string
		// spoil runs between the check that passes and the probe.
		spoil func(t *testing.T, f *intakeFixture, uploader identity.UserID)
	}{
		{"MusicBrainz goes down", func(t *testing.T, f *intakeFixture, _ identity.UserID) {
			f.serveFrom(t, newMBFake(t, &mbFake{status: http.StatusServiceUnavailable}))
		}},
		{"the release no longer scores", func(t *testing.T, f *intakeFixture, _ identity.UserID) {
			changed := strings.Replace(dubplatesReleases()[weakRelease], weakRelease, dubplatesRelease, 1)
			f.serveFrom(t, newMBFake(t, &mbFake{releases: map[string]string{dubplatesRelease: changed}}))
		}},
		{"the Library takes the release first", func(t *testing.T, f *intakeFixture, uploader identity.UserID) {
			holdInLibrary(t, f.h, uploader, dubplatesRelease)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := probeFixture(t, silentMB(t))
			june := member(t, f.h)
			sub := f.pushedBackAlbum(t, june, dubplatesTracks(t))
			earlier := matchOf(t, f, sub)
			f.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))
			if err := nameRelease(t, f, june, sub, dubplatesRelease); err != nil {
				t.Fatalf("NameRelease: %v", err)
			}

			tt.spoil(t, f, june)
			f.in.probe(deadline(t), sub)

			if kind, reason := lastEvent(t, f.h, sub); stateOf(t, f.h, sub) != "pushed_back" || kind != "pushed_back" || reason != "named_dropped" {
				t.Errorf("state %q, last event %q %q, want pushed_back with named_dropped", stateOf(t, f.h, sub), kind, reason)
			}
			if releaseID, release := requestColumns(t, f.h, sub); releaseID.Valid || release.Valid {
				t.Errorf("request columns = %q, %q, want both NULL", releaseID.String, release.String)
			}
			if got := matchOf(t, f, sub); got != earlier {
				t.Errorf("the stored match = %+v, want the earlier %+v", got, earlier)
			}
			if got := closestOf(t, f, sub); !slices.Equal(got, []string{weakRelease}) {
				t.Errorf("closest = %q, want the earlier list", got)
			}
			if release, dropped := namedAnswers(t, f, june, sub); release != nil || !dropped {
				t.Errorf("named_release %+v, named_dropped %v, want none and true", release, dropped)
			}

			f.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases(), search: []string{strongRelease}}))
			if _, err := f.in.Service().RetrySubmission(deadline(t), actorOf(june), ops.RetrySubmissionRequest{SubmissionID: sub}); err != nil {
				t.Fatalf("RetrySubmission: %v", err)
			}
			if _, dropped := namedAnswers(t, f, june, sub); dropped {
				t.Error("named_dropped still answers true after a retry")
			}
			f.in.probe(deadline(t), sub)
			if got := matchOf(t, f, sub).releaseID.String; stateOf(t, f.h, sub) != "accepted" || got != strongRelease {
				t.Errorf("the retry ends %q as %q, want accepted as %q", stateOf(t, f.h, sub), got, strongRelease)
			}
		})
	}
}

// asRunRow marks sub as a folder-admit run's that asks for release.
func asRunRow(t *testing.T, h *store.Handle, sub id.ID, release string) {
	t.Helper()
	if err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET job_id = x'90909090909090909090909090909090',
			requested_release_id = nullif(?, '') WHERE id = ?`, release, sub)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// The member a folder-admit run names is its rows' user, so each query
// tells the two apart by job id.
//
// Mutations: uploaderCheck, or the write's ownedState, reads a run's row.
func TestNameReleaseLeavesRunRowsAlone(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	june := member(t, f.h)
	sub := f.pushedBackAlbum(t, june, dubplatesTracks(t))
	asRunRow(t, f.h, sub, "")
	f.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))
	before := submissionRows(t, f.h)

	if e := opsError(t, nameRelease(t, f, june, sub, twelveRelease)); e.Code != ops.CodeNotFound {
		t.Errorf("NameRelease of a run's row answered %q, want not_found", e.Code)
	}
	if err := f.in.subs.nameRelease(deadline(t), june, sub, ops.Release{ReleaseID: dubplatesRelease}); !errors.Is(err, errNotFound) {
		t.Errorf("the write over a run's row = %v, want errNotFound", err)
	}
	if after := submissionRows(t, f.h); !slices.Equal(before, after) {
		t.Errorf("the run's row changed:\nbefore %v\nafter  %v", before, after)
	}
}

// Mutation: commitProbe drops a run's release as it drops a member's.
func TestRunReleaseIsNotDropped(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	sub := f.matchingAlbum(t, member(t, f.h), false, dubplatesTracks(t))
	asRunRow(t, f.h, sub, twelveRelease)
	f.serveFrom(t, newMBFake(t, &mbFake{releases: dubplatesReleases()}))
	f.in.probe(deadline(t), sub)

	if kind, reason := lastEvent(t, f.h, sub); kind != "pushed_back" || reason != "" {
		t.Errorf("last event %q %q, want pushed_back with no reason", kind, reason)
	}
	if got, _ := requestColumns(t, f.h, sub); got.String != twelveRelease {
		t.Errorf("requested_release_id = %q, want the run's %q kept", got.String, twelveRelease)
	}
	if got := closestOf(t, f, sub); !slices.Equal(got, []string{twelveRelease}) {
		t.Errorf("closest = %q, want the run's release", got)
	}
}

// A member's second check waits for the first, within the check's limit
// and before it reads anything, and holds up no other member's.
//
// Mutations: turns-unbounded gives every check a turn at once, and
// read-first reads the upload before the turn.
func TestNameReleaseTakesTurns(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	june, other := member(t, f.h), member(t, f.h)
	tracks := dubplatesTracks(t)
	sub, others := f.pushedBackAlbum(t, june, tracks), f.pushedBackAlbum(t, other, tracks)
	fake := newMBFake(t, &mbFake{releases: dubplatesReleases()})
	f.serveFrom(t, fake)
	done, err := f.in.turns.take(deadline(t), june)
	if err != nil {
		t.Fatal(err)
	}

	f.in.cfg.Probe.Deadline = 50 * time.Millisecond
	if e := opsError(t, nameRelease(t, f, june, sub, dubplatesRelease)); e.Detail != ops.DetailMusicBrainzUnreachable {
		t.Errorf("a check whose turn never came answered %q %q, want musicbrainz_unreachable", e.Code, e.Detail)
	}
	// An upload that doesn't exist is not_found as soon as its row is read.
	if e := opsError(t, nameRelease(t, f, june, id.New(), dubplatesRelease)); e.Detail != ops.DetailMusicBrainzUnreachable {
		t.Errorf("a check of no upload answered %q %q before its turn, want musicbrainz_unreachable", e.Code, e.Detail)
	}
	if got := fake.requests(); len(got) != 0 {
		t.Errorf("it asked MusicBrainz %q before its turn", got)
	}
	f.in.cfg.Probe.Deadline = time.Minute
	if err := nameRelease(t, f, other, others, dubplatesRelease); err != nil {
		t.Errorf("another member's check: %v", err)
	}
	done()
	if err := nameRelease(t, f, june, sub, dubplatesRelease); err != nil {
		t.Errorf("a check after the first ended: %v", err)
	}
}

// The server cuts off a response 30 seconds after the request
// (defaultWriteTimeout in internal/serve), and a refusal after that
// reaches no one.
func TestReleaseCheckAnswersInTime(t *testing.T) {
	if got := releaseCheckLimit + writeWait; got >= 30*time.Second {
		t.Errorf("a check and its write may wait %s, want under 30s", got)
	}
}

// An upload cancelled while MusicBrainz holds its answer stays cancelled.
func TestNameReleaseLosesToACancel(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	june := member(t, f.h)
	sub := f.pushedBackAlbum(t, june, dubplatesTracks(t))
	held := newBarrier(2)
	fake := newMBFake(t, &mbFake{releases: dubplatesReleases(), arrive: held})
	f.serveFrom(t, fake)
	named := make(chan error, 1)
	go func() {
		_, err := f.in.Service().NameRelease(deadline(t), actorOf(june), ops.NameReleaseRequest{SubmissionID: sub, Release: dubplatesRelease})
		named <- err
	}()
	for ctx := deadline(t); len(fake.requests()) == 0; time.Sleep(time.Millisecond) {
		if ctx.Err() != nil {
			t.Fatal("NameRelease never asked MusicBrainz")
		}
	}
	if err := f.in.subs.cancel(deadline(t), june, sub); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	before := submissionRows(t, f.h)
	held.wait(deadline(t))

	if e := opsError(t, <-named); e.Code != ops.CodeConflict || e.Detail != ops.DetailNotWaiting {
		t.Errorf("NameRelease answered %q %q, want conflict not_waiting", e.Code, e.Detail)
	}
	if after := submissionRows(t, f.h); !slices.Equal(before, after) {
		t.Errorf("the cancelled upload changed:\nbefore %v\nafter  %v", before, after)
	}
}

// MusicBrainz answers a merged release's old id with the release it
// became, and that id is the one stored.
func TestNameReleaseStoresTheMergedID(t *testing.T) {
	f, _ := probeFixture(t, silentMB(t))
	june := member(t, f.h)
	sub := f.pushedBackAlbum(t, june, dubplatesTracks(t))
	f.serveFrom(t, newMBFake(t, &mbFake{releases: map[string]string{unknownRelease: dubplatesReleases()[dubplatesRelease]}}))
	if err := nameRelease(t, f, june, sub, unknownRelease); err != nil {
		t.Fatalf("NameRelease: %v", err)
	}
	if got, _ := requestColumns(t, f.h, sub); got.String != dubplatesRelease {
		t.Errorf("requested_release_id = %q, want %q", got.String, dubplatesRelease)
	}
}
