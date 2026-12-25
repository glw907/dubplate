package subsonic

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
)

// removalCleanupRevoker revokes nothing, so a refusal in the test comes from the
// store and never from a revocation epoch.
type removalCleanupRevoker struct{}

func (removalCleanupRevoker) Revoke(context.Context, string, time.Time) error { return nil }

// TestRemovedKeyUnknown proves a removed member's API key answers byte
// for byte as a key never issued, before and after a re-add, and that
// their token answers as a wrong one does (record 0094). Fixture state:
// a store holding amy, an admin with one app password, bo, and cy, a
// second admin, so amy's removal leaves one.
//
// Mutation: lookup-kept, the trigger leaving lookup set (the CHECK that
// a revoked app password holds no lookup refuses the removal).
func TestRemovedKeyUnknown(t *testing.T) {
	f := newSignInFixture(t)
	ctx := deadline(t)
	operator := identity.LocalActor("operator")
	roster := member.NewRoster(f.h, removalCleanupRevoker{}, time.Now, slog.New(slog.DiscardHandler))
	if _, err := roster.AddMember(ctx, member.Member{Address: "cy@example.com", DisplayName: "Cy", Username: "cy", Admin: true}, operator); err != nil {
		t.Fatalf("AddMember cy: %v", err)
	}
	amy, err := roster.Lookup(ctx, "amy@example.com")
	if err != nil {
		t.Fatalf("Lookup amy: %v", err)
	}

	const ping, salt = "/dubplate/rest/ping?", "c0ffee5a1t"
	// neverIssued has an issued password's length, so only the store can
	// tell the two apart.
	const neverIssued = "AAAAAAAAAAAAAAAAAAAAAAAA"
	if len(neverIssued) != len(f.password) {
		t.Fatalf("an app password is %d characters, and neverIssued %d", len(f.password), len(neverIssued))
	}
	token := ping + "f=json&u=amy&t=" + tokenFor(f.password, salt) + "&s=" + salt
	for _, target := range []string{ping + "f=json&apiKey=" + f.password, token} {
		if got := get(f.server, target); got != jsonOpen+"}}" {
			t.Fatalf("before the removal: %s, want ok", got)
		}
	}

	refused := func(when string) {
		t.Helper()
		for _, form := range []struct{ query, want string }{
			{"f=json&apiKey=", jsonFailed("44", "Invalid API key.")},
			{"apiKey=", xmlFailed("44", "Invalid API key.")},
		} {
			for _, key := range []struct{ name, value string }{{"the removed member's key", f.password}, {"a never-issued key", neverIssued}} {
				if got := get(f.server, ping+form.query+key.value); got != form.want {
					t.Errorf("%s: %s answers\n%s\nwant\n%s", when, key.name, got, form.want)
				}
			}
		}
		if got, want := get(f.server, token), jsonFailed("40", "Wrong username or password."); got != want {
			t.Errorf("%s: the token answers %s, want %s", when, got, want)
		}
	}

	if err := roster.RemoveMember(ctx, amy.ID, operator); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	refused("after the removal")
	if _, err := roster.AddMember(ctx, member.Member{Address: "amy@example.com", DisplayName: "Amy", Username: "amy"}, operator); err != nil {
		t.Fatalf("re-add amy: %v", err)
	}
	refused("after the re-add")
}
