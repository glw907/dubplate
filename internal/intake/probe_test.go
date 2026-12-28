package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake/gate"
)

// The release ids the fake MusicBrainz serves.
const (
	strongRelease = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	weakRelease   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

// mbFake is a MusicBrainz WS/2 stand-in on loopback. It serves each
// release in releases by id and answers every search with search, or,
// when status is set, answers everything with status and Retry-After:
// 0. A silent fake answers nothing until the request's context ends.
// It logs each request's path.
type mbFake struct {
	srv      *httptest.Server
	releases map[string]string
	search   []string
	status   int
	silent   bool
	// arrive, when set, holds each request until its count has arrived.
	arrive *barrier

	mu    sync.Mutex
	paths []string
}

// A barrier holds every caller of wait until n callers have arrived, then
// lets every caller through.
type barrier struct {
	mu      sync.Mutex
	n       int
	arrived chan struct{}
}

func newBarrier(n int) *barrier { return &barrier{n: n, arrived: make(chan struct{})} }

func (b *barrier) wait(ctx context.Context) {
	b.mu.Lock()
	b.n--
	if b.n == 0 {
		close(b.arrived)
	}
	b.mu.Unlock()
	select {
	case <-b.arrived:
	case <-ctx.Done():
	}
}

func newMBFake(t *testing.T, fake *mbFake) *mbFake {
	t.Helper()
	fake.srv = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.srv.Close)
	return fake
}

// silentMB is a fake MusicBrainz that never answers.
func silentMB(t *testing.T) *mbFake {
	t.Helper()
	return newMBFake(t, &mbFake{silent: true})
}

func (m *mbFake) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	m.paths = append(m.paths, r.URL.Path)
	m.mu.Unlock()
	if m.arrive != nil {
		m.arrive.wait(r.Context())
	}
	switch {
	case m.silent:
		<-r.Context().Done()
		return
	case m.status != 0:
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(m.status)
		return
	case r.URL.Path == "/ws/2/release":
		ids := make([]string, len(m.search))
		for i, s := range m.search {
			ids[i] = fmt.Sprintf(`{"id": %q}`, s)
		}
		_, _ = fmt.Fprintf(w, `{"releases": [%s]}`, strings.Join(ids, ", "))
		return
	}
	body, ok := m.releases[strings.TrimPrefix(r.URL.Path, "/ws/2/release/")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(body))
}

func (m *mbFake) requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.paths)
}

// client is a client of m paced at 1ms.
func (m *mbFake) client(t *testing.T) *musicbrainz.Client {
	t.Helper()
	return m.pacedClient(t, time.Millisecond)
}

