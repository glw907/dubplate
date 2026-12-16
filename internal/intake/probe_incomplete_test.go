package intake

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// corpusCases is where the committed beets corpus keeps its cases.
const corpusCases = "../../corpus/cases"

// A recordedCase is the part of a corpus case, or of a capture under
// testdata/incomplete, that a replay reads: the requests it logged, each
// with the file holding MusicBrainz's answer, and its input items.
type recordedCase struct {
	dir      string
	Requests []struct {
		Method    string `json:"method"`
		PathQuery string `json:"path_query"`
		Response  string `json:"response"`
	} `json:"requests"`
	Input struct {
		Items []caseItem `json:"items"`
	} `json:"input"`
}

// A caseItem is one input file's tags as a case records them.
type caseItem struct {
	Artist      string  `json:"artist"`
	AlbumArtist string  `json:"albumartist"`
	Album       string  `json:"album"`
	Title       string  `json:"title"`
	Track       int     `json:"track"`
	Year        int     `json:"year"`
	MBAlbumID   string  `json:"mb_albumid"`
	MBTrackID   string  `json:"mb_trackid"`
	Length      float64 `json:"length"`
}

func loadRecordedCase(t *testing.T, dir string) recordedCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := recordedCase{dir: dir}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("decode %s: %v", dir, err)
	}
	return c
}

// canonicalRequest is a request's path and its query re-encoded in key
// order, so a logged request and the client's compare whatever order or
// escaping each wrote its query in.
func canonicalRequest(t *testing.T, pathQuery string) string {
	t.Helper()
	u, err := url.Parse(pathQuery)
	if err != nil {
		t.Fatalf("parse %q: %v", pathQuery, err)
	}
	return u.Path + "?" + u.Query().Encode()
}

// replayMB serves a recorded case's answers on loopback, as a MusicBrainz
// that knows only what the case logged. A request the log lacks answers
// 404, which the probe reads as a release that does not exist, and is
// kept so a test can name it.
type replayMB struct {
	srv     *httptest.Server
	answers map[string][]byte

	mu     sync.Mutex
	misses []string
}

