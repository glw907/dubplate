package pictures

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// openStore returns a write handle on a fresh, migrated store.
func openStore(t *testing.T) *store.Handle {
	t.Helper()
	dir := t.TempDir()
	created, err := store.OpenServe(context.Background(), dir, store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatal(err)
	}
	h, err := store.OpenWrite(context.Background(), dir, 5*time.Second)
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

// storedValue returns the value of key's stored row, or "" and false
// when the store holds none.
func storedValue(t *testing.T, h *store.Handle, reg *config.Registry, key string) (string, bool) {
	t.Helper()
	ev, err := settings.Evaluate(context.Background(), h, reg, nil)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	for _, o := range ev.Outcomes {
		if o.Key == key && o.Stored != nil {
			return o.Stored.Value, true
		}
	}
	return "", false
}

// TestListSettingsRoundTrip writes a reordered cover order as an admin
// whose sign-in is a day old, well past any re-authentication window,
// and reads it back from the store. The write passes no guard and
// answers not sensitive, which is what lets the admin seam skip the
// fresh sign-in. A list naming a source outside the set is refused and
// leaves the stored row as it was.
func TestListSettingsRoundTrip(t *testing.T) {
	const key = "DUBPLATE_PICTURES_COVER_ORDER"
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	reg := config.NewRegistry()
	Register(reg)
	h := openStore(t)
	admin := identity.NetworkActor(identity.Identity{
		Address: "admin@example.org", UserID: identity.UserID(id.New()), Username: "admin", Channel: identity.ChannelCookie,
	}, now.Add(-24*time.Hour), "192.0.2.1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const reordered = "deezer,files,cover_art_archive,discogs"
	res, err := settings.Set(ctx, h, reg, nil, admin, nil, key, reordered, now)
	if err != nil {
		t.Fatalf("Set(%q): %v", reordered, err)
	}
	if !res.Written || res.Source != settings.SourceAdmin || res.Value != reordered {
		t.Errorf("Set result = %+v, want written by admin with %q", res, reordered)
	}
	if res.Sensitive {
		t.Errorf("Set result Sensitive = true, want a write with no fresh sign-in")
	}
	if got, ok := storedValue(t, h, reg, key); !ok || got != reordered {
		t.Fatalf("stored %s = %q (present %v), want %q", key, got, ok, reordered)
	}

	_, err = settings.Set(ctx, h, reg, nil, admin, nil, key, "deezer,tidal", now)
	if !errors.Is(err, settings.ErrInvalidValue) {
		t.Fatalf("Set with an unknown source = %v, want ErrInvalidValue", err)
	}
	keyed, ok := errors.AsType[*config.KeyError](err)
	if !ok || keyed.Key != key {
		t.Errorf("Set with an unknown source = %v, want a *KeyError naming %s", err, key)
	}
	if got, _ := storedValue(t, h, reg, key); got != reordered {
		t.Errorf("stored %s after a refused write = %q, want it left at %q", key, got, reordered)
	}
}
