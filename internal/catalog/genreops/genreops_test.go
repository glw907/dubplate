package genreops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// actor is a signed-in browser session of user's.
func actor(user identity.UserID) identity.Actor {
	return identity.NetworkActor(identity.Identity{
		Address: "caller@example.invalid", UserID: user, Username: "caller", Channel: identity.ChannelCookie,
	}, time.UnixMicro(1_000_000), "192.0.2.1")
}

// refused fails t unless err is an answer of code and detail.
func refused(t *testing.T, what string, err error, code ops.Code, detail ops.Detail) {
	t.Helper()
	var got *ops.Error
	if !errors.As(err, &got) || got.Code != code || got.Detail != detail {
		t.Errorf("%s answers %v, want %s with detail %q", what, err, code, detail)
	}
}

func (f *fixture) add(t *testing.T, req ops.AddGenreRequest) ops.Genre {
	t.Helper()
	got, err := f.s.AddGenre(t.Context(), actor(f.june), req)
	if err != nil {
		t.Fatalf("AddGenre(%q): %v", req.Name, err)
	}
	return got.Genre
}

func (f *fixture) tick(t *testing.T, style int64, ticked bool) {
	t.Helper()
	if _, err := f.s.SetStyleTicked(t.Context(), actor(f.june), ops.SetStyleTickedRequest{StyleID: style, Ticked: ticked}); err != nil {
		t.Fatalf("SetStyleTicked(%d, %t): %v", style, ticked, err)
	}
}

