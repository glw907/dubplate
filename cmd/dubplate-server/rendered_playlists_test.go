//go:build rendered

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// renderedPlaylistsRows are the rows of "Playlists", which
// web/scripts/rendered/playlists.ts reports. Each signs one fixture
// member in once, but the real-server row, which signs in both.
var renderedPlaylistsRows = []renderedRow{
	{id: "playlists/playlists-390", consumptions: 1},
	{id: "playlists/playlists-1280", consumptions: 1},
	{id: "playlists/playlists-who-390", consumptions: 1},
	{id: "playlists/playlists-who-1280", consumptions: 1},
	{id: "playlists/playlists-who-night-1280", consumptions: 1},
	{id: "playlists/playlists-saved-390", consumptions: 1},
	{id: "playlists/playlists-saved-1280", consumptions: 1},
	{id: "playlists/playlists-leave-390", consumptions: 1},
	{id: "playlists/playlists-leave-1280", consumptions: 1},
	{id: "playlists/playlists-alone-390", consumptions: 1},
	{id: "playlists/playlists-alone-1280", consumptions: 1},
	{id: "playlists/playlists-empty-390", consumptions: 1},
	{id: "playlists/playlists-empty-1280", consumptions: 1},
	{id: "playlists/editors-save-as-one", consumptions: 1},
	{id: "playlists/leave-asks-first", consumptions: 1},
	{id: "playlists/save-refused", consumptions: 1},
	{id: "playlists/leave-refused", consumptions: 1},
	{id: "playlists/session-ended", consumptions: 1},
	{id: "playlists/in-flight", consumptions: 1},
	{id: "playlists/draft", consumptions: 1},
	{id: "playlists/keyboard", consumptions: 1},
	{id: "playlists/narrow", consumptions: 1},
	{id: "playlists/long-names", consumptions: 1},
	{id: "playlists/covers-and-lengths", consumptions: 1},
	{id: "playlists/real-server", consumptions: 2},
}

// seedRenderedPlaylist writes one playlist the fixture admin owns into
// the store under stateDir: "Fixture playlist", with no editors, holding
// a 90-second song from each of three of the albums [seedRenderedAlbums]
// wrote. The fixture member owns none and edits none, which the empty
// scene needs.
func seedRenderedPlaylist(t *testing.T, stateDir string) {
	t.Helper()
	h, err := store.OpenWrite(t.Context(), stateDir, testBackupBusy)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		list := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at)
			SELECT ?, id, 'Fixture playlist', '', 0, 1, 1 FROM users WHERE address = ?`, list, renderedAdminAddress); err != nil {
			return err
		}
		for i := range 3 {
			track, album := id.New(), fmt.Sprintf("Album %02d", i+1)
			if _, err := tx.Exec(ctx, `INSERT INTO tracks (id, album_id, collection_id, rel_path, disc, track, title, artist,
				title_sort_key, audio_key, file_hash, size, sample_rate, bits_per_sample, channels, samples)
				SELECT ?, id, collection_id, CAST('Fixture Artist/' || title || '/01 Song.flac' AS BLOB), 1, 1, 'Song', 'Fixture Artist',
				'song', randomblob(16), zeroblob(32), 0, 44100, 16, 2, 44100 * 90 FROM albums WHERE title = ?`, track, album); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO playlist_entries (id, playlist_id, position, track_id) VALUES (?, ?, ?, ?)`,
				id.New(), list, i, track); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed the admin's playlist: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close the store: %v", err)
	}
}

// TestRenderedPlaylists runs the rows of "Playlists" alone, on the same
// fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=playlists. Fixture state: the scene rows sign in
// as the member and answer list_playlists, set_playlist_editors,
// leave_playlist, and get_me themselves with the mockup's playlists, but
// the empty ones reach the real server, where the member may edit none.
// The real-server row intercepts nothing: the admin names the member an
// editor of the seeded playlist, and the member leaves it.
func TestRenderedPlaylists(t *testing.T) {
	runRenderedAlone(t, "playlists", renderedPlaylistsRows)
}
