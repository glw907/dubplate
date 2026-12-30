//go:build rendered

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// renderedAlbumsRows are every row of "Your albums": a member's and an
// admin's.
var renderedAlbumsRows = slices.Concat(renderedAlbumsMemberRows, renderedAlbumsAdminRows)

// renderedAlbumsAdminRows are the rows of an admin's view of "Your
// albums", which web/scripts/rendered/albums-admin.ts reports. The first
// one signs the fixture admin in and the rest share its session, so the
// module spends two consumptions: that one and the member row's.
var renderedAlbumsAdminRows = []renderedRow{
	{id: "albums-admin/albums-admin-390", consumptions: 1},
	{id: "albums-admin/albums-admin-1280"},
	{id: "albums-admin/albums-admin-edit-390"},
	{id: "albums-admin/albums-admin-edit-1280"},
	{id: "albums-admin/member", consumptions: 1},
	{id: "albums-admin/more"},
	{id: "albums-admin/search"},
	{id: "albums-admin/search-overtaken"},
	{id: "albums-admin/tabs"},
	{id: "albums-admin/note-in-both-lists"},
	{id: "albums-admin/draft"},
	{id: "albums-admin/lost-write"},
	{id: "albums-admin/failure-follows-its-form"},
	{id: "albums-admin/demoted"},
	{id: "albums-admin/read-refused"},
	{id: "albums-admin/session-ended"},
	{id: "albums-admin/narrow"},
	{id: "albums-admin/real-server"},
}

// renderedAlbumsMemberRows are the rows of a member's "Your albums",
// which web/scripts/rendered/albums.ts reports. Each signs one fixture member
// in once, spending one consumption of a link the capture mint answers.
var renderedAlbumsMemberRows = []renderedRow{
	{id: "albums/albums-390", consumptions: 1},
	{id: "albums/albums-1280", consumptions: 1},
	{id: "albums/albums-write-390", consumptions: 1},
	{id: "albums/albums-write-1280", consumptions: 1},
	{id: "albums/albums-edit-390", consumptions: 1},
	{id: "albums/albums-edit-1280", consumptions: 1},
	{id: "albums/albums-edit-night-1280", consumptions: 1},
	{id: "albums/albums-near-limit-390", consumptions: 1},
	{id: "albums/albums-near-limit-1280", consumptions: 1},
	{id: "albums/albums-too-long-390", consumptions: 1},
	{id: "albums/albums-too-long-1280", consumptions: 1},
	{id: "albums/albums-saved-390", consumptions: 1},
	{id: "albums/albums-saved-1280", consumptions: 1},
	{id: "albums/albums-empty-390", consumptions: 1},
	{id: "albums/albums-empty-1280", consumptions: 1},
	{id: "albums/field-grows", consumptions: 1},
	{id: "albums/count", consumptions: 1},
	{id: "albums/too-long-sends-nothing", consumptions: 1},
	{id: "albums/save-and-remove", consumptions: 1},
	{id: "albums/write-refused", consumptions: 1},
	{id: "albums/session-ended", consumptions: 1},
	{id: "albums/in-flight", consumptions: 1},
	{id: "albums/draft", consumptions: 1},
	{id: "albums/list-moved", consumptions: 1},
	{id: "albums/list-moves-between-reads", consumptions: 1},
	{id: "albums/more-refused", consumptions: 1},
	{id: "albums/more-session-ended", consumptions: 1},
	{id: "albums/narrow", consumptions: 1},
	{id: "albums/row-shape", consumptions: 1},
	{id: "albums/meta-line", consumptions: 1},
	{id: "albums/real-server", consumptions: 1},
}

// renderedAlbumCount is how many albums the fixture admin added: one
// full page of list_my_albums and two more.
const renderedAlbumCount = 52

// renderedSearchAlbum is the fixture album titled "Lantern Rock" in
// place of its number, since a search skips a word as short as a number.
const renderedSearchAlbum = 7

// seedRenderedAlbums writes renderedAlbumCount admitted albums the
// fixture admin added into the store under stateDir, "Album 52" the
// newest, so the page's real-server row reads two pages and writes a
// note through the real operations. The fixture member added none, which
// the empty scene needs.
func seedRenderedAlbums(t *testing.T, stateDir string) {
	t.Helper()
	h, err := store.OpenWrite(t.Context(), stateDir, testBackupBusy)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var admin id.ID
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE address = ?`, renderedAdminAddress).Scan(&admin); err != nil {
			return err
		}
		coll := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
			VALUES (?, 'albums-fixture', CAST('albums-fixture' AS BLOB), ?, 'group', 'server')`, coll, admin); err != nil {
			return err
		}
		for i := 1; i <= renderedAlbumCount; i++ {
			sub, title := id.New(), fmt.Sprintf("Album %02d", i)
			if i == renderedSearchAlbum {
				title = "Lantern Rock"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
				declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'vinyl', 0, 0, ?, ?)`, sub, admin, coll, i, i); err != nil {
				return err
			}
			key := sha256.Sum256([]byte(title))
			if _, err := tx.Exec(ctx, `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir,
				title, artist, title_sort_key, artist_sort_key, disc_total, admitted_at)
				VALUES (?, ?, ?, 'album', ?, 'vinyl', ?, CAST(? AS BLOB), ?, 'Fixture Artist', ?, 'fixture artist', 1, ?)`,
				id.New(), coll, sub, admin, key[:], "Fixture Artist/"+title, title, title, i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the admin's albums: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close the store: %v", err)
	}
}

// TestRenderedAlbums runs a member's rows of "Your albums" alone, on the same
// fixture server TestRendered builds, with DUBPLATE_RENDERED_ONLY=albums.
// Fixture state: the scene rows sign in as the member and answer
// list_my_albums, set_album_note, and get_me themselves with the
// mockup's albums, but the empty ones reach the real server, where the
// member added no album. The real-server row signs in as the admin, who
// added renderedAlbumCount, and intercepts nothing.
func TestRenderedAlbums(t *testing.T) {
	runRenderedAlone(t, "albums", renderedAlbumsMemberRows)
}

// TestRenderedAlbumsAdmin runs the rows of an admin's view of "Your
// albums" alone, on the same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=albums-admin. Fixture state: the rows sign in as
// the admin and answer list_my_albums, set_album_note, and get_me
// themselves, over the mockup's albums from three members or a numbered
// list, and the member row does so for the member. The real-server row
// intercepts nothing and finds the renderedAlbumCount albums the admin
// added.
func TestRenderedAlbumsAdmin(t *testing.T) {
	runRenderedAlone(t, "albums-admin", renderedAlbumsAdminRows)
}
