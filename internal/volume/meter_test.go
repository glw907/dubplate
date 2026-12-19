package volume

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
)

// body is the 1,000-byte file every answer in these tests serves.
var body = bytes.Repeat([]byte("0123456789"), 100)

// errClientGone is the write error of a client that hung up.
var errClientGone = errors.New("the client hung up")

// A cutWriter is a client that takes keep bytes and then hangs up:
// every write past them fails.
type cutWriter struct {
	header http.Header
	keep   int
	taken  int
}

func (w *cutWriter) Header() http.Header { return w.header }

func (w *cutWriter) WriteHeader(int) {}

func (w *cutWriter) Write(b []byte) (int, error) {
	n := min(len(b), w.keep-w.taken)
	w.taken += n
	if n < len(b) {
		return n, errClientGone
	}
	return n, nil
}

// serve answers r with body through the meter, counted as s, the way a
// media answer does: http.ServeContent writing to the counted writer.
func (f *fixture) serve(w http.ResponseWriter, r *http.Request, s Source) {
	counted := f.meter.Count(w, r, s)
	defer counted.Done()
	http.ServeContent(counted, r, "a.flac", time.Time{}, counted.Reader(bytes.NewReader(body)))
}

// play answers a plain request for s in full.
func (f *fixture) play(s Source) {
	f.serve(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/dubplate/rest/stream", nil), s)
}

// boNotice is the notice the admin amy gets when bo streams n tracks
// through names, spelled out from the approved words.
func boNotice(n int, names string) mail {
	return mail{
		to:      "amy@example.com",
		subject: fmt.Sprintf("Bo streamed %d tracks today", n),
		body: fmt.Sprintf("Bo streamed %d tracks in 24 hours through %s. Syncing a whole library to a phone looks like this. "+
			"If these app passwords aren't Bo's, remove them on the App passwords page.\n", n, names),
	}
}

// TestServed proves each audio answer writes one served row when it
// ends, holding the bytes the client took and, only for an answer from
// the file's first byte, the track or album it sent. Fixture state: a
// store holding bo's app password "Amperfy" and an album of two tracks,
// and no served row before each case.
//
// Mutations: the row written only for an answer that finishes (the
// aborted case writes none); the track kept for a range that starts
// past 0 (the 100-199 case names the track).
func TestServed(t *testing.T) {
	tests := []struct {
		name string
		// rangeHeader is the request's Range header, or "" for none.
		rangeHeader string
		// album serves the album's zip in place of the first track.
		album bool
		// keep, when nonzero, is the bytes the client takes before it
		// hangs up, with the request's context cancelled.
		keep      int
		wantCode  int
		wantBytes int64
		// wantSent names the row's track or album column: "track",
		// "album", or "" for neither.
		wantSent string
	}{
		{name: "a whole answer", wantCode: http.StatusOK, wantBytes: 1000, wantSent: "track"},
		{name: "a 206 from 0", rangeHeader: "bytes=0-1", wantCode: http.StatusPartialContent, wantBytes: 2, wantSent: "track"},
		{name: "a range past 0", rangeHeader: "bytes=100-199", wantCode: http.StatusPartialContent, wantBytes: 100},
		{name: "a suffix range", rangeHeader: "bytes=-10", wantCode: http.StatusPartialContent, wantBytes: 10},
		{name: "a suffix range longer than the file", rangeHeader: "bytes=-99999999", wantCode: http.StatusPartialContent,
			wantBytes: 1000, wantSent: "track"},
		{name: "a signed start of 0", rangeHeader: "bytes=+0-", wantCode: http.StatusPartialContent, wantBytes: 1000,
			wantSent: "track"},
		{name: "an aborted stream", keep: 256, wantBytes: 256, wantSent: "track"},
		{name: "an album's zip", album: true, wantCode: http.StatusOK, wantBytes: 1000, wantSent: "album"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, 2, "Amperfy")
			cred := f.passwords["Amperfy"]
			s := Source{AppPassword: cred, Track: f.tracks[0]}
			if tt.album {
				s = Source{AppPassword: cred, Album: f.album}
			}
			r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/stream", nil)
			if tt.rangeHeader != "" {
				r.Header.Set("Range", tt.rangeHeader)
			}
			if tt.keep > 0 {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
				f.serve(&cutWriter{header: http.Header{}, keep: tt.keep}, r, s)
			} else {
				rec := httptest.NewRecorder()
				f.serve(rec, r, s)
				if rec.Code != tt.wantCode {
					t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
				}
			}

			track, album := "-", "-"
			switch tt.wantSent {
			case "track":
				track = hexOf(f.tracks[0])
			case "album":
				album = hexOf(f.album)
			}
			want := []servedRow{{user: hexOf(f.bo), credential: hexOf(cred), track: track, album: album,
				bytes: tt.wantBytes, at: testStart}}
			if got := f.rows(t); !slices.Equal(got, want) {
				t.Errorf("served rows = %+v, want %+v", got, want)
			}
		})
	}
}

