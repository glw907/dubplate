package opshttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/notes/notesops"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The note fixture's albums that are not ana's.
const (
	bensApe    = 60 // Super Ape by Lee Perry, in the group library
	bensHidden = 61 // Super Ape Returns by Lee Perry, on ben's private shelf
	dansJungle = 62 // Blackboard Jungle by Lee Perry, in the group library
)

// noteFixture is a store and a mount over it for each live member: ana
// and ben, and carol, an admin. dan is removed. Album n came in n
// minutes into December 2026. ana added albums 1 to 51 to the group
// library, each "Record n" by Artist, from vinyl; only album 51 has a
// cover. ana wrote the note on album 51, and dan the one on album 50.
type noteFixture struct {
	h *store.Handle
	memberMounts
}

func newNoteFixture(t *testing.T) *noteFixture {
	t.Helper()
	h := seededStore(t, seedNotes)
	f := &noteFixture{h: h, memberMounts: memberMounts{}}
	service := notesops.New(h, time.Now)
	for _, m := range []struct {
		name, user string
		granted    ops.Privilege
	}{{"ana", playAna, ops.PrivilegeMember}, {"ben", playBen, ops.PrivilegeMember}, {"carol", playCarol, ops.PrivilegeAdmin}} {
		who := identity.Identity{Address: m.name + "@example.com", UserID: identity.UserID(parseID(m.user)), Username: m.name + "_login", Channel: identity.ChannelCookie}
		mounted, err := NewMount(&fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, &fakeAppPasswords{}, &fakeAppPasswords{}, &fakeVolume{},
			&fakePlaylists{}, service, service, &fakeQueue{}, &fakeRepairs{}, &fakeGenres{}, testPrefix(t), grant(who, m.granted), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("NewMount: %v", err)
		}
		f.memberMounts[m.name] = mounted
	}
	return f
}

func seedNotes(ctx context.Context, tx *store.Tx) error {
	for _, u := range []struct {
		id, name, display string
		admin             int
		removed           any
	}{
		{playAna, "ana", "Ana", 0, nil}, {playBen, "ben", "Ben", 0, nil}, {playCarol, "carol", "Carol", 1, nil}, {playDan, "dan", "Dan", 0, 5},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, 1)`, parseID(u.id), u.name+"@example.com", u.display, u.name+"_login", u.admin, u.removed); err != nil {
			return err
		}
	}
	library, shelf := numbered(0xc0, 1), numbered(0xc0, 2)
	for _, c := range []struct {
		id               id.ID
		root, visibility string
	}{{library, "library", "group"}, {shelf, "shelf", "private"}} {
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES (?, ?, ?, ?, ?, 'server')`,
			c.id, c.root, []byte(c.root), parseID(playBen), c.visibility); err != nil {
			return err
		}
	}
	add := func(n byte, coll id.ID, adder, title, artist, source string, cover []byte) error {
		sub := numbered(0xb0, n)
		if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
			declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', 'admitted', ?, 1, 0, 1, 1)`,
			sub, parseID(adder), coll, source); err != nil {
			return err
		}
		return catalog.AddAlbum(ctx, tx, catalog.Album{ID: numbered(0xa0, n), Collection: coll, Submission: sub,
			User: identity.UserID(parseID(adder)), Source: source, AlbumKey: bytes.Repeat([]byte{n}, 32), RelDir: title, Title: title, Artist: artist,
			TitleSortKey: strings.ToLower(title), ArtistSortKey: strings.ToLower(artist), DiscTotal: 1, CoverHash: cover,
			Artists: []catalog.Credit{{Name: artist, SortKey: strings.ToLower(artist)}}},
			time.Date(2026, 12, 1, 0, int(n), 0, 0, time.UTC).UnixMicro())
	}
	for n := byte(1); n <= 51; n++ {
		var cover []byte
		if n == 51 {
			cover = bytes.Repeat([]byte{7}, 32)
		}
		if err := add(n, library, playAna, fmt.Sprintf("Record %d", n), "Artist", "vinyl", cover); err != nil {
			return err
		}
	}
	if err := add(bensApe, library, playBen, "Super Ape", "Lee Perry", "cd", nil); err != nil {
		return err
	}
	if err := add(bensHidden, shelf, playBen, "Super Ape Returns", "Lee Perry", "bought", nil); err != nil {
		return err
	}
	if err := add(dansJungle, library, playDan, "Blackboard Jungle", "Lee Perry", "folder_admit", nil); err != nil {
		return err
	}
	for _, n := range []struct {
		album        byte
		writer, body string
	}{{51, playAna, "Bought in Kingston.\nPlays well."}, {50, playDan, "From a removed member."}} {
		if _, err := tx.Exec(ctx, `INSERT INTO album_notes (album_id, user_id, body, updated_at) VALUES (?, ?, ?, 1)`,
			numbered(0xa0, n.album), parseID(n.writer), n.body); err != nil {
			return err
		}
	}
	return nil
}

