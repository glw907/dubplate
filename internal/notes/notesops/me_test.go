package notesops

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/queue/queueops"
	"github.com/glw907/dubplate/internal/store"
)

// Mutation: counts-hidden counts the reports on albums the admin cannot
// see.
func TestGetMeWaiting(t *testing.T) {
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	now := func() time.Time { return time.UnixMicro(1_796_083_200_000_000) }
	me, waiting := New(h, now), queueops.New(h, func(context.Context) (time.Duration, error) { return time.Hour, nil }, now)

	mara, june := id.New(), id.New()
	actor := func(user id.ID) identity.Actor {
		return identity.NetworkActor(identity.Identity{Address: "caller@example.invalid", UserID: identity.UserID(user),
			Username: "caller", Channel: identity.ChannelCookie}, now(), "192.0.2.1")
	}
	body := func(user id.ID, p ops.Privilege) string {
		t.Helper()
		got, err := me.GetMe(t.Context(), actor(user), p, ops.GetMeRequest{})
		if err != nil {
			t.Fatalf("GetMe: %v", err)
		}
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	update := func(fn func(ctx context.Context, tx *store.Tx) error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		if err := h.Update(ctx, fn); err != nil {
			t.Fatalf("update: %v", err)
		}
	}

	update(func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at) VALUES
			(?, 'mara@example.invalid', 'Mara', 'mara.member', 0, 1, 1), (?, 'june@example.invalid', 'June', 'june.admin', 1, 1, 1)`, mara, june)
		return err
	})
	if got, want := body(june, ops.PrivilegeAdmin), `{"display_name":"June","admin":true,"waiting":0}`; got != want {
		t.Errorf("with nothing waiting an admin's get_me = %s, want %s", got, want)
	}

	library, shelf := id.New(), id.New()
	var albums []id.ID
	update(func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES
			(?, 'Library', ?, ?, 'group', 'server'), (?, 'Shelf', ?, ?, 'private', 'server')`,
			library, []byte("library"), june, shelf, []byte("shelf"), mara); err != nil {
			return err
		}
		submission := func(coll id.ID, state string) (id.ID, error) {
			sub := id.New()
			_, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source,
				declared_bytes, reserved_bytes, created_at, updated_at) VALUES (?, ?, ?, 'album', 'files', ?, 'vinyl', 1, 0, 1, 1)`, sub, mara, coll, state)
			return sub, err
		}
		for i, coll := range []id.ID{library, library, shelf} {
			sub, err := submission(coll, "admitted")
			if err != nil {
				return err
			}
			a := catalog.Album{ID: id.New(), Collection: coll, Submission: sub, User: identity.UserID(mara), Source: "vinyl",
				AlbumKey: bytes.Repeat([]byte{byte(i)}, 32), RelDir: sub.String(), Title: "Super Ape", Artist: "The Upsetters",
				TitleSortKey: "super ape", ArtistSortKey: "the upsetters", DiscTotal: 1}
			if err := catalog.AddAlbum(ctx, tx, a, 1); err != nil {
				return err
			}
			albums = append(albums, a.ID)
		}
		for _, state := range []string{"asked", "asked", "asked", "matching"} {
			sub, err := submission(library, state)
			if err != nil {
				return err
			}
			if err := queue.OpenAsk(ctx, tx, identity.UserID(mara), sub, "", 1); err != nil {
				return err
			}
			if state == "matching" {
				if err := queue.NameRelease(ctx, tx, sub, identity.UserID(june), 2); err != nil {
					return err
				}
			}
		}
		return nil
	})
	for _, album := range albums {
		if _, err := waiting.ReportProblem(t.Context(), actor(mara), ops.ReportProblemRequest{AlbumID: album, Kind: "audio"}); err != nil {
			t.Fatalf("ReportProblem: %v", err)
		}
	}

	list, err := waiting.ListWaiting(t.Context(), actor(june), ops.PrivilegeAdmin, ops.ListWaitingRequest{})
	if err != nil || len(list.Asks) != 3 || len(list.Reports) != 2 {
		t.Fatalf("list_waiting shows %d asks and %d reports (%v), want 3 and 2", len(list.Asks), len(list.Reports), err)
	}
	if got, want := body(june, ops.PrivilegeAdmin), `{"display_name":"June","admin":true,"waiting":5}`; got != want {
		t.Errorf("an admin's get_me = %s, want %s", got, want)
	}
	if got, want := body(mara, ops.PrivilegeMember), `{"display_name":"Mara","admin":false}`; got != want {
		t.Errorf("a member's get_me = %s, want %s", got, want)
	}
}
