package apppass

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// addBo adds the member bo to ts's store and returns bo's network actor.
func (ts *testStore) addBo(t *testing.T) identity.Actor {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(ts.h, nil, time.Now, slog.New(slog.DiscardHandler))
	m, err := roster.AddMember(ctx, member.Member{Address: "bo@example.com", DisplayName: "Bo", Username: "bo"},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	return identity.NetworkActor(identity.Identity{Address: "bo@example.com", UserID: m.ID, Username: "bo",
		Channel: identity.ChannelCookie}, testNow, "192.0.2.2")
}

// TestAppPasswordsStayTheMembers proves each member reaches only their
// own app passwords, and that a member's own cap overrides the cap in
// force. Fixture state: a store holding amy and bo, with amy's own cap
// set to 2 and bo's to 1 under a cap in force of 10, and amy holding two
// app passwords, her cap.
//
// Mutations: Remove's user_id condition dropped (bo removes amy's app
// password); the own-cap override ignored (amy's third create succeeds);
// Create's count over every member's rows (bo's first create is refused
// for amy's two).
func TestAppPasswordsStayTheMembers(t *testing.T) {
	ts := newTestStore(t, mustKey(t))
	amy := ts.actor()
	bo := ts.addBo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := ts.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO app_password_caps (user_id, cap) VALUES (?, 2), (?, 1)`, ts.member, bo.UserID())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var amys []Made
	for _, name := range []string{"Phone", "Tablet"} {
		made, err := ts.s.Create(ctx, amy, name)
		if err != nil {
			t.Fatalf("amy's create of %s: %v", name, err)
		}
		amys = append(amys, made)
	}

	t.Run("a member's own cap overrides the cap in force", func(t *testing.T) {
		if _, err := ts.s.Create(ctx, amy, "Desktop"); !errors.Is(err, ErrCap) {
			t.Errorf("amy's third create under her own cap of 2 = %v, want ErrCap", err)
		}
		if got, err := ts.s.Cap(ctx, amy); err != nil || got != 2 {
			t.Errorf("Cap(amy) = %d, %v; want 2", got, err)
		}
		if got, err := ts.s.Cap(ctx, bo); err != nil || got != 1 {
			t.Errorf("Cap(bo) = %d, %v; want his own, 1", got, err)
		}
	})

	t.Run("another member's app password cannot be removed", func(t *testing.T) {
		if err := ts.s.Remove(ctx, bo, amys[0].ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("bo's removal of amy's app password = %v, want ErrNotFound", err)
		}
		listed, err := ts.s.List(ctx, amy)
		if err != nil {
			t.Fatal(err)
		}
		if len(listed) != 2 || !slices.ContainsFunc(listed, func(c Credential) bool { return c.ID == amys[0].ID }) {
			t.Errorf("after bo's removal amy lists %+v, want both of hers still live", listed)
		}
	})

	t.Run("a member lists only their own and is capped by their own count", func(t *testing.T) {
		listed, err := ts.s.List(ctx, bo)
		if err != nil || len(listed) != 0 {
			t.Fatalf("bo's list = %+v, %v; want none of amy's", listed, err)
		}
		made, err := ts.s.Create(ctx, bo, "Phone")
		if err != nil {
			t.Fatalf("bo's first create under his own cap of 1, while amy holds 2: %v", err)
		}
		listed, err = ts.s.List(ctx, bo)
		if err != nil || len(listed) != 1 || listed[0].ID != made.ID {
			t.Errorf("bo's list = %+v, %v; want only bo's one", listed, err)
		}
		if _, err := ts.s.Create(ctx, bo, "Tablet"); !errors.Is(err, ErrCap) {
			t.Errorf("bo's second create under his own cap of 1 = %v, want ErrCap", err)
		}
	})

	t.Run("a removed member makes none", func(t *testing.T) {
		if err := ts.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE users SET tombstoned_at = 1 WHERE id = ?`, bo.UserID())
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := ts.s.Create(ctx, bo, "Laptop"); !errors.Is(err, ErrNoMember) {
			t.Errorf("a removed member's create = %v, want ErrNoMember", err)
		}
	})
}

// TestNameRefusals proves a name may not be blank, longer than 64
// characters, or hold a character that hides or reorders text, and that
// an ordinary name with a symbol passes trimmed. Fixture state: a store
// holding one member with no app password and a cap of 10.
func TestNameRefusals(t *testing.T) {
	ts := newTestStore(t, mustKey(t))
	for _, tt := range []struct {
		name, in, want string
		err            error
	}{
		{"spaces only", "   ", "", ErrName},
		{"a zero-width space alone", "\u200b", "", ErrName},
		{"a right-to-left override", "Phone\u202egnp.exe", "", ErrName},
		{"a line separator", "a\u2028b", "", ErrName},
		{"a private-use character", "a\ue000", "", ErrName},
		{"a tab", "a\tb", "", ErrName},
		{"65 characters", strings.Repeat("é", 65), "", ErrName},
		{"64 characters", strings.Repeat("é", 64), strings.Repeat("é", 64), nil},
		{"a name with a note, trimmed", "  Amperfy ♫  ", "Amperfy ♫", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			made, err := ts.s.Create(t.Context(), ts.actor(), tt.in)
			if !errors.Is(err, tt.err) {
				t.Fatalf("Create(%q) = %v, want %v", tt.in, err, tt.err)
			}
			if err == nil {
				if made.Name != tt.want {
					t.Errorf("Create(%q) named it %q, want %q", tt.in, made.Name, tt.want)
				}
				if err := ts.s.Remove(t.Context(), ts.actor(), made.ID); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