// albumWire is album n's id on the wire.
func albumWire(n int) string { return fmt.Sprintf("a0%028x%02x", 0, n) }

// The fixture's albums as a caller reads them.
var (
	record51 = `"album_id":"a0000000000000000000000000000033","title":"Record 51","artist":"Artist","cover_hash":` + cover("7") +
		`,"added_at":"2026-12-01T00:51:00Z","source":"vinyl","note":"Bought in Kingston.\nPlays well."`
	record50 = `"album_id":"a0000000000000000000000000000032","title":"Record 50","artist":"Artist","cover_hash":null,` +
		`"added_at":"2026-12-01T00:50:00Z","source":"vinyl","note":""`
	record1 = `"album_id":"a0000000000000000000000000000001","title":"Record 1","artist":"Artist","cover_hash":null,` +
		`"added_at":"2026-12-01T00:01:00Z","source":"vinyl","note":""`
	superApe = `"album_id":"a000000000000000000000000000003c","title":"Super Ape","artist":"Lee Perry","cover_hash":null,` +
		`"added_at":"2026-12-01T01:00:00Z","source":"cd","note":""`
	superApeReturns = `"album_id":"a000000000000000000000000000003d","title":"Super Ape Returns","artist":"Lee Perry","cover_hash":null,` +
		`"added_at":"2026-12-01T01:01:00Z","source":"bought","note":""`
	jungle = `"album_id":"a000000000000000000000000000003e","title":"Blackboard Jungle","artist":"Lee Perry","cover_hash":null,` +
		`"added_at":"2026-12-01T01:02:00Z","source":"folder_admit","note":""`
)

