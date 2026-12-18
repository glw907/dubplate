package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/serve"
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

// TestAppPasswordCapIsRegistered proves the production registry carries
// the cap in force for a member with no cap of their own: an integer from
// 1 to 100, 10 by default.
func TestAppPasswordCapIsRegistered(t *testing.T) {
	s, ok := newProductionRegistry().Setting("DUBPLATE_APP_PASSWORD_CAP")
	if !ok {
		t.Fatal("DUBPLATE_APP_PASSWORD_CAP is not a registered setting")
	}
	if s.Kind != config.KindInt || s.Default != "10" || s.Floor != "1" || s.Ceiling != "100" {
		t.Errorf("DUBPLATE_APP_PASSWORD_CAP = kind %v, default %q, floor %q, ceiling %q; want an int, 10, 1, 100",
			s.Kind, s.Default, s.Floor, s.Ceiling)
	}
}

// TestServeRefusesABadAppPasswordKey proves serve does not start on an
// app password key of the wrong mode or size: the build returns no
// server, and its error names the key. Fixture state: a state directory
// seeded for serve whose auth leaf already holds a key file.
func TestServeRefusesABadAppPasswordKey(t *testing.T) {
	for _, tt := range []struct {
		name  string
		bytes int
		mode  os.FileMode
		want  string
	}{
		{"mode 0644", 32, 0o644, "mode 644, want 600"},
		{"31 bytes", 31, 0o600, "31 bytes, want 32"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			environ := serveAuthEnviron(t)
			stateDir := environValue(environ, "DUBPLATE_STATE_DIR")
			seedBackupStore(t, stateDir)
			seedMembers(t, stateDir, apiMembers...)
			if err := os.MkdirAll(filepath.Join(stateDir, "auth"), 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(stateDir, "auth", "app-passwords.key")
			if err := os.WriteFile(path, bytes.Repeat([]byte{7}, tt.bytes), tt.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tt.mode); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(environ, productionRegistry())
			if err != nil {
				t.Fatalf("config.Load: %v", err)
			}
			listen, err := serve.ParseConfig(environ)
			if err != nil {
				t.Fatalf("serve.ParseConfig: %v", err)
			}
			srv, err := newServeShell(t.Context(), environ, productionRegistry(), listen.Prefix, listen.BindAddrs, cfg,
				slog.New(slog.DiscardHandler))
			if err == nil {
				_ = srv.Close()
				t.Fatal("serve started on a bad app password key")
			}
			if !strings.Contains(err.Error(), "app-passwords.key") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("serve's refusal = %v, want one naming the key and %q", err, tt.want)
			}
		})
	}
}
