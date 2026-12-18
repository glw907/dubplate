package opshttp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/apppass/apppassops"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// appPasswordMount builds a mount whose app password operations run
// against a real store under a fresh key, with a cap of limit, for the
// member it adds; every other seam is a fake.
func appPasswordMount(t *testing.T, limit int) *mount {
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
	m, err := roster.AddMember(ctx, member.Member{Address: "cy@example.com", DisplayName: "Cy", Username: "cy", Admin: true},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if err := os.Mkdir(filepath.Join(stateDir, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	key, err := apppass.LoadKey(stateDir)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	passwords := apppass.New(apppass.Config{
		Store: h, Key: key, Cap: func(context.Context) (int, error) { return limit, nil },
		Now: time.Now, Logger: slog.New(slog.DiscardHandler),
	})
	cy := identity.Identity{Address: "cy@example.com", UserID: m.ID, Username: "cy", Channel: identity.ChannelCookie}
	handler, err := NewMount(&fakeAdmin{}, &fakeSubmissions{}, &fakePictures{}, apppassops.New(passwords), testPrefix(t),
		grant(cy, ops.PrivilegeMember), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewMount: %v", err)
	}
	mounted, ok := handler.(*mount)
	if !ok {
		t.Fatalf("NewMount returned %T, want *mount", handler)
	}
	return mounted
}

// postTo sends one operation's JSON body to m.
func postTo(m *mount, op ops.Op, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, mountPrefix+"/api/v1/"+string(op), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, req)
	return rec
}

// TestAppPasswordOps proves the member's three operations over a real
// store with the default cap of 10: ten creates succeed, each answering
// a 24-character password once; the 11th answers conflict with the
// app_password_cap detail; a list and a removal never carry a password;
// and after a removal a create succeeds again. Fixture state: a store
// holding one live member with no app password.
//
// Mutation: the cap check removed (the 11th create succeeds).
func TestAppPasswordOps(t *testing.T) {
	m := appPasswordMount(t, 10)
	var passwords, ids []string
	for i := range 10 {
		rec := postTo(m, ops.OpCreateAppPassword, `{"name":"Phone `+strconv.Itoa(i)+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %d = %d %s, want 200", i+1, rec.Code, rec.Body)
		}
		var made ops.CreateAppPasswordResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
			t.Fatal(err)
		}
		if len(made.Password) != 24 || made.Username != "cy" || made.AppPassword.Name != "Phone "+strconv.Itoa(i) {
			t.Errorf("create %d answered %s, want a 24-character password for cy named Phone %d", i+1, rec.Body, i)
		}
		passwords = append(passwords, made.Password)
		ids = append(ids, made.AppPassword.AppPasswordID.String())
	}

	rec := postTo(m, ops.OpCreateAppPassword, `{"name":"One too many"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("the 11th create = %d %s, want 409", rec.Code, rec.Body)
	}
	if code, _, _ := errorAnswer(t, rec); code != ops.CodeConflict {
		t.Errorf("the 11th create's code = %q, want conflict", code)
	}
	if detail, _ := errorDetailOf(t, rec); detail != "app_password_cap" {
		t.Errorf("the 11th create's detail = %q, want app_password_cap", detail)
	}

	list := postTo(m, ops.OpListMyAppPasswords, `{}`)
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d %s", list.Code, list.Body)
	}
	var listed ops.ListMyAppPasswordsResponse
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.AppPasswords) != 10 || listed.Cap != 10 {
		t.Errorf("list carries %d app passwords and cap %d, want 10 and 10", len(listed.AppPasswords), listed.Cap)
	}

	removal := postTo(m, ops.OpRemoveMyAppPassword, `{"app_password_id":"`+ids[0]+`"}`)
	if removal.Code != http.StatusOK || removal.Body.String() != "{}" {
		t.Errorf("remove = %d %s, want 200 {}", removal.Code, removal.Body)
	}
	again := postTo(m, ops.OpRemoveMyAppPassword, `{"app_password_id":"`+ids[0]+`"}`)
	if again.Code != http.StatusNotFound {
		t.Errorf("a second removal of one app password = %d %s, want 404", again.Code, again.Body)
	}
	for _, body := range []string{list.Body.String(), removal.Body.String(), again.Body.String(), rec.Body.String()} {
		for _, p := range passwords {
			if strings.Contains(body, p) {
				t.Errorf("an answer other than its create carries the password %s: %s", p, body)
			}
		}
	}

	if rec := postTo(m, ops.OpCreateAppPassword, `{"name":"After a removal"}`); rec.Code != http.StatusOK {
		t.Errorf("a create below the cap after a removal = %d %s, want 200", rec.Code, rec.Body)
	}
}

// TestAppPasswordOpsRefusals proves what the member's operations refuse:
// a name blank, too long, or carrying a control character answers
// invalid_request, and an id that names no app password of the
// caller's answers not_found. Fixture state: a store holding one live
// member with no app password.
func TestAppPasswordOpsRefusals(t *testing.T) {
	m := appPasswordMount(t, 10)
	for _, tt := range []struct {
		name string
		op   ops.Op
		body string
		want int
	}{
		{"a blank name", ops.OpCreateAppPassword, `{"name":"   "}`, http.StatusBadRequest},
		{"a 65-character name", ops.OpCreateAppPassword, `{"name":"` + strings.Repeat("x", 65) + `"}`, http.StatusBadRequest},
		{"a name with a tab", ops.OpCreateAppPassword, `{"name":"a\tb"}`, http.StatusBadRequest},
		{"an id no app password has", ops.OpRemoveMyAppPassword, `{"app_password_id":"` + testHandle + `"}`, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if rec := postTo(m, tt.op, tt.body); rec.Code != tt.want {
				t.Errorf("%s = %d %s, want %d", tt.op, rec.Code, rec.Body, tt.want)
			}
		})
	}
}
