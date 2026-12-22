package apppass

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // The Subsonic token is MD5 by protocol; it is compared, never used to protect a secret.
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// The refusals [Verifier.Verify] returns for a credential that does not
// sign in.
var (
	// ErrRefused is a wrong password, a removed member or app password,
	// a member revoked since the app password was made, one sealed
	// under another key, or a sign-in over a limit.
	ErrRefused = errors.New("the app password does not sign in")

	// ErrUnknownKey is an API key no live app password has.
	ErrUnknownKey = errors.New("no app password has that API key")
)

// Epochs reads a member's revocation epoch by their login address: every
// credential made at or before it is revoked. ok is false when the
// address has never been revoked.
type Epochs interface {
	Read(address string) (epoch time.Time, ok bool, err error)
}

// VerifierConfig is what [NewVerifier] builds a [Verifier] from.
type VerifierConfig struct {
	Store  *store.Handle
	Key    *Key
	Epochs Epochs
	Limits *Limits
	Now    func() time.Time
	Logger *slog.Logger
}

// A Verifier signs music apps in with app passwords.
type Verifier struct {
	h      *store.Handle
	key    *Key
	epochs Epochs
	limits *Limits
	now    func() time.Time
	logger *slog.Logger
}

// NewVerifier returns the Verifier cfg describes.
func NewVerifier(cfg VerifierConfig) *Verifier {
	return &Verifier{h: cfg.Store, key: cfg.Key, epochs: cfg.Epochs, limits: cfg.Limits, now: cfg.Now, logger: cfg.Logger}
}

// An Attempt is one sign-in: a username with the Subsonic token and
// salt, or an API key alone, from the client address Address.
type Attempt struct {
	Username string
	Token    string
	Salt     string
	APIKey   string
	Address  string
}

// SignedIn is who an attempt signed in as, by which app password.
type SignedIn struct {
	User        identity.UserID
	Username    string
	AppPassword id.ID
}

// useWait bounds the write that records a sign-in, which a busy store
// may skip: the sign-in stands without it.
const useWait = time.Second

// useInterval is how stale last_used_at may grow before a sign-in from
// an address already recorded today writes it again, so an app's run of
// requests is not a run of writes.
const useInterval = time.Minute

// errLimited is a sign-in refused over a limit, its credential unread.
var errLimited = fmt.Errorf("%w: over a sign-in limit", ErrRefused)

// Verify signs a in. It returns an error wrapping [ErrUnknownKey] for an
// API key no live app password has, and [ErrRefused] for every other
// credential that does not sign in. Any other error is the check's own
// failure. A sign-in over a limit is refused before its credential is
// read, and only a refusal of a credential that was read counts against
// the limits.
func (v *Verifier) Verify(ctx context.Context, a Attempt) (SignedIn, error) {
	now := v.now()
	address := addressKey(a.Address)
	if v.limits.addresses.spent(now, address) {
		v.logger.Info("app password sign-in limited", "limit", "address", "client_ip", a.Address)
		return SignedIn{}, errLimited
	}
	signedIn, member, err := v.check(ctx, a, address, now)
	if refused(err) && !errors.Is(err, errLimited) {
		v.limits.addresses.fail(now, address)
		if member != "" {
			v.limits.members.fail(now, member)
		}
	}
	if err != nil {
		return SignedIn{}, err
	}
	v.recordUse(ctx, signedIn.AppPassword, a.Address, now)
	return signedIn, nil
}

// refused reports whether err is a credential that does not sign in.
func refused(err error) bool {
	return errors.Is(err, ErrRefused) || errors.Is(err, ErrUnknownKey)
}

// A candidate is one live app password and the member who holds it.
// For a token sign-in the member is found first, and the password
// fields stay empty until a password matches.
type candidate struct {
	user      identity.UserID
	username  string
	address   string
	removed   bool
	id        id.ID
	keyID     []byte
	createdAt int64
}