func (m *mbFake) pacedClient(t *testing.T, interval time.Duration) *musicbrainz.Client {
	t.Helper()
	c, err := musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL: m.srv.URL, UserAgent: "dubplate-test/0 ( test )", Now: time.Now, Interval: interval,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

// probeTunables are the production tunables: beets' defaults, quiet,
// with the pinned transliterator.
func probeTunables() matcher.Tunables {
	tun := matcher.DefaultTunables()
	tun.Quiet = true
	tun.Transliterate = testTransliterate
	return tun
}

// releaseJSON is a minimal WS/2 release by artist titled album, one
// track per title on one medium.
func releaseJSON(releaseID, artist, album string, titles ...string) string {
	credit := fmt.Sprintf(`[{"name": %q, "joinphrase": "", "artist": {"id": "artist-1", "name": %q, "sort-name": %q}}]`,
		artist, artist, artist)
	tracks := make([]string, len(titles))
	for i, title := range titles {
		tracks[i] = fmt.Sprintf(`{"id": "track-%d", "position": %d, "number": "%d", "title": %q, "artist-credit": [],
			"recording": {"id": "rec-%d", "title": %q, "video": false, "artist-credit": %s}}`,
			i+1, i+1, i+1, title, i+1, title, credit)
	}
	return fmt.Sprintf(`{"id": %q, "title": %q, "status": "Official", "artist-credit": %s,
		"media": [{"position": 1, "title": "", "track-count": %d, "tracks": [%s]}],
		"release-group": {"id": "rg-1", "title": %q}, "relations": []}`,
		releaseID, album, credit, len(titles), strings.Join(tracks, ", "), album)
}

// probeReleases are the two releases the fake serves: the same two-track
// album under each id.
func probeReleases() map[string]string {
	return map[string]string{
		strongRelease: releaseJSON(strongRelease, "Probe Artist", "Probe Album", "Track One", "Track Two"),
		weakRelease:   releaseJSON(weakRelease, "Probe Artist", "Probe Album", "Track One", "Track Two"),
	}
}

// taggedAlbum is a passing two-track album whose files carry artist and
// album and each track's title and number, plus extra tags on both.
func taggedAlbum(t *testing.T, artist, album string, extra ...[2]string) [][]byte {
	t.Helper()
	var out [][]byte
	for n, title := range []string{"Track One", "Track Two"} {
		spec := cdTrack(uint64(n+1), n+1)
		spec.tags = append(spec.tags, [2]string{"ARTIST", artist}, [2]string{"ALBUM", album}, [2]string{"TITLE", title})
		spec.tags = append(spec.tags, extra...)
		out = append(out, spec.encode(t))
	}
	return out
}

// strongAlbum's tags name the strong release, so its ID lookup alone
// scores strong.
func strongAlbum(t *testing.T) [][]byte {
	return taggedAlbum(t, "Probe Artist", "Probe Album", [2]string{"MUSICBRAINZ_ALBUMID", strongRelease})
}

// weakAlbum's tags name another artist and album, so the release a
// search finds scores far from it.
func weakAlbum(t *testing.T) [][]byte {
	return taggedAlbum(t, "Someone Else", "Another Record")
}

// matchingAlbum checks tracks in as uploader's album, loose or as one
// archive, and returns it in matching.
func (f *intakeFixture) matchingAlbum(t *testing.T, uploader identity.UserID, zip bool, tracks [][]byte) id.ID {
	t.Helper()
	var c createdSubmission
	if zip {
		archive := zipOfMembers(t, zipMember{"01.flac", tracks[0]}, zipMember{"02.flac", tracks[1]})
		c = f.checkingWith(t, uploader, zipped(gate.UnitAlbum, archive), archive)
	} else {
		c = f.checkingWith(t, uploader, albumOf(tracks...), tracks...)
	}
	f.in.check(deadline(t), c.id)
	if got := stateOf(t, f.h, c.id); got != "matching" {
		t.Fatalf("fixture state %q (%s), want matching", got, eventKinds(t, f.h, c.id))
	}
	return c.id
}

// logRecorder keeps every record logged through it.
type logRecorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (l *logRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (l *logRecorder) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r)
	return nil
}
func (l *logRecorder) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *logRecorder) WithGroup(string) slog.Handler      { return l }

// levels are the levels of the records whose message holds substr.
func (l *logRecorder) levels(substr string) []slog.Level {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []slog.Level
	for _, r := range l.records {
		if strings.Contains(r.Message, substr) {
			out = append(out, r.Level)
		}
	}
	return out
}

// probeFixture is an intake fixture whose probe asks fake, at the
// default 1ms pace, with every log record kept.
func probeFixture(t *testing.T, fake *mbFake) (*intakeFixture, *logRecorder) {
	t.Helper()
	f := newIntakeFixture(t)
	f.in.cfg.Probe = Probe{Client: fake.client(t), Tunables: probeTunables(), Deadline: time.Minute}
	rec := &logRecorder{}
	f.in.cfg.Log = slog.New(rec)
	return f, rec
}

// matchColumns are a submission's stored match.
type matchColumns struct {
	releaseID   sql.NullString
	candidate   sql.NullString
	evaluatedAt sql.NullInt64
}

func matchOf(t *testing.T, f *intakeFixture, sub id.ID) matchColumns {
	t.Helper()
	var m matchColumns
	if err := f.h.QueryRow(deadline(t), `SELECT mb_release_id, match_candidate, match_evaluated_at
		FROM submissions WHERE id = ?`, sub).Scan(&m.releaseID, &m.candidate, &m.evaluatedAt); err != nil {
		t.Fatal(err)
	}
	return m
}

// containers runs fn once for a loose album and once for a ZIP album.
func containers(t *testing.T, fn func(t *testing.T, zip bool)) {
	t.Run("loose", func(t *testing.T) { fn(t, false) })
	t.Run("zip", func(t *testing.T) { fn(t, true) })
}

