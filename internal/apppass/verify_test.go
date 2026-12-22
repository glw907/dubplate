package apppass

import (
	"context"
	"database/sql"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// uses reads the app password's last_used_at and its use rows, each as
// address and day.
func (f *verifyFixture) uses(t *testing.T) (sql.NullInt64, []string) {
	t.Helper()
	var used sql.NullInt64
	if err := f.ts.h.QueryRow(t.Context(), `SELECT last_used_at FROM app_passwords`).Scan(&used); err != nil {
		t.Fatal(err)
	}
	rows, err := f.ts.h.Query(t.Context(), `SELECT address, day FROM app_password_uses ORDER BY day, address`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var address, day string
		if err := rows.Scan(&address, &day); err != nil {
			t.Fatal(err)
		}
		out = append(out, address+" "+day)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return used, out
}

// TestVerify proves a sign-in records its use, and that a removed app
// password and a removed member are each refused. Fixture state: a
// store holding amy, an admin, with one app password made at testNow,
// and the clock an hour on.
//
// Mutations: the use row not written (no row for 192.0.2.30); the full
// IPv6 address recorded (two rows for the one /64); the
// tombstone check removed (a tombstoned member whose app password is
// still live signs in).
func TestVerify(t *testing.T) {
	ctx := context.Background()

	t.Run("a sign-in records its use", func(t *testing.T) {
		f := newVerifyFixture(t)
		if used, rows := f.uses(t); used.Valid || len(rows) != 0 {
			t.Fatalf("before any sign-in: last used %v, uses %v; want neither", used, rows)
		}
		for _, address := range []string{"192.0.2.30", "192.0.2.30", "192.0.2.31", "2001:db8::1", "2001:db8::2"} {
			if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, address)); err != nil {
				t.Fatalf("Verify from %s: %v", address, err)
			}
		}
		f.clk.advance(24 * time.Hour)
		if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "192.0.2.30"}); err != nil {
			t.Fatalf("Verify by key: %v", err)
		}
		used, rows := f.uses(t)
		if want := testNow.Add(25 * time.Hour).UnixMicro(); !used.Valid || used.Int64 != want {
			t.Errorf("last_used_at = %v, want %d", used, want)
		}
		want := []string{"192.0.2.30 2026-12-18", "192.0.2.31 2026-12-18", "2001:db8::/64 2026-12-18", "192.0.2.30 2026-12-19"}
		if strings.Join(rows, ", ") != strings.Join(want, ", ") {
			t.Errorf("uses = %v, want %v", rows, want)
		}
	})

	t.Run("a removed app password is refused", func(t *testing.T) {
		f := newVerifyFixture(t)
		creds, err := f.ts.s.List(ctx, f.ts.actor())
		if err != nil || len(creds) != 1 {
			t.Fatalf("List = %v, %v; want one", creds, err)
		}
		if err := f.ts.s.Remove(ctx, f.ts.actor(), creds[0].ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.40")); !errors.Is(err, ErrRefused) {
			t.Errorf("token after removal = %v, want ErrRefused", err)
		}
		if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "192.0.2.40"}); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("key after removal = %v, want ErrUnknownKey", err)
		}
	})

	for _, tt := range []struct {
		name    string
		trigger bool
		wantKey error
	}{
		{"a removed member is refused", true, ErrUnknownKey},
		// Without the trigger the app password stays live, so only the
		// verifier's tombstone check can refuse it.
		{"a tombstone alone refuses", false, ErrRefused},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newVerifyFixture(t)
			wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if !tt.trigger {
				f.ts.dropRemovalCleanupTrigger(t)
			}
			// A second admin, so amy's removal leaves one.
			roster := member.NewRoster(f.ts.h, nopRevoker{}, time.Now, slog.New(slog.DiscardHandler))
			if _, err := roster.AddMember(wctx, member.Member{Address: "cy@example.com", DisplayName: "Cy", Username: "cy", Admin: true},
				identity.LocalActor("operator")); err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			if err := roster.RemoveMember(wctx, f.ts.member, identity.LocalActor("operator")); err != nil {
				t.Fatalf("RemoveMember: %v", err)
			}
			if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.50")); !errors.Is(err, ErrRefused) {
				t.Errorf("token after the member's removal = %v, want ErrRefused", err)
			}
			if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "192.0.2.50"}); !errors.Is(err, tt.wantKey) {
				t.Errorf("key after the member's removal = %v, want %v", err, tt.wantKey)
			}
		})
	}
}

// dropRemovalCleanupTrigger drops the trigger that ends a removed member's app
// passwords (record 0094), so a removal leaves them live and the
// tombstone alone must hide or refuse them.
func (ts *testStore) dropRemovalCleanupTrigger(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := ts.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `DROP TRIGGER users_removal_ends_access`)
		return err
	})
	if err != nil {
		t.Fatalf("drop the trigger: %v", err)
	}
}

