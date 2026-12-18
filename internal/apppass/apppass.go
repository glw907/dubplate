// Package apppass keeps the app passwords a music app signs in with
// (record 0083). It owns three tables: app_passwords, which holds each
// password sealed under a [Key] serve mints into the auth leaf, beside
// the SHA-256 of its plaintext; app_password_uses; and
// app_password_caps. A plaintext leaves this package once, in the
// answer to the create that made it, and no error or log line it writes
// carries one.
package apppass

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// The refusals a caller branches on.
var (
	// ErrCap is a create by a member who already holds their cap.
	ErrCap = errors.New("the member holds the most app passwords allowed")

	// ErrName is a name blank, longer than 64 characters, or carrying
	// a control, format, line, paragraph, or private-use character,
	// which could hide or reorder what a list shows.
	ErrName = errors.New("the name is blank, too long, or carries a hidden character")

	// ErrNotFound is an app password that is not one of the caller's
	// live ones.
	ErrNotFound = errors.New("no such app password")

	// ErrNoMember is a create by an actor who is no longer a member.
	ErrNoMember = errors.New("the actor is no longer a member")
)

// hidden is the character classes a name may not hold.
var hidden = []*unicode.RangeTable{unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co}

// maxName is the most characters a name holds, as 0016's CHECK does.
const maxName = 64

const writeWait = 5 * time.Second

// passwordBytes is the randomness of one password: 120 bits, which the
// alphabet below spells in exactly 24 characters.
const passwordBytes = 15

// passwordEncoding spells a password in 32 characters a person can
// read back from a screen: digits and lowercase letters without i, l,
// o, and u, as Crockford's base 32 has them.
var passwordEncoding = base32.NewEncoding("0123456789abcdefghjkmnpqrstvwxyz").WithPadding(base32.NoPadding)

// Config is what [New] builds a [Store] from. Cap reads the cap in
// force for a member with no row of their own, at each create.
type Config struct {
	Store  *store.Handle
	Key    *Key
	Cap    func(context.Context) (int, error)
	Now    func() time.Time
	Logger *slog.Logger
}

// A Store is the app passwords of one store, sealed under one key.
type Store struct {
	h      *store.Handle
	key    *Key
	cap    func(context.Context) (int, error)
	now    func() time.Time
	logger *slog.Logger
}

// New returns the app password store cfg describes.
func New(cfg Config) *Store {
	return &Store{h: cfg.Store, key: cfg.Key, cap: cfg.Cap, now: cfg.Now, logger: cfg.Logger}
}

// A Credential is one live app password, never with its password.
// LastUsedAt is the zero time until an app first signs in with it.
// Readable is false for one sealed under another key.
type Credential struct {
	ID         id.ID
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
	Readable   bool
}

// A Made is the app password a create made: the credential, its
// password, and the username an app signs in with.
type Made struct {
	Credential
	Password string
	Username string
}

// Create makes an app password named name for the acting member and
// returns it with its password, which nothing reads back afterwards.
// It refuses with [ErrName], [ErrCap] when the member already holds as
// many live app passwords as their own cap or, with none, the cap in
// force, and [ErrNoMember] when the actor is no longer a member.
func (s *Store) Create(ctx context.Context, actor identity.Actor, name string) (Made, error) {
	name, err := checkName(name)
	if err != nil {
		return Made{}, err
	}
	limit, err := s.cap(ctx)
	if err != nil {
		return Made{}, fmt.Errorf("read the app password cap: %w", err)
	}
	raw := make([]byte, passwordBytes)
	_, _ = rand.Read(raw)
	password := passwordEncoding.EncodeToString(raw)
	lookup := sha256.Sum256([]byte(password))
	made := Made{ID: id.New(), Name: name, CreatedAt: s.now().UTC().Truncate(time.Microsecond), Readable: true, Password: password}
	sealed := s.key.seal(made.ID, actor.UserID(), password)

	wctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	err = s.h.Update(wctx, func(ctx context.Context, tx *store.Tx) error {
		var own sql.NullInt64
		var held int
		err := tx.QueryRow(ctx, `SELECT username,
				(SELECT cap FROM app_password_caps WHERE user_id = users.id),
				(SELECT count(*) FROM app_passwords WHERE user_id = users.id AND revoked_at IS NULL)
			FROM users WHERE id = ? AND tombstoned_at IS NULL`, actor.UserID()).Scan(&made.Username, &own, &held)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoMember
		}
		if err != nil {
			return err
		}
		if own.Valid {
			limit = int(own.Int64)
		}
		if held >= limit {
			return ErrCap
		}
		_, err = tx.Exec(ctx, `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, made.ID, actor.UserID(), name, sealed, lookup[:], s.key.id[:], made.CreatedAt.UnixMicro())
		return err
	})
	if err != nil {
		return Made{}, fmt.Errorf("make an app password: %w", err)
	}
	s.logger.Info("app password made", "actor", actor.String(), "app_password", made.ID.String())
	return made, nil
}

// List returns the acting member's live app passwords, oldest first.
func (s *Store) List(ctx context.Context, actor identity.Actor) ([]Credential, error) {
	rows, err := s.h.Query(ctx, `SELECT id, name, created_at, last_used_at, key_id FROM app_passwords
		WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at, id`, actor.UserID())
	if err != nil {
		return nil, fmt.Errorf("list app passwords: %w", err)
	}
	defer func() { _ = rows.Close() }()
	creds := []Credential{}
	for rows.Next() {
		var c Credential
		var created int64
		var used sql.NullInt64
		var keyID []byte
		if err := rows.Scan(&c.ID, &c.Name, &created, &used, &keyID); err != nil {
			return nil, fmt.Errorf("list app passwords: %w", err)
		}
		c.CreatedAt = time.UnixMicro(created).UTC()
		if used.Valid {
			c.LastUsedAt = time.UnixMicro(used.Int64).UTC()
		}
		c.Readable = string(keyID) == string(s.key.id[:])
		creds = append(creds, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list app passwords: %w", err)
	}
	return creds, nil
}

// Cap returns how many live app passwords the acting member may hold:
// their own cap, or the cap in force when they have none.
func (s *Store) Cap(ctx context.Context, actor identity.Actor) (int, error) {
	var own int
	err := s.h.QueryRow(ctx, `SELECT cap FROM app_password_caps WHERE user_id = ?`, actor.UserID()).Scan(&own)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return s.cap(ctx)
	case err != nil:
		return 0, fmt.Errorf("read the member's app password cap: %w", err)
	}
	return own, nil
}

// Remove removes the acting member's live app password cred: it records
// the removal and clears the sealed secret and its lookup, so no app
// signs in with it again and no column keeps it. Any other id answers
// [ErrNotFound].
func (s *Store) Remove(ctx context.Context, actor identity.Actor, cred id.ID) error {
	wctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	err := s.h.Update(wctx, func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.Exec(ctx, `UPDATE app_passwords SET revoked_at = ?, secret = NULL, lookup = NULL
			WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, s.now().UnixMicro(), cred, actor.UserID())
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove an app password: %w", err)
	}
	s.logger.Info("app password removed", "actor", actor.String(), "app_password", cred.String())
	return nil
}

// checkName returns name trimmed of surrounding space, or [ErrName].
func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxName ||
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsOneOf(hidden, r) }) {
		return "", ErrName
	}
	return name, nil
}