// TestServedEdges proves three answers the table above does not: a
// multi-range 206 whose second range starts at byte 0 names the track,
// a HEAD that sends no byte writes no row, and a notice floor that
// cannot be read still writes the row. Fixture state: a store holding
// bo's app password "Amperfy" and an album of two tracks, and no served
// row before each case.
//
// Mutations: the first byte marked only by the answer's first read (the
// multi-range row names no track); the floor's failure returned before
// the write (no row).
func TestServedEdges(t *testing.T) {
	t.Run("a multi-range answer that sends byte 0", func(t *testing.T) {
		f := newFixture(t, 2, "Amperfy")
		r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/stream", nil)
		r.Header.Set("Range", "bytes=500-509,0-0")
		rec := httptest.NewRecorder()
		f.serve(rec, r, Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[0]})
		got := f.rows(t)
		if rec.Code != http.StatusPartialContent || len(got) != 1 || got[0].track != hexOf(f.tracks[0]) ||
			got[0].bytes != int64(rec.Body.Len()) {
			t.Errorf("status %d, served rows = %+v; want a 206 and one row naming the track with the %d bytes sent",
				rec.Code, got, rec.Body.Len())
		}
	})

	t.Run("a HEAD", func(t *testing.T) {
		f := newFixture(t, 2, "Amperfy")
		f.serve(httptest.NewRecorder(), httptest.NewRequest(http.MethodHead, "/dubplate/rest/stream", nil),
			Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[0]})
		if got := f.rows(t); len(got) != 0 {
			t.Errorf("served rows = %+v, want none", got)
		}
	})

	t.Run("an unreadable floor", func(t *testing.T) {
		f := newFixture(t, 2, "Amperfy")
		f.meter.cfg.Floor = func(context.Context) (int, error) { return 0, errors.New("the settings read failed") }
		f.play(Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[0]})
		want := []servedRow{{user: hexOf(f.bo), credential: hexOf(f.passwords["Amperfy"]), track: hexOf(f.tracks[0]),
			album: "-", bytes: 1000, at: testStart}}
		if got := f.rows(t); !slices.Equal(got, want) {
			t.Errorf("served rows = %+v, want %+v", got, want)
		}
	})
}

// TestServedPrunes proves a row older than 8 days is removed when a
// later answer is counted, and a younger one stays. Fixture state: a
// store holding one served row from testStart and one from 2 days
// later, with the clock 8 days and 1 hour past testStart.
//
// Mutation: the prune's cutoff at 9 days (the 8-day-1-hour row stays).
func TestServedPrunes(t *testing.T) {
	f := newFixture(t, 2, "Amperfy")
	cred := f.passwords["Amperfy"]
	answer := Source{AppPassword: cred, Track: f.tracks[0]}
	f.play(answer)
	f.clock.advance(2 * 24 * time.Hour)
	f.play(answer)
	f.clock.advance(6*24*time.Hour + time.Hour)
	f.play(answer)

	var at []time.Time
	for _, r := range f.rows(t) {
		at = append(at, r.at)
	}
	want := []time.Time{testStart.Add(2 * 24 * time.Hour), testStart.Add(8*24*time.Hour + time.Hour)}
	if !slices.Equal(at, want) {
		t.Errorf("served rows at %v, want %v", at, want)
	}
}

