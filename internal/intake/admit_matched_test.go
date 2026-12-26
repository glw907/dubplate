package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// The release ids of the two corpus cases TestAdmitMatched admits.
const (
	lowCountryRelease = "af104edf-4ad0-42bc-8328-627d5f4e0429"
	harborRelease     = "796b5580-c491-5652-a2b8-333f7669e35c"
)

// staleRelease is a release id no case records, which a file of a
// matched album carries until admission replaces it.
const staleRelease = "00000000-0000-4000-8000-0000000000aa"

// A matchedItem is one input item of a corpus case, with the disc a
// multi-disc case records.
type matchedItem struct {
	caseItem
	Disc int `json:"disc"`
}

// matchedCase is a recorded corpus case with its items and the applied
// fields beets left on each, keyed by the item's index.
type matchedCase struct {
	recordedCase
	items   []matchedItem
	applied map[string]map[string]any
}

func loadMatchedCase(t *testing.T, name string) matchedCase {
	t.Helper()
	dir := filepath.Join(corpusCases, name)
	data, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Input struct {
			Items []matchedItem `json:"items"`
		} `json:"input"`
		Expected struct {
			AppliedFields map[string]map[string]any `json:"applied_fields"`
		} `json:"expected"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return matchedCase{recordedCase: loadRecordedCase(t, dir), items: raw.Input.Items, applied: raw.Expected.AppliedFields}
}

// countingMB serves a recorded case's answers and counts every request
// that reaches it.
type countingMB struct {
	*replayMB
	srv      *httptest.Server
	requests atomic.Int64
}

func newCountingMB(t *testing.T, c recordedCase) *countingMB {
	t.Helper()
	m := &countingMB{replayMB: newReplayMB(t, c)}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		m.replayMB.srv.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

// matchedAlbumFiles is one passing FLAC file for each item, from seeds
// counting up from seed, carrying the item's tags, its disc, and extra's
// tags for its index.
func matchedAlbumFiles(t *testing.T, items []matchedItem, seed uint64, extra func(i int) [][2]string) [][]byte {
	t.Helper()
	var out [][]byte
	for i, it := range items {
		spec := cdTrack(seed+uint64(i), it.Track)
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
		if it.Disc != 0 {
			spec.tags = append(spec.tags, [2]string{"DISCNUMBER", strconv.Itoa(it.Disc)})
		}
		if extra != nil {
			spec.tags = append(spec.tags, extra(i)...)
		}
		out = append(out, spec.encode(t))
	}
	return out
}

// matchedFixture is an admission fixture whose probe asks a counting
// replay of one recorded case.
type matchedFixture struct {
	*admitFixture
	mb *countingMB
}

func newMatchedFixture(t *testing.T, c recordedCase) *matchedFixture {
	t.Helper()
	f := &matchedFixture{admitFixture: newAdmitFixture(t), mb: newCountingMB(t, c)}
	client := (&mbFake{srv: f.mb.srv}).client(t)
	f.in.cfg.Probe = Probe{Client: client, Tunables: probeTunables(), Deadline: time.Minute}
	return f
}

// probed checks tracks in as one album bound for the Library and probes
// it as probeAs does, returning the submission in whatever state the
// probe left it.
func (f *matchedFixture) probed(t *testing.T, items []matchedItem, tracks [][]byte, accept bool) id.ID {
	t.Helper()
	setAccepting(f.intakeFixture, true)
	sub := f.checkingWith(t, member(t, f.h), albumOf(tracks...), tracks...).id
	f.probeAs(t, sub, items, accept)
	return sub
}

// probeAs checks submission sub, whose tracks lie at albumOf's paths,
// gives each track's row the length its item records, since a generated
// file is a fraction of a second long, and probes it with the incomplete
// setting as accept says.
func (f *matchedFixture) probeAs(t *testing.T, sub id.ID, items []matchedItem, accept bool) {
	t.Helper()
	f.in.check(deadline(t), sub)
	if got := stateOf(t, f.h, sub); got != "matching" {
		t.Fatalf("fixture state %q (%s), want matching", got, eventKinds(t, f.h, sub))
	}
	paths := albumOf(make([][]byte, len(items))...).manifest.Files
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
	setAccepting(f.intakeFixture, accept)
	f.in.probe(deadline(t), sub)
	f.clock.advance(time.Second)
}

// accepted is probed, failing the test unless the album lands accepted.
func (f *matchedFixture) accepted(t *testing.T, items []matchedItem, tracks [][]byte, accept bool) id.ID {
	t.Helper()
	sub := f.probed(t, items, tracks, accept)
	if got := stateOf(t, f.h, sub); got != "accepted" {
		t.Fatalf("fixture state %q (%s), want accepted", got, eventKinds(t, f.h, sub))
	}
	return sub
}

// seedLevels gives sub's first file, in rel_path order, the loudness
// -20.05 LUFS and true peak -1.20 dBTP, and its album -19.00 LUFS and
// -0.50 dBTP, as the gate's meter would have recorded them.
func seedLevels(t *testing.T, h *store.Handle, sub id.ID) {
	t.Helper()
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET loudness = NULL, true_peak = NULL WHERE submission_id = ?`, sub); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE submission_files SET loudness = -20.05, true_peak = -1.20
			WHERE submission_id = ? AND rel_path = ?`, sub, []byte("01.flac")); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE submissions SET loudness = -19.00, true_peak = -0.50 WHERE id = ?`, sub)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

