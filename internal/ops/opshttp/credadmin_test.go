package opshttp

import (
	"context"
	"crypto/md5" //nolint:gosec // The test computes the Subsonic token, MD5 by protocol.
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/apppass/apppassops"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// A credClock is the settable time the admin fixture's store and
// verifier read.
type credClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *credClock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *credClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// noRevocations is an epoch store in which no one was revoked.
type noRevocations struct{}

func (noRevocations) Read(string) (time.Time, bool, error) { return time.Time{}, false, nil }

// credAdmin is a store holding cy, an admin, and dee, a member; a
// mount over it for each, counting addresses or not; and the music API
// over the same store, signing in with app passwords.
type credAdmin struct {
	clk     *credClock
	mounts  map[string]http.Handler
	subsAPI http.Handler
	userDee identity.UserID
}

// newCredAdmin builds the fixture. counted is whether the mounts run as
// in trusted-proxy mode, where the admin's list counts addresses.
func newCredAdmin(t *testing.T, counted bool) *credAdmin {
	t.Helper()
	stateDir := t.TempDir()
	h, err := store.OpenServe(t.Context(), stateDir, store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(h, nil, time.Now, slog.New(slog.DiscardHandler))
	people := map[string]identity.Identity{}
	for _, m := range []member.Member{
		{Address: "cy@example.com", DisplayName: "Cy", Username: "cy", Admin: true},
		{Address: "dee@example.com", DisplayName: "Dee", Username: "dee"},
	} {
		added, err := roster.AddMember(ctx, m, identity.LocalActor("operator"))
		if err != nil {
			t.Fatalf("AddMember %s: %v", m.Username, err)
		}
		people[m.Username] = identity.Identity{Address: m.Address, UserID: added.ID, Username: m.Username, Channel: identity.ChannelCookie}
	}
	if err := os.Mkdir(filepath.Join(stateDir, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	clk := &credClock{now: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)}
	passwords := apppass.New(apppass.Config{
		Store: h, Key: key, Cap: func(context.Context) (int, error) { return 10, nil },
		Now: clk.read, Logger: slog.New(slog.DiscardHandler),
	})
	service := apppassops.New(passwords, counted)
	f := &credAdmin{clk: clk, mounts: map[string]http.Handler{}, userDee: people["dee"].UserID}
	for name, p := range map[string]ops.Privilege{"cy": ops.PrivilegeAdmin, "dee": ops.PrivilegeMember} {
		mounted, err := NewMount(&fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, service, service, &fakeVolume{}, &fakePlaylists{}, &fakeNotes{}, &fakeNotes{}, &fakeQueue{}, &fakeRepairs{}, &fakeGenres{}, testPrefix(t),
			grant(people[name], p), slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("NewMount: %v", err)
		}
		f.mounts[name] = mounted
	}
	signIn := subsonic.NewAppPasswords(apppass.NewVerifier(apppass.VerifierConfig{
		Store: h, Key: key, Epochs: noRevocations{}, Limits: apppass.NewLimits(), Now: clk.read, Logger: slog.New(slog.DiscardHandler),
	}), func(r *http.Request) string {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		return host
	})
	f.subsAPI = signIn.Wrap(subsonic.New(subsonic.Config{
		Prefix: mountPrefix, Version: "dev", Store: h, StateDir: stateDir, Now: clk.read,
		ClientIP: func(r *http.Request) string { return r.RemoteAddr }, Authenticator: signIn, Logger: slog.New(slog.DiscardHandler),
	}))
	return f
}

// post sends op as who.
func (f *credAdmin) post(who string, op ops.Op, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, mountPrefix+"/api/v1/"+string(op), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mounts[who].ServeHTTP(rec, req)
	return rec
}

// ping signs dee in with password from address by the legacy scheme
// and returns the music API's JSON answer.
func (f *credAdmin) ping(password, address string) string {
	sum := md5.Sum([]byte(password + "pepper5a1t")) //nolint:gosec // The Subsonic token is MD5 by protocol.
	req := httptest.NewRequest(http.MethodGet, mountPrefix+"/rest/ping.view?f=json&v=1.16.1&c=test&u=dee&t="+
		hex.EncodeToString(sum[:])+"&s=pepper5a1t", nil)
	req.RemoteAddr = address + ":40000"
	rec := httptest.NewRecorder()
	f.subsAPI.ServeHTTP(rec, req)
	return rec.Body.String()
}

const (
	pingOK      = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"dubplate","serverVersion":"dev","openSubsonic":true}}`
	pingRefused = `{"subsonic-response":{"status":"failed","version":"1.16.1","type":"dubplate","serverVersion":"dev"` +
		`,"openSubsonic":true,"error":{"code":40,"message":"Wrong username or password."}}}`
)

// TestAdminAppPasswords proves the admin's three app password
// operations end to end: a member is refused all three; an admin's list
// names each live app password with its member and, in trusted-proxy
// mode, the distinct addresses it signed in from in the last 7 days, and
// none in the default mode; an admin's cap for a member is the cap the
// member's own list reads, and a set without a cap changes nothing; and
// an admin's removal makes the removed
// password's next ping answer error 40 while the member's other one
// still signs in. Fixture state: a store holding cy, an admin, and dee,
// a member who made Amperfy eight days ago and signed in with it from
// 192.0.2.12 then, and from 192.0.2.10 and 192.0.2.11 today, and who
// made Feishin a minute later and never signed in with it.
//
// Mutations: the three operations' privilege rows set to member (dee's
// calls answer 200); the mode check removed (the default mode's list
// carries counts).
func TestAdminAppPasswords(t *testing.T) {
	type listed struct {
		AppPasswords []struct {
			Name        string     `json:"name"`
			Username    string     `json:"username"`
			DisplayName string     `json:"display_name"`
			CreatedAt   time.Time  `json:"created_at"`
			LastUsedAt  *time.Time `json:"last_used_at"`
			Addresses   *int       `json:"addresses"`
		} `json:"app_passwords"`
		AddressesCounted bool `json:"addresses_counted"`
	}
	today := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	eightDaysAgo := today.AddDate(0, 0, -8)
	// build returns the fixture in one mode with dee's two app passwords
	// made and used, and their passwords.
	build := func(t *testing.T, counted bool) (*credAdmin, map[string]string) {
		f := newCredAdmin(t, counted)
		made := map[string]string{}
		for i, name := range []string{"Amperfy", "Feishin"} {
			f.clk.set(eightDaysAgo.Add(time.Duration(i) * time.Minute))
			rec := f.post("dee", ops.OpCreateAppPassword, `{"name":"`+name+`"}`)
			var resp ops.CreateAppPasswordResponse
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &resp) != nil {
				t.Fatalf("dee's create of %s = %d %s", name, rec.Code, rec.Body)
			}
			made[name] = resp.Password
		}
		if got := f.ping(made["Amperfy"], "192.0.2.12"); got != pingOK {
			t.Fatalf("Amperfy's ping eight days ago = %s, want ok", got)
		}
		f.clk.set(today)
		for _, address := range []string{"192.0.2.10", "192.0.2.11", "192.0.2.10"} {
			if got := f.ping(made["Amperfy"], address); got != pingOK {
				t.Fatalf("Amperfy's ping today from %s = %s, want ok", address, got)
			}
		}
		return f, made
	}
	list := func(t *testing.T, f *credAdmin) (listed, string) {
		t.Helper()
		rec := f.post("cy", ops.OpListAppPasswords, `{}`)
		var l listed
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &l) != nil {
			t.Fatalf("cy's list = %d %s", rec.Code, rec.Body)
		}
		return l, rec.Body.String()
	}

	t.Run("a member is refused all three", func(t *testing.T) {
		f, made := build(t, true)
		for op, body := range map[ops.Op]string{
			ops.OpListAppPasswords:  `{}`,
			ops.OpSetAppPasswordCap: `{"user_id":"` + f.userDee.String() + `","cap":0}`,
			ops.OpRemoveAppPassword: `{"app_password_id":"` + testHandle + `"}`,
		} {
			rec := f.post("dee", op, body)
			if rec.Code != http.StatusForbidden {
				t.Errorf("dee's %s = %d %s, want 403 forbidden", op, rec.Code, rec.Body)
				continue
			}
			if code, _, _ := errorAnswer(t, rec); code != ops.CodeForbidden {
				t.Errorf("dee's %s = %d %s, want 403 forbidden", op, rec.Code, rec.Body)
			}
		}
		if got := f.ping(made["Amperfy"], "192.0.2.10"); got != pingOK {
			t.Errorf("Amperfy's ping after dee's refused calls = %s, want ok", got)
		}
		own := f.post("dee", ops.OpListMyAppPasswords, `{}`)
		if !strings.Contains(own.Body.String(), `"cap":10`) {
			t.Errorf("dee's own list after the refused set = %s, want cap 10", own.Body)
		}
	})

	t.Run("trusted-proxy mode counts addresses", func(t *testing.T) {
		f, _ := build(t, true)
		l, _ := list(t, f)
		if !l.AddressesCounted || len(l.AppPasswords) != 2 {
			t.Fatalf("list = %+v, want two app passwords with addresses counted", l)
		}
		amperfy, feishin := l.AppPasswords[0], l.AppPasswords[1]
		if amperfy.Name != "Amperfy" || amperfy.Username != "dee" || amperfy.DisplayName != "Dee" ||
			!amperfy.CreatedAt.Equal(eightDaysAgo) || amperfy.LastUsedAt == nil || !amperfy.LastUsedAt.Equal(today) ||
			amperfy.Addresses == nil || *amperfy.Addresses != 2 {
			t.Errorf("Amperfy's row = %+v, want dee's, made eight days ago, used today, from 2 addresses", amperfy)
		}
		if feishin.Name != "Feishin" || feishin.LastUsedAt != nil || feishin.Addresses == nil || *feishin.Addresses != 0 {
			t.Errorf("Feishin's row = %+v, want never used, from 0 addresses", feishin)
		}
	})

	t.Run("the default mode counts none", func(t *testing.T) {
		f, _ := build(t, false)
		l, body := list(t, f)
		if l.AddressesCounted || len(l.AppPasswords) != 2 || strings.Count(body, `"addresses":null`) != 2 {
			t.Errorf("list = %s, want two app passwords, each with addresses null, and addresses_counted false", body)
		}
	})

	t.Run("an admin's cap is the member's cap", func(t *testing.T) {
		f, _ := build(t, true)
		rec := f.post("cy", ops.OpSetAppPasswordCap, `{"user_id":"`+f.userDee.String()+`","cap":2}`)
		if rec.Code != http.StatusOK || rec.Body.String() != "{}" {
			t.Fatalf("cy's set of dee's cap = %d %s, want 200 {}", rec.Code, rec.Body)
		}
		own := f.post("dee", ops.OpListMyAppPasswords, `{}`)
		if !strings.Contains(own.Body.String(), `"cap":2`) {
			t.Errorf("dee's own list = %s, want cap 2", own.Body)
		}
		if rec := f.post("dee", ops.OpCreateAppPassword, `{"name":"Supersonic"}`); rec.Code != http.StatusConflict {
			t.Errorf("dee's third create under a cap of 2 = %d %s, want 409", rec.Code, rec.Body)
		}
		for body, want := range map[string]int{
			`{"user_id":"` + f.userDee.String() + `"}`:           http.StatusBadRequest,
			`{"user_id":"` + f.userDee.String() + `","cap":101}`: http.StatusBadRequest,
			`{"user_id":"` + testHandle + `","cap":3}`:           http.StatusNotFound,
		} {
			if rec := f.post("cy", ops.OpSetAppPasswordCap, body); rec.Code != want {
				t.Errorf("cy's set %s = %d %s, want %d", body, rec.Code, rec.Body, want)
			}
		}
		if own := f.post("dee", ops.OpListMyAppPasswords, `{}`); !strings.Contains(own.Body.String(), `"cap":2`) {
			t.Errorf("dee's own list after the refused sets = %s, want cap 2 still", own.Body)
		}
		clear := `{"user_id":"` + f.userDee.String() + `","cap":null}`
		if rec := f.post("cy", ops.OpSetAppPasswordCap, clear); rec.Code != http.StatusOK {
			t.Errorf("cy's clear of dee's cap = %d %s, want 200", rec.Code, rec.Body)
		}
		if own := f.post("dee", ops.OpListMyAppPasswords, `{}`); !strings.Contains(own.Body.String(), `"cap":10`) {
			t.Errorf("dee's own list after the clear = %s, want cap 10", own.Body)
		}
	})

	t.Run("a removed password's next ping answers 40", func(t *testing.T) {
		f, made := build(t, true)
		ids := map[string]string{}
		rec := f.post("cy", ops.OpListAppPasswords, `{}`)
		var raw struct {
			AppPasswords []struct {
				ID   string `json:"app_password_id"`
				Name string `json:"name"`
			} `json:"app_passwords"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		for _, a := range raw.AppPasswords {
			ids[a.Name] = a.ID
		}
		removal := f.post("cy", ops.OpRemoveAppPassword, `{"app_password_id":"`+ids["Amperfy"]+`"}`)
		if removal.Code != http.StatusOK || removal.Body.String() != "{}" {
			t.Fatalf("cy's removal of Amperfy = %d %s, want 200 {}", removal.Code, removal.Body)
		}
		if got := f.ping(made["Amperfy"], "192.0.2.10"); got != pingRefused {
			t.Errorf("Amperfy's ping after the removal = %s, want %s", got, pingRefused)
		}
		if got := f.ping(made["Feishin"], "192.0.2.10"); got != pingOK {
			t.Errorf("Feishin's ping after Amperfy's removal = %s, want ok", got)
		}
		if again := f.post("cy", ops.OpRemoveAppPassword, `{"app_password_id":"`+ids["Amperfy"]+`"}`); again.Code != http.StatusNotFound {
			t.Errorf("a second removal = %d %s, want 404", again.Code, again.Body)
		}
		l, _ := list(t, f)
		if len(l.AppPasswords) != 1 || l.AppPasswords[0].Name != "Feishin" {
			t.Errorf("list after the removal = %+v, want Feishin alone", l)
		}
	})
}
