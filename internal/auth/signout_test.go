package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// signOutFixture is the sign-out endpoint and the verifier over one
// epoch store, as serve wires them.
type signOutFixture struct {
	verifierFixture
	signOut http.Handler
	logs    *logCapture
	folder  string
}

func newSignOutFixture(t *testing.T) signOutFixture {
	t.Helper()
	fx := newVerifierFixture(t,
		userRow{address: "member@example.com", displayName: "Member", username: "member"},
		userRow{address: "other@example.com", displayName: "Other", username: "other"},
	)
	logs := newLogCapture()
	h := NewHandlers(HandlersConfig{
		SessionSecret:         []byte(currentFixture),
		PreviousSessionSecret: []byte(previousFixture),
		Epoch:                 fx.epoch,
		ClientIP:              func(*http.Request) string { return peerIP },
		Now:                   func() time.Time { return verifierBirth.Add(2 * time.Hour) },
		Logger:                slog.New(slog.NewJSONHandler(logs, nil)),
	})
	return signOutFixture{verifierFixture: fx, signOut: h.SignOut, logs: logs, folder: filepath.Join(fx.dir, "auth", "signout")}
}

func (fx signOutFixture) post(value string) *httptest.ResponseRecorder {
	r := post("/logout", peerIPPort, "")
	r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: value})
	return serveOne(fx.signOut, r)
}

// verify presents value two hours after verifierBirth, as an image load
// from another site does, so nothing is refreshed.
func (fx signOutFixture) verify(t *testing.T, value string) error {
	t.Helper()
	_, err := fx.seam.VerifyIdentity(requestWithSession(t, value), verifierBirth.Add(2*time.Hour), false)
	return err
}

// TestSignedOutSessionIsRefused signs one cookie out and presents
// another, which is admitted until then. A refreshed cookie is one a
// request in flight set after the sign-out was answered.
func TestSignedOutSessionIsRefused(t *testing.T) {
	const address = "member@example.com"
	same := func(_ *testing.T, _ signOutFixture, signedOut string) string { return signedOut }
	tests := []struct {
		name        string
		secret      string
		present     func(t *testing.T, fx signOutFixture, signedOut string) string
		wantRefused bool
	}{
		{name: "same cookie", secret: currentFixture, present: same, wantRefused: true},
		{name: "previous secret", secret: previousFixture, present: same, wantRefused: true},
		{
			name:   "refreshed cookie",
			secret: currentFixture,
			present: func(t *testing.T, fx signOutFixture, signedOut string) string {
				v, err := fx.seam.VerifyIdentity(requestWithSession(t, signedOut), verifierBirth.Add(time.Hour), true)
				if err != nil {
					t.Fatalf("fixture state: refresh: %v", err)
				}
				if v.RefreshedValue == "" || v.RefreshedValue == signedOut {
					t.Fatalf("fixture state: refreshed value = %q, want a new cookie", v.RefreshedValue)
				}
				return v.RefreshedValue
			},
			wantRefused: true,
		},
		{
			name:   "another device",
			secret: currentFixture,
			present: func(t *testing.T, _ signOutFixture, _ string) string {
				return mintAt(t, currentFixture, address, verifierBirth.Add(time.Second))
			},
		},
		{
			name:   "another member",
			secret: currentFixture,
			present: func(t *testing.T, _ signOutFixture, _ string) string {
				return mintAt(t, currentFixture, "other@example.com", verifierBirth)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newSignOutFixture(t)
			signedOut := mintAt(t, tt.secret, address, verifierBirth)
			presented := tt.present(t, fx, signedOut)
			if err := fx.verify(t, presented); err != nil {
				t.Fatalf("before sign-out: %v, want the cookie admitted", err)
			}

			if w := fx.post(signedOut); w.Code != http.StatusOK || outcomeOf(t, w) != "signed_out" {
				t.Fatalf("sign-out = %d %s, want 200 signed_out", w.Code, w.Body.String())
			}

			err := fx.verify(t, presented)
			if !tt.wantRefused {
				if err != nil {
					t.Errorf("after sign-out: %v, want the cookie admitted", err)
				}
				return
			}
			if err == nil {
				t.Fatal("after sign-out: the cookie was admitted, want a refusal")
			}
			if reason, level := gateRefusalReason(err); reason != "session signed out" || level != slog.LevelInfo {
				t.Errorf("gate logs %q at %v, want %q at INFO", reason, level, "session signed out")
			}
		})
	}
}