// A strong match with quiet tunables is ActionApply: the album is
// accepted with its release id.
//
// Mutation: the probe maps every outcome to pushed_back.
func TestProbeAcceptsAStrongMatch(t *testing.T) {
	containers(t, func(t *testing.T, zip bool) {
		fake := newMBFake(t, &mbFake{releases: probeReleases()})
		f, _ := probeFixture(t, fake)
		sub := f.matchingAlbum(t, member(t, f.h), zip, strongAlbum(t))

		f.in.probe(deadline(t), sub)

		if got := stateOf(t, f.h, sub); got != "accepted" {
			t.Fatalf("state = %q, want accepted", got)
		}
		if got := eventsOf(t, f.h, sub); !slices.Equal(got, []string{"uploading", "checking", "matching", "accepted"}) {
			t.Errorf("events = %q", got)
		}
		if got := matchOf(t, f, sub).releaseID.String; got != strongRelease {
			t.Errorf("mb_release_id = %q, want %q", got, strongRelease)
		}
		assertStatesMatchEvents(t, f.h)
	})
}

// A second strong match of the same album in the same collection is
// refused by accept as already_in_library.
//
// Mutation: commitProbe moves to accepted without running accept.
func TestProbeAcceptRefusesADuplicate(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases()})
	f, _ := probeFixture(t, fake)
	m := member(t, f.h)
	first := f.matchingAlbum(t, m, false, strongAlbum(t))
	f.in.probe(deadline(t), first)
	second := f.matchingAlbum(t, m, false, strongAlbum(t))

	f.in.probe(deadline(t), second)

	if got := stateOf(t, f.h, second); got != "rejected" {
		t.Fatalf("state = %q, want rejected", got)
	}
	if _, reason := lastEvent(t, f.h, second); reason != "already_in_library" {
		t.Errorf("reason = %q, want already_in_library", reason)
	}
}

// Each outcome stores its columns: a strong match its release id, its
// candidate, and when it ran; a weak match its candidate and when it
// ran, but no release id. The candidate is intake's own snake_case
// shape, and only an accepted one carries its release's credits.
//
// Mutation: commitProbe writes match_candidate NULL.
// Mutation: the probe stores credits for an album it pushes back.
func TestProbeStoresTheCandidate(t *testing.T) {
	tests := []struct {
		name        string
		tracks      func(*testing.T) [][]byte
		search      []string
		releaseID   string
		candidateID string
		zeroAlbum   bool
		keys        []string
	}{
		{name: "strong", tracks: strongAlbum, releaseID: strongRelease, candidateID: strongRelease, zeroAlbum: true,
			keys: []string{"album", "artist", "closest", "credits", "distance", "pairs", "penalties", "release", "release_id"}},
		{name: "weak", tracks: weakAlbum, search: []string{weakRelease}, candidateID: weakRelease,
			keys: []string{"album", "artist", "closest", "distance", "pairs", "penalties", "release_id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newMBFake(t, &mbFake{releases: probeReleases(), search: tt.search})
			f, _ := probeFixture(t, fake)
			sub := f.matchingAlbum(t, member(t, f.h), false, tt.tracks(t))

			f.in.probe(deadline(t), sub)

			got := matchOf(t, f, sub)
			if got.releaseID.Valid != (tt.releaseID != "") || got.releaseID.String != tt.releaseID {
				t.Errorf("mb_release_id = %v, want %q", got.releaseID, tt.releaseID)
			}
			if !got.evaluatedAt.Valid || got.evaluatedAt.Int64 != testNow {
				t.Errorf("match_evaluated_at = %v, want %d", got.evaluatedAt, testNow)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(got.candidate.String), &raw); err != nil {
				t.Fatalf("match_candidate %q: %v", got.candidate.String, err)
			}
			if keys := slices.Sorted(maps.Keys(raw)); !slices.Equal(keys, tt.keys) {
				t.Errorf("match_candidate keys = %q", keys)
			}
			var mc struct {
				ReleaseID string             `json:"release_id"`
				Distance  float64            `json:"distance"`
				Penalties map[string]float64 `json:"penalties"`
				Pairs     []struct{ Item, Track int }
			}
			if err := json.Unmarshal([]byte(got.candidate.String), &mc); err != nil {
				t.Fatal(err)
			}
			if mc.ReleaseID != tt.candidateID {
				t.Errorf("release_id = %q, want %q", mc.ReleaseID, tt.candidateID)
			}
			wantPairs := []struct{ Item, Track int }{{0, 1}, {1, 2}}
			if !slices.Equal(mc.Pairs, wantPairs) {
				t.Errorf("pairs = %v, want %v", mc.Pairs, wantPairs)
			}
			album, ok := mc.Penalties["album"]
			if !ok || (album == 0) != tt.zeroAlbum {
				t.Errorf("penalties[album] = %v, %v; want zero %v", album, ok, tt.zeroAlbum)
			}
			if strong := mc.Distance < 0.04; strong != tt.zeroAlbum {
				t.Errorf("distance = %v, want strong %v", mc.Distance, tt.zeroAlbum)
			}
		})
	}
}

