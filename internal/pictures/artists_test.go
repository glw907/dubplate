package pictures

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The artists of the fixtures: Portishead, as research's artist body
// names it, a second credited artist, and two that only an upload that
// never reached accepted credits, and one MusicBrainz refuses with a 403.
const (
	portishead = "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11"
	beth       = "5e3dd4a5-4b8e-4c50-9d2e-6d1e7d0d6a11"
	cancelled  = "0f1e2d3c-4b5a-4968-8778-695a4b3c2d1e"
	rejected   = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
	forbidden  = "9e8d7c6b-5a49-4382-b1a0-f9e8d7c6b5a4"
)

// trackArtist is the literal id of the compilation's nth track artist.
func trackArtist(n int) string { return fmt.Sprintf("c0c0c0c0-0000-4000-8000-0000000000%02d", n) }

// mustID parses a literal id.
func mustID(t *testing.T, s string) id.ID {
	t.Helper()
	v, err := id.Parse(s)
	if err != nil {
		t.Fatalf("id.Parse(%q): %v", s, err)
	}
	return v
}

// The literal ids of the carrier fixture's members and submissions.
const (
	memberA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	memberB = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"

	// subB sorts before subA and is seeded first, so only the accepted
	// events can put subA ahead of it.
	subB       = "10000000000000000000000000000001"
	subA       = "20000000000000000000000000000002"
	subCancel  = "30000000000000000000000000000003"
	subReject  = "40000000000000000000000000000004"
	subComp    = "50000000000000000000000000000005"
	subUnlistA = "60000000000000000000000000000006"
	subUnlistB = "70000000000000000000000000000007"
)

// artistFixture is a store with two members, a collection, and a fake
// MusicBrainz the fill's client reaches over loopback.
type artistFixture struct {
	s          *Store
	h          *store.Handle
	collection id.ID
	mb         *musicbrainz.Client
	srv        *mbServer
}