type matchedAlbumRow struct {
	release, group, title, artist, titleKey, artistKey string
	relDir                                             string
	year, month, day, originalYear, discTotal          sql.NullInt64
	missing, links                                     sql.NullString
}

func readMatchedAlbum(t *testing.T, h *store.Handle, sub id.ID) matchedAlbumRow {
	t.Helper()
	var a matchedAlbumRow
	var dir []byte
	err := h.QueryRow(deadline(t), `SELECT coalesce(mb_release_id, ''), coalesce(mb_release_group_id, ''), title, artist,
		title_sort_key, artist_sort_key, rel_dir, year, month, day, original_year, disc_total, missing_tracks, release_links
		FROM albums WHERE submission_id = ?`, sub).Scan(&a.release, &a.group, &a.title, &a.artist, &a.titleKey, &a.artistKey,
		&dir, &a.year, &a.month, &a.day, &a.originalYear, &a.discTotal, &a.missing, &a.links)
	if err != nil {
		t.Fatalf("read the album of %s: %v", sub, err)
	}
	a.relDir = string(dir)
	return a
}

// A matchedTrackRow is one track row as TestAdmitMatched reads it, with
// its credited artists in order as mb_artist_id|name|sort_name|sort_key.
type matchedTrackRow struct {
	relPath, title, artist, titleKey, recording, track string
	disc, number                                       int
	artists                                            []string
}

func readMatchedTracks(t *testing.T, h *store.Handle, sub id.ID) []matchedTrackRow {
	t.Helper()
	var ids []id.ID
	rows, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (matchedTrackRow, error) {
		var r matchedTrackRow
		var p []byte
		var tid id.ID
		err := rows.Scan(&tid, &p, &r.title, &r.artist, &r.titleKey, &r.recording, &r.track, &r.disc, &r.number)
		r.relPath = string(p)
		ids = append(ids, tid)
		return r, err
	}, `SELECT t.id, t.rel_path, t.title, t.artist, t.title_sort_key, coalesce(t.mb_recording_id, ''), coalesce(t.mb_track_id, ''),
		t.disc, t.track FROM tracks t JOIN albums a ON a.id = t.album_id WHERE a.submission_id = ? ORDER BY t.rel_path`, sub)
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		rows[i].artists = creditRows(t, h, `SELECT coalesce(ar.mb_artist_id, ''), ar.name, ar.sort_name, ar.sort_key
			FROM track_artists ta JOIN artists ar ON ar.id = ta.artist_id WHERE ta.track_id = ? ORDER BY ta.position`, ids[i])
	}
	return rows
}

