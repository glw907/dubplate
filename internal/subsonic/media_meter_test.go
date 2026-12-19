package subsonic

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/volume"
)

// meterAuth signs member in through the app password cred, as the app
// password Authenticator does.
type meterAuth struct{ cred id.ID }

func (a meterAuth) Authenticate(ctx context.Context, c Credential) (Member, error) {
	m, err := memberAuth{}.Authenticate(ctx, c)
	m.AppPassword = a.cred
	return m, err
}

// TestMediaIsMetered proves each audio answer reaches the meter, counted
// against the app password the request signed in with: a stream names
// its track, a ranged stream from past the first byte names none, a
// song's download its track, and an
// album's zip its album. An error answer writes no row. Fixture state:
// the shelf, with the member holding the app password 7a7a..., and no
// served row before the first request.
//
// Mutations: the meter left out of serveOpened (no stream row); the
// album left out of the zip's source (the zip's row names neither).
func TestMediaIsMetered(t *testing.T) {
	sh := openShelf(t)
	cred := mustID("7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a7a")
	sh.update(t, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
			VALUES (?, ?, 'Amperfy', zeroblob(52), zeroblob(32), zeroblob(8), 1)`, cred, mustID("e0000000000000000000000000000001"))
		return err
	})
	s := New(Config{
		Prefix:      "/dubplate",
		Version:     "test",
		Store:       sh.h,
		LibraryRoot: sh.root,
		Now:         time.Now,
		Meter: volume.New(volume.Config{
			Store:  sh.h,
			Floor:  func(context.Context) (int, error) { return 1000, nil },
			Admins: func(context.Context) ([]string, error) { return nil, nil },
			Send:   func(context.Context, string, string, string) error { return nil },
			Now:    time.Now,
			Logger: slog.New(slog.DiscardHandler),
		}),
		Authenticator: meterAuth{cred: cred},
		Logger:        slog.New(slog.DiscardHandler),
		ClientIP:      func(*http.Request) string { return "192.0.2.7" },
	})

	original := int64(len(sh.files["library/John Coltrane/Blue Train/01 Blue Train.flac"]))
	for _, req := range []struct {
		query  string
		header []string
	}{
		{query: "stream?id=" + sh.blueOne.String()},
		{query: "stream?id=" + sh.blueOne.String(), header: []string{"Range", "bytes=10-19"}},
		{query: "download?id=" + sh.blueTwo.String()},
		{query: "download?id=" + sh.blueTrain.String()},
		{query: "stream?id=" + id.New().String()},
	} {
		if rec := media(s, http.MethodGet, req.query, req.header...); rec.Code >= 300 {
			t.Fatalf("%s = %d, want an answer", req.query, rec.Code)
		}
	}

	ids := func(v id.ID) string { return fmt.Sprintf("%X", v[:]) }
	rows, err := store.QueryAll(t.Context(), sh.h, func(r *sql.Rows) (string, error) {
		var cred, track, album string
		var n int64
		err := r.Scan(&cred, &track, &album, &n)
		return fmt.Sprintf("%s %s %s %d", cred, track, album, n), err
	}, `SELECT hex(credential_id), iif(track_id IS NULL, '-', hex(track_id)), iif(album_id IS NULL, '-', hex(album_id)), bytes
		FROM served ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	c := ids(cred)
	want := []string{
		fmt.Sprintf("%s %s - %d", c, ids(sh.blueOne), original),
		fmt.Sprintf("%s - - 10", c),
		fmt.Sprintf("%s %s - %d", c, ids(sh.blueTwo), len(sh.files["library/John Coltrane/Blue Train/02 Moment's Notice.flac"])),
	}
	// The zip's length depends on its headers, so its row is matched up
	// to the bytes.
	zip := fmt.Sprintf("%s - %s ", c, ids(sh.blueTrain))
	if len(rows) != 4 || !slices.Equal(rows[:3], want) || !strings.HasPrefix(rows[3], zip) {
		t.Errorf("served rows = %q, want %q and %q with the zip's bytes", rows, want, zip)
	}
}
