package volume

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// TestMeterCountsAShare proves an answer through a share writes its
// served row against the member who made the share, under the share's
// id and no app password: the track when the answer sent the file's
// first byte, none for a range that began later, and no row for an
// answer that sent nothing. Fixture state: bo, with one share of the
// album of two tracks.
func TestMeterCountsAShare(t *testing.T) {
	f := newFixture(t, 2)
	share := id.New()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := f.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO shares (id, user_id, token, lookup, album_id, description, created_at, expires_at, pause_at)
			VALUES (?, ?, randomblob(16), randomblob(32), ?, '', 1, 2, 50)`, share, f.bo, f.album)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	serveShare := func(track id.ID, header http.Header) {
		r := httptest.NewRequest(http.MethodGet, "/dubplate/share/t/audio/x", nil)
		maps.Copy(r.Header, header)
		counted := f.meter.CountShare(httptest.NewRecorder(), r, share, track)
		defer counted.Done()
		http.ServeContent(counted, r, "128.ogg", time.Time{}, counted.Reader(bytes.NewReader(body)))
	}
	serveShare(f.tracks[0], nil)
	serveShare(f.tracks[1], http.Header{"Range": {"bytes=500-"}})
	r := httptest.NewRequest(http.MethodHead, "/dubplate/share/t/audio/x", nil)
	counted := f.meter.CountShare(httptest.NewRecorder(), r, share, f.tracks[0])
	http.ServeContent(counted, r, "128.ogg", time.Time{}, counted.Reader(bytes.NewReader(body)))
	counted.Done()

	got, err := store.QueryAll(t.Context(), f.h, func(r *sql.Rows) (string, error) {
		var user, share, cred, track string
		var n int64
		err := r.Scan(&user, &share, &cred, &track, &n)
		return fmt.Sprintf("%s %s %s %s %d", user, share, cred, track, n), err
	}, `SELECT hex(user_id), hex(share_id), iif(credential_id IS NULL, '-', 'set'), iif(track_id IS NULL, '-', hex(track_id)), bytes
		FROM served ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		hexOf(f.bo) + " " + hexOf(share) + " - " + hexOf(f.tracks[0]) + " 1000",
		hexOf(f.bo) + " " + hexOf(share) + " - - 500",
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("served rows =\n%q\nwant\n%q", got, want)
	}
}