// check checks a's credential, sent from the limits key address. For a
// token sign-in it also returns the [memberKey] of the member the
// username names, whose limit a refusal spends, and refuses unchecked
// when that limit is spent. An API key carries no username and is a
// 120-bit secret no guess reaches, so it answers to the address limit
// alone, and the member limit never refuses it.
func (v *Verifier) check(ctx context.Context, a Attempt, address string, now time.Time) (SignedIn, string, error) {
	if a.APIKey != "" {
		c, err := v.byKey(ctx, a.APIKey)
		if err != nil {
			return SignedIn{}, "", err
		}
		signedIn, err := v.admit(ctx, c, a)
		return signedIn, "", err
	}
	c, err := v.memberNamed(ctx, a.Username)
	if err != nil {
		return SignedIn{}, "", err
	}
	member := memberKey(c.user, address)
	if v.limits.members.spent(now, member) {
		v.logger.Info("app password sign-in limited", "limit", "member", "client_ip", a.Address)
		return SignedIn{}, "", errLimited
	}
	signedIn, err := v.admit(ctx, c, a)
	return signedIn, member, err
}

// admit checks the credential a presents for the member c, whose app
// password byKey has already found when a carries an API key.
func (v *Verifier) admit(ctx context.Context, c candidate, a Attempt) (SignedIn, error) {
	if a.APIKey == "" {
		var err error
		if c.id, c.createdAt, err = v.matchToken(ctx, c.user, a.Token, a.Salt); err != nil {
			return SignedIn{}, err
		}
	} else if !bytes.Equal(c.keyID, v.key.id[:]) {
		return SignedIn{}, fmt.Errorf("%w: sealed under another key", ErrRefused)
	}
	if c.removed {
		return SignedIn{}, fmt.Errorf("%w: the member was removed", ErrRefused)
	}
	epoch, revoked, err := v.epochs.Read(c.address)
	if err != nil {
		return SignedIn{}, fmt.Errorf("read the member's revocation epoch: %w", err)
	}
	// The epoch is stored to the second, so the app password's time is
	// cut to the second too: one made in the epoch's second is revoked.
	created := time.UnixMicro(c.createdAt).UTC().Truncate(time.Second)
	if revoked && !epoch.Before(created) {
		return SignedIn{}, fmt.Errorf("%w: the member was revoked after the app password was made", ErrRefused)
	}
	return SignedIn{User: c.user, Username: c.username, AppPassword: c.id}, nil
}

// memberNamed returns the member whose username is username, live or
// removed, compared as the users table's NOCASE collation compares.
func (v *Verifier) memberNamed(ctx context.Context, username string) (candidate, error) {
	var c candidate
	err := v.h.QueryRow(ctx, `SELECT id, username, address, tombstoned_at IS NOT NULL FROM users WHERE username = ?`, username).
		Scan(&c.user, &c.username, &c.address, &c.removed)
	if errors.Is(err, sql.ErrNoRows) {
		return candidate{}, fmt.Errorf("%w: no member has the username", ErrRefused)
	}
	if err != nil {
		return candidate{}, fmt.Errorf("find the member by username: %w", err)
	}
	return c, nil
}

