package pictures

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/tokens"
)

// useFetcher makes f the process's fetcher until t ends. No test in
// this package runs in parallel, which makes the swap safe.
func useFetcher(t *testing.T, f *fetcher) {
	t.Helper()
	processFetchMu.Lock()
	orig := processFetch
	processFetch = f
	processFetchMu.Unlock()
	t.Cleanup(func() {
		processFetchMu.Lock()
		processFetch = orig
		processFetchMu.Unlock()
	})
}

// retryRow is a picture row's retry columns as the test reads them back.
type retryRow struct {
	state string
	tries int
	next  sql.NullInt64
	plan  sql.NullString
}

// readRetry reads the retry columns of the row of table whose column
// key is v.
func readRetry(t *testing.T, h *store.Handle, table, key string, v any) retryRow {
	t.Helper()
	var r retryRow
	if err := h.QueryRow(t.Context(), `SELECT state, tries, next_try_at, walked_plan FROM `+table+` WHERE `+key+` = ?`, v).
		Scan(&r.state, &r.tries, &r.next, &r.plan); err != nil {
		t.Fatalf("read the retry columns of %s: %v", table, err)
	}
	return r
}

// TestWalkRetriesAFailure proves a walk that keeps nothing and meets a
// failure is tried again on the schedule of "When it goes wrong", eight
// tries and then rest; that a clean nothing is final; and that a
// picture a later source answers is kept with no retry. Fixture states:
// a matched album whose Cover Art Archive answers a 503, a 429, or
// nothing before the fetcher's deadline, with no file of its own; the
// same album with a 404; one with a 503 and a cover file; and an artist
// row whose one photo source fails. The Store's clock is a fake the
// test moves.
func TestWalkRetriesAFailure(t *testing.T) {
	// The schedule, written out here rather than read from the code: the
	// wait after each failed walk before the next try.
	schedule := []time.Duration{
		time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 12 * time.Hour,
		24 * time.Hour, 24 * time.Hour, 24 * time.Hour,
	}
	discard := slog.New(slog.DiscardHandler)

	// archive serves the fake Cover Art Archive with answer and counts
	// the requests it takes.
	archive := func(t *testing.T, answer string) func() int {
		t.Helper()
		var mu sync.Mutex
		asks := 0
		f, _ := fakeHosts(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			asks++
			mu.Unlock()
			switch answer {
			case "503":
				http.Error(w, "down", http.StatusServiceUnavailable)
			case "429":
				http.Error(w, "slow down", http.StatusTooManyRequests)
			case "timeout":
				<-r.Context().Done()
			default:
				http.NotFound(w, r)
			}
		}))
		f.timeout = 50 * time.Millisecond
		useFetcher(t, f)
		return func() int { mu.Lock(); defer mu.Unlock(); return asks }
	}
	fill := func(t *testing.T, f *fillFixture) {
		t.Helper()
		if err := f.s.fillOnce(t.Context(), f.staging, discard); err != nil {
			t.Fatalf("fillOnce() error = %v", err)
		}
	}

	for _, fault := range []string{"503", "429", "timeout"} {
		t.Run("a "+fault+" is tried again", func(t *testing.T) {
			f := newFillFixture(t)
			clk := &fakeClock{now: testNow}
			f.s.now = clk.Now
			asks := archive(t, fault)
			f.album(t, id.ID{0x01}, f.a, "accepted", caaRelease, 10)

			fill(t, f)
			if n := asks(); n != 1 {
				t.Fatalf("the first walk asked the archive %d times, want 1", n)
			}
			for i, wait := range schedule {
				r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease)
				due := clk.Now().Add(wait).UnixMicro()
				if r.state != "none" || r.tries != i+1 || !r.next.Valid || r.next.Int64 != due {
					t.Fatalf("after failed walk %d: %+v, want none, tries %d, next try at %d", i+1, r, i+1, due)
				}
				clk.now = time.UnixMicro(due - 1)
				fill(t, f)
				if n := asks(); n != i+1 {
					t.Fatalf("a fill a microsecond before try %d asked the archive, %d asks in all", i+1, n)
				}
				clk.now = time.UnixMicro(due)
				fill(t, f)
				if n := asks(); n != i+2 {
					t.Fatalf("try %d asked the archive %d times in all, want %d", i+1, n, i+2)
				}
			}
			r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease)
			if r.state != "none" || r.tries != 9 || r.next.Valid {
				t.Fatalf("after the eighth try: %+v, want none, tries 9, and no next try", r)
			}
			clk.now = clk.now.Add(30 * 24 * time.Hour)
			fill(t, f)
			if n := asks(); n != 9 {
				t.Errorf("a resting row was walked again: %d asks, want 9", n)
			}

			// A new plan ends the rest and starts the schedule afresh.
			setList(t, f.h, coverOrderSetting.Key, "files,cover_art_archive,discogs,deezer")
			fill(t, f)
			due := clk.Now().Add(time.Minute).UnixMicro()
			if r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease); asks() != 10 || r.tries != 1 || r.next.Int64 != due {
				t.Errorf("after a new plan: %d asks and %+v, want 10 asks, tries 1, next try at %d", asks(), r, due)
			}
		})
	}

	t.Run("a clean nothing schedules none", func(t *testing.T) {
		f := newFillFixture(t)
		clk := &fakeClock{now: testNow}
		f.s.now = clk.Now
		asks := archive(t, "404")
		f.album(t, id.ID{0x01}, f.a, "accepted", caaRelease, 10)
		fill(t, f)
		if r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease); r.state != "none" || r.tries != 0 || r.next.Valid {
			t.Fatalf("after a clean nothing: %+v, want none, tries 0, and no next try", r)
		}
		clk.now = clk.now.Add(30 * 24 * time.Hour)
		fill(t, f)
		if n := asks(); n != 1 {
			t.Errorf("a final row was walked again: %d asks, want 1", n)
		}
	})

	t.Run("a later source's picture is kept with no retry", func(t *testing.T) {
		f := newFillFixture(t)
		clk := &fakeClock{now: testNow}
		f.s.now = clk.Now
		asks := archive(t, "503")
		f.album(t, id.ID{0x01}, f.a, "accepted", caaRelease, 10,
			file{rel: "cover.jpg", role: "extra", data: solid(t, 800, 800, red)})
		fill(t, f)
		r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease)
		if r.state != "found" || r.tries != 0 || r.next.Valid {
			t.Fatalf("after a failed archive and a cover file: %+v, want found, tries 0, and no next try", r)
		}
		clk.now = clk.now.Add(30 * 24 * time.Hour)
		fill(t, f)
		if n := asks(); n != 1 {
			t.Errorf("a found row was walked again: %d asks, want 1", n)
		}
	})

	t.Run("a photo's failure is tried again", func(t *testing.T) {
		f := newFillFixture(t)
		clk := &fakeClock{now: testNow}
		f.s.now = clk.Now
		var calls []string
		useAdapters(t, map[string]fakeSource{"wikimedia_commons": {name: "wikimedia_commons", calls: &calls, err: errSourceFailed}})
		sub, row := id.ID{0x01}, id.ID{0x0a}
		f.album(t, sub, f.a, "accepted", "", 10)
		exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
			VALUES (?, ?, 'Portishead', ?, ?, ?, 1, 'pending', 1)`, row, portishead, sub, f.a,
			`[{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`)
		photos := func() {
			t.Helper()
			if err := f.s.fillPhotos(t.Context(), f.s.newWalker(discard)); err != nil {
				t.Fatalf("fillPhotos() error = %v", err)
			}
		}
		photos()
		due := testNow.Add(time.Minute).UnixMicro()
		if r := readRetry(t, f.h, "artist_photos", "id", row); r.state != "none" || r.tries != 1 || r.next.Int64 != due {
			t.Fatalf("after a failed photo walk: %+v, want none, tries 1, next try at %d", r, due)
		}
		photos()
		clk.now = time.UnixMicro(due)
		photos()
		if len(calls) != 2 {
			t.Fatalf("Commons was asked %d times, want twice: once at first and once when the try came due", len(calls))
		}
		if r := readRetry(t, f.h, "artist_photos", "id", row); r.tries != 2 || r.next.Int64 != clk.now.Add(5*time.Minute).UnixMicro() {
			t.Errorf("after the first try: %+v, want tries 2 and the next try five minutes on", r)
		}
	})
}

// recordingSource is a fake source that answers by target and records
// each walk that asks it, as its name and the target's release id, the
// artist's name, or "unlisted".
type recordingSource struct {
	name   string
	calls  *[]string
	answer func(target) []candidate
}

func (r recordingSource) find(_ context.Context, t target, _ mode) ([]candidate, error) {
	key := t.releaseID
	if t.kind == kindPhoto {
		key = t.name
	}
	if key == "" {
		key = "unlisted"
	}
	*r.calls = append(*r.calls, r.name+":"+key)
	return r.answer(t), nil
}

// useSources replaces the adapters with srcs until t ends.
func useSources(t *testing.T, srcs map[string]source) {
	t.Helper()
	orig := adapters
	adapters = map[string]func(sourceDeps) source{}
	for name, s := range srcs {
		adapters[name] = func(sourceDeps) source { return s }
	}
	t.Cleanup(func() { adapters = orig })
}

// TestWalkAgainOnANewPlan proves a row a walk left with no picture, a
// none cover and an artist on the fallback, is walked again once the
// source lists change, by a reorder or a source turned on, or a token
// is saved, and that a found row and an unchanged plan walk nothing. Fixture states: a
// matched album whose cover the archive holds, an unlisted album no
// source has a cover for, an artist with a photo, and an artist with
// none carried by the album with a cover, so it shows that cover. Every
// source answers cleanly, so no row has a try scheduled.
func TestWalkAgainOnANewPlan(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	f := newFillFixture(t)
	var calls []string
	nothing := func(target) []candidate { return nil }
	useSources(t, map[string]source{
		"cover_art_archive": recordingSource{name: "cover_art_archive", calls: &calls, answer: func(tg target) []candidate {
			if tg.releaseID == caaRelease {
				return []candidate{pic(t, 1200, 1200, blue, "caa")}
			}
			return nil
		}},
		"files":   recordingSource{name: "files", calls: &calls, answer: nothing},
		"deezer":  recordingSource{name: "deezer", calls: &calls, answer: nothing},
		"discogs": recordingSource{name: "discogs", calls: &calls, answer: nothing},
		"wikimedia_commons": recordingSource{name: "wikimedia_commons", calls: &calls, answer: func(tg target) []candidate {
			if tg.name == "Portishead" {
				return []candidate{pic(t, 600, 450, green, "commons")}
			}
			return nil
		}},
	})
	matched, unlisted := id.ID{0x01}, id.ID{0x02}
	f.album(t, matched, f.a, "accepted", caaRelease, 10)
	f.album(t, unlisted, f.a, "accepted", "", 20)
	const links = `[{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`
	withPhoto, onFallback := id.ID{0x0a}, id.ID{0x0b}
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
		VALUES (?, ?, 'Portishead', ?, ?, ?, 1, 'pending', 1)`, withPhoto, portishead, matched, f.a, links)
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
		VALUES (?, ?, 'Beth Gibbons', ?, ?, ?, 1, 'pending', 1)`, onFallback, beth, matched, f.a, links)
	for _, a := range []id.ID{withPhoto, onFallback} {
		exec(t, f.h, `INSERT INTO artist_carriers (id, submission_id, artist_photo_id) VALUES (?, ?, ?)`, id.New(), matched, a)
	}

	round := func(name string, want []string) {
		t.Helper()
		calls = nil
		if err := f.s.fillOnce(t.Context(), f.staging, discard); err != nil {
			t.Fatalf("%s: fillOnce() error = %v", name, err)
		}
		if err := f.s.fillPhotos(t.Context(), f.s.newWalker(discard)); err != nil {
			t.Fatalf("%s: fillPhotos() error = %v", name, err)
		}
		slices.Sort(calls)
		if !slices.Equal(calls, want) {
			t.Errorf("%s: walks asked %q, want %q", name, calls, want)
		}
	}
	round("the first walk", []string{"cover_art_archive:" + caaRelease, "cover_art_archive:unlisted", "files:unlisted",
		"wikimedia_commons:Beth Gibbons", "wikimedia_commons:Portishead"})
	if r := readRetry(t, f.h, "covers", "unlisted_submission_id", unlisted); r.state != "none" || r.next.Valid || !r.plan.Valid {
		t.Fatalf("the unlisted album's cover = %+v, want none with its plan and no try scheduled", r)
	}
	if r := readRetry(t, f.h, "artist_photos", "id", onFallback); r.state != "none" || r.next.Valid {
		t.Fatalf("the artist on the fallback = %+v, want none with no try scheduled", r)
	}
	round("an unchanged plan", nil)

	setList(t, f.h, coverOrderSetting.Key, "files,cover_art_archive,discogs,deezer")
	round("after a reorder", []string{"cover_art_archive:unlisted", "files:unlisted", "wikimedia_commons:Beth Gibbons"})
	round("the reordered plan again", nil)

	setList(t, f.h, coverSourcesSetting.Key, "cover_art_archive,files,deezer")
	round("after a source is turned on", []string{"cover_art_archive:unlisted", "deezer:unlisted", "files:unlisted",
		"wikimedia_commons:Beth Gibbons"})
	round("the new plan again", nil)

	setList(t, f.h, coverSourcesSetting.Key, "cover_art_archive,files,deezer,discogs")
	round("after Discogs is turned on with no token", []string{"cover_art_archive:unlisted", "deezer:unlisted", "files:unlisted",
		"wikimedia_commons:Beth Gibbons"})
	round("Discogs still with no token", nil)
	if err := tokens.Leaf(f.stateDir).Write("discogs", map[string]string{"token": "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"}); err != nil {
		t.Fatal(err)
	}
	round("after Discogs' token is saved", []string{"cover_art_archive:unlisted", "deezer:unlisted", "discogs:unlisted",
		"files:unlisted", "wikimedia_commons:Beth Gibbons"})
	round("the token's plan again", nil)

	if r := readRetry(t, f.h, "covers", "mb_release_id", caaRelease); r.state != "found" {
		t.Errorf("the matched album's cover = %+v, want found", r)
	}
	if r := readRetry(t, f.h, "artist_photos", "id", withPhoto); r.state != "found" {
		t.Errorf("the artist with a photo = %+v, want found", r)
	}
}

// TestWalkAgainLeavesAMembersPicture proves a walk again never
// overwrites a picture a member set while the walk was fetching: the
// write is guarded on the none state the walk read. Fixture states: a
// none cover and a none artist row, a new plan that takes both again,
// and fake sources that set each row as a member's upload does before
// answering a picture of their own.
func TestWalkAgainLeavesAMembersPicture(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	f := newFillFixture(t)
	var calls []string
	sub, row := id.ID{0x01}, id.ID{0x0a}
	upload := false
	useSources(t, map[string]source{
		"cover_art_archive": recordingSource{name: "cover_art_archive", calls: &calls, answer: func(target) []candidate {
			if !upload {
				return nil
			}
			exec(t, f.h, `UPDATE covers SET state = 'found', source = 'upload' WHERE unlisted_submission_id = ?`, sub)
			return []candidate{pic(t, 1200, 1200, blue, "caa")}
		}},
		"files": recordingSource{name: "files", calls: &calls, answer: func(target) []candidate { return nil }},
		"wikimedia_commons": recordingSource{name: "wikimedia_commons", calls: &calls, answer: func(target) []candidate {
			if !upload {
				return nil
			}
			exec(t, f.h, `UPDATE artist_photos SET state = 'found', source = 'upload' WHERE id = ?`, row)
			return []candidate{pic(t, 600, 450, green, "commons")}
		}},
	})
	f.album(t, sub, f.a, "accepted", "", 10)
	exec(t, f.h, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, links, links_at, state, updated_at)
		VALUES (?, ?, 'Portishead', ?, ?, ?, 1, 'pending', 1)`, row, portishead, sub, f.a,
		`[{"type":"wikidata","url":"https://www.wikidata.org/wiki/Q191352"}]`)
	round := func() {
		t.Helper()
		if err := f.s.fillOnce(t.Context(), f.staging, discard); err != nil {
			t.Fatalf("fillOnce() error = %v", err)
		}
		if err := f.s.fillPhotos(t.Context(), f.s.newWalker(discard)); err != nil {
			t.Fatalf("fillPhotos() error = %v", err)
		}
	}
	round()
	upload = true
	setList(t, f.h, coverOrderSetting.Key, "files,cover_art_archive,discogs,deezer")
	round()
	if len(calls) != 6 {
		t.Fatalf("sources were asked %q, want both rows walked twice", calls)
	}
	for _, r := range []struct{ table, key string }{{"covers", "unlisted_submission_id"}, {"artist_photos", "id"}} {
		v := any(sub)
		if r.table == "artist_photos" {
			v = row
		}
		var state, source string
		var picture []byte
		if err := f.h.QueryRow(t.Context(), `SELECT state, source, picture_id FROM `+r.table+` WHERE `+r.key+` = ?`, v).
			Scan(&state, &source, &picture); err != nil {
			t.Fatal(err)
		}
		if state != "found" || source != "upload" || picture != nil {
			t.Errorf("%s row after the walk = %s from %s, picture %x; want the member's upload untouched", r.table, state, source, picture)
		}
	}
}

// TestWalkAgainIsBoundedARound proves a cover round walks at most
// twelve rows again, after every album that has no row yet, so a new
// plan's backfill never holds up a new upload's cover. Fixture states:
// fourteen unlisted albums at none, a reorder that takes them all
// again, and a matched album accepted after them with no row.
func TestWalkAgainIsBoundedARound(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)
	f := newFillFixture(t)
	var calls []string
	nothing := func(target) []candidate { return nil }
	useSources(t, map[string]source{
		"cover_art_archive": recordingSource{name: "cover_art_archive", calls: &calls, answer: nothing},
		"files":             recordingSource{name: "files", calls: &calls, answer: nothing},
	})
	for i := range 14 {
		f.album(t, id.ID{0x01, byte(i)}, f.a, "accepted", "", int64(10+i))
	}
	fill := func() {
		t.Helper()
		calls = nil
		if err := f.s.fillOnce(t.Context(), f.staging, discard); err != nil {
			t.Fatalf("fillOnce() error = %v", err)
		}
	}
	fill()
	f.album(t, id.ID{0x02}, f.a, "accepted", caaRelease, 100)
	setList(t, f.h, coverOrderSetting.Key, "files,cover_art_archive,discogs,deezer")
	fill()
	if len(calls) != 26 || calls[0] != "files:"+caaRelease {
		t.Fatalf("the round after the reorder asked %d sources, first %q; want 26, the new album first", len(calls), calls[:1])
	}
	fill()
	if len(calls) != 4 {
		t.Errorf("the next round asked %d sources, want 4: the two rows the first round left", len(calls))
	}
}