// TestRemovalCleanupTombstoneHides proves the admin's list and the doctor's count
// each leave out a removed member's app password by the tombstone, which
// the trigger would otherwise hide from a test. Fixture state: a store
// without the trigger, holding amy with one app password, and cy,
// removed while holding a live one.
//
// Mutations: list-tombstone-dropped, ListAll without its tombstone
// filter (cy's is listed); count-tombstone-dropped, the doctor's count
// without its own (the key's count is 2).
func TestRemovalCleanupTombstoneHides(t *testing.T) {
	key := mustKey(t)
	ts := newTestStore(t, key)
	ts.dropRemovalCleanupTrigger(t)
	if _, err := ts.s.Create(t.Context(), ts.actor(), "Amperfy"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	ts.addRemoved(t, "cy")
	var live int
	if err := ts.h.QueryRow(t.Context(), `SELECT count(*) FROM app_passwords WHERE revoked_at IS NULL`).Scan(&live); err != nil || live != 2 {
		t.Fatalf("live app passwords = %d, %v; want 2, or the fixture proves nothing", live, err)
	}

	all, err := ts.s.ListAll(t.Context())
	if err != nil || len(all) != 1 || all[0].Username != "amy" {
		t.Errorf("ListAll = %+v, %v; want amy's alone", all, err)
	}
	var f Facts
	if err := f.Reader()(t.Context(), keyDoctorQuerier{ts.h}, 23); err != nil {
		t.Fatalf("read the facts: %v", err)
	}
	if want := map[[8]byte]int{key.id: 1}; !maps.Equal(f.live, want) {
		t.Errorf("live app passwords by key = %v, want %v", f.live, want)
	}
}

// nopRevoker revokes nothing, so a removal reaches the verifier through
// the store alone.
type nopRevoker struct{}

func (nopRevoker) Revoke(context.Context, string, time.Time) error { return nil }

// TestTokenCompareIsConstantTime proves the token sign-in compares the
// token it computes with the one sent through
// subtle.ConstantTimeCompare and never with == or !=, which return at the
// first differing byte. No request can time the difference in a test,
// so the check reads matchToken's source.
//
// Mutation: == for the constant-time compare.
func TestTokenCompareIsConstantTime(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "verify.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body *ast.BlockStmt
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "matchToken" {
			body = fn.Body
		}
	}
	if body == nil {
		t.Fatal("verify.go declares no matchToken")
	}
	compares := 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if isConstantTimeCompare(n) {
				compares++
			}
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Equal" {
				t.Errorf("%s: matchToken calls %s.Equal", fset.Position(n.Pos()), sel.X)
			}
		case *ast.BinaryExpr:
			if isConstantTimeCompare(n.X) {
				return true
			}
			if (n.Op == token.EQL || n.Op == token.NEQ) && (mentions(n, "got") || mentions(n, "want")) {
				t.Errorf("%s: matchToken compares the token with %s", fset.Position(n.Pos()), n.Op)
			}
		}
		return true
	})
	if compares != 1 {
		t.Errorf("matchToken calls subtle.ConstantTimeCompare %d times, want 1", compares)
	}
}

// isConstantTimeCompare reports whether n is a call of
// subtle.ConstantTimeCompare.
func isConstantTimeCompare(n ast.Expr) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "ConstantTimeCompare" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "subtle"
}

// mentions reports whether n refers to the identifier name.
func mentions(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

// TestSignedInUser proves a sign-in names the member it signed in as by
// their users.id, for both schemes. Fixture state: a store holding amy
// and bo, each with one app password, so an id read from the wrong row
// names the other member. The ids each want are read straight from the
// users table.
//
// Mutation: SignedIn's User left zero (every sign-in names no member).
func TestSignedInUser(t *testing.T) {
	f := newVerifyFixture(t)
	bo := f.ts.addBo(t)
	madeBo, err := f.ts.s.Create(t.Context(), bo, "Symfonium")
	if err != nil {
		t.Fatalf("Create for bo: %v", err)
	}
	for _, m := range []struct{ username, password string }{{"amy", f.password}, {"bo", madeBo.Password}} {
		var want identity.UserID
		if err := f.ts.h.QueryRow(t.Context(), `SELECT id FROM users WHERE username = ?`, m.username).Scan(&want); err != nil {
			t.Fatalf("read %s's id: %v", m.username, err)
		}
		if want.IsZero() {
			t.Fatalf("%s's users.id is zero", m.username)
		}
		for _, a := range []struct {
			scheme  string
			attempt Attempt
		}{
			{"legacy", f.legacy(m.username, m.password, "192.0.2.60")},
			{"apiKey", Attempt{APIKey: m.password, Address: "192.0.2.60"}},
		} {
			t.Run(m.username+", "+a.scheme, func(t *testing.T) {
				got, err := f.v.Verify(t.Context(), a.attempt)
				if err != nil {
					t.Fatalf("Verify: %v", err)
				}
				if got.User != want || got.Username != m.username {
					t.Errorf("signed in as %s (%s), want %s (%s)", got.User, got.Username, want, m.username)
				}
			})
		}
	}
}
