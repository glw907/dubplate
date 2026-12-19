package apppass

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// TestLoweredCap proves an admin's cap for one member: four app
// passwords made under the cap in force all stay when the cap is
// lowered to two, and the fifth create is refused; clearing the cap
// returns the member to the cap in force; a cap outside 0 to 100, or
// one for no live member, is refused and writes nothing. Fixture state:
// a store holding amy, an admin, bo, and cy, a removed member, with amy
// holding four app passwords under a cap in force of 10 and no cap of
// her own.
//
// Mutations: SetCap removes the app passwords over the new cap (amy's
// list holds two); the own cap left unwritten (the fifth create
// succeeds); a clear that writes a cap of 0 (the create after the clear
// is refused); the tombstone check dropped (cy's cap is written).
func TestLoweredCap(t *testing.T) {
	ts := newTestStore(t, mustKey(t))
	amy := ts.actor()
	bo := ts.addBo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	removed := ts.addRemoved(t, "cy").UserID()
	for _, name := range []string{"Phone", "Tablet", "Desktop", "Car"} {
		if _, err := ts.s.Create(ctx, amy, name); err != nil {
			t.Fatalf("amy's create of %s: %v", name, err)
		}
	}

	if err := ts.s.SetCap(ctx, amy, amy.UserID(), new(2)); err != nil {
		t.Fatalf("SetCap(amy, 2): %v", err)
	}
	listed, err := ts.s.List(ctx, amy)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 4 {
		t.Errorf("amy holds %d app passwords after her cap fell to 2, want all 4", len(listed))
	}
	if _, err := ts.s.Create(ctx, amy, "Watch"); !errors.Is(err, ErrCap) {
		t.Errorf("amy's fifth create under a cap of 2 = %v, want ErrCap", err)
	}
	if got, err := ts.s.Cap(ctx, amy); err != nil || got != 2 {
		t.Errorf("Cap(amy) = %d, %v; want 2", got, err)
	}

	t.Run("a cleared cap returns to the cap in force", func(t *testing.T) {
		if err := ts.s.SetCap(ctx, amy, amy.UserID(), nil); err != nil {
			t.Fatalf("SetCap(amy, nil): %v", err)
		}
		if got := ownCaps(t, ts); got != 0 {
			t.Errorf("app_password_caps holds %d rows after the clear, want 0", got)
		}
		if _, err := ts.s.Create(ctx, amy, "Watch"); err != nil {
			t.Errorf("amy's fifth create under the cap in force of 10 = %v, want nil", err)
		}
	})

	t.Run("refusals write nothing", func(t *testing.T) {
		for _, tt := range []struct {
			name  string
			user  identity.UserID
			limit int
			want  error
		}{
			{"a cap of 101", bo.UserID(), 101, ErrCapRange},
			{"a cap of -1", bo.UserID(), -1, ErrCapRange},
			{"no such member", identity.UserID(id.New()), 3, ErrNoSuchMember},
			{"a removed member", removed, 3, ErrNoSuchMember},
		} {
			if err := ts.s.SetCap(ctx, amy, tt.user, &tt.limit); !errors.Is(err, tt.want) {
				t.Errorf("%s: SetCap = %v, want %v", tt.name, err, tt.want)
			}
		}
		if got := ownCaps(t, ts); got != 0 {
			t.Errorf("app_password_caps holds %d rows after the refusals, want 0", got)
		}
	})

	t.Run("the bounds are allowed", func(t *testing.T) {
		for _, limit := range []int{0, 100} {
			if err := ts.s.SetCap(ctx, amy, bo.UserID(), &limit); err != nil {
				t.Errorf("SetCap(bo, %d) = %v, want nil", limit, err)
			}
			if got, err := ts.s.Cap(ctx, bo); err != nil || got != limit {
				t.Errorf("Cap(bo) = %d, %v; want %d", got, err, limit)
			}
		}
	})
}