func newReplayMB(t *testing.T, c recordedCase) *replayMB {
	t.Helper()
	r := &replayMB{answers: make(map[string][]byte)}
	for _, req := range c.Requests {
		body, err := os.ReadFile(filepath.Join(c.dir, req.Response))
		if err != nil {
			t.Fatal(err)
		}
		r.answers[canonicalRequest(t, req.PathQuery)] = body
	}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, ok := r.answers[req.URL.Path+"?"+req.URL.Query().Encode()]
		if !ok {
			r.mu.Lock()
			r.misses = append(r.misses, req.URL.String())
			r.mu.Unlock()
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// missed is every request the log lacked, in arrival order, but for
// the lookup of epUncaptured.
func (r *replayMB) missed() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.misses {
		if !strings.Contains(m, epUncaptured) {
			out = append(out, m)
		}
	}
	return out
}

// The EP-with-parent capture's release ids. MusicBrainz refused the
// capture's lookup of epUncaptured, a 108-track collection its search
// also returns, so the replay answers it 404, which the probe skips.
const (
	epRelease    = "ecd89d9c-eb2d-4257-bb6c-c2f95377e77a"
	epUncaptured = "7046bb9a-0551-431c-bba5-4ab3b9d15f77"
)

// epItems is the EP as a member would upload it, read from its captured
// release (responses/002.json): each track's title, position, and
// length, under the artist and album "Pink Floyd", with no release id.
func epItems(t *testing.T, c recordedCase) []caseItem {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(c.dir, "responses", "002.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rel struct {
		ID    string `json:"id"`
		Media []struct {
			Tracks []struct {
				Position int    `json:"position"`
				Title    string `json:"title"`
				Length   int    `json:"length"`
			} `json:"tracks"`
		} `json:"media"`
	}
	if err := json.Unmarshal(data, &rel); err != nil {
		t.Fatal(err)
	}
	if rel.ID != epRelease {
		t.Fatalf("responses/002.json is release %s, want the EP %s", rel.ID, epRelease)
	}
	var items []caseItem
	for _, m := range rel.Media {
		for _, tr := range m.Tracks {
			items = append(items, caseItem{Artist: "Pink Floyd", AlbumArtist: "Pink Floyd", Album: "Pink Floyd",
				Title: tr.Title, Track: tr.Position, Length: float64(tr.Length) / 1000})
		}
	}
	return items
}

// caseAlbum is one passing FLAC file for each item, carrying the item's
// tags, with its track number from the item.
func caseAlbum(t *testing.T, items []caseItem) [][]byte {
	t.Helper()
	var out [][]byte
	for i, it := range items {
		spec := cdTrack(uint64(900+i), it.Track)
		for _, tag := range [][2]string{
			{"ARTIST", it.Artist}, {"ALBUMARTIST", it.AlbumArtist}, {"ALBUM", it.Album}, {"TITLE", it.Title},
			{"MUSICBRAINZ_ALBUMID", it.MBAlbumID}, {"MUSICBRAINZ_TRACKID", it.MBTrackID},
		} {
			if tag[1] != "" {
				spec.tags = append(spec.tags, tag)
			}
		}
		if it.Year != 0 {
			spec.tags = append(spec.tags, [2]string{"DATE", strconv.Itoa(it.Year)})
		}
		out = append(out, spec.encode(t))
	}
	return out
}

// setAccepting makes f's limits take an album with tracks missing, or
// not, from the next read on.
func setAccepting(f *intakeFixture, on bool) {
	f.in.cfg.Settings.limits = func(context.Context) (limits, error) {
		lim := testLimits()
		lim.policy.AcceptIncomplete = on
		return lim, nil
	}
}

// probeCase checks items in as one album with the setting on, so an
// album with a gap reaches the probe, then probes it from c's recorded
// answers with the setting as accept says. The gate's rows record each
// file's length from its samples; a generated file is a fraction of a
// second long, so each row is given the length its item records, which
// the probe reads from the row.
func probeCase(t *testing.T, c recordedCase, items []caseItem, accept bool) (*intakeFixture, id.ID, *replayMB) {
	t.Helper()
	mb := newReplayMB(t, c)
	f := newIntakeFixture(t)
	client := (&mbFake{srv: mb.srv}).client(t)
	f.in.cfg.Probe = Probe{Client: client, Tunables: probeTunables(), Deadline: time.Minute}
	setAccepting(f, true)
	uploader := member(t, f.h)
	tracks := caseAlbum(t, items)
	sub := f.checkingWith(t, uploader, albumOf(tracks...), tracks...).id
	f.in.check(deadline(t), sub)
	if got := stateOf(t, f.h, sub); got != "matching" {
		t.Fatalf("fixture state %q (%s), want matching", got, eventKinds(t, f.h, sub))
	}
	paths := albumOf(tracks...).manifest.Files
	if err := f.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for i, it := range items {
			if _, err := tx.Exec(ctx, `UPDATE submission_files SET samples = ? WHERE submission_id = ? AND rel_path = ?`,
				int64(math.Round(it.Length*44100)), sub, []byte(paths[i].Path)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	setAccepting(f, accept)
	f.in.probe(deadline(t), sub)
	return f, sub, mb
}

// The tracks real-noise-dylan-bootleg's release holds that the rip lacks,
// read from the release its case recorded (responses/001.json).
var dylanMissing = []ops.MissingTrack{
	{Disc: 1, Position: 4, Title: "Man of Constant Sorrow", Length: 190.373},
	{Disc: 1, Position: 10, Title: "House of the Rising Sun", Length: 320.226},
	{Disc: 1, Position: 16, Title: "Hard Times in New York Town", Length: 117.906},
	{Disc: 1, Position: 22, Title: "Rambling Gambling Willie", Length: 219.466},
}

const dylanRelease = "df215f20-28d7-4455-894e-52d913c58d04"

// TestProbeIncomplete drives the probe over corpus albums with tracks
// missing, from the answers each case recorded, with the setting on and
// off. With it on, an album whose files all match tracks of one release
// is accepted as that release and get_submission names what is missing;
// with it off, every one is pushed back as today.
//
// Mutation: the probe ignores the setting and takes every partial album.
// Mutation: onlyTracksMissing passes an album with a file the release
// lacks.
func TestProbeIncomplete(t *testing.T) {
	dylan := loadRecordedCase(t, filepath.Join(corpusCases, "real-noise-dylan-bootleg"))
	gd := loadRecordedCase(t, filepath.Join(corpusCases, "real-noise-grateful-dead-de1996"))
	ep := loadRecordedCase(t, filepath.Join("testdata", "incomplete", "pink-floyd-ep"))
	stripped := func(items []caseItem) []caseItem {
		out := slices.Clone(items)
		for i := range out {
			out[i].MBAlbumID = ""
		}
		return out
	}
	withStranger := func(items []caseItem) []caseItem {
		out := slices.Clone(items)
		stranger := out[0]
		stranger.Title, stranger.Track, stranger.MBTrackID = "A Song No Release Holds", 25, ""
		return append(out, stranger)
	}

	tests := []struct {
		name    string
		c       recordedCase
		items   []caseItem
		release string             // with the setting on; "" for pushed_back
		missing []ops.MissingTrack // with the setting on
		// complete is a whole release matched strongly, which is accepted
		// with the setting off too, and has nothing missing.
		complete bool
	}{
		{"the Dylan rip, 20 of 24, tagged", dylan, dylan.Input.Items, dylanRelease, dylanMissing, false},
		// The tag lookup made no request here: the search alone finds the
		// release, which it returns first.
		{"the Dylan rip, its release id stripped", dylan, stripped(dylan.Input.Items), dylanRelease, dylanMissing, false},
		{"the Dylan rip with a file the release lacks", dylan, withStranger(dylan.Input.Items), "", nil, false},
		{"the Grateful Dead rip, 7 of 9, tagged", gd, gd.Input.Items, "bdf92574-72f3-4a7c-acd3-0c5970c83542", []ops.MissingTrack{
			{Disc: 1, Position: 4, Title: "Sunshine Daydream", Length: 227},
			{Disc: 1, Position: 7, Title: "Here Comes Sunshine", Length: 382},
		}, false},
		// The recorded search returns five releases by other artists and
		// none by the Grateful Dead, so nothing it finds matches.
		{"the Grateful Dead rip, its release id stripped", gd, stripped(gd.Input.Items), "", nil, false},
		// The whole 2000 EP "Pink Floyd", untagged, whose search also
		// answers "Best of Pink Floyd", which holds all four of its tracks:
		// the EP outranks the album it part-fills.
		{"a complete EP whose parent album also answers", ep, epItems(t, ep), epRelease, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("setting on", func(t *testing.T) {
				f, sub, mb := probeCase(t, tt.c, tt.items, true)
				if missed := mb.missed(); missed != nil {
					t.Errorf("the probe asked for what the case never recorded: %q", missed)
				}
				want := "accepted"
				if tt.release == "" {
					want = "pushed_back"
				}
				if got := stateOf(t, f.h, sub); got != want {
					t.Fatalf("state = %q, want %q", got, want)
				}
				if got := matchOf(t, f, sub).releaseID.String; got != tt.release {
					t.Errorf("mb_release_id = %q, want %q", got, tt.release)
				}
				if tt.release == "" {
					return
				}
				status, err := f.in.Service().GetSubmission(deadline(t), actorOf(uploaderOf(t, f, sub)), ops.GetSubmissionRequest{SubmissionID: sub})
				if err != nil {
					t.Fatal(err)
				}
				if status.TrackCount != len(tt.items) {
					t.Errorf("track_count = %d, want %d", status.TrackCount, len(tt.items))
				}
				if tt.missing != nil && !reflect.DeepEqual(status.MissingTracks, tt.missing) {
					t.Errorf("missing_tracks = %+v, want %+v", status.MissingTracks, tt.missing)
				}
				if tt.missing != nil && status.MissingCount != len(tt.missing) {
					t.Errorf("missing_count = %d, want %d", status.MissingCount, len(tt.missing))
				}
				if tt.complete && (status.MissingCount != 0 || status.MissingTracks != nil) {
					t.Errorf("missing = %d %+v, want none", status.MissingCount, status.MissingTracks)
				}
				list, err := f.in.Service().ListSubmissions(deadline(t), actorOf(uploaderOf(t, f, sub)), ops.ListSubmissionsRequest{})
				if err != nil {
					t.Fatal(err)
				}
				if len(list.Submissions) != 1 || list.Submissions[0].TrackCount != status.TrackCount ||
					list.Submissions[0].MissingCount != status.MissingCount {
					t.Errorf("list_submissions = %+v, want one row with track_count %d and missing_count %d",
						list.Submissions, status.TrackCount, status.MissingCount)
				}
			})
			t.Run("setting off", func(t *testing.T) {
				f, sub, mb := probeCase(t, tt.c, tt.items, false)
				if missed := mb.missed(); missed != nil {
					t.Errorf("the probe asked for what the case never recorded: %q", missed)
				}
				want, release := "pushed_back", ""
				if tt.complete {
					want, release = "accepted", tt.release
				}
				if got := stateOf(t, f.h, sub); got != want {
					t.Fatalf("state = %q, want %q", got, want)
				}
				if got := matchOf(t, f, sub).releaseID.String; got != release {
					t.Errorf("mb_release_id = %q, want %q", got, release)
				}
			})
		})
	}
}

// TestIncompleteKeepsTheBadTrackRule proves one track that fails the
// gate still rejects an album with tracks missing when the library takes
// one: the album is the verdict unit either way. The same album with its
// bad track left out reaches matching, so the rejection is the bad
// track's and not the gap's.
//
// Mutation: conclude passes an album whose failing files leave a gap.
func TestIncompleteKeepsTheBadTrackRule(t *testing.T) {
	good := [][]byte{cdTrack(71, 1).encode(t), cdTrack(72, 3).encode(t)}
	bad := flipped(cdTrack(73, 4).encode(t))
	for _, tt := range []struct {
		name   string
		tracks [][]byte
		want   string
	}{
		{"a gap and a corrupt track", append(slices.Clone(good), bad), "rejected"},
		{"the gap alone", good, "matching"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newIntakeFixture(t)
			setAccepting(f, true)
			c := f.checkingWith(t, member(t, f.h), albumOf(tt.tracks...), tt.tracks...)
			f.in.check(deadline(t), c.id)
			if got := stateOf(t, f.h, c.id); got != tt.want {
				t.Fatalf("state = %q (%s), want %q", got, eventKinds(t, f.h, c.id), tt.want)
			}
			if tt.want != "rejected" {
				return
			}
			var verdict string
			if err := f.h.QueryRow(deadline(t), `SELECT coalesce(verdict, '') FROM submission_files
				WHERE submission_id = ? AND rel_path = ?`, c.id, []byte("03.flac")).Scan(&verdict); err != nil {
				t.Fatal(err)
			}
			if verdict != "corrupt" {
				t.Errorf("the bad track's verdict = %q, want corrupt", verdict)
			}
		})
	}
}

// uploaderOf is submission sub's uploader.
func uploaderOf(t *testing.T, f *intakeFixture, sub id.ID) (uploader identity.UserID) {
	t.Helper()
	if err := f.h.QueryRow(deadline(t), `SELECT user_id FROM submissions WHERE id = ?`, sub).Scan(&uploader); err != nil {
		t.Fatal(err)
	}
	return uploader
}