// creditRows reads credited artists as mb_artist_id|name|sort_name|sort_key.
func creditRows(t *testing.T, h *store.Handle, query string, key any) []string {
	t.Helper()
	out, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (string, error) {
		var mb, name, sortName, sortKey string
		err := rows.Scan(&mb, &name, &sortName, &sortKey)
		return mb + "|" + name + "|" + sortName + "|" + sortKey, err
	}, query, key)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func albumCredits(t *testing.T, h *store.Handle, sub id.ID) []string {
	t.Helper()
	return creditRows(t, h, `SELECT coalesce(ar.mb_artist_id, ''), ar.name, ar.sort_name, ar.sort_key
		FROM album_artists aa JOIN artists ar ON ar.id = aa.artist_id JOIN albums a ON a.id = aa.album_id
		WHERE a.submission_id = ? ORDER BY aa.position`, sub)
}

// releaseKeys are the 53 tag keys a release owns, which
// TestAdmitMatched compares with the corpus's applied fields.
var releaseKeys = []string{
	"album", "albumartist", "albumartist_credit", "albumartist_sort", "albumartists",
	"albumartists_credit", "albumartists_sort", "albumdisambig", "albumstatus", "albumtype",
	"albumtypes", "artist", "artist_credit", "artist_sort", "artists", "artists_credit",
	"artists_sort", "asin", "barcode", "catalognum", "comp", "country", "year", "month", "day",
	"disc", "disctitle", "disctotal", "label", "language", "mb_albumartistid",
	"mb_albumartistids", "mb_albumid", "mb_artistid", "mb_artistids", "mb_releasegroupid",
	"mb_releasetrackid", "mb_trackid", "media", "original_year", "original_month",
	"original_day", "script", "title", "track", "tracktotal",
	"arrangers", "composers", "composer_sort", "lyricists", "remixers", "mb_workid", "isrc",
}

// emptyValue reports whether a decoded JSON value is one a tag leaves
// unset: null, "", 0, false, or an empty list.
func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case float64:
		return x == 0
	case bool:
		return !x
	case []any:
		return len(x) == 0
	}
	return false
}