func newArtistFixture(t *testing.T) *artistFixture {
	t.Helper()
	s, h, _ := openTestPictures(t)
	f := &artistFixture{s: s, h: h, collection: id.New(), srv: newMBServer(t)}
	for i, m := range []string{memberA, memberB} {
		exec(t, h, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
			VALUES (?, ?, 'Member', ?, 0, ?, ?)`, mustID(t, m), m+"@example.invalid", m, i, i)
	}
	exec(t, h, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (?, 'Library', ?, ?, 'group', 'server')`, f.collection, []byte("library"), mustID(t, memberA))
	mb, err := musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL:   f.srv.URL,
		UserAgent: "dubplate-test/0 ( test )",
		Now:       time.Now,
		Interval:  time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	f.mb = mb
	return f
}

// submission seeds one submission as intake leaves it. at is the
// instant of its one event, kind st. credits are the matched release's
// artists as match_candidate stores them, and a nil credits leaves the
// release and the candidate unset. entered is the submission's entered
// artist, and tracks each audio file's.
type submission struct {
	id, member string
	unit       string
	st         string
	at         int64
	credits    [][2]string
	entered    string
	tracks     []string
}

// candidateJSON is the match_candidate intake stores for release.
func candidateJSON(t *testing.T, release any, credits [][2]string) string {
	t.Helper()
	artists := make([]map[string]string, len(credits))
	for i, c := range credits {
		artists[i] = map[string]string{"id": c[0], "name": c[1]}
	}
	b, err := json.Marshal(map[string]any{"release_id": release, "artist": "A", "album": "B",
		"credits": map[string]any{"barcode": "", "artists": artists, "discogs_ids": []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *artistFixture) seed(t *testing.T, s submission) {
	t.Helper()
	var release, candidate, entered any
	if s.credits != nil {
		release = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"
		candidate = candidateJSON(t, release, s.credits)
	}
	if s.entered != "" {
		entered = s.entered
	}
	sub := mustID(t, s.id)
	exec(t, f.h, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
		declared_bytes, reserved_bytes, mb_release_id, match_candidate, entered_artist, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'files', ?, 'own_recording', 1, 1, ?, ?, ?, 1, 1)`,
		sub, mustID(t, s.member), f.collection, s.unit, s.st, release, candidate, entered)
	exec(t, f.h, `INSERT INTO submission_events (id, submission_id, seq, at, kind) VALUES (?, ?, 1, ?, ?)`,
		id.New(), sub, s.at, s.st)
	for i, name := range s.tracks {
		exec(t, f.h, `INSERT INTO submission_files (id, submission_id, rel_path, size, role, entered_artist)
			VALUES (?, ?, ?, 1, 'audio', ?)`, id.New(), sub, fmt.Appendf(nil, "%02d.flac", i+1), name)
	}
}

// artistRow is one artist_photos row as a test reads it: the artist,
// by MusicBrainz id or "name:" and the entered name, and its first carrier.
type artistRow struct {
	artist, submission, user string
}

func (f *artistFixture) rows(t *testing.T) []artistRow {
	t.Helper()
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (artistRow, error) {
		var r artistRow
		var mbid sql.NullString
		var name string
		var sub, user []byte
		if err := rows.Scan(&mbid, &name, &sub, &user); err != nil {
			return r, err
		}
		r.artist = "name:" + name
		if mbid.Valid {
			r.artist = mbid.String
		}
		r.submission, r.user = fmt.Sprintf("%x", sub), fmt.Sprintf("%x", user)
		return r, nil
	}, `SELECT mb_artist_id, name, submission_id, user_id FROM artist_photos`)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got, func(a, b artistRow) int {
		return strings.Compare(a.artist+a.submission, b.artist+b.submission)
	})
	return got
}

// carriers is each submission's carried artists, sorted, each by its
// key: the MusicBrainz id, or the entered name and the hex of the
// submission whose row it is.
func (f *artistFixture) carriers(t *testing.T) map[string][]string {
	t.Helper()
	type pair struct{ sub, key string }
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (pair, error) {
		var p pair
		var sub []byte
		err := rows.Scan(&sub, &p.key)
		p.sub = fmt.Sprintf("%x", sub)
		return p, err
	}, `SELECT c.submission_id, coalesce(a.mb_artist_id, 'name:' || a.name || '@' || lower(hex(a.submission_id)))
		FROM artist_carriers c
		JOIN artist_photos a ON a.id = c.artist_photo_id`)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string][]string{}
	for _, p := range got {
		m[p.sub] = append(m[p.sub], p.key)
	}
	for k := range m {
		slices.Sort(m[k])
	}
	return m
}

// mbServer is a fake MusicBrainz: Portishead answers research's artist
// body, forbidden a 403, any other artist a 404, and every request 503 while down is
// set. It records each artist path it answers.
type mbServer struct {
	*httptest.Server
	mu    sync.Mutex
	down  bool
	paths []string
}

func newMBServer(t *testing.T) *mbServer {
	t.Helper()
	m := &mbServer{}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.paths = append(m.paths, r.URL.Path)
		down := m.down
		m.mu.Unlock()
		switch {
		case down:
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path == "/ws/2/artist/"+forbidden:
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/ws/2/artist/"+portishead:
			w.Write([]byte(`{"id":"` + portishead + `","name":"Portishead","relations":[` + //nolint:errcheck // best-effort write to a test stub
				`{"type":"discogs","target-type":"url","url":{"resource":"https://www.discogs.com/artist/2774"}},` +
				`{"type":"free streaming","target-type":"url","url":{"resource":"https://www.deezer.com/artist/1069"}},` +
				`{"type":"wikidata","target-type":"url","url":{"resource":"https://www.wikidata.org/wiki/Q191352"}}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *mbServer) setDown(down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.down = down
}

func (m *mbServer) requested() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.paths)
}

var discardLog = slog.New(slog.DiscardHandler)

// Each artist row names the first accepted upload to carry it and that
// upload's member (record 0066), whatever order the uploads were
// created in; an upload that never reached accepted writes nothing; a
// compilation writes a row for each track artist and none for Various
// Artists; and two members who enter one artist name on unlisted
// uploads each get their own row.
//
// Mutation: AcceptedSubmissions orders by id rather than by the
// accepted event, so subB carries Portishead first.
// Mutation: AcceptedSubmissions reads every state, so the cancelled and
// rejected uploads write rows.
// Mutation: the fill keeps Various Artists.
// Mutation: an unlisted artist is keyed by its name alone, so subUnlistB
// shares subUnlistA's row.
func TestFirstCarrierIsRecorded(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subB, member: memberB, unit: "album", st: "accepted", at: 200,
		credits: [][2]string{{portishead, "Portishead"}, {beth, "Beth Gibbons"}}})
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{portishead, "Portishead"}}})
	f.seed(t, submission{id: subCancel, member: memberB, unit: "album", st: "cancelled", at: 50,
		credits: [][2]string{{cancelled, "Never Here"}}})
	f.seed(t, submission{id: subReject, member: memberA, unit: "album", st: "rejected", at: 60,
		credits: [][2]string{{rejected, "Never There"}}})
	comp := [][2]string{{"89ad4ac3-39f7-470e-963a-56509c546377", "Various Artists"}}
	for n := 1; n <= 14; n++ {
		comp = append(comp, [2]string{trackArtist(n), fmt.Sprintf("Track Artist %d", n)})
	}
	f.seed(t, submission{id: subComp, member: memberA, unit: "album", st: "accepted", at: 300, credits: comp})
	f.seed(t, submission{id: subUnlistA, member: memberA, unit: "album", st: "accepted", at: 400,
		entered: "Ghost Choir", tracks: []string{"Ghost Choir", " Ghost Choir "}})
	f.seed(t, submission{id: subUnlistB, member: memberB, unit: "track", st: "accepted", at: 500,
		tracks: []string{"Ghost Choir", "Other Voice", ""}})

	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists: %v", err)
	}

	want := []artistRow{
		{artist: "5e3dd4a5-4b8e-4c50-9d2e-6d1e7d0d6a11", submission: subB, user: memberB},
		{artist: "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", submission: subA, user: memberA},
	}
	for n := 1; n <= 14; n++ {
		want = append(want, artistRow{artist: trackArtist(n), submission: subComp, user: memberA})
	}
	want = append(want,
		artistRow{artist: "name:Ghost Choir", submission: subUnlistA, user: memberA},
		artistRow{artist: "name:Ghost Choir", submission: subUnlistB, user: memberB},
		artistRow{artist: "name:Other Voice", submission: subUnlistB, user: memberB},
	)
	slices.SortFunc(want, func(a, b artistRow) int { return strings.Compare(a.artist+a.submission, b.artist+b.submission) })
	if got := f.rows(t); !slices.Equal(got, want) {
		t.Errorf("artist rows =\n%v\nwant\n%v", got, want)
	}

	carried := f.carriers(t)
	if got, want := carried[subB], []string{beth, portishead}; !slices.Equal(got, want) {
		t.Errorf("subB carries %q, want %q", got, want)
	}
	if got, want := carried[subA], []string{portishead}; !slices.Equal(got, want) {
		t.Errorf("subA carries %q, want %q", got, want)
	}
	if got, want := carried[subUnlistA], []string{"name:Ghost Choir@" + subUnlistA}; !slices.Equal(got, want) {
		t.Errorf("subUnlistA carries %q, want %q", got, want)
	}
	if got, want := carried[subUnlistB], []string{"name:Ghost Choir@" + subUnlistB, "name:Other Voice@" + subUnlistB}; !slices.Equal(got, want) {
		t.Errorf("subUnlistB carries %q, want %q: an unlisted upload carries only its own rows", got, want)
	}
	if got := len(carried[subComp]); got != 14 {
		t.Errorf("the compilation carries %d artists, want 14", got)
	}
	for _, sub := range []string{subCancel, subReject} {
		if got := carried[sub]; got != nil {
			t.Errorf("%s, never accepted, carries %q, want nothing", sub, got)
		}
	}

	// A second round finds every accepted upload carried and writes no
	// row twice.
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("second fillArtists: %v", err)
	}
	if got := f.rows(t); !slices.Equal(got, want) {
		t.Errorf("artist rows after a second round =\n%v\nwant\n%v", got, want)
	}
}

