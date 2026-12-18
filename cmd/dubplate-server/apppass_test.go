package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// storeCellsHolding names every cell of every table in a's store whose
// text or bytes contain needle, as table.column.
func storeCellsHolding(t *testing.T, a *apiHarness, needle string) []string {
	t.Helper()
	rows, err := a.h.Query(t.Context(), `SELECT name FROM sqlite_schema WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if len(tables) < 20 {
		t.Fatalf("the store lists %d tables; the scan would prove nothing", len(tables))
	}
	var found []string
	for _, table := range tables {
		rows, err := a.h.Query(t.Context(), `SELECT * FROM "`+table+`"`)
		if err != nil {
			t.Fatal(err)
		}
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			cells := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range cells {
				ptrs[i] = &cells[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for i, c := range cells {
				var b []byte
				switch v := c.(type) {
				case string:
					b = []byte(v)
				case []byte:
					b = v
				}
				if bytes.Contains(b, []byte(needle)) {
					found = append(found, table+"."+cols[i])
				}
			}
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return found
}

// TestAppPasswordNeverLogged proves an app password's plaintext lands
// nowhere but the create's answer: after a create, a list, and a
// removal through the serve shell, no line the shell's logger took and
// no cell of any store table, the audit table settings_audit among
// them, holds it, while the log does
// record the create and the removal as events. Fixture state: the shell
// over two admins and a member with no app password, the member signed
// in.
//
// Mutation: a plaintext secret column (the store scan finds the
// password in app_passwords.secret).
func TestAppPasswordNeverLogged(t *testing.T) {
	a := newAPIHarness(t, apiMembers, nil)
	session := a.session("member@example.com", time.Now())

	rec := a.call("create_app_password", session, `{"name":"Amperfy on my phone"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var made struct {
		AppPassword struct {
			AppPasswordID string `json:"app_password_id"`
		} `json:"app_password"`
		Password string `json:"password"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	if len(made.Password) != 24 || made.Username != "member" {
		t.Fatalf("create answered %s, want a 24-character password for member", rec.Body)
	}
	if found := storeCellsHolding(t, a, made.Password); len(found) > 0 {
		t.Errorf("after the create the store holds the password in %v", found)
	}

	if rec := a.call("list_my_app_passwords", session, `{}`); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), made.Password) {
		t.Errorf("list = %d %s, want 200 without the password", rec.Code, rec.Body)
	}
	if rec := a.call("remove_my_app_password", session, `{"app_password_id":"`+made.AppPassword.AppPasswordID+`"}`); rec.Code != http.StatusOK {
		t.Errorf("remove = %d %s", rec.Code, rec.Body)
	}

	logs := a.logs.String()
	for _, event := range []string{"app password made", "app password removed"} {
		if !strings.Contains(logs, event) {
			t.Errorf("the log records no %q event; the scan below would prove nothing:\n%s", event, logs)
		}
	}
	if strings.Contains(logs, made.Password) {
		t.Errorf("the log holds the password:\n%s", logs)
	}
	if found := storeCellsHolding(t, a, made.Password); len(found) > 0 {
		t.Errorf("after the removal the store holds the password in %v", found)
	}
	key, err := os.ReadFile(filepath.Join(environValue(a.environ, "DUBPLATE_STATE_DIR"), "auth", "app-passwords.key"))
	if err != nil || len(key) != 32 {
		t.Errorf("serve's key file: %d bytes, %v; want the 32 bytes serve minted", len(key), err)
	}
}