// A weak match is not applied: the album is pushed back.
//
// Mutation: the probe accepts whatever the top candidate is.
func TestProbePushesBackAWeakMatch(t *testing.T) {
	containers(t, func(t *testing.T, zip bool) {
		fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
		f, _ := probeFixture(t, fake)
		sub := f.matchingAlbum(t, member(t, f.h), zip, weakAlbum(t))

		f.in.probe(deadline(t), sub)

		if got := stateOf(t, f.h, sub); got != "pushed_back" {
			t.Fatalf("state = %q, want pushed_back", got)
		}
		if got := matchOf(t, f, sub); got.releaseID.Valid || !got.candidate.Valid {
			t.Errorf("match = %+v, want a candidate and no release id", got)
		}
		assertStatesMatchEvents(t, f.h)
	})
}

// A search that finds nothing pushes the album back with no candidate.
//
// Mutation: an empty proposal reads as an outage.
func TestProbePushesBackNoCandidates(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases()})
	f, _ := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, weakAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "pushed_back" {
		t.Fatalf("state = %q, want pushed_back", got)
	}
	got := matchOf(t, f, sub)
	if got.releaseID.Valid || got.candidate.Valid || !got.evaluatedAt.Valid {
		t.Errorf("match = %+v, want only match_evaluated_at", got)
	}
}

// MusicBrainz answering 503 to every attempt is match_unavailable,
// logged at warn, with nothing stored, after the client spent every
// retry at the fake.
//
// Mutation: ErrUnavailable is logged at error.
func TestProbeOutageIsMatchUnavailable(t *testing.T) {
	fake := newMBFake(t, &mbFake{status: http.StatusServiceUnavailable})
	f, rec := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "match_unavailable" {
		t.Fatalf("state = %q, want match_unavailable", got)
	}
	if paths := fake.requests(); len(paths) != 7 {
		t.Errorf("the fake logged %d attempts %q, want the client's 7", len(paths), paths)
	}
	if got := rec.levels("MusicBrainz did not answer"); !slices.Equal(got, []slog.Level{slog.LevelWarn}) {
		t.Errorf("log levels = %v, want one warn", got)
	}
	if got := matchOf(t, f, sub); got.releaseID.Valid || got.candidate.Valid || got.evaluatedAt.Valid {
		t.Errorf("match = %+v, want nothing stored", got)
	}
}

// Any other failure is match_unavailable too, logged at error: an
// answer the client does not expect, and tunables the matcher refuses,
// as a missing transliteration table leaves them.
//
// Mutation: a non-outage error is logged at warn.
func TestProbeErrorIsMatchUnavailable(t *testing.T) {
	t.Run("an unexpected status", func(t *testing.T) {
		fake := newMBFake(t, &mbFake{status: http.StatusBadRequest})
		f, rec := probeFixture(t, fake)
		sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

		f.in.probe(deadline(t), sub)

		if got := stateOf(t, f.h, sub); got != "match_unavailable" {
			t.Fatalf("state = %q, want match_unavailable", got)
		}
		if got := rec.levels("a match failed"); !slices.Equal(got, []slog.Level{slog.LevelError}) {
			t.Errorf("log levels = %v, want one error", got)
		}
	})
	t.Run("no table", func(t *testing.T) {
		fake := newMBFake(t, &mbFake{releases: probeReleases()})
		f, rec := probeFixture(t, fake)
		f.in.cfg.Probe.Unavailable = fmt.Errorf("load the transliteration table: no such file")
		sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

		f.in.probe(deadline(t), sub)

		if got := stateOf(t, f.h, sub); got != "match_unavailable" {
			t.Fatalf("state = %q, want match_unavailable", got)
		}
		if got := rec.levels("no album can be matched"); !slices.Equal(got, []slog.Level{slog.LevelError}) {
			t.Errorf("log levels = %v, want one error", got)
		}
		if paths := fake.requests(); len(paths) != 0 {
			t.Errorf("the fake logged %q, want no request", paths)
		}
	})
}