func TestSignOutRecords(t *testing.T) {
	skipAsRoot := func(t *testing.T) {
		t.Helper()
		if os.Geteuid() == 0 {
			t.Skip("root ignores permission bits")
		}
	}

	t.Run("unwritable", func(t *testing.T) {
		skipAsRoot(t)
		fx := newSignOutFixture(t)
		value := mintAt(t, currentFixture, "member@example.com", verifierBirth)
		chmodRestoring(t, fx.folder, 0o500)

		w := fx.post(value)
		if w.Code != http.StatusInternalServerError || outcomeOf(t, w) != "failed" {
			t.Errorf("sign-out = %d %s, want 500 failed", w.Code, w.Body.String())
		}
		if got := w.Header().Values("Set-Cookie"); len(got) != 0 {
			t.Errorf("Set-Cookie = %q, want none", got)
		}
		if rec := fx.logs.waitFor(t, "auth sign-out failed"); rec["level"] != "ERROR" {
			t.Errorf("logged at %v, want ERROR", rec["level"])
		}
	})

	t.Run("unreadable", func(t *testing.T) {
		skipAsRoot(t)
		fx := newSignOutFixture(t)
		value := mintAt(t, currentFixture, "member@example.com", verifierBirth)
		if err := fx.verify(t, value); err != nil {
			t.Fatalf("fixture state: %v, want the cookie admitted", err)
		}
		chmodRestoring(t, fx.folder, 0o000)

		err := fx.verify(t, value)
		if err == nil {
			t.Fatal("the cookie was admitted with its record unreadable, want a refusal")
		}
		if _, level := gateRefusalReason(err); level != slog.LevelError {
			t.Errorf("gate logs the failed read at %v, want ERROR", level)
		}
	})

	t.Run("sweep", func(t *testing.T) {
		fx := newSignOutFixture(t)
		for _, anchor := range []time.Time{
			time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 5, 1, 0, 0, 2, 0, time.UTC),
		} {
			if w := fx.post(mintAt(t, currentFixture, "member@example.com", anchor)); w.Code != http.StatusOK {
				t.Fatalf("fixture state: sign-out = %d %s, want 200", w.Code, w.Body.String())
			}
		}
		fx.wantRecords(t, earlierRecord, laterRecord)

		// 17,520 hours is 730 days: the records expire at 2028-04-30
		// 00:00:00 and 00:00:02.
		got, err := fx.epoch.sweepSignOuts(time.Date(2028, 4, 30, 0, 0, 1, 0, time.UTC))
		if err != nil {
			t.Fatalf("sweep: %v", err)
		}
		if want := (signOutSweep{removed: 1}); got != want {
			t.Errorf("sweep = %+v, want %+v", got, want)
		}
		fx.wantRecords(t, laterRecord)

		if got, err = fx.epoch.sweepSignOuts(time.Date(2028, 4, 30, 0, 0, 2, 0, time.UTC)); err != nil || got.removed != 0 {
			t.Errorf("sweep at the expiry = %+v, %v, want nothing removed", got, err)
		}
	})

	t.Run("sweep keeps a record it cannot parse", func(t *testing.T) {
		fx := newSignOutFixture(t)
		if err := os.WriteFile(filepath.Join(fx.folder, earlierRecord), nil, 0o600); err != nil {
			t.Fatalf("fixture state: %v", err)
		}
		got, err := fx.epoch.sweepSignOuts(time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("sweep: %v", err)
		}
		if want := (signOutSweep{malformed: 1}); got != want {
			t.Errorf("sweep = %+v, want %+v", got, want)
		}
		if err := fx.verify(t, mintAt(t, currentFixture, "member@example.com", verifierBirth)); !errors.Is(err, errSessionSignedOut) {
			t.Errorf("verify = %v, want %v", err, errSessionSignedOut)
		}
	})

	t.Run("file", func(t *testing.T) {
		fx := newSignOutFixture(t)
		fx.post(mintAt(t, currentFixture, "member@example.com", verifierBirth))
		path := filepath.Join(fx.folder, earlierRecord)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read the record: %v", err)
		}
		if want := "dubplate-signout-1 1840665600\n"; string(got) != want {
			t.Errorf("record = %q, want %q", got, want)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat the record: %v", err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("mode = %o, want 600", mode)
		}
	})

	for name, value := range map[string]string{
		"forged cookie":    mintAt(t, foreignFixture, "member@example.com", verifierBirth),
		"malformed cookie": "not-a-session",
	} {
		t.Run(name, func(t *testing.T) {
			fx := newSignOutFixture(t)
			w := fx.post(value)
			if w.Code != http.StatusOK || outcomeOf(t, w) != "signed_out" {
				t.Errorf("sign-out = %d %s, want 200 signed_out", w.Code, w.Body.String())
			}
			if got := w.Header().Values("Set-Cookie"); len(got) != 1 {
				t.Errorf("Set-Cookie = %q, want the one that clears the session", got)
			}
			fx.wantRecords(t)
		})
	}
}