// storedLinks is each MusicBrainz artist's links column, "" while NULL.
func (f *artistFixture) storedLinks(t *testing.T) map[string]string {
	t.Helper()
	type row struct{ mbid, links string }
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (row, error) {
		var r row
		var links sql.NullString
		err := rows.Scan(&r.mbid, &links)
		r.links = links.String
		return r, err
	}, `SELECT mb_artist_id, links FROM artist_photos WHERE mb_artist_id IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, r := range got {
		m[r.mbid] = r.links
	}
	return m
}

// A MusicBrainz outage holds the links queue where it stands: the rows
// are written, no artist's links are, and the queue's first artist is
// the only one asked for. Once MusicBrainz answers, the queue moves in
// order, and an artist MusicBrainz doesn't know is stored with no links.
//
// Mutation: fillLinks stores empty links on ErrUnavailable, as on a
// 404, so the outage moves the queue.
// Mutation: fillLinks goes on to the next artist after an outage.
func TestFillHoldsOnAnOutage(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{portishead, "Portishead"}, {beth, "Beth Gibbons"}}})
	f.srv.setDown(true)

	err := f.s.fillArtists(t.Context(), f.mb, discardLog)
	if !errors.Is(err, musicbrainz.ErrUnavailable) {
		t.Fatalf("fillArtists in an outage = %v, want ErrUnavailable", err)
	}
	if got, want := f.storedLinks(t), map[string]string{portishead: "", beth: ""}; !maps.Equal(got, want) {
		t.Errorf("links in an outage = %q, want none stored", got)
	}
	for _, p := range f.srv.requested() {
		if p != "/ws/2/artist/"+portishead {
			t.Errorf("an outage asked for %s, want only the queue's first artist", p)
		}
	}

	f.srv.setDown(false)
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists after the outage: %v", err)
	}
	want := map[string]string{
		portishead: `[{"type":"discogs","url":"https://www.discogs.com/artist/2774"},` +
			`{"type":"free streaming","url":"https://www.deezer.com/artist/1069"},` +
			`{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`,
		beth: `[]`,
	}
	if got := f.storedLinks(t); !maps.Equal(got, want) {
		t.Errorf("links after the outage =\n%q\nwant\n%q", got, want)
	}
	paths := f.srv.requested()
	if got := paths[len(paths)-2:]; !slices.Equal(got, []string{"/ws/2/artist/" + portishead, "/ws/2/artist/" + beth}) {
		t.Errorf("the queue's last two lookups = %q, want Portishead then Beth Gibbons", got)
	}
}

// A cancelled context ends a round with its error and stores nothing.
func TestFillArtistsStopsWithItsContext(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{portishead, "Portishead"}}})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.s.fillArtists(ctx, f.mb, discardLog); !errors.Is(err, context.Canceled) {
		t.Fatalf("fillArtists = %v, want context.Canceled", err)
	}
}

// A links lookup MusicBrainz never answers holds only the links queue:
// an album accepted while it waits still gets its cover row at the
// next tick.
//
// Mutation: RunFill runs fillArtists in the cover fill's loop, so the
// held lookup holds the second album's cover.
func TestCoversDoNotWaitForLinks(t *testing.T) {
	f := newFillFixture(t)
	arrived := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	mb, err := musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL:   srv.URL,
		UserAgent: "dubplate-test/0 ( test )",
		Now:       time.Now,
		Interval:  time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	const release = "76df3287-6cda-33eb-8e9a-044b5e15ffdd"
	first, second := id.ID{0x01}, id.ID{0x02}
	f.album(t, first, f.a, "accepted", release, 10, file{rel: "cover.jpg", role: "extra", data: solid(t, 600, 600, red)})
	exec(t, f.h, `UPDATE submissions SET match_candidate = ? WHERE id = ?`,
		`{"release_id":"`+release+`","credits":{"barcode":"","artists":[{"id":"`+portishead+`","name":"Portishead"}],"discogs_ids":[]}}`,
		first)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.s.RunFill(ctx, f.staging, mb, discardLog)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	select {
	case <-arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("the fill never looked up Portishead's links")
	}

	f.album(t, second, f.b, "accepted", "", 20, file{rel: "cover.jpg", role: "extra", data: solid(t, 600, 600, blue)})
	deadline := time.Now().Add(3 * fillInterval)
	for {
		rows := f.covers(t)
		if len(rows) == 2 {
			if got := id.ID(rows[1].submission); got != second {
				t.Errorf("second cover row's submission = %s, want %s", got, second)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("cover rows while a links lookup waits = %d, want 2: the second album's cover waited", len(rows))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A lookup that fails for one artist, short of an outage, leaves that
// artist queued and holds none of the artists behind it. The row waits
// out a backoff that doubles with each failure before it is tried
// again, and it is never given up. Only a 404 stores an artist with no
// links. The store's clock is fixed at 1_700_000_000_000_000 µs.
//
// Mutation: fillLinks stores empty links on any error but an outage,
// so the 403 empties forbidden's links for good.
// Mutation: fillLinks returns on any error, so the 403 holds Portishead
// and Beth Gibbons behind it.
// Mutation: the queue ignores links_retry_at, so the second round asks
// for forbidden again at once.
// Mutation: the backoff does not double, so the second failure's retry
// is 5s after the clock rather than 10s.
func TestFillKeepsAFailedLookupQueued(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{forbidden, "Refused"}, {portishead, "Portishead"}, {beth, "Beth Gibbons"}}})
	asked := func() int {
		var n int
		for _, p := range f.srv.requested() {
			if p == "/ws/2/artist/"+forbidden {
				n++
			}
		}
		return n
	}
	retry := func() (tries int, at int64) {
		t.Helper()
		type row struct {
			tries int
			at    sql.NullInt64
		}
		got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (row, error) {
			var r row
			return r, rows.Scan(&r.tries, &r.at)
		}, `SELECT links_tries, links_retry_at FROM artist_photos WHERE mb_artist_id = ?`, forbidden)
		if err != nil || len(got) != 1 {
			t.Fatalf("read forbidden's retry: %v, %d rows", err, len(got))
		}
		return got[0].tries, got[0].at.Int64
	}

	for round := range 2 {
		if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
			t.Fatalf("fillArtists round %d: %v", round, err)
		}
	}
	want := map[string]string{
		forbidden: "",
		portishead: `[{"type":"discogs","url":"https://www.discogs.com/artist/2774"},` +
			`{"type":"free streaming","url":"https://www.deezer.com/artist/1069"},` +
			`{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`,
		beth: `[]`,
	}
	if got := f.storedLinks(t); !maps.Equal(got, want) {
		t.Errorf("links =\n%q\nwant\n%q", got, want)
	}
	if n := asked(); n != 1 {
		t.Errorf("forbidden was looked up %d times in two rounds inside its backoff, want 1", n)
	}
	if tries, at := retry(); tries != 1 || at != 1_700_000_005_000_000 {
		t.Errorf("after one failure, tries %d retry at %d, want 1 and 1_700_000_005_000_000", tries, at)
	}

	exec(t, f.h, `UPDATE artist_photos SET links_retry_at = 0 WHERE mb_artist_id = ?`, forbidden)
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists once the backoff passed: %v", err)
	}
	if n := asked(); n != 2 {
		t.Errorf("forbidden was looked up %d times, want 2: once its backoff passed, it is tried again", n)
	}
	if tries, at := retry(); tries != 2 || at != 1_700_000_010_000_000 {
		t.Errorf("after two failures, tries %d retry at %d, want 2 and 1_700_000_010_000_000", tries, at)
	}
	if got := f.storedLinks(t)[forbidden]; got != "" {
		t.Errorf("forbidden's links = %q, want none stored", got)
	}
}

// The links backoff doubles from fillInterval and stops at an hour.
//
// Mutation: linksBackoff has no ceiling, so the twentieth failure waits
// past a month.
func TestLinksBackoff(t *testing.T) {
	tests := []struct {
		tries int
		want  time.Duration
	}{
		{0, 5 * time.Second},
		{1, 10 * time.Second},
		{9, 2560 * time.Second},
		{10, time.Hour},
		{20, time.Hour},
		{70, time.Hour},
	}
	for _, tt := range tests {
		if got := linksBackoff(tt.tries); got != tt.want {
			t.Errorf("linksBackoff(%d) = %v, want %v", tt.tries, got, tt.want)
		}
	}
}

// A submission whose rows fail to write holds the submissions after
// it, so a later upload of the same artist can't take the first
// carrier's place; the next round writes both in accepted order. A row
// written before the failure still gets its links.
//
// Mutation: fillArtists logs a failed write and goes on, so subB
// becomes Portishead's first carrier.
// Mutation: fillArtists returns on a failed write before the links
// lookups, so Beth Gibbons gets none.
func TestFillHoldsTheRoundOnAFailedWrite(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subComp, member: memberB, unit: "album", st: "accepted", at: 50,
		credits: [][2]string{{beth, "Beth Gibbons"}}})
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{portishead, "Portishead"}}})
	f.seed(t, submission{id: subB, member: memberB, unit: "album", st: "accepted", at: 200,
		credits: [][2]string{{portishead, "Portishead"}}})
	// A trigger takes no bound parameters, so subA is a blob literal.
	exec(t, f.h, `CREATE TRIGGER hold_a BEFORE INSERT ON artist_photos
		WHEN NEW.submission_id = X'`+subA+`' BEGIN SELECT RAISE(ABORT, 'held'); END`)

	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err == nil {
		t.Fatal("fillArtists with subA's write refused = nil, want its error")
	}
	held := []artistRow{{artist: "5e3dd4a5-4b8e-4c50-9d2e-6d1e7d0d6a11", submission: subComp, user: memberB}}
	if got := f.rows(t); !slices.Equal(got, held) {
		t.Errorf("rows after a refused write = %v, want only the earlier upload's %v", got, held)
	}
	if got := f.storedLinks(t)[beth]; got != "[]" {
		t.Errorf("Beth Gibbons' links after a refused write = %q, want [] from her lookup", got)
	}

	exec(t, f.h, `DROP TRIGGER hold_a`)
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists once the write succeeds: %v", err)
	}
	want := []artistRow{
		{artist: "5e3dd4a5-4b8e-4c50-9d2e-6d1e7d0d6a11", submission: subComp, user: memberB},
		{artist: "8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11", submission: subA, user: memberA},
	}
	if got := f.rows(t); !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// One round looks up at most maxLookupsARound artists, so a long queue
// never holds the next round's rows for long.
//
// Mutation: fillLinks walks the whole queue in one round.
func TestFillCapsLookupsARound(t *testing.T) {
	f := newArtistFixture(t)
	var credits [][2]string
	for n := 1; n <= 14; n++ {
		credits = append(credits, [2]string{trackArtist(n), fmt.Sprintf("Track Artist %d", n)})
	}
	f.seed(t, submission{id: subComp, member: memberA, unit: "album", st: "accepted", at: 300, credits: credits})
	stored := func() int {
		var n int
		for _, l := range f.storedLinks(t) {
			if l != "" {
				n++
			}
		}
		return n
	}

	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists: %v", err)
	}
	if n := stored(); n != 12 {
		t.Errorf("artists with links after one round = %d, want 12", n)
	}
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists: %v", err)
	}
	if n := stored(); n != 14 {
		t.Errorf("artists with links after two rounds = %d, want 14", n)
	}
}

// changeRelease records a change of the release of sub's album, asked for
// at at and now in state, to one that credits credits. The album's row is
// written with its first change.
func (f *artistFixture) changeRelease(t *testing.T, sub, state string, at int64, credits [][2]string) {
	t.Helper()
	s := mustID(t, sub)
	exec(t, f.h, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
		title_sort_key, artist_sort_key, disc_total, admitted_at)
		SELECT ?, collection_id, id, 'album', user_id, source, ?, ?, 'Album', 'Artist', 'album', 'artist', 1, 1
		FROM submissions WHERE id = ? AND NOT EXISTS (SELECT 1 FROM albums WHERE submission_id = ?)`,
		id.New(), slices.Concat(s[:], s[:]), []byte(sub), s, s)
	exec(t, f.h, `INSERT INTO album_repairs (id, album_id, kind, release_candidate, state, requested_at, at)
		SELECT ?, id, 'release', ?, ?, ?, ? FROM albums WHERE submission_id = ?`,
		id.New(), candidateJSON(t, "aaaaaaaa-0000-4000-8000-000000000001", credits), state, at, at, s)
}

// fill runs one round of the artist fill.
func (f *artistFixture) fill(t *testing.T) {
	t.Helper()
	if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
		t.Fatalf("fillArtists: %v", err)
	}
}

// givePhoto stores img and makes it the photo of each artist row that has
// none, and returns the file's path.
func (f *artistFixture) givePhoto(t *testing.T, img []byte) string {
	t.Helper()
	n, err := normalize(t.Context(), img)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.writeFile(n); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), writeWait)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		pic, err := f.s.insertPicture(ctx, tx, n)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE artist_photos SET state = 'found', source = 'upload', picture_id = ? WHERE picture_id IS NULL`, pic)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return f.s.path(hex.EncodeToString(n.hash[:]))
}

// photoless counts the artist rows with no photo.
func (f *artistFixture) photoless(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.h.QueryRow(t.Context(), `SELECT count(*) FROM artist_photos WHERE picture_id IS NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// An upload's artists follow a finished change of its album's release.
// Fixture state: five filled uploads whose artists all have a photo.
// subA's new release keeps Beth Gibbons, drops Portishead, and credits a
// new artist. subUnlistA, with a typed-in artist, is given a release.
// subComp's new release credits Various Artists alone, subUnlistB's
// credits nobody, and subB's change is still waiting.
//
// Mutation: a new release that credits nobody deletes the upload's
// carriers.
// Mutation: the dropped artists' carriers are never deleted.
// Mutation: a dropped artist's photo row is deleted with its carrier.
func TestChangedReleaseMovesCarriers(t *testing.T) {
	const various = "89ad4ac3-39f7-470e-963a-56509c546377"
	f := newArtistFixture(t)
	for _, s := range []submission{
		{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
			credits: [][2]string{{portishead, "Portishead"}, {beth, "Beth Gibbons"}}},
		{id: subUnlistA, member: memberA, unit: "album", st: "accepted", at: 200, entered: "Ghost Choir"},
		{id: subComp, member: memberB, unit: "album", st: "accepted", at: 300, credits: [][2]string{{trackArtist(3), "Three"}}},
		{id: subUnlistB, member: memberB, unit: "album", st: "accepted", at: 400, credits: [][2]string{{trackArtist(4), "Four"}}},
		{id: subB, member: memberB, unit: "album", st: "accepted", at: 500, credits: [][2]string{{trackArtist(5), "Five"}}},
	} {
		f.seed(t, s)
	}
	f.fill(t)
	photo := f.givePhoto(t, solid(t, 600, 600, green))

	f.changeRelease(t, subA, "done", 1, [][2]string{{beth, "Beth Gibbons"}, {trackArtist(1), "One"}, {trackArtist(1), "One"}})
	f.changeRelease(t, subUnlistA, "done", 2, [][2]string{{various, "Various Artists"}, {trackArtist(2), "Two"}, {"", "No id"}, {trackArtist(6), ""}})
	f.changeRelease(t, subComp, "done", 3, [][2]string{{various, "Various Artists"}})
	f.changeRelease(t, subUnlistB, "done", 4, nil)
	f.changeRelease(t, subB, "waiting", 5, [][2]string{{portishead, "Portishead"}})
	f.fill(t)

	carried := f.carriers(t)
	for sub, want := range map[string][]string{
		subA:       {beth, trackArtist(1)},
		subUnlistA: {trackArtist(2)},
		subComp:    {trackArtist(3)},
		subUnlistB: {trackArtist(4)},
		subB:       {trackArtist(5)},
	} {
		if got := carried[sub]; !slices.Equal(got, want) {
			t.Errorf("%s carries %q, want %q", sub, got, want)
		}
	}
	want := []artistRow{
		{artist: beth, submission: subA, user: memberA},
		{artist: portishead, submission: subA, user: memberA},
		{artist: trackArtist(1), submission: subA, user: memberA},
		{artist: trackArtist(2), submission: subUnlistA, user: memberA},
		{artist: trackArtist(3), submission: subComp, user: memberB},
		{artist: trackArtist(4), submission: subUnlistB, user: memberB},
		{artist: trackArtist(5), submission: subB, user: memberB},
		{artist: "name:Ghost Choir", submission: subUnlistA, user: memberA},
	}
	if got := f.rows(t); !slices.Equal(got, want) {
		t.Errorf("artist rows =\n%v\nwant\n%v", got, want)
	}
	if n := f.photoless(t); n != 2 {
		t.Errorf("artists with no photo = %d, want the 2 new ones alone", n)
	}
	if _, err := os.Stat(photo); err != nil {
		t.Errorf("the photo's file: %v, want it kept", err)
	}
}

// An upload whose artists already match its new release is read and not
// written: the walk changes no row, and ends while another writer holds
// the database. Fixture state: a changed upload one round has settled,
// and another whose new release credits nobody.
//
// Mutation: a changed upload is written whether or not its artists
// differ.
func TestChangedReleaseWritesOnce(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100,
		credits: [][2]string{{portishead, "Portishead"}}})
	f.seed(t, submission{id: subB, member: memberB, unit: "album", st: "accepted", at: 200,
		credits: [][2]string{{portishead, "Portishead"}}})
	f.fill(t)
	f.changeRelease(t, subA, "done", 1, [][2]string{{beth, "Beth Gibbons"}, {trackArtist(1), "One"}})
	f.changeRelease(t, subB, "done", 2, nil)
	f.fill(t)
	if got, want := f.carriers(t)[subA], []string{beth, trackArtist(1)}; !slices.Equal(got, want) {
		t.Fatalf("subA carries %q, want %q", got, want)
	}

	// The deadline outlasts writeWait, so a walk that writes ends with its
	// own error and not the outer write's.
	ctx, cancel := context.WithTimeout(t.Context(), 3*writeWait)
	defer cancel()
	var before, after int64
	err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT total_changes()`).Scan(&before); err != nil {
			return err
		}
		if err := f.s.fillArtists(t.Context(), f.mb, discardLog); err != nil {
			return fmt.Errorf("a walk of settled uploads beside another writer: %w", err)
		}
		return tx.QueryRow(ctx, `SELECT total_changes()`).Scan(&after)
	})
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("a second walk changed %d rows, want none", after-before)
	}
	if before == 0 {
		t.Error("total_changes() = 0 after the first walk, so it counts another connection's rows")
	}
}

// A shared photo passes to the earliest accepted upload left when the
// upload that first carried its artist drops it, and that upload's member
// may then change it. Fixture state: four uploads of Portishead, whose
// photo is stored. In accepted order they are memberA's subA, memberB's
// subComp, subB, which a folder-admit run brought in for memberA, and
// memberB's subUnlistB. subB's id sorts first.
//
// Mutation: the row keeps its first carrier.
// Mutation: the row passes to the lowest submission id.
// Mutation: the row passes on when any carrier drops the artist.
func TestDroppedFirstCarrierHandsOn(t *testing.T) {
	f := newArtistFixture(t)
	credits := [][2]string{{portishead, "Portishead"}}
	for _, s := range []submission{
		{id: subA, member: memberA, unit: "album", st: "accepted", at: 100, credits: credits},
		{id: subComp, member: memberB, unit: "album", st: "accepted", at: 200, credits: credits},
		{id: subB, member: memberA, unit: "album", st: "accepted", at: 300, credits: credits},
		{id: subUnlistB, member: memberB, unit: "album", st: "accepted", at: 400, credits: credits},
	} {
		f.seed(t, s)
	}
	exec(t, f.h, `UPDATE submissions SET job_id = ?, source = 'folder_admit' WHERE id = ?`,
		mustID(t, "90909090909090909090909090909090"), mustID(t, subB))
	f.fill(t)
	f.givePhoto(t, solid(t, 600, 600, green))

	v := f.s.Service(fakeSubmissions{}, t.TempDir(), discardLog)
	o := &opsFixture{artistFixture: f}
	row := o.artistID(t, portishead, "")
	img := encodePNG(t, gradient(600, 600))
	for i, step := range []struct {
		dropped string
		want    artistRow
		codes   map[string]ops.Code
	}{
		{subUnlistB, artistRow{portishead, subA, memberA}, map[string]ops.Code{memberA: "", memberB: ops.CodeForbidden}},
		{subA, artistRow{portishead, subComp, memberB}, map[string]ops.Code{memberA: ops.CodeForbidden, memberB: ""}},
		{subComp, artistRow{portishead, subB, ""}, map[string]ops.Code{memberA: ops.CodeForbidden, memberB: ops.CodeForbidden}},
	} {
		f.changeRelease(t, step.dropped, "done", int64(i+1), [][2]string{{beth, "Beth Gibbons"}})
		f.fill(t)
		if got := f.rows(t)[1]; got != step.want {
			t.Errorf("after %s drops Portishead, the row is %v, want %v", step.dropped, got, step.want)
		}
		if state, _, hash := o.photoOf(t, row); state != "found" || hash == nil {
			t.Errorf("after %s drops Portishead, the photo is gone", step.dropped)
		}
		for member, want := range step.codes {
			_, err := v.UploadPicture(t.Context(), actor(t, member), ops.PrivilegeMember,
				ops.UploadPictureRequest{Kind: "photo", ArtistID: &row, Image: img})
			var got ops.Code
			if err != nil {
				got = ops.CodeOf(err)
			}
			if got != want {
				t.Errorf("after %s drops Portishead, %s's upload: code = %q (%v), want %q", step.dropped, member, got, err, want)
			}
		}
	}
}

// An artist's row that no upload carries keeps its first carrier until an
// upload credits the artist again, and that upload then takes the row.
// Fixture state: memberA's subA credits Portishead and memberB's subComp
// credits Beth Gibbons, each row with its photo. One round swaps the two,
// so subA drops Portishead before subComp carries it. subComp then drops
// it with no carrier left, and memberA's subB arrives crediting it.
//
// Mutation: a row with no carrier keeps its first one for good.
func TestUncarriedRowGoesToTheNextCarrier(t *testing.T) {
	f := newArtistFixture(t)
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100, credits: [][2]string{{portishead, "Portishead"}}})
	f.seed(t, submission{id: subComp, member: memberB, unit: "album", st: "accepted", at: 200, credits: [][2]string{{beth, "Beth Gibbons"}}})
	f.fill(t)
	f.givePhoto(t, solid(t, 600, 600, green))

	f.changeRelease(t, subA, "done", 1, [][2]string{{beth, "Beth Gibbons"}})
	f.changeRelease(t, subComp, "done", 2, [][2]string{{portishead, "Portishead"}})
	f.fill(t)
	if got, want := f.rows(t), []artistRow{{beth, subA, memberA}, {portishead, subComp, memberB}}; !slices.Equal(got, want) {
		t.Errorf("after the swap the rows are %v, want %v", got, want)
	}

	exec(t, f.h, `UPDATE album_repairs SET release_candidate = ? WHERE album_id = (SELECT id FROM albums WHERE submission_id = ?)`,
		candidateJSON(t, "bbbbbbbb-0000-4000-8000-000000000002", [][2]string{{beth, "Beth Gibbons"}}), mustID(t, subComp))
	f.fill(t)
	if got, want := f.rows(t)[1], (artistRow{portishead, subComp, memberB}); got != want {
		t.Errorf("with no carrier left the row is %v, want %v", got, want)
	}

	f.seed(t, submission{id: subB, member: memberA, unit: "album", st: "accepted", at: 300, credits: [][2]string{{portishead, "Portishead"}}})
	f.fill(t)
	if got, want := f.rows(t)[1], (artistRow{portishead, subB, memberA}); got != want {
		t.Errorf("after another upload credits Portishead the row is %v, want %v", got, want)
	}
	if n := f.photoless(t); n != 0 {
		t.Errorf("artists with no photo = %d, want none", n)
	}
}

// A rejected upload's carrier doesn't hold an artist's row for the member
// who dropped it. Fixture state: memberA's subA and memberB's subComp both
// credit Portishead, whose photo is stored, and subComp is then rejected,
// which leaves its carrier. subA drops Portishead, and subB, which a
// folder-admit run brought in for memberA, arrives crediting it.
//
// Mutation: a row passes on only when no upload at all carries it.
func TestRejectedCarrierHoldsNoRow(t *testing.T) {
	f := newArtistFixture(t)
	credits := [][2]string{{portishead, "Portishead"}}
	f.seed(t, submission{id: subA, member: memberA, unit: "album", st: "accepted", at: 100, credits: credits})
	f.seed(t, submission{id: subComp, member: memberB, unit: "album", st: "accepted", at: 200, credits: credits})
	f.fill(t)
	f.givePhoto(t, solid(t, 600, 600, green))
	exec(t, f.h, `UPDATE submissions SET state = 'rejected' WHERE id = ?`, mustID(t, subComp))

	f.changeRelease(t, subA, "done", 1, [][2]string{{beth, "Beth Gibbons"}})
	f.fill(t)
	if got, want := f.rows(t)[1], (artistRow{portishead, subA, memberA}); got != want {
		t.Errorf("with a rejected carrier left the row is %v, want %v", got, want)
	}

	f.seed(t, submission{id: subB, member: memberA, unit: "album", st: "accepted", at: 300, credits: credits})
	exec(t, f.h, `UPDATE submissions SET job_id = ?, source = 'folder_admit' WHERE id = ?`,
		mustID(t, "90909090909090909090909090909090"), mustID(t, subB))
	f.fill(t)
	if got, want := f.rows(t)[1], (artistRow{portishead, subB, ""}); got != want {
		t.Errorf("after another upload credits Portishead the row is %v, want %v", got, want)
	}
}
