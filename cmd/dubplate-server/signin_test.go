package main

import (
	"crypto/md5" //nolint:gosec // The test computes the Subsonic token, MD5 by protocol.
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRevokedMemberAppPassword proves the roster's revocation reaches
// app passwords: after an admin removes a member, ping with that
// member's app password answers error 40 by either scheme, and it still
// does once the admin adds the member back, when only the revocation
// epoch refuses it. Fixture state: the real serve shell over two admins
// and the member, who has made one app password through the API.
//
// Mutation: the epoch check removed (the re-added member's ping answers
// ok).
func TestRevokedMemberAppPassword(t *testing.T) {
	a := newAPIHarness(t, apiMembers, nil)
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
	const (
		ok      = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"dev","openSubsonic":true}}`
		refused = `{"subsonic-response":{"status":"failed","version":"1.16.1","type":"dubplate","serverVersion":"dev"` +
			`,"openSubsonic":true,"error":{"code":40,"message":"Wrong username or password."}}}`
	)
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
		if got := ping(scheme); got != refused {
			t.Errorf("%s ping after the removal = %s, want %s", scheme, got, refused)
		}
	}

	if rec := a.call("add_member", admin, `{"address":"member@example.com","display_name":"Member","username":"member"}`); rec.Code != http.StatusOK {
		t.Fatalf("add_member = %d %s", rec.Code, rec.Body)
	}
	for scheme := range schemes {
		if got := ping(scheme); got != refused {
			t.Errorf("%s ping after the member is added back = %s, want %s", scheme, got, refused)
		}
	}
}
