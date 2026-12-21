package subsonic

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// starredItem is the part of a song, album, or artist a stars test reads.
type starredItem struct {
	ID         string `json:"id"`
	Starred    string `json:"starred"`
	UserRating int    `json:"userRating"`
}

type starredLists struct {
	Artist []starredItem `json:"artist"`
	Album  []starredItem `json:"album"`
	Song   []starredItem `json:"song"`
}

// starsAnswer is one JSON answer the stars tests read.
type starsAnswer struct {
	Response struct {
		Status   string        `json:"status"`
		Starred  *starredLists `json:"starred"`
		Starred2 *starredLists `json:"starred2"`
		Album    *struct {
			starredItem
			Song []starredItem `json:"song"`
		} `json:"album"`
		Song      *starredItem `json:"song"`
		AlbumList *struct {
			Album []starredItem `json:"album"`
		} `json:"albumList"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"subsonic-response"`
}

func readStarsAnswer(t *testing.T, body string) starsAnswer {
	t.Helper()
	var a starsAnswer
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return a
}

func itemIDs(list []starredItem) []string {
	out := []string{}
	for _, v := range list {
		out = append(out, v.ID)
	}
	return out
}

// wantOK checks body is an ok answer.
func wantOK(t *testing.T, body string) {
	t.Helper()
	if a := readStarsAnswer(t, body); a.Response.Status != "ok" {
		t.Fatalf("answer = %s, want ok", body)
	}
}

// starsFixture is the member-state fixture with its clock fixed at now,
// which a test moves, so a star's time is literal.
type starsFixture struct {
	*memberState
	now time.Time
}

func openStars(t *testing.T) *starsFixture {
	t.Helper()
	f := &starsFixture{memberState: openMemberState(t), now: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}
	f.server.cfg.Now = func() time.Time { return f.now }
	return f
}

// TestStars proves star, unstar, setRating, getStarred, getStarred2,
// getAlbumList's starred and highest, and the starred and userRating
// fields on getAlbum and getSong. Fixture state: the member-state
// library with its clock fixed, then moved five minutes; Blue Train is in the group Library both
// members see, the Demo Tape is member's private shelf, and Secret
// Sessions other's. Subtests run in order and build on one store.
//
// Mutations: another member's star shown; a partial batch committed;
// rating 6 stored.
func TestStars(t *testing.T) {
	f := openStars(t)
	const at = "2026-12-20T10:00:00Z"

	t.Run("a star of a song, an album, and an artist lists for the starrer", func(t *testing.T) {
		wantOK(t, f.as("member", "star?f=json&id="+f.blueOne.String()+"&albumId="+f.blueTrain.String()+
			"&artistId="+f.coltrane.String()))
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil {
			t.Fatal("getStarred2 answered no starred2")
		}
		want := starredLists{
			Artist: []starredItem{{ID: f.coltrane.String(), Starred: at}},
			Album:  []starredItem{{ID: f.blueTrain.String(), Starred: at}},
			Song:   []starredItem{{ID: f.blueOne.String(), Starred: at}},
		}
		if !slices.Equal(got.Artist, want.Artist) || !slices.Equal(got.Album, want.Album) || !slices.Equal(got.Song, want.Song) {
			t.Errorf("getStarred2 = %+v, want %+v", *got, want)
		}
		v1 := readStarsAnswer(t, f.as("member", "getStarred?f=json")).Response.Starred
		if v1 == nil || !slices.Equal(v1.Artist, want.Artist) || !slices.Equal(v1.Album, want.Album) ||
			!slices.Equal(v1.Song, want.Song) {
			t.Errorf("getStarred = %+v, want %+v", v1, want)
		}
	})

	t.Run("a star shows on getAlbum for the starrer alone", func(t *testing.T) {
		mine := readStarsAnswer(t, f.as("member", "getAlbum?f=json&id="+f.blueTrain.String())).Response.Album
		if mine == nil || mine.Starred != at || len(mine.Song) != 2 || mine.Song[0].Starred != at || mine.Song[1].Starred != "" {
			t.Errorf("member's getAlbum = %+v, want the album and its first song starred at %s", mine, at)
		}
		theirs := f.as("other", "getAlbum?f=json&id="+f.blueTrain.String())
		if strings.Contains(theirs, `"starred"`) {
			t.Errorf("other's getAlbum carries member's star:\n%s", theirs)
		}
		empty := `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"test",` +
			`"openSubsonic":true,"starred2":{"artist":[],"album":[],"song":[]}}}`
		if got := f.as("other", "getStarred2?f=json"); got != empty {
			t.Errorf("other's getStarred2 =\n%s\nwant\n%s", got, empty)
		}
	})

	t.Run("an album and its artist star by id, and list newest first", func(t *testing.T) {
		f.now = f.now.Add(5 * time.Minute)
		wantOK(t, f.as("member", "star?f=json&id="+f.demoTape.String()+"&id="+f.nightOwls.String()))
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil || !slices.Equal(itemIDs(got.Album), []string{f.demoTape.String(), f.blueTrain.String()}) ||
			!slices.Equal(itemIDs(got.Artist), []string{f.nightOwls.String(), f.coltrane.String()}) {
			t.Errorf("getStarred2 = %+v, want the Demo Tape and Blue Train, Night Owls and Coltrane", got)
		}
		list := readStarsAnswer(t, f.as("member", "getAlbumList?f=json&type=starred")).Response.AlbumList
		if list == nil || !slices.Equal(itemIDs(list.Album), []string{f.demoTape.String(), f.blueTrain.String()}) {
			t.Errorf("member's starred list = %+v, want the Demo Tape then Blue Train", list)
		}
		theirs := readStarsAnswer(t, f.as("other", "getAlbumList?f=json&type=starred")).Response.AlbumList
		if theirs == nil || len(theirs.Album) != 0 {
			t.Errorf("other's starred list = %+v, want none", theirs)
		}
	})

	t.Run("a music folder narrows the starred lists", func(t *testing.T) {
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json&musicFolderId=1")).Response.Starred2
		if got == nil || !slices.Equal(itemIDs(got.Album), []string{f.blueTrain.String()}) ||
			!slices.Equal(itemIDs(got.Artist), []string{f.coltrane.String()}) ||
			!slices.Equal(itemIDs(got.Song), []string{f.blueOne.String()}) {
			t.Errorf("getStarred2 in the Library = %+v, want Blue Train, Coltrane, and its first song", got)
		}
		list := readStarsAnswer(t, f.as("member", "getAlbumList?f=json&type=starred&musicFolderId=2")).Response.AlbumList
		if list == nil || !slices.Equal(itemIDs(list.Album), []string{f.demoTape.String()}) {
			t.Errorf("member's starred list on the Demo Tape shelf = %+v, want the Demo Tape", list)
		}
		wantError(t, f.as("member", "getStarred2?f=json&musicFolderId=3"), 70, notFoundMessage)
		page := readStarsAnswer(t, f.as("member", "getAlbumList?f=json&type=starred&size=1&offset=1")).Response.AlbumList
		if page == nil || !slices.Equal(itemIDs(page.Album), []string{f.blueTrain.String()}) {
			t.Errorf("member's starred list, second page of one = %+v, want Blue Train", page)
		}
	})

	t.Run("unstar removes", func(t *testing.T) {
		wantOK(t, f.as("member", "unstar?f=json&id="+f.blueOne.String()+"&albumId="+f.demoTape.String()))
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil || len(got.Song) != 0 || !slices.Equal(itemIDs(got.Album), []string{f.blueTrain.String()}) {
			t.Errorf("after unstar, getStarred2 = %+v, want no song and Blue Train alone", got)
		}
	})

	t.Run("a batch with an unknown or private id stars nothing", func(t *testing.T) {
		for _, q := range []string{
			"id=" + f.blueTwo.String() + "&id=" + mustID("0f000000000000000000000000000009").String(),
			"id=" + f.blueTwo.String() + "&id=" + f.secretOne.String(),
			"id=" + f.blueTwo.String() + "&albumId=" + f.secret.String(),
			"id=" + f.blueTwo.String() + "&artistId=" + f.blueOne.String(),
			"id=" + f.blueTwo.String() + "&id=not-an-id",
		} {
			wantError(t, f.as("member", "star?f=json&"+q), 70, notFoundMessage)
		}
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil || len(got.Song) != 0 {
			t.Errorf("after refused batches, getStarred2 = %+v, want no song", got)
		}
		wantError(t, f.as("member", "unstar?f=json&id="+f.coltrane.String()+"&id="+f.secretOne.String()), 70, notFoundMessage)
		got = readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil || !slices.Equal(itemIDs(got.Artist), []string{f.nightOwls.String(), f.coltrane.String()}) {
			t.Errorf("after a refused unstar, artists = %+v, want Night Owls and Coltrane", got)
		}
	})

	t.Run("no id answers error 10", func(t *testing.T) {
		wantError(t, f.as("member", "star?f=json"), 10, "Required parameter is missing: id.")
		wantError(t, f.as("member", "unstar?f=json"), 10, "Required parameter is missing: id.")
		wantError(t, f.as("member", "setRating?f=json&rating=3"), 10, "Required parameter is missing: id.")
		wantError(t, f.as("member", "setRating?f=json&id="+f.blueOne.String()), 10, "Required parameter is missing: rating.")
	})

	t.Run("each member reads their own rating", func(t *testing.T) {
		wantOK(t, f.as("member", "setRating?f=json&id="+f.blueOne.String()+"&rating=2"))
		wantOK(t, f.as("other", "setRating?f=json&id="+f.blueOne.String()+"&rating=5"))
		for _, tt := range []struct {
			user string
			want int
		}{{"member", 2}, {"other", 5}} {
			got := readStarsAnswer(t, f.as(tt.user, "getSong?f=json&id="+f.blueOne.String())).Response.Song
			if got == nil || got.UserRating != tt.want {
				t.Errorf("%s's getSong = %+v, want userRating %d", tt.user, got, tt.want)
			}
		}
	})

	t.Run("highest orders by the member's own ratings", func(t *testing.T) {
		wantOK(t, f.as("member", "setRating?f=json&id="+f.demoTape.String()+"&rating=3"))
		wantOK(t, f.as("member", "setRating?f=json&id="+f.blueTrain.String()+"&rating=2"))
		wantOK(t, f.as("other", "setRating?f=json&id="+f.blueTrain.String()+"&rating=5"))
		wantOK(t, f.as("other", "setRating?f=json&id="+f.secret.String()+"&rating=1"))
		for _, tt := range []struct {
			user string
			want []string
		}{
			{"member", []string{f.demoTape.String(), f.blueTrain.String()}},
			{"other", []string{f.blueTrain.String(), f.secret.String()}},
		} {
			list := readStarsAnswer(t, f.as(tt.user, "getAlbumList?f=json&type=highest")).Response.AlbumList
			if list == nil || !slices.Equal(itemIDs(list.Album), tt.want) {
				t.Errorf("%s's highest = %+v, want %v", tt.user, list, tt.want)
			}
		}
		album := readStarsAnswer(t, f.as("member", "getAlbum?f=json&id="+f.blueTrain.String())).Response.Album
		if album == nil || album.UserRating != 2 {
			t.Errorf("member's getAlbum = %+v, want userRating 2", album)
		}
	})

	t.Run("rating 0 clears the caller's rating alone", func(t *testing.T) {
		wantOK(t, f.as("member", "setRating?f=json&id="+f.blueOne.String()+"&rating=0"))
		if got := f.as("member", "getSong?f=json&id="+f.blueOne.String()); strings.Contains(got, `"userRating"`) {
			t.Errorf("member's getSong after a clear carries a rating:\n%s", got)
		}
		got := readStarsAnswer(t, f.as("other", "getSong?f=json&id="+f.blueOne.String())).Response.Song
		if got == nil || got.UserRating != 5 {
			t.Errorf("other's getSong = %+v, want userRating 5", got)
		}
	})

	t.Run("a rating outside 0 to 5 answers error 0 and stores nothing", func(t *testing.T) {
		for _, r := range []string{"6", "-1", "high"} {
			wantError(t, f.as("other", "setRating?f=json&id="+f.blueOne.String()+"&rating="+r), 0,
				"Invalid value for parameter: rating.")
		}
		got := readStarsAnswer(t, f.as("other", "getSong?f=json&id="+f.blueOne.String())).Response.Song
		if got == nil || got.UserRating != 5 {
			t.Errorf("other's getSong after refused ratings = %+v, want userRating 5", got)
		}
		wantError(t, f.as("member", "setRating?f=json&id="+f.secretOne.String()+"&rating=4"), 70, notFoundMessage)
	})

	t.Run("an offset past every album answers an empty page", func(t *testing.T) {
		for _, kind := range []string{"starred", "highest"} {
			list := readStarsAnswer(t, f.as("member",
				"getAlbumList?f=json&type="+kind+"&size=10&offset=9223372036854775807")).Response.AlbumList
			if list == nil || len(list.Album) != 0 {
				t.Errorf("%s with the largest offset = %+v, want an empty list", kind, list)
			}
		}
	})

	t.Run("a star or a rating on an item later hidden leaves every list", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE collections SET visibility = 'private' WHERE name = 'Library'`)
			return err
		})
		if err != nil {
			t.Fatalf("hide the Library: %v", err)
		}
		got := readStarsAnswer(t, f.as("member", "getStarred2?f=json")).Response.Starred2
		if got == nil || len(got.Album) != 0 || !slices.Equal(itemIDs(got.Artist), []string{f.nightOwls.String()}) ||
			len(got.Song) != 0 {
			t.Errorf("member's getStarred2 with the Library hidden = %+v, want Night Owls alone", got)
		}
		for _, tt := range []struct{ kind, want string }{{"starred", ""}, {"highest", f.demoTape.String()}} {
			list := readStarsAnswer(t, f.as("member", "getAlbumList?f=json&type="+tt.kind)).Response.AlbumList
			want := []string{}
			if tt.want != "" {
				want = []string{tt.want}
			}
			if list == nil || !slices.Equal(itemIDs(list.Album), want) {
				t.Errorf("member's %s with the Library hidden = %+v, want %v", tt.kind, list, want)
			}
		}
	})
}
