package main

import (
	"context"
	"crypto/md5" //nolint:gosec // The test computes the Subsonic token, MD5 by protocol.
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// TestRevokedMemberAppPassword proves a removal through the API ends the
// member's app passwords, and that they stay ended once the admin adds
// the member back. The store's trigger ends them (record 0094), so their
// key answers error 44, as a key never issued does. With the trigger
// dropped, the tombstone and then the revocation epoch alone refuse
// them, with error 40. Fixture state: the real serve shell over two
// admins and the member, who has made one app password through the API.
//
// Mutations: the trigger leaving app passwords alone (the removed
// member's key answers 40); the epoch check removed (without the
// trigger, the re-added member's ping answers ok).
func TestRevokedMemberAppPassword(t *testing.T) {
	const failed = `{"subsonic-response":{"status":"failed","version":"1.16.1","type":"dubplate","serverVersion":"dev","openSubsonic":true,"error":`
	const wrongCredentials = failed + `{"code":40,"message":"Wrong username or password."}}}`
	t.Run("by the trigger", func(t *testing.T) {
		a := newAPIHarness(t, apiMembers, nil)
		checkRemovalCleanupPings(t, a, map[string]string{
			"legacy": wrongCredentials,
			"apiKey": failed + `{"code":44,"message":"Invalid API key."}}}`,
		})
	})
	t.Run("by the tombstone and the epoch alone", func(t *testing.T) {
		a := newAPIHarness(t, apiMembers, nil)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `DROP TRIGGER users_removal_ends_access`)
			return err
		}); err != nil {
			t.Fatalf("drop the trigger: %v", err)
		}
		checkRemovalCleanupPings(t, a, map[string]string{"legacy": wrongCredentials, "apiKey": wrongCredentials})
	})
}

// checkRemovalCleanupPings makes the member an app password, removes them,
// adds them back, and checks that ping by each scheme answers ok before
// the removal and refused[scheme] after each of the two changes.
func checkRemovalCleanupPings(t *testing.T, a *apiHarness, refused map[string]string) {
	t.Helper()
	rec := a.call("create_app_password", a.session("member@example.com", time.Now()), `{"name":"Amperfy on my phone"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var made struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Password == "" {
		t.Fatalf("create answered %s (%v), want a password", rec.Body, err)
	}
	sum := md5.Sum([]byte(made.Password + "pepper5a1t")) //nolint:gosec // The Subsonic token is MD5 by protocol.
	schemes := map[string]string{
		"legacy": "u=member&t=" + hex.EncodeToString(sum[:]) + "&s=pepper5a1t",
		"apiKey": "apiKey=" + made.Password,
	}
	ping := func(scheme string) string {
		r := httptest.NewRequest(http.MethodGet, "/dubplate/rest/ping.view?f=json&v=1.16.1&c=test&"+schemes[scheme], nil)
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		return w.Body.String()
	}
	const ok = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"dev","openSubsonic":true}}`
	for scheme := range schemes {
		if got := ping(scheme); got != ok {
			t.Fatalf("%s ping before the removal = %s, want ok; the fixture proves nothing", scheme, got)
		}
	}

	admin := a.session("admin@example.com", time.Now())
	if rec := a.call("remove_member", admin, `{"user_id":"`+apiMemberID+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("remove_member = %d %s", rec.Code, rec.Body)
	}
	for scheme := range schemes {
		if got := ping(scheme); got != refused[scheme] {
			t.Errorf("%s ping after the removal = %s, want %s", scheme, got, refused[scheme])
		}
	}

	if rec := a.call("add_member", admin, `{"address":"member@example.com","display_name":"Member","username":"member"}`); rec.Code != http.StatusOK {
		t.Fatalf("add_member = %d %s", rec.Code, rec.Body)
	}
	for scheme := range schemes {
		if got := ping(scheme); got != refused[scheme] {
			t.Errorf("%s ping after the member is added back = %s, want %s", scheme, got, refused[scheme])
		}
	}
}