// readTags is the tag set of the file at path, as decoded JSON.
func readTags(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := json.Marshal(mustTags(t, path))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestAdmitMatched admits two albums the probe matched from recorded
// corpus answers, a two-disc album and a various-artists album, and holds
// the rows and the files to literals and to the corpus's applied fields.
// Fixture state: each file arrives with a lyrics and a genres tag, which
// stay, and an album disambiguation and a compilation flag the release
// does not give, which go or are replaced; one file carries a release id
// no case knows, which the release's replaces. The first file was
// measured at -20.05 LUFS and -1.20 dBTP and the album at -19.00 LUFS
// and -0.50 dBTP. No request reaches MusicBrainz once the probe is done.
//
// Mutation: admission writes a stale release-owned key the release
// leaves empty (albumdisambig survives).
// Mutation: a track row's recording id is the release track's id.
// Mutation: the matched tags carry no gain.
func TestAdmitMatched(t *testing.T) {
	type album struct {
		release, group, title, artist, titleKey, artistKey, relDir string
		year, month, day, originalYear, discTotal                  int64
		credits                                                    []string
	}
	type track struct {
		relPath, title, artist, titleKey, recording, releaseTrack string
		disc, number                                              int
		credits                                                   []string
	}
	fenwick := "9d87e9ac-102e-6c66-9f3d-d0556991dedc|Fenwick Aldous|Fenwick Aldous|fenwick aldous"
	tests := []struct {
		name   string
		cas    string
		comp   string // the stale COMPILATION tag every file carries
		album  album
		tracks []track
	}{
		{
			name: "two discs",
			cas:  "media-baseline",
			comp: "1",
			album: album{
				release: lowCountryRelease, group: "4fc33de6-b934-60a3-569b-3ab0fcf09272",
				title: "Low Country Suite", artist: "Fenwick Aldous",
				titleKey: "low country suite", artistKey: "fenwick aldous",
				relDir: "Fenwick Aldous/Low Country Suite",
				year:   2015, month: 6, day: 12, originalYear: 2015, discTotal: 2,
				credits: []string{fenwick},
			},
			tracks: []track{
				{"Fenwick Aldous/Low Country Suite/1-01 Tideline.flac", "Tideline", "Fenwick Aldous", "tideline",
					"a5b85225-e72b-25ed-9f48-d69b31d1b942", "250d3c5c-479e-62f6-32e8-2d9cada73032", 1, 1, []string{fenwick}},
				{"Fenwick Aldous/Low Country Suite/1-02 Salt Air.flac", "Salt Air", "Fenwick Aldous", "salt air",
					"eb330964-7775-f95e-95cd-8145a8e6951c", "21058b88-f2a2-5b4d-ee0e-91762ebb6784", 1, 2, []string{fenwick}},
				{"Fenwick Aldous/Low Country Suite/1-03 North Wind.flac", "North Wind", "Fenwick Aldous", "north wind",
					"630730e9-420c-fd4c-f896-70eedfe34376", "ac5b8af8-6c93-744b-8932-7c20b3b4cbf0", 1, 3, []string{fenwick}},
				{"Fenwick Aldous/Low Country Suite/2-01 Quiet Harbor.flac", "Quiet Harbor", "Fenwick Aldous", "quiet harbor",
					"0b21922a-a97d-2d3b-ec44-400faaf382af", "14e39de2-e897-c96d-15e4-e83688663167", 2, 1, []string{fenwick}},
				{"Fenwick Aldous/Low Country Suite/2-02 Grey Water.flac", "Grey Water", "Fenwick Aldous", "grey water",
					"1016a8f1-b07e-7496-7c02-f4318f288d0e", "1dcfe4eb-eb06-1357-2427-81577e10aa9b", 2, 2, []string{fenwick}},
				{"Fenwick Aldous/Low Country Suite/2-03 Homebound.flac", "Homebound", "Fenwick Aldous", "homebound",
					"36d85732-df10-c718-b2c2-017b87e95251", "4f378c02-4efe-2f08-da21-f7d69aa23477", 2, 3, []string{fenwick}},
			},
		},
		{
			name: "various artists",
			cas:  "va-exact",
			comp: "0",
			album: album{
				release: harborRelease, group: "88298893-8c4d-6797-3c11-8f3fde6f5f0a",
				title: "Harbor Lantern Sessions", artist: "Various Artists",
				titleKey: "harbor lantern sessions", artistKey: "various artists",
				relDir: "Various Artists/Harbor Lantern Sessions",
				year:   2016, month: 5, day: 20, originalYear: 2016, discTotal: 1,
				credits: []string{"89ad4ac3-39f7-470e-963a-56509c546377|Various Artists|Various Artists|various artists"},
			},
			tracks: []track{
				{"Various Artists/Harbor Lantern Sessions/01 Salt Line.flac", "Salt Line", "Nova Ridge", "salt line",
					"9be62ba6-e84b-c869-6df8-ff000222be53", "0c44220f-bb40-5a8c-39ed-f948c1de7d8f", 1, 1,
					[]string{"b2380246-099f-9210-b4b9-f755a96311b9|Nova Ridge|Nova Ridge|nova ridge"}},
				{"Various Artists/Harbor Lantern Sessions/02 Tideglass.flac", "Tideglass", "Petra Vance", "tideglass",
					"2f6ae58b-7094-0a9f-ddce-f037968b9425", "4752db24-684c-4916-d193-bbe9b1c25ee5", 1, 2,
					[]string{"5955ffef-b954-d959-86c6-304a9447041a|Petra Vance|Petra Vance|petra vance"}},
				{"Various Artists/Harbor Lantern Sessions/03 Amber Hours.flac", "Amber Hours", "Callum Reyes", "amber hours",
					"f432c2a4-1a86-fb8c-d315-4cb7dc228b79", "b0155ee0-05a7-a8f1-bc39-657db96d87bf", 1, 3,
					[]string{"bd655f77-4f42-a27a-7bb2-fdf3fdf51032|Callum Reyes|Callum Reyes|callum reyes"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := loadMatchedCase(t, tt.cas)
			f := newMatchedFixture(t, c.recordedCase)
			last := len(c.items) - 1
			tracks := matchedAlbumFiles(t, c.items, 300, func(i int) [][2]string {
				tags := [][2]string{
					{"MUSICBRAINZ_ALBUMCOMMENT", "a stale disambiguation"}, {"COMPILATION", tt.comp},
					{"LYRICS", "words for track " + strconv.Itoa(i+1)}, {"GENRE", "Folk"},
				}
				return tags
			})
			// One file of several names a release no case knows; the files'
			// most common id still names the case's release.
			tracks[last] = matchedAlbumFiles(t, c.items[last:], 300+uint64(last), func(int) [][2]string {
				return [][2]string{
					{"MUSICBRAINZ_ALBUMCOMMENT", "a stale disambiguation"}, {"COMPILATION", tt.comp},
					{"LYRICS", "words for track " + strconv.Itoa(last+1)}, {"GENRE", "Folk"},
					{"MUSICBRAINZ_ALBUMID", staleRelease},
				}
			})[0]
			sub := f.accepted(t, c.items, tracks, false)
			seedLevels(t, f.h, sub)
			before := f.mb.requests.Load()

			if n := f.admitAll(t); n != 1 {
				t.Fatalf("admitter took %d submissions, want 1", n)
			}

			if n := f.mb.requests.Load() - before; n != 0 {
				t.Errorf("%d requests reached MusicBrainz during admission, want 0", n)
			}
			if got := stateOf(t, f.h, sub); got != "admitted" {
				t.Fatalf("state = %q (%s), want admitted", got, eventKinds(t, f.h, sub))
			}
			a := readMatchedAlbum(t, f.h, sub)
			got := album{release: a.release, group: a.group, title: a.title, artist: a.artist, titleKey: a.titleKey,
				artistKey: a.artistKey, relDir: a.relDir, year: a.year.Int64, month: a.month.Int64, day: a.day.Int64,
				originalYear: a.originalYear.Int64, discTotal: a.discTotal.Int64, credits: albumCredits(t, f.h, sub)}
			if !reflect.DeepEqual(got, tt.album) {
				t.Errorf("album row =\n%+v\nwant\n%+v", got, tt.album)
			}
			if a.missing.Valid || a.links.Valid {
				t.Errorf("missing_tracks %v, release_links %v; want both NULL for a whole release with no purchase link", a.missing, a.links)
			}
			var gotTracks []track
			for _, r := range readMatchedTracks(t, f.h, sub) {
				gotTracks = append(gotTracks, track{r.relPath, r.title, r.artist, r.titleKey, r.recording, r.track, r.disc,
					r.number, r.artists})
			}
			if !reflect.DeepEqual(gotTracks, tt.tracks) {
				t.Errorf("track rows =\n%+v\nwant\n%+v", gotTracks, tt.tracks)
			}

			root := f.rootOf(t, sub)
			for i, tr := range tt.tracks {
				tags := readTags(t, filepath.Join(root, filepath.FromSlash(tr.relPath)))
				want := c.applied[strconv.Itoa(i)]
				for _, key := range releaseKeys {
					g, w := tags[key], want[key]
					if (emptyValue(g) && emptyValue(w)) || reflect.DeepEqual(g, w) {
						continue
					}
					t.Errorf("file %d: tag %s = %#v, the corpus's applied value %#v", i+1, key, g, w)
				}
				if got, want := tags["lyrics"], "words for track "+strconv.Itoa(i+1); got != want {
					t.Errorf("file %d: lyrics = %#v, want %q (kept)", i+1, got, want)
				}
				if got := tags["genres"]; !reflect.DeepEqual(got, []any{"Folk"}) {
					t.Errorf("file %d: genres = %#v, want [Folk] (kept)", i+1, got)
				}
				wantGain := map[string]any{"rg_album_gain": 1.00, "rg_album_peak": 0.944061, "r128_track_gain": nil, "r128_album_gain": nil}
				if i == 0 {
					wantGain["rg_track_gain"], wantGain["rg_track_peak"] = 2.05, 0.870964
				} else {
					wantGain["rg_track_gain"], wantGain["rg_track_peak"] = nil, nil
				}
				for key, w := range wantGain {
					if g := tags[key]; g != w {
						t.Errorf("file %d: %s = %#v, want %#v", i+1, key, g, w)
					}
				}
			}
			assertStatesMatchEvents(t, f.h)
		})
	}
}

// TestAdmitDifferentRip refuses a second rip of a release the Library
// holds or will hold. Fixture states: a rip admitted before the second is
// probed, which the probe refuses; and two rips accepted at once, the
// first held out of accepted while the second is probed, so only the
// admit transaction's release index can refuse the second. The two rips
// carry different audio, so their album keys differ and the album-key
// index can't be the one that refuses.
//
// Mutation: the held read leaves out the release (the probe accepts the
// second rip).
// Mutation: the album insert drops its release conflict clause (the
// second rip fails admission and stays accepted).
func TestAdmitDifferentRip(t *testing.T) {
	c := loadMatchedCase(t, "media-baseline")

	t.Run("refused at the probe", func(t *testing.T) {
		f := newMatchedFixture(t, c.recordedCase)
		first := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 500, nil), false)
		if n := f.admitAll(t); n != 1 {
			t.Fatalf("admitter took %d submissions, want 1", n)
		}
		second := f.probed(t, c.items, matchedAlbumFiles(t, c.items, 600, nil), false)
		if got := stateOf(t, f.h, second); got != "rejected" {
			t.Fatalf("second rip = %q (%s), want rejected", got, eventKinds(t, f.h, second))
		}
		if kind, reason := lastEvent(t, f.h, second); kind != "rejected" || reason != "already_in_library" {
			t.Errorf("second rip's last event = %s %q, want rejected already_in_library", kind, reason)
		}
		// The probe refused it: admission never planned it.
		if got := journal(t, f.admitFixture, second); len(got) != 0 {
			t.Errorf("second rip's journal = %v, want none", got)
		}
		if got := stateOf(t, f.h, first); got != "admitted" {
			t.Errorf("first rip = %q, want admitted", got)
		}
		assertStatesMatchEvents(t, f.h)
	})

	t.Run("refused by the release index", func(t *testing.T) {
		f := newMatchedFixture(t, c.recordedCase)
		first := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 700, nil), false)
		var second id.ID
		f.hold(t, first, func() { second = f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 800, nil), false) })

		if n := f.admitAll(t); n != 2 {
			t.Fatalf("admitter took %d submissions, want 2", n)
		}
		if got := stateOf(t, f.h, first); got != "admitted" {
			t.Fatalf("first rip = %q, want admitted", got)
		}
		if got := stateOf(t, f.h, second); got != "rejected" {
			t.Fatalf("second rip = %q (%s), want rejected", got, eventKinds(t, f.h, second))
		}
		if kind, reason := lastEvent(t, f.h, second); kind != "rejected" || reason != "already_in_library" {
			t.Errorf("second rip's last event = %s %q, want rejected already_in_library", kind, reason)
		}
		// Only the admit transaction writes a refused journal row, and
		// the rips' album keys differ, so the release index refused it.
		if got := journal(t, f.admitFixture, second); len(got) != 1 || got["refused"] != 1 {
			t.Errorf("second rip's journal = %v, want one refused row, the index's refusal", got)
		}
		var firstKey, secondKey []byte
		if err := f.h.QueryRow(deadline(t), `SELECT album_key FROM submissions WHERE id = ?`, first).Scan(&firstKey); err != nil {
			t.Fatal(err)
		}
		if err := f.h.QueryRow(deadline(t), `SELECT album_key FROM submissions WHERE id = ?`, second).Scan(&secondKey); err != nil {
			t.Fatal(err)
		}
		if slices.Equal(firstKey, secondKey) {
			t.Fatal("the two rips share an album key, so the album-key index could have refused the second")
		}
		var albums int
		if err := f.h.QueryRow(deadline(t), `SELECT count(*) FROM albums WHERE mb_release_id = ?`, lowCountryRelease).Scan(&albums); err != nil {
			t.Fatal(err)
		}
		if albums != 1 {
			t.Errorf("%d albums of the release, want 1", albums)
		}
		if f.exists(t, buildDir(second)) {
			t.Error("the refused rip's build directory is still in staging")
		}
		if got := reservedBytes(t, f.h, second); got != 0 {
			t.Errorf("refused rip's reservation = %d, want 0", got)
		}
		assertStatesMatchEvents(t, f.h)
	})
}

