package apppass

import (
	"context"
	"crypto/md5" //nolint:gosec // The test computes the Subsonic token, MD5 by protocol.
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// A clock is a settable time a verifier reads.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// noEpochs is a revocation epoch store in which no one was revoked.
type noEpochs struct{}

func (noEpochs) Read(string) (time.Time, bool, error) { return time.Time{}, false, nil }

// subsonicToken is the Subsonic token of password under salt, the hex MD5 of the
// two joined, computed here from the protocol's definition.
func subsonicToken(password, salt string) string {
	sum := md5.Sum([]byte(password + salt)) //nolint:gosec // The Subsonic token is MD5 by protocol.
	return hex.EncodeToString(sum[:])
}

// A verifyFixture is a store holding amy with one app password, and a
// verifier over it reading clk.
type verifyFixture struct {
	ts       *testStore
	key      *Key
	clk      *clock
	password string
	v        *Verifier
}

func newVerifyFixture(t *testing.T) *verifyFixture {
	t.Helper()
	key := mustKey(t)
	ts := newTestStore(t, key)
	made, err := ts.s.Create(t.Context(), ts.actor(), "Amperfy")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	clk := &clock{now: testNow.Add(time.Hour)}
	f := &verifyFixture{ts: ts, key: key, clk: clk, password: made.Password}
	f.v = NewVerifier(VerifierConfig{
		Store: ts.h, Key: key, Epochs: noEpochs{}, Limits: NewLimits(), Now: clk.read, Logger: slog.New(slog.DiscardHandler),
	})
	return f
}

func (f *verifyFixture) legacy(username, password, address string) Attempt {
	return Attempt{Username: username, Token: subsonicToken(password, "5a1t"), Salt: "5a1t", Address: address}
}

// TestSignInLimits proves the failed sign-in limits: after 10 failures in
// a minute for one member at one address, or 30 from one address, the
// right password there is refused unchecked until the window passes; an
// API key answers to the address limit alone; a refusal made unchecked
// spends nothing; a burst of right passwords never refuses itself; and a
// full address map makes room only by dropping a refilled bucket. Fixture
// state: a store holding amy with one app password, a verifier with full
// buckets, and a clock the test moves; for the full map, a map of two
// one-token buckets, one refilled.
//
// Mutations: a bucket refilled at window/n (the right password signs in
// 59 seconds on); an IPv6 address keyed on itself (the /64's 30 failures
// from 30 addresses lock no one); an API key refused by its member's
// limit (the right key is refused at 192.0.2.7 after amy's 10 failures
// there); an unchecked refusal spends the address (the 40 limited tries
// spend 192.0.2.7); a sign-in that spends a token (the sign-ins after the
// burst are refused); a full map evicts a spent bucket (b is reset); a
// full map tracks no new key (c goes untracked after a refills).
func TestSignInLimits(t *testing.T) {
	ctx := context.Background()

	t.Run("10 failures for one member", func(t *testing.T) {
		f := newVerifyFixture(t)
		for i := range 10 {
			if _, err := f.v.Verify(ctx, f.legacy("amy", "wrong", "192.0.2.1")); !errors.Is(err, ErrRefused) {
				t.Fatalf("failure %d = %v, want ErrRefused", i+1, err)
			}
		}
		right := f.legacy("amy", f.password, "192.0.2.1")
		if _, err := f.v.Verify(ctx, right); !errors.Is(err, ErrRefused) {
			t.Errorf("the right password after 10 failures = %v, want ErrRefused", err)
		}
		if got, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "198.51.100.2"}); err != nil || got.Username != "amy" {
			t.Errorf("the right API key from another address after 10 failures = %+v, %v; want amy", got, err)
		}
		f.clk.advance(59 * time.Second)
		if _, err := f.v.Verify(ctx, right); !errors.Is(err, ErrRefused) {
			t.Errorf("the right password 59 seconds on = %v, want ErrRefused", err)
		}
		f.clk.advance(2 * time.Second)
		if got, err := f.v.Verify(ctx, right); err != nil || got.Username != "amy" {
			t.Errorf("the right password once the window passes = %+v, %v; want amy", got, err)
		}
	})

	t.Run("30 failures from one address", func(t *testing.T) {
		f := newVerifyFixture(t)
		for i := range 30 {
			if _, err := f.v.Verify(ctx, f.legacy(fmt.Sprintf("nobody%d", i), "wrong", "192.0.2.9")); !errors.Is(err, ErrRefused) {
				t.Fatalf("failure %d = %v, want ErrRefused", i+1, err)
			}
		}
		if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.9")); !errors.Is(err, ErrRefused) {
			t.Errorf("the right password from the address = %v, want ErrRefused", err)
		}
		if _, err := f.v.Verify(ctx, Attempt{APIKey: "not a key", Address: "192.0.2.9"}); !errors.Is(err, ErrRefused) {
			t.Errorf("an unknown API key from the address = %v, want ErrRefused unchecked, not ErrUnknownKey", err)
		}
		if got, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.10")); err != nil || got.Username != "amy" {
			t.Errorf("the right password from another address = %+v, %v; want amy", got, err)
		}
		f.clk.advance(59 * time.Second)
		if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.9")); !errors.Is(err, ErrRefused) {
			t.Errorf("the right password from the address 59 seconds on = %v, want ErrRefused", err)
		}
		f.clk.advance(2 * time.Second)
		if got, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.9")); err != nil || got.Username != "amy" {
			t.Errorf("the right password once the window passes = %+v, %v; want amy", got, err)
		}
	})

	t.Run("an IPv6 /64 is one address", func(t *testing.T) {
		f := newVerifyFixture(t)
		for i := range 30 {
			if _, err := f.v.Verify(ctx, Attempt{APIKey: "not a key", Address: fmt.Sprintf("2001:db8::%x", i+1)}); !errors.Is(err, ErrUnknownKey) {
				t.Fatalf("failure %d = %v, want ErrUnknownKey", i+1, err)
			}
		}
		if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "2001:db8::ffff"}); !errors.Is(err, ErrRefused) {
			t.Errorf("the right key from the same /64 = %v, want ErrRefused", err)
		}
		if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "2001:db8:0:1::1"}); err != nil {
			t.Errorf("the right key from another /64 = %v, want a sign-in", err)
		}
	})

	t.Run("an unchecked refusal spends nothing", func(t *testing.T) {
		f := newVerifyFixture(t)
		for i := range 10 {
			if _, err := f.v.Verify(ctx, f.legacy("amy", "wrong", "192.0.2.7")); !errors.Is(err, ErrRefused) {
				t.Fatalf("failure %d = %v, want ErrRefused", i+1, err)
			}
		}
		// amy's limit here is spent, so each of these is refused unread.
		for i := range 40 {
			if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.7")); !errors.Is(err, ErrRefused) {
				t.Fatalf("limited try %d = %v, want ErrRefused", i+1, err)
			}
		}
		if _, err := f.v.Verify(ctx, Attempt{APIKey: f.password, Address: "192.0.2.7"}); err != nil {
			t.Errorf("the right key from the address after 40 unchecked refusals = %v, want a sign-in", err)
		}
	})

	t.Run("a burst of right passwords signs in", func(t *testing.T) {
		f := newVerifyFixture(t)
		var wg sync.WaitGroup
		errs := make(chan error, 40)
		for range 40 {
			wg.Go(func() {
				_, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.20"))
				errs <- err
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Errorf("a sign-in in the burst = %v, want a sign-in", err)
			}
		}
		for i := range 40 {
			if _, err := f.v.Verify(ctx, f.legacy("amy", f.password, "192.0.2.20")); err != nil {
				t.Fatalf("sign-in %d after the burst = %v, want a sign-in", i+1, err)
			}
		}
	})

	t.Run("a full address map keeps spent buckets", func(t *testing.T) {
		// A map of two one-token buckets: a spent at t0, b at t0+30s.
		// At t0+60s a has refilled and b has not.
		f := newFailures(1, 2)
		f.fail(testNow, "a")
		f.fail(testNow.Add(30*time.Second), "b")
		f.fail(testNow.Add(40*time.Second), "c")
		if _, ok := f.byKey["c"]; ok {
			t.Error("c was tracked with the map full and nothing refilled; want untracked")
		}
		at := testNow.Add(failureWindow)
		f.fail(at, "c")
		if !f.spent(at, "c") {
			t.Error("c once a has refilled is not tracked; want its one token spent")
		}
		if _, ok := f.byKey["a"]; ok {
			t.Error("the refilled bucket a survived; it should make room for c")
		}
		if !f.spent(at, "b") {
			t.Error("the spent bucket b was reset by the full map; want it still spent")
		}
	})
}