// strs reads the first column query returns.
func (f *fixture) strs(t *testing.T, query string, args ...any) []string {
	t.Helper()
	got, err := store.QueryAll(t.Context(), f.h, func(rows *sql.Rows) (string, error) {
		var s string
		return s, rows.Scan(&s)
	}, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// list reads each row of the genre list as text, and every row that
// leads to one or gives one to an album.
func (f *fixture) list(t *testing.T) []string {
	t.Helper()
	return f.strs(t, `SELECT format('genre %d|%s|%s|%s|%d', id, name, name_key, coalesce(style_of_genre_id, 'none'), ticked) FROM genres
		UNION ALL SELECT format('name %s|%d', name_key, genre_id) FROM genre_names
		UNION ALL SELECT format('album %s|%d|%d', hex(album_id), genre_id, position) FROM album_genres
		ORDER BY 1`)
}

func (f *fixture) albumGenres(t *testing.T, album id.ID) []string {
	t.Helper()
	return f.strs(t, `SELECT g.name FROM album_genres a JOIN genres g ON g.id = a.genre_id
		WHERE a.album_id = ? ORDER BY a.position`, album)
}

// TestListGenres: the list is every row, with the albums the caller can
// see. Fixture state: the list a new store starts with, two albums in
// the library, and one on mara's shelf that june can't see. Trip Hop is
// unticked.
//
// Mutation: count-unseen, the count takes in an album the caller can't see.
func TestListGenres(t *testing.T) {
	f := newFixture(t)
	f.album(t, f.library, "Rocker", "", "rock")
	f.album(t, f.library, "Tripper", "", "trip hop")
	f.album(t, f.shelf, "Hidden", "", "trip hop", "rock")

	for _, tt := range []struct {
		who    string
		user   identity.UserID
		counts map[int64]int
	}{
		{"june", f.june, map[int64]int{5: 1, 14: 1, 256: 1}},
		{"mara", f.mara, map[int64]int{5: 2, 14: 2, 256: 2}},
	} {
		got, err := f.s.ListGenres(t.Context(), actor(tt.user), ops.ListGenresRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Genres) != 767 {
			t.Fatalf("%s's list holds %d rows, want 767", tt.who, len(got.Genres))
		}
		counts, styles := map[int64]int{}, map[int64]int{}
		rows := map[int64]string{}
		tickedStyles := 0
		for i, g := range got.Genres {
			if g.ID != int64(i+1) {
				t.Fatalf("%s's row %d has id %d, want the rows by id", tt.who, i, g.ID)
			}
			if g.Albums != 0 {
				counts[g.ID] = g.Albums
			}
			under := "none"
			if g.GenreID != nil {
				under = fmt.Sprint(*g.GenreID)
				styles[*g.GenreID]++
				if g.Ticked {
					tickedStyles++
				}
			}
			rows[g.ID] = fmt.Sprintf("%s|%s|%t", g.Name, under, g.Ticked)
		}
		if !maps.Equal(counts, tt.counts) {
			t.Errorf("%s's counts are %v, want %v", tt.who, counts, tt.counts)
		}
		if want := map[int64]int{1: 16, 2: 6, 3: 4, 4: 77, 5: 144, 6: 143, 7: 16, 8: 37, 9: 28, 10: 68, 11: 27, 12: 41, 13: 19, 14: 117, 15: 9}; !maps.Equal(styles, want) {
			t.Errorf("the styles under each genre number %v, want %v", styles, want)
		}
		if tickedStyles != 18 {
			t.Errorf("%d styles are ticked, want 18", tickedStyles)
		}
		for id, want := range map[int64]string{
			1: "Blues|none|true", 14: "Rock|none|true", 16: "Boogie Woogie|1|false",
			256: "Trip Hop|5|false", 419: "Soul|7|true", 690: "Heavy Metal|14|false", 767: "Video Game Music|15|false",
		} {
			if rows[id] != want {
				t.Errorf("row %d is %q, want %q", id, rows[id], want)
			}
		}
	}
}

// TestAddGenre: an added row takes its place in the list, leads from its
// name, and reaches the albums at once. Fixture state: a library album
// and a shelf album june can't see that carry each name before it is
// added.
//
// Mutation: add-takes-the-name, an added name stops leading where it led.
func TestAddGenre(t *testing.T) {
	f := newFixture(t)
	zamrock := f.album(t, f.library, "Zambia", "", "zamrock")
	hidden := f.album(t, f.shelf, "Hidden", "", "zamrock")
	northern := f.album(t, f.library, "Wigan", "", "northern soul")
	shanty := f.album(t, f.library, "Whitby", "", "sea shanty")
	if got, want := f.albumGenres(t, northern), []string{"Funk / Soul", "Soul"}; !slices.Equal(got, want) {
		t.Fatalf("Wigan starts with %q, want %q", got, want)
	}

	for _, tt := range []struct {
		req   ops.AddGenreRequest
		want  ops.Genre
		key   string
		leads []string
		album id.ID
		has   []string
	}{
		{ops.AddGenreRequest{Name: " Zamrock ", GenreID: new(int64(14))},
			ops.Genre{ID: 768, Name: "Zamrock", GenreID: new(int64(14)), Ticked: true, Albums: 1},
			"zamrock", []string{"768"}, zamrock, []string{"Rock", "Zamrock"}},
		{ops.AddGenreRequest{Name: "Northern Soul", GenreID: new(int64(7))},
			ops.Genre{ID: 769, Name: "Northern Soul", GenreID: new(int64(7)), Ticked: true, Albums: 1},
			"northernsoul", []string{"419", "769"}, northern, []string{"Funk / Soul", "Northern Soul", "Soul"}},
		{ops.AddGenreRequest{Name: "Sea Shanty"},
			ops.Genre{ID: 770, Name: "Sea Shanty", Ticked: true, Albums: 1},
			"seashanty", []string{"770"}, shanty, []string{"Sea Shanty"}},
	} {
		got := f.add(t, tt.req)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("adding %q answers %+v, want %+v", tt.req.Name, got, tt.want)
		}
		if leads := f.strs(t, `SELECT genre_id FROM genre_names WHERE name_key = ? ORDER BY genre_id`, tt.key); !slices.Equal(leads, tt.leads) {
			t.Errorf("%q leads to %v, want %v", tt.key, leads, tt.leads)
		}
		if has := f.albumGenres(t, tt.album); !slices.Equal(has, tt.has) {
			t.Errorf("after %q its album has %q, want %q", tt.req.Name, has, tt.has)
		}
	}
	if got, want := f.albumGenres(t, hidden), []string{"Rock", "Zamrock"}; !slices.Equal(got, want) {
		t.Errorf("the album june can't see has %q, want %q", got, want)
	}

	before := f.list(t)
	for _, tt := range []struct {
		name   string
		genre  *int64
		detail ops.Detail
	}{
		{"", nil, "invalid_genre_name"},
		{" \t ", nil, "invalid_genre_name"},
		{"Zam\x00rock Two", nil, "invalid_genre_name"},
		{"Zam\nrock Two", nil, "invalid_genre_name"},
		{"Two \u202ekcormaz", nil, "invalid_genre_name"},
		{strings.Repeat("z", 65), nil, "invalid_genre_name"},
		{strings.Repeat("é", 33), nil, "invalid_genre_name"},
		{"!!!", nil, "invalid_genre_name"},
		{"rock", nil, "invalid_genre_name"},
		{"rock", new(int64(14)), "invalid_genre_name"},
		{"Trip-Hop", new(int64(5)), "invalid_genre_name"},
		{"ZAM ROCK", new(int64(14)), "invalid_genre_name"},
		{"Zam Two", new(int64(256)), ""},
		{"Zam Two", new(int64(0)), ""},
		{"Zam Two", new(int64(9999)), ""},
	} {
		_, err := f.s.AddGenre(t.Context(), actor(f.june), ops.AddGenreRequest{Name: tt.name, GenreID: tt.genre})
		refused(t, fmt.Sprintf("adding %q", tt.name), err, ops.CodeInvalidRequest, tt.detail)
	}
	_, err := f.s.AddGenre(t.Context(), actor(f.mara), ops.AddGenreRequest{Name: "Zam Two"})
	refused(t, "a member's add", err, ops.CodeForbidden, "")
	if after := f.list(t); !slices.Equal(after, before) {
		t.Errorf("a refused add changed the list: %d rows, want %d", len(after), len(before))
	}

	if got := f.add(t, ops.AddGenreRequest{Name: strings.Repeat("z", 64)}); got.ID != 771 {
		t.Errorf("a name of 64 bytes is row %d, want 771", got.ID)
	}
}

// TestAddGenreLimits: the list takes 1,000 rows and 5,000 names.
// Fixture state: a list one short of each limit in turn.
func TestAddGenreLimits(t *testing.T) {
	for _, tt := range []struct{ name, fill string }{
		{"rows", `WITH RECURSIVE n(i) AS (SELECT 768 UNION ALL SELECT i + 1 FROM n WHERE i < 999)
			INSERT INTO genres (id, name, name_key, ticked) SELECT i, 'Filler ' || i, 'filler' || i, 1 FROM n`},
		{"names", `WITH RECURSIVE n(i) AS (SELECT 1601 UNION ALL SELECT i + 1 FROM n WHERE i < 4999)
			INSERT INTO genre_names (name_key, genre_id) SELECT 'filler' || i, 14 FROM n`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(t, tt.fill)
			f.add(t, ops.AddGenreRequest{Name: "The Last"})
			before := f.list(t)
			_, err := f.s.AddGenre(t.Context(), actor(f.june), ops.AddGenreRequest{Name: "One More"})
			refused(t, "an add to a full list", err, ops.CodeInvalidRequest, "genre_list_full")
			if after := f.list(t); !slices.Equal(after, before) {
				t.Errorf("a refused add changed the list: %d rows, want %d", len(after), len(before))
			}
		})
	}
}