// The probe projects every tag the matcher reads into its field, and
// each file's length from the gate's row: 4 frames of 1024 samples at
// 44.1 kHz. An untagged field stays zero, and no file names a data
// source.
//
// Mutations: the length query yields 0; Label reads CatalogNum's tag.
func TestProbeProjectsEveryField(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases()})
	f, _ := probeFixture(t, fake)
	tracks := taggedAlbum(t, "Probe Artist", "Probe Album",
		[2]string{"ALBUMARTIST", "Probe Album Artist"}, [2]string{"DATE", "1979"}, [2]string{"DISCTOTAL", "1"},
		[2]string{"MUSICBRAINZ_ALBUMID", strongRelease}, [2]string{"LABEL", "Harbour"},
		[2]string{"BARCODE", "0123456789012"}, [2]string{"CATALOGNUMBER", "HB-001"},
		[2]string{"RELEASECOUNTRY", "GB"}, [2]string{"MEDIA", "CD"},
		[2]string{"MUSICBRAINZ_ALBUMCOMMENT", "first press"}, [2]string{"MUSICBRAINZ_TRACKID", "rec-x"},
		[2]string{"DISCNUMBER", "1"}, [2]string{"COMPILATION", "1"})
	sub := f.matchingAlbum(t, member(t, f.h), false, tracks)

	items, err := f.in.probeItems(deadline(t), sub, stateMatching, testLimits())
	if err != nil {
		t.Fatalf("probeItems: %v", err)
	}
	want := matcher.ItemFields{
		Artist: "Probe Artist", Album: "Probe Album", AlbumArtist: "Probe Album Artist", Year: 1979, DiscTotal: 1,
		MBAlbumID: strongRelease, Label: "Harbour", Barcode: "0123456789012", CatalogNum: "HB-001", Country: "GB",
		Media: "CD", AlbumDisambig: "first press", Length: 4096.0 / 44100.0, Title: "Track One", Track: 1,
		MBTrackID: "rec-x", Disc: 1, Comp: true,
	}
	if len(items) != 2 {
		t.Fatalf("%d items, want 2", len(items))
	}
	if items[0] != want {
		t.Errorf("item 0 = %+v\nwant     %+v", items[0], want)
	}
	if items[1].Title != "Track Two" || items[1].Track != 2 {
		t.Errorf("item 1 = %q #%d, want Track Two #2, in rel_path order", items[1].Title, items[1].Track)
	}
}