// TestAlbumNoteOps proves list_my_albums over a real store: a member's
// own albums, newest first, 50 to a page, and an admin's list of every
// album they can see, which a member may not read.
func TestAlbumNoteOps(t *testing.T) {
	f := newNoteFixture(t)
	type page struct {
		Albums []json.RawMessage `json:"albums"`
		Total  int               `json:"total"`
	}
	list := func(t *testing.T, who, body string) page {
		t.Helper()
		code, got := f.post(who, ops.OpListMyAlbums, body)
		if code != http.StatusOK {
			t.Fatalf("%s's list_my_albums %s = %d %s, want 200", who, body, code, got)
		}
		if strings.Contains(got, "@") || strings.Contains(got, "_login") {
			t.Errorf("%s's list_my_albums %s holds an address or a username: %s", who, body, got)
		}
		var p page
		if err := json.Unmarshal([]byte(got), &p); err != nil {
			t.Fatalf("decode %s: %v", got, err)
		}
		return p
	}
	own := func(row string) string { return `{` + row + `,"yours":true,"adder_display_name":null}` }
	added := func(row, name string, yours bool) string {
		return fmt.Sprintf(`{%s,"yours":%t,"adder_display_name":"%s"}`, row, yours, name)
	}

	t.Run("a member's first page", func(t *testing.T) {
		p := list(t, "ana", `{}`)
		if len(p.Albums) != 50 || p.Total != 51 {
			t.Fatalf("the first page holds %d albums of %d, want 50 of 51", len(p.Albums), p.Total)
		}
		for i, row := range p.Albums {
			if want := `{"album_id":"` + albumWire(51-i) + `"`; !strings.HasPrefix(string(row), want) {
				t.Errorf("row %d = %s, want it to begin %s", i, row, want)
			}
		}
		// ana does not read the note a removed member left on album 50.
		for i, want := range []string{own(record51), own(record50)} {
			if got := string(p.Albums[i]); got != want {
				t.Errorf("row %d =\n%s\nwant\n%s", i, got, want)
			}
		}
	})

	for _, tt := range []struct {
		name, who, body string
		total           int
		rows            []string
	}{
		{"a member's last page", "ana", `{"offset":50}`, 51, []string{own(record1)}},
		{"past the last page", "ana", `{"offset":51}`, 51, nil},
		{"the adder's private album is theirs", "ben", `{}`, 2, []string{own(superApeReturns), own(superApe)}},
		{"an admin who added nothing", "carol", `{}`, 0, nil},
		{"an admin finds by title", "carol", `{"all":true,"search":"super ape"}`, 1, []string{added(superApe, "Ben", false)}},
		{"an admin finds by artist", "carol", `{"all":true,"search":"perry"}`, 2, []string{added(jungle, "Dan", false), added(superApe, "Ben", false)}},
		{"an admin pages a search", "carol", `{"all":true,"search":"perry","offset":1}`, 2, []string{added(superApe, "Ben", false)}},
		{"a control character in a search", "carol", `{"all":true,"search":"super\u0000ape"}`, 1, []string{added(superApe, "Ben", false)}},
		{"a search that finds nothing", "carol", `{"all":true,"search":"zzz"}`, 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := list(t, tt.who, tt.body)
			if p.Total != tt.total || len(p.Albums) != len(tt.rows) {
				t.Fatalf("answer holds %d albums of %d, want %d of %d: %s", len(p.Albums), p.Total, len(tt.rows), tt.total, p.Albums)
			}
			if p.Albums == nil {
				t.Error("albums is null, want a list")
			}
			for i, want := range tt.rows {
				if got := string(p.Albums[i]); got != want {
					t.Errorf("row %d =\n%s\nwant\n%s", i, got, want)
				}
			}
		})
	}

	t.Run("an admin's whole list", func(t *testing.T) {
		p := list(t, "carol", `{"all":true}`)
		if len(p.Albums) != 50 || p.Total != 53 {
			t.Fatalf("the first page holds %d albums of %d, want 50 of 53", len(p.Albums), p.Total)
		}
		for i, want := range []string{added(jungle, "Dan", false), added(superApe, "Ben", false), added(record51, "Ana", false)} {
			if got := string(p.Albums[i]); got != want {
				t.Errorf("row %d =\n%s\nwant\n%s", i, got, want)
			}
		}
	})

	for _, tt := range []struct {
		name, who, body string
		status          int
		want            string
	}{
		{"a member's all", "ana", `{"all":true}`, http.StatusForbidden,
			`{"error":{"code":"forbidden","reason":"only an admin lists every album"}}`},
		{"a search of the caller's own albums", "ana", `{"search":"record"}`, http.StatusBadRequest,
			`{"error":{"code":"invalid_request","reason":"search needs all"}}`},
		{"a negative offset", "ana", `{"offset":-1}`, http.StatusBadRequest,
			`{"error":{"code":"invalid_request","reason":"offset is negative"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if code, got := f.post(tt.who, ops.OpListMyAlbums, tt.body); code != tt.status || got != tt.want {
				t.Errorf("list_my_albums = %d %s, want %d %s", code, got, tt.status, tt.want)
			}
		})
	}
}

// TestAlbumNoteWrites proves who may write an album's note, what a
// write stores, and that a refused write stores nothing. Each row
// starts from the fixture's notes and reads the stored row back.
func TestAlbumNoteWrites(t *testing.T) {
	const (
		notAdder = `{"error":{"code":"forbidden","reason":"only the member who added the album or an admin writes its note"}}`
		noAlbum  = `{"error":{"code":"not_found","reason":"no album you can see has that album_id"}}`
		tooLong  = `{"error":{"code":"invalid_request","reason":"the note is longer than 500 characters","detail":"note_too_long"}}`
		noNote   = `{"error":{"code":"invalid_request","reason":"note is required"}}`
		stood    = "ana: Bought in Kingston.\nPlays well."
	)
	for _, tt := range []struct {
		name, who string
		album     int
		// note is the request's note as JSON.
		note         string
		status       int
		body, stored string
	}{
		{"the adder adds a note", "ana", 1, `"Quiet pressing."`, http.StatusOK, `{}`, "ana: Quiet pressing."},
		{"the adder replaces a note", "ana", 51, `"New."`, http.StatusOK, `{}`, "ana: New."},
		{"an admin replaces a note", "carol", 51, `"Check side B."`, http.StatusOK, `{}`, "carol: Check side B."},
		{"another member", "ben", 51, `"Mine."`, http.StatusForbidden, notAdder, stood},
		{"another member's delete", "ben", 51, `""`, http.StatusForbidden, notAdder, stood},
		{"the adder on their private album", "ben", bensHidden, `"Mine."`, http.StatusOK, `{}`, "ben: Mine."},
		{"an admin on another member's private album", "carol", bensHidden, `"Hello."`, http.StatusNotFound, noAlbum, ""},
		{"a member on another member's private album", "ana", bensHidden, `"Hello."`, http.StatusNotFound, noAlbum, ""},
		{"an album no one has", "carol", 99, `"Hello."`, http.StatusNotFound, noAlbum, ""},
		{"501 characters", "ana", 51, `"` + strings.Repeat("é", 501) + `"`, http.StatusBadRequest, tooLong, stood},
		{"far past the limit", "ana", 51, `"` + strings.Repeat("é", 5000) + `"`, http.StatusBadRequest, tooLong, stood},
		{"500 characters", "ana", 51, `"` + strings.Repeat("é", 500) + `"`, http.StatusOK, `{}`, "ana: " + strings.Repeat("é", 500)},
		{"500 characters and space around them", "ana", 51, `"  ` + strings.Repeat("é", 500) + `\n"`, http.StatusOK, `{}`, "ana: " + strings.Repeat("é", 500)},
		{"500 characters outside the basic plane", "ana", 51, `"` + strings.Repeat(`\ud83c\udfb5`, 500) + `"`, http.StatusOK, `{}`, "ana: " + strings.Repeat("🎵", 500)},
		{"empty text deletes", "ana", 51, `""`, http.StatusOK, `{}`, ""},
		{"an admin's empty text deletes", "carol", 51, `""`, http.StatusOK, `{}`, ""},
		{"blank text deletes", "ana", 51, `" \n\t "`, http.StatusOK, `{}`, ""},
		{"empty text where there is no note", "ana", 1, `""`, http.StatusOK, `{}`, ""},
		{"empty text keeps a removed member's note", "ana", 50, `""`, http.StatusOK, `{}`, "dan: From a removed member."},
		{"a note replaces a removed member's", "ana", 50, `"Mine."`, http.StatusOK, `{}`, "ana: Mine."},
		{"no note", "ana", 51, `null`, http.StatusBadRequest, noNote, stood},
		{"line breaks stay and control characters go", "ana", 1, `"One\r\ntwo\tthree\u0007\u202e."`, http.StatusOK, `{}`, "ana: One\ntwo three."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newNoteFixture(t)
			code, got := f.post(tt.who, ops.OpSetAlbumNote, `{"album_id":"`+albumWire(tt.album)+`","note":`+tt.note+`}`)
			if code != tt.status || got != tt.body {
				t.Errorf("set_album_note = %d %s, want %d %s", code, got, tt.status, tt.body)
			}
			var stored string
			err := f.h.QueryRow(t.Context(), `SELECT coalesce((SELECT lower(u.display_name) || ': ' || n.body FROM album_notes n
				JOIN users u ON u.id = n.user_id WHERE n.album_id = ?), '')`, parseID(albumWire(tt.album))).Scan(&stored)
			if err != nil {
				t.Fatalf("read the stored note: %v", err)
			}
			if stored != tt.stored {
				t.Errorf("the store holds %q, want %q", stored, tt.stored)
			}
		})
	}

	// Each mount still admits its member with the privilege they had, as
	// a session read just before the roster changed does.
	for _, tt := range []struct{ name, who, change, user string }{
		{"an admin demoted after their session was read", "carol", `UPDATE users SET admin = 0 WHERE id = ?`, playCarol},
		{"an admin removed after their session was read", "carol", `UPDATE users SET tombstoned_at = 5 WHERE id = ?`, playCarol},
		{"the adder removed after their session was read", "ana", `UPDATE users SET tombstoned_at = 5 WHERE id = ?`, playAna},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newNoteFixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, tt.change, parseID(tt.user))
				return err
			}); err != nil {
				t.Fatalf("change the roster: %v", err)
			}
			code, got := f.post(tt.who, ops.OpSetAlbumNote, `{"album_id":"`+albumWire(51)+`","note":"Late."}`)
			if code != http.StatusForbidden || got != notAdder {
				t.Errorf("set_album_note = %d %s, want 403 %s", code, got, notAdder)
			}
			var stored string
			if err := f.h.QueryRow(ctx, `SELECT body FROM album_notes WHERE album_id = ?`, parseID(albumWire(51))).Scan(&stored); err != nil {
				t.Fatalf("read the stored note: %v", err)
			}
			if stored != "Bought in Kingston.\nPlays well." {
				t.Errorf("the store holds %q, want the note as it stood", stored)
			}
		})
	}
}

// TestGetMe proves get_me names the caller by display name, says
// whether they are an admin, and holds nothing else of them.
func TestGetMe(t *testing.T) {
	f := newNoteFixture(t)
	for who, want := range map[string]string{
		"ana":   `{"display_name":"Ana","admin":false}`,
		"carol": `{"display_name":"Carol","admin":true,"waiting":0}`,
	} {
		t.Run(who, func(t *testing.T) {
			if code, got := f.post(who, ops.OpGetMe, `{}`); code != http.StatusOK || got != want {
				t.Errorf("get_me = %d %s, want 200 %s", code, got, want)
			}
		})
	}
}