// TestAddGenreIsOneChange: an add that fails at a later album leaves the
// list and the albums before it as they were. Fixture state: an album
// the new name reaches, and one whose kept names can't be read.
func TestAddGenreIsOneChange(t *testing.T) {
	f := newFixture(t)
	f.album(t, f.library, "Zambia", "", "zamrock")
	broken := f.album(t, f.library, "Broken", "", "zamrock")
	f.write(t, `UPDATE albums SET mb_genres = '{"album":3}' WHERE id = ?`, broken)
	before := f.list(t)
	if _, err := f.s.AddGenre(t.Context(), actor(f.june), ops.AddGenreRequest{Name: "Zamrock", GenreID: new(int64(14))}); err == nil {
		t.Fatal("the add passed over an album it could not read")
	}
	if after := f.list(t); !slices.Equal(after, before) {
		t.Errorf("a failed add left %d rows, want %d", len(after), len(before))
	}
}

// TestSetStyleTicked: a tick changes its style's row and nothing else.
// Fixture state: Trip Hop unticked, with an album that has it, and a
// store that refuses any write to an album or its genres.
//
// Mutation: tick-writes-albums, a tick picks every album's genres again.
func TestSetStyleTicked(t *testing.T) {
	f := newFixture(t)
	tripper := f.album(t, f.library, "Tripper", "", "trip hop")
	// Without its rows the album's pick differs from what it has, so a
	// tick that picks again has something to write.
	f.write(t, `DELETE FROM album_genres WHERE album_id = ?`, tripper)
	for _, on := range []string{"UPDATE ON albums", "INSERT ON album_genres", "UPDATE ON album_genres", "DELETE ON album_genres"} {
		f.write(t, fmt.Sprintf(`CREATE TRIGGER "no %s" BEFORE %s BEGIN SELECT RAISE(ABORT, 'a tick wrote an album'); END`, on, on))
	}
	before := f.list(t)

	f.tick(t, 256, true)
	want := slices.Clone(before)
	i := slices.Index(want, "genre 256|Trip Hop|triphop|5|0")
	if i < 0 {
		t.Fatal("Trip Hop does not start unticked under Electronic")
	}
	want[i] = "genre 256|Trip Hop|triphop|5|1"
	if got := f.list(t); !slices.Equal(got, want) {
		t.Error("ticking Trip Hop changed more than its own tick, or did not change it")
	}

	for _, style := range []int64{14, 0, 9999} {
		for _, ticked := range []bool{false, true} {
			_, err := f.s.SetStyleTicked(t.Context(), actor(f.june), ops.SetStyleTickedRequest{StyleID: style, Ticked: ticked})
			refused(t, fmt.Sprintf("ticking %d %t", style, ticked), err, ops.CodeInvalidRequest, "")
		}
	}
	_, err := f.s.SetStyleTicked(t.Context(), actor(f.mara), ops.SetStyleTickedRequest{StyleID: 256})
	refused(t, "a member's tick", err, ops.CodeForbidden, "")
	if got := f.list(t); !slices.Equal(got, want) {
		t.Error("a refused tick changed the list")
	}

	f.tick(t, 256, false)
	if got := f.list(t); !slices.Equal(got, before) {
		t.Error("unticking Trip Hop did not put the list back")
	}
}

// TestBusyStore: a write that can't have the store in time answers busy.
func TestBusyStore(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := f.s.SetStyleTicked(ctx, actor(f.june), ops.SetStyleTickedRequest{StyleID: 256, Ticked: true})
	refused(t, "a tick out of time", err, ops.CodeUnavailable, ops.DetailBusy)
}