// ownCaps counts the rows of app_password_caps.
func ownCaps(t *testing.T, ts *testStore) int {
	t.Helper()
	var n int
	if err := ts.h.QueryRow(t.Context(), `SELECT count(*) FROM app_password_caps`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAdminList proves the admin's list across members: every live app
// password with its member, oldest first, and the distinct addresses
// each signed in from on the 7 UTC days ending today; a removal by the
// admin takes any member's app password off the list and clears its
// secret. Fixture state: a store holding amy, who signed in from
// 192.0.2.10 on two days and 192.0.2.11 today, and from 192.0.2.12
// eight days ago; bo, who never signed in; and cy, removed while
// holding a live app password.
//
// Mutations: the window widened to 8 days (amy's count is 3); a count
// of rows rather than addresses (amy's count is 3); RemoveAny scoped to
// the actor (the admin's removal of bo's answers ErrNotFound); the
// tombstone filter dropped (cy's app password is listed).
func TestAdminList(t *testing.T) {
	ts := newTestStore(t, mustKey(t))
	amy := ts.actor()
	bo := ts.addBo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	amys, err := ts.s.Create(ctx, amy, "Amperfy")
	if err != nil {
		t.Fatal(err)
	}
	bos, err := ts.s.Create(ctx, bo, "Feishin")
	if err != nil {
		t.Fatal(err)
	}
	ts.addRemoved(t, "cy")
	// testNow's UTC day and the days around it.
	today := testNow.UTC()
	day := func(back int) string { return today.AddDate(0, 0, -back).Format(time.DateOnly) }
	if err := ts.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, u := range []struct {
			address string
			day     string
		}{
			{"192.0.2.10", day(0)}, {"192.0.2.10", day(6)}, {"192.0.2.11", day(0)}, {"192.0.2.12", day(7)},
		} {
			if _, err := tx.Exec(ctx, `INSERT INTO app_password_uses (id, credential_id, address, day) VALUES (?, ?, ?, ?)`,
				id.New(), amys.ID, u.address, u.day); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	all, err := ts.s.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	type row struct {
		name, username, displayName string
		addresses                   int
	}
	var got []row
	for _, c := range all {
		got = append(got, row{c.Name, c.Username, c.DisplayName, c.Addresses})
	}
	want := []row{{"Amperfy", "amy", "Amy", 2}, {"Feishin", "bo", "Bo", 0}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("ListAll = %+v, want %+v", got, want)
	}

	if err := ts.s.RemoveAny(ctx, amy, bos.ID); err != nil {
		t.Fatalf("the admin's removal of bo's app password: %v", err)
	}
	if err := ts.s.RemoveAny(ctx, amy, bos.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second removal = %v, want ErrNotFound", err)
	}
	if secret := ts.storedSecret(t, bos.ID); secret != nil {
		t.Errorf("bo's removed app password keeps a secret of %d bytes", len(secret))
	}
	if left, err := ts.s.List(ctx, bo); err != nil || len(left) != 0 {
		t.Errorf("bo's list after the removal = %v, %v; want empty", left, err)
	}
}

// TestOwnCapCeiling proves a member's own cap tops out where the
// library's cap does, so no member's cap passes the most the library's
// could be.
func TestOwnCapCeiling(t *testing.T) {
	if got := strconv.Itoa(maxOwnCap); got != CapSetting.Ceiling {
		t.Errorf("maxOwnCap = %s, want CapSetting's ceiling, %s", got, CapSetting.Ceiling)
	}
}

// addRemoved adds the member username to ts's store, makes them one app
// password, then removes them from the roster, the state a member is in
// when an admin removes them, and returns their actor.
func (ts *testStore) addRemoved(t *testing.T, username string) identity.Actor {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(ts.h, nopRevoker{}, time.Now, slog.New(slog.DiscardHandler))
	address := username + "@example.com"
	m, err := roster.AddMember(ctx, member.Member{Address: address, DisplayName: username, Username: username},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	actor := identity.NetworkActor(identity.Identity{Address: address, UserID: m.ID, Username: username,
		Channel: identity.ChannelCookie}, testNow, "192.0.2.3")
	if _, err := ts.s.Create(ctx, actor, "Supersonic"); err != nil {
		t.Fatalf("%s's create: %v", username, err)
	}
	if err := roster.RemoveMember(ctx, m.ID, identity.LocalActor("operator")); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	return actor
}