// TestNotice proves the admins hear once for each crossing of the
// notice line: two crossings a day apart send two notices, and a
// request past the line within a crossing sends none. A crossing ends
// only a tenth under the line, so a dip to the line and back sends none.
// The line is the floor or half the library's tracks, whichever is
// larger. Fixture state: a store holding the admin amy, the member cy,
// and bo with app passwords "Amperfy" and "Tempus", and an album of 4
// tracks, or 20 for the dip.
//
// Mutations: the notice sent on every request past the line (the
// fourth track sends a second notice); the crossing cleared at the line
// (the dip sends a second notice); the line read as the floor alone
// (floor 1 sends at the second track).
func TestNotice(t *testing.T) {
	t.Run("two crossings a day apart", func(t *testing.T) {
		f := newFixture(t, 4, "Amperfy", "Tempus")
		f.floor = 2
		play := func(name string, track int) {
			f.play(Source{AppPassword: f.passwords[name], Track: f.tracks[track]})
		}
		play("Amperfy", 0)
		play("Amperfy", 1)
		if len(f.sent) != 0 {
			t.Fatalf("at the line, sent %+v, want none", f.sent)
		}
		play("Tempus", 2)
		play("Tempus", 3)
		play("Amperfy", 0)
		want := []mail{boNotice(3, "Amperfy and Tempus")}
		if !slices.Equal(f.sent, want) {
			t.Fatalf("after one crossing, sent %+v, want %+v", f.sent, want)
		}

		f.clock.advance(25 * time.Hour)
		play("Tempus", 0)
		play("Tempus", 1)
		play("Tempus", 2)
		want = append(want, boNotice(3, "Tempus"))
		if !slices.Equal(f.sent, want) {
			t.Errorf("after a second crossing a day later, sent %+v, want %+v", f.sent, want)
		}
	})

	t.Run("a dip of one track under the line", func(t *testing.T) {
		// The line is 10 of 20 tracks, and a crossing ends at 9.
		f := newFixture(t, 20, "Amperfy")
		f.floor = 10
		play := func(track int) { f.play(Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[track]}) }
		for i := range 11 {
			play(i)
			f.clock.advance(time.Minute)
		}
		// Track 0 leaves the window, so a replay of track 1 finds the
		// count at the line, and track 11 takes it past again.
		f.clock.advance(24*time.Hour - 10*time.Minute)
		play(1)
		play(11)
		if want := []mail{boNotice(11, "Amperfy")}; !slices.Equal(f.sent, want) {
			t.Errorf("after a dip to the line and a pass, sent %+v, want only %+v", f.sent, want)
		}
	})

	t.Run("half the library over a lower floor", func(t *testing.T) {
		f := newFixture(t, 4, "Amperfy")
		f.floor = 1
		for i := range 2 {
			f.play(Source{AppPassword: f.passwords["Amperfy"], Track: f.tracks[i]})
		}
		if len(f.sent) != 0 {
			t.Errorf("at 2 tracks of 4 with floor 1, sent %+v, want none: half the library is the line", f.sent)
		}
	})

	t.Run("an album's zip counts its tracks", func(t *testing.T) {
		f := newFixture(t, 4, "Amperfy")
		f.floor = 2
		f.play(Source{AppPassword: f.passwords["Amperfy"], Album: f.album})
		if want := []mail{boNotice(4, "Amperfy")}; !slices.Equal(f.sent, want) {
			t.Errorf("after a zip of 4 tracks with the line at 2, sent %+v, want %+v", f.sent, want)
		}
	})
}

// TestServedUnknownCredential proves an answer counted against an app
// password the store does not hold writes no row and logs the failure.
// Fixture state: a store holding no app password.
func TestServedUnknownCredential(t *testing.T) {
	f := newFixture(t, 1)
	f.play(Source{AppPassword: id.New(), Track: f.tracks[0]})
	if got := f.rows(t); len(got) != 0 {
		t.Errorf("served rows = %+v, want none", got)
	}
	if !strings.Contains(f.log.String(), "volume: count an answer") {
		t.Errorf("log = %q, want the failed count", f.log.String())
	}
}