// An album id in the tags that is no release id costs no lookup and
// stops nothing: the search runs, as beets' album_for_id returns None
// and tag_album searches on.
//
// Mutation: release returns its malformed-id error unwrapped, so the
// probe stops before the search and answers match_unavailable.
func TestProbeSearchesPastAMalformedAlbumID(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
	f, _ := probeFixture(t, fake)
	tracks := taggedAlbum(t, "Someone Else", "Another Record", [2]string{"MUSICBRAINZ_ALBUMID", "not-a-release-id"})
	sub := f.matchingAlbum(t, member(t, f.h), false, tracks)

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "pushed_back" {
		t.Fatalf("state = %q, want pushed_back", got)
	}
	want := []string{"/ws/2/release", "/ws/2/release/" + weakRelease}
	if got := fake.requests(); !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

// A panic inside a probe, on a member's tags or MusicBrainz's answer,
// is the server's fault: the album answers match_unavailable, logged at
// error with the stack, and the process goes on.
//
// Mutation: match runs without its recover, so the panic ends the test
// binary.
func TestProbeContainsAPanic(t *testing.T) {
	fake := newMBFake(t, &mbFake{releases: probeReleases()})
	f, rec := probeFixture(t, fake)
	f.in.cfg.Probe.Tunables.Transliterate = func(rune) (string, bool) { panic("transliterate") }
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "match_unavailable" {
		t.Fatalf("state = %q, want match_unavailable", got)
	}
	if got := rec.levels("a probe panicked"); !slices.Equal(got, []slog.Level{slog.LevelError}) {
		t.Errorf("log levels = %v, want one error", got)
	}
}

// A probe past its deadline is match_unavailable, logged at warn.
//
// Mutation: the probe runs under the worker's context, so it waits on
// the silent fake until the test's deadline.
func TestProbeDeadlineIsMatchUnavailable(t *testing.T) {
	fake := newMBFake(t, &mbFake{silent: true})
	f, rec := probeFixture(t, fake)
	f.in.cfg.Probe.Deadline = 50 * time.Millisecond
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	f.in.probe(deadline(t), sub)

	if got := stateOf(t, f.h, sub); got != "match_unavailable" {
		t.Fatalf("state = %q, want match_unavailable", got)
	}
	if got := rec.levels("MusicBrainz did not answer"); !slices.Equal(got, []slog.Level{slog.LevelWarn}) {
		t.Errorf("log levels = %v, want one warn", got)
	}
}

// The worker's context ending mid-probe commits nothing: the album stays
// matching for the next start, and nothing is logged as failed.
//
// Mutation: the probe ignores the cancellation and commits
// match_unavailable.
func TestProbeShutdownCommitsNothing(t *testing.T) {
	fake := newMBFake(t, &mbFake{silent: true})
	f, rec := probeFixture(t, fake)
	sub := f.matchingAlbum(t, member(t, f.h), false, strongAlbum(t))

	ctx, cancel := context.WithCancel(deadline(t))
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.in.probe(ctx, sub)
	}()
	waitFor(t, func() bool { return len(fake.requests()) > 0 })
	cancel()
	<-done

	if got := stateOf(t, f.h, sub); got != "matching" {
		t.Fatalf("state = %q, want matching", got)
	}
	if got := eventsOf(t, f.h, sub); !slices.Equal(got, []string{"uploading", "checking", "matching"}) {
		t.Errorf("events = %q", got)
	}
	if got := matchOf(t, f, sub); got.releaseID.Valid || got.candidate.Valid || got.evaluatedAt.Valid {
		t.Errorf("match = %+v, want nothing stored", got)
	}
	if got := rec.levels("intake:"); len(got) != 0 {
		t.Errorf("logged %v, want nothing", got)
	}
}

// sendLog is a transport that records when the client hands it each
// request, then sends it through next.
type sendLog struct {
	next http.RoundTripper

	mu    sync.Mutex
	sends []time.Time
}

func (s *sendLog) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.sends = append(s.sends, time.Now())
	s.mu.Unlock()
	return s.next.RoundTrip(r)
}

// logSends wraps [http.DefaultTransport], which a MusicBrainz client
// sends through, in a sendLog until t ends. No test in this package
// runs in parallel, which makes the swap safe.
func logSends(t *testing.T) *sendLog {
	t.Helper()
	orig := http.DefaultTransport
	log := &sendLog{next: orig}
	http.DefaultTransport = log
	t.Cleanup(func() { http.DefaultTransport = orig })
	return log
}

// Workers probing at once share the client's one pace: no two requests
// reach the transport less than the interval apart.
//
// Mutation: each probe builds its own client from the same config, so
// two workers' requests overlap.
func TestProbesShareOnePace(t *testing.T) {
	const interval = 50 * time.Millisecond
	sends := logSends(t)
	fake := newMBFake(t, &mbFake{releases: probeReleases(), search: []string{weakRelease}})
	f, _ := probeFixture(t, fake)
	f.in.cfg.Probe.Client = fake.pacedClient(t, interval)
	f.in.cfg.Settings.checkWorkers = 3
	m := member(t, f.h)
	var subs []id.ID
	for _, zip := range []bool{false, true, false} {
		subs = append(subs, f.matchingAlbum(t, m, zip, weakAlbum(t)))
	}

	if err := f.in.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, sub := range subs {
		if got := f.await(t, sub, "matching"); got != "pushed_back" {
			t.Errorf("state = %q, want pushed_back", got)
		}
	}

	paths := fake.requests()
	sends.mu.Lock()
	at := slices.Clone(sends.sends)
	sends.mu.Unlock()
	if len(at) != 6 || len(paths) != 6 {
		t.Fatalf("%d sends, and the fake logged %q; want a search and a lookup for each of 3 albums", len(at), paths)
	}
	slices.SortFunc(at, func(a, b time.Time) int { return a.Compare(b) })
	for i := 1; i < len(at); i++ {
		if gap := at[i].Sub(at[i-1]); gap < interval {
			t.Errorf("requests %d and %d were sent %v apart, under the %v interval", i-1, i, gap, interval)
		}
	}
}