// TestAdmitIncomplete admits the Dylan rip, 20 of its release's 24
// tracks, with the incomplete setting on: 20 track rows, the four
// missing tracks named on the album row, and no row for any of them.
//
// Mutation: admission stores no missing tracks.
func TestAdmitIncomplete(t *testing.T) {
	c := loadMatchedCase(t, "real-noise-dylan-bootleg")
	f := newMatchedFixture(t, c.recordedCase)
	sub := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 900, nil), true)

	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}

	if got := stateOf(t, f.h, sub); got != "admitted" {
		t.Fatalf("state = %q (%s), want admitted", got, eventKinds(t, f.h, sub))
	}
	a := readMatchedAlbum(t, f.h, sub)
	if a.release != dylanRelease {
		t.Errorf("mb_release_id = %q, want %q", a.release, dylanRelease)
	}
	var missing []catalog.MissingTrack
	if !a.missing.Valid {
		t.Fatal("missing_tracks is NULL, want four tracks")
	}
	if err := json.Unmarshal([]byte(a.missing.String), &missing); err != nil {
		t.Fatalf("decode missing_tracks %q: %v", a.missing.String, err)
	}
	wantMissing := []catalog.MissingTrack{
		{Disc: 1, Position: 4, Title: "Man of Constant Sorrow", Length: 190.373},
		{Disc: 1, Position: 10, Title: "House of the Rising Sun", Length: 320.226},
		{Disc: 1, Position: 16, Title: "Hard Times in New York Town", Length: 117.906},
		{Disc: 1, Position: 22, Title: "Rambling Gambling Willie", Length: 219.466},
	}
	if !reflect.DeepEqual(missing, wantMissing) {
		t.Errorf("missing_tracks = %+v, want %+v", missing, wantMissing)
	}
	tracks := readMatchedTracks(t, f.h, sub)
	if len(tracks) != 20 {
		t.Errorf("%d track rows, want 20", len(tracks))
	}
	for _, tr := range tracks {
		for _, m := range wantMissing {
			if tr.title == m.Title || tr.number == m.Position {
				t.Errorf("track row %q at %d stands for missing track %q at %d", tr.title, tr.number, m.Title, m.Position)
			}
		}
		if _, err := os.Stat(filepath.Join(f.rootOf(t, sub), filepath.FromSlash(tr.relPath))); err != nil {
			t.Errorf("track row %s names no file: %v", tr.relPath, err)
		}
	}
	assertStatesMatchEvents(t, f.h)
}