// earlierRecord and laterRecord name the records of member@example.com's
// sessions anchored at 2026-05-01 00:00:00 and 00:00:02 UTC. Python's
// hashlib computed them, from the kind and "<unix second> <address>",
// each after its length as eight big-endian bytes.
const (
	earlierRecord = "cdaf374a71ea38063afc82adc9fe634ec6345a753849270fb1ccfaf969b809bd"
	laterRecord   = "a1212ecca5a8378b1ed2d5d7179b9d1daf011b6be7326afb5e5e3988e85059a5"
)

func (fx signOutFixture) wantRecords(t *testing.T, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(fx.folder)
	if err != nil {
		t.Fatalf("read %s: %v", fx.folder, err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("records = %q, want %q", got, want)
	}
}

// TestRunSignOutSweep: the driver sweeps once before any tick and again
// on each tick, a failed sweep stops neither, and canceling ctx returns.
func TestRunSignOutSweep(t *testing.T) {
	fx := newSignOutFixture(t)
	fx.post(mintAt(t, currentFixture, "member@example.com", verifierBirth))
	logs := newLogCapture()
	tick := make(chan time.Time)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fx.epoch.RunSignOutSweep(ctx, tick, func() time.Time { return time.Date(2028, 5, 1, 0, 0, 0, 0, time.UTC) }, slog.New(slog.NewJSONHandler(logs, nil)))
	}()

	if rec := logs.waitFor(t, "sign-out sweep completed"); rec["removed"] != float64(1) {
		t.Errorf("first sweep removed %v, want 1", rec["removed"])
	}
	fx.wantRecords(t)

	if err := os.Remove(fx.folder); err != nil {
		t.Fatalf("fixture state: %v", err)
	}
	tick <- time.Time{}
	if rec := logs.waitFor(t, "sign-out sweep failed"); rec["level"] != "ERROR" {
		t.Errorf("failed sweep logged at %v, want ERROR", rec["level"])
	}
	select {
	case tick <- time.Time{}:
	case <-time.After(5 * time.Second):
		t.Fatal("the driver stopped after a failed sweep")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the driver kept running after ctx was canceled")
	}
}

// TestSignOutRecordOutlivesItsSession ties the record's life to the
// absolute cap's registered ceiling. A ceiling raised alone would let a
// session outlive the record that refuses it.
func TestSignOutRecordOutlivesItsSession(t *testing.T) {
	ceiling, err := time.ParseDuration(sessionAbsoluteCapSetting.Ceiling)
	if err != nil {
		t.Fatalf("parse the cap's ceiling: %v", err)
	}
	if signOutRecordLife < ceiling {
		t.Errorf("record life = %v, want at least the cap's ceiling %v", signOutRecordLife, ceiling)
	}
}