// TestSignInLimitKeys proves the member limit keys on the member and the
// client address together: a stale app locks its member out at its own
// address alone, however the username is cased and whichever address of an
// IPv6 /64 the app sends from, and leaves another member there signing in.
// It also proves the map those keys fill is bounded. Fixture state: a
// store holding amy with one app password and a verifier with full
// buckets; for the second member, bo with an app password too; for the
// bound, limits given 10,001 failed member keys.
//
// Mutations: no-address, the key without the address (amy is refused at
// 198.51.100.9); no-member, the key without the member (bo is refused at
// 192.0.2.7); typed-name, the key made from the username as sent (5
// failures as AMY and 5 as amy lock no one); no-bound, the member map's
// capacity raised past 10,001 (it holds every key).
func TestSignInLimitKeys(t *testing.T) {
	// failTimes sends n wrong passwords, each of which must be checked.
	failTimes := func(t *testing.T, f *verifyFixture, n int, username, address string) {
		t.Helper()
		for i := range n {
			_, err := f.v.Verify(t.Context(), f.legacy(username, "wrong", address))
			if !errors.Is(err, ErrRefused) || errors.Is(err, errLimited) {
				t.Fatalf("failure %d as %s from %s = %v, want a checked refusal", i+1, username, address, err)
			}
		}
	}
	wantLimited := func(t *testing.T, f *verifyFixture, username, address string) {
		t.Helper()
		if _, err := f.v.Verify(t.Context(), f.legacy(username, f.password, address)); !errors.Is(err, errLimited) {
			t.Errorf("the right password as %s from %s = %v, want it refused unchecked", username, address, err)
		}
	}
	wantSignIn := func(t *testing.T, f *verifyFixture, username, address string) {
		t.Helper()
		if got, err := f.v.Verify(t.Context(), f.legacy(username, f.password, address)); err != nil || got.Username != "amy" {
			t.Errorf("the right password as %s from %s = %+v, %v; want amy", username, address, got, err)
		}
	}

	t.Run("a stale app locks out only its address", func(t *testing.T) {
		f := newVerifyFixture(t)
		failTimes(t, f, 10, "amy", "192.0.2.7")
		wantLimited(t, f, "amy", "192.0.2.7")
		wantSignIn(t, f, "amy", "198.51.100.9")
	})

	t.Run("a stale app leaves another member at its address alone", func(t *testing.T) {
		f := newVerifyFixture(t)
		made, err := f.ts.s.Create(t.Context(), f.ts.addBo(t), "Symfonium")
		if err != nil {
			t.Fatalf("Create for bo: %v", err)
		}
		failTimes(t, f, 10, "amy", "192.0.2.7")
		wantLimited(t, f, "amy", "192.0.2.7")
		if got, err := f.v.Verify(t.Context(), f.legacy("bo", made.Password, "192.0.2.7")); err != nil || got.Username != "bo" {
			t.Errorf("bo's right password from amy's locked address = %+v, %v; want bo", got, err)
		}
	})

	t.Run("a username's case mints no bucket", func(t *testing.T) {
		f := newVerifyFixture(t)
		failTimes(t, f, 5, "AMY", "192.0.2.7")
		failTimes(t, f, 5, "amy", "192.0.2.7")
		wantLimited(t, f, "amy", "192.0.2.7")
		wantLimited(t, f, "AMY", "192.0.2.7")
	})

	t.Run("an IPv6 /64 shares one bucket", func(t *testing.T) {
		f := newVerifyFixture(t)
		failTimes(t, f, 5, "amy", "2001:db8::1")
		failTimes(t, f, 5, "amy", "2001:db8::2")
		wantLimited(t, f, "amy", "2001:db8::1")
		wantLimited(t, f, "amy", "2001:db8::2")
		wantSignIn(t, f, "amy", "2001:db8:0:1::1")
	})

	t.Run("the member map is bounded", func(t *testing.T) {
		members := NewLimits().members
		for i := range 10_001 {
			members.fail(testNow, fmt.Sprintf("member %d", i))
		}
		if got := len(members.byKey); got != 10_000 {
			t.Errorf("after failures under 10001 keys the map holds %d, want 10000", got)
		}
	})
}