// TestStoredMatchGuards refuses a stored match admission can't trust: a
// release whose id is not the one the submission records, so the
// release index would key on another release, and two files paired with
// one track, which would share a name in the build.
//
// Mutation: readStoredMatch skips the id check.
// Mutation: pairedTracks lets two files share a track.
func TestStoredMatchGuards(t *testing.T) {
	const release = "11111111-1111-4111-8111-111111111111"
	match := func(releaseID, albumID string, pairs string) string {
		return `{"release_id": "` + releaseID + `", "pairs": ` + pairs + `, "release": {"mb_albumid": "` + albumID +
			`", "tracks": [{"title": "One", "track": 1}, {"title": "Two", "track": 2}]}}`
	}
	tests := []struct {
		name, candidate string
		wantErr         bool
	}{
		{"the submission's release", match(release, release, `[{"item": 0, "track": 1}, {"item": 1, "track": 2}]`), false},
		{"another release under the submission's id", match(release, "22222222-2222-4222-8222-222222222222",
			`[{"item": 0, "track": 1}, {"item": 1, "track": 2}]`), true},
		{"a release with no id", match(release, "", `[{"item": 0, "track": 1}, {"item": 1, "track": 2}]`), true},
		{"two files paired with one track", match(release, release, `[{"item": 0, "track": 1}, {"item": 1, "track": 1}]`), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mc, err := readStoredMatch(tt.candidate, release)
			if err == nil {
				_, err = pairedTracks(mc, 2)
			}
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want an error %v", err, tt.wantErr)
			}
		})
	}
}