// matchToken returns the id and creation time of the member's live app
// password whose token, the hex MD5 of the password and salt, is token.
// Every app password the key can open is compared in constant time; one
// sealed under another key matches nothing.
func (v *Verifier) matchToken(ctx context.Context, user identity.UserID, token, salt string) (id.ID, int64, error) {
	rows, err := v.h.Query(ctx, `SELECT id, secret, created_at FROM app_passwords
		WHERE user_id = ? AND revoked_at IS NULL AND key_id = ?`, user, v.key.id[:])
	if err != nil {
		return id.ID{}, 0, fmt.Errorf("read the member's app passwords: %w", err)
	}
	defer func() { _ = rows.Close() }()
	want := []byte(strings.ToLower(token))
	var match id.ID
	var matchCreated int64
	found := false
	for rows.Next() {
		var cred id.ID
		var secret []byte
		var createdAt int64
		if err := rows.Scan(&cred, &secret, &createdAt); err != nil {
			return id.ID{}, 0, fmt.Errorf("read the member's app passwords: %w", err)
		}
		password, err := v.key.open(cred, user, secret)
		if err != nil {
			v.logger.Warn("an app password does not open under the key", "app_password", cred.String())
			continue
		}
		sum := md5.Sum([]byte(password + salt)) //nolint:gosec // The Subsonic token is MD5 by protocol.
		got := []byte(hex.EncodeToString(sum[:]))
		if subtle.ConstantTimeCompare(got, want) == 1 && !found {
			match, matchCreated, found = cred, createdAt, true
		}
	}
	if err := rows.Err(); err != nil {
		return id.ID{}, 0, fmt.Errorf("read the member's app passwords: %w", err)
	}
	if !found {
		return id.ID{}, 0, fmt.Errorf("%w: no app password matches the token", ErrRefused)
	}
	return match, matchCreated, nil
}

// byKey returns the live app password whose lookup is the SHA-256 of
// key, found by that hash: the key itself is never compared.
func (v *Verifier) byKey(ctx context.Context, key string) (candidate, error) {
	lookup := sha256.Sum256([]byte(key))
	var c candidate
	err := v.h.QueryRow(ctx, `SELECT p.id, u.id, u.username, u.address, u.tombstoned_at IS NOT NULL, p.key_id, p.created_at
		FROM app_passwords p JOIN users u ON u.id = p.user_id
		WHERE p.lookup = ? AND p.revoked_at IS NULL`, lookup[:]).
		Scan(&c.id, &c.user, &c.username, &c.address, &c.removed, &c.keyID, &c.createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return candidate{}, ErrUnknownKey
	}
	if err != nil {
		return candidate{}, fmt.Errorf("find the app password by its key: %w", err)
	}
	return c, nil
}

// recordUse sets cred's last_used_at and records today's use of it from
// address, writing only when either is out of date. The use row holds
// the address as the limits key it, an IPv6 address as its /64, so one
// host that rotates its addresses adds one row a day. A failed write is
// logged and the sign-in stands: the record serves the admin's view,
// not the check.
func (v *Verifier) recordUse(ctx context.Context, cred id.ID, client string, now time.Time) {
	day := now.UTC().Format(time.DateOnly)
	address := addressKey(client)
	withUse := address != unparsedAddress
	var used sql.NullInt64
	var recorded bool
	err := v.h.QueryRow(ctx, `SELECT last_used_at,
			EXISTS (SELECT 1 FROM app_password_uses WHERE credential_id = ? AND address = ? AND day = ?)
		FROM app_passwords WHERE id = ?`, cred, address, day, cred).Scan(&used, &recorded)
	if err != nil {
		v.logger.Warn("read an app password's last use", "app_password", cred.String(), "error", err)
		return
	}
	stale := !used.Valid || now.Sub(time.UnixMicro(used.Int64)) >= useInterval
	if !stale && (recorded || !withUse) {
		return
	}
	wctx, cancel := context.WithTimeout(ctx, useWait)
	defer cancel()
	err = v.h.Update(wctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE app_passwords SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL`,
			now.UnixMicro(), cred); err != nil {
			return err
		}
		if !withUse {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO app_password_uses (id, credential_id, address, day) VALUES (?, ?, ?, ?)
			ON CONFLICT (credential_id, address, day) DO NOTHING`, id.New(), cred, address, day)
		return err
	})
	if err != nil {
		v.logger.Warn("record an app password's use", "app_password", cred.String(), "error", err)
	}
}

// open returns the password sealed, the secret of the row cred of the
// member user, or an error when it does not open under k.
func (k *Key) open(cred id.ID, user identity.UserID, sealed []byte) (string, error) {
	if len(sealed) < nonceSize {
		return "", errors.New("the sealed secret is shorter than its nonce")
	}
	plain, err := k.aead.Open(nil, sealed[:nonceSize], sealed[nonceSize:], additional(cred, user))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
