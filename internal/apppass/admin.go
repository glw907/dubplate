package apppass

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// The refusals of an admin's call.
var (
	// ErrCapRange is a member's cap outside 0 to 100.
	ErrCapRange = errors.New("a member's app password cap must be from 0 to 100")

	// ErrNoSuchMember is a cap for a user who is not a live member.
	ErrNoSuchMember = errors.New("no live member has that id")
)

// maxOwnCap is the most a member's own cap may be: the ceiling of
// [CapSetting], so no member's cap passes the most the library's could
// be. A cap of 0 is allowed, for a member who may hold none.
const maxOwnCap = 100

// addressWindow is how many UTC days, today included, a
// [MemberCredential]'s Addresses counts.
const addressWindow = 7

// A MemberCredential is one live app password as the admin's list
// shows it: the credential, the member who holds it, and how many
// distinct client addresses it signed in from on the last 7 UTC days,
// today included.
type MemberCredential struct {
	Credential
	UserID      identity.UserID
	Username    string
	DisplayName string
	Addresses   int
}

// ListAll returns the live app passwords of every live member, ordered
// by username, then oldest first. A removed member's app passwords sign
// nothing in, so none is listed.
func (s *Store) ListAll(ctx context.Context) ([]MemberCredential, error) {
	since := s.now().UTC().AddDate(0, 0, 1-addressWindow).Format(time.DateOnly)
	rows, err := s.h.Query(ctx, `SELECT p.id, p.name, p.created_at, p.last_used_at, p.key_id,
			u.id, u.username, u.display_name,
			(SELECT count(DISTINCT address) FROM app_password_uses WHERE credential_id = p.id AND day >= ?)
		FROM app_passwords p JOIN users u ON u.id = p.user_id
		WHERE p.revoked_at IS NULL AND u.tombstoned_at IS NULL ORDER BY u.username, p.created_at, p.id`, since)
	if err != nil {
		return nil, fmt.Errorf("list every member's app passwords: %w", err)
	}
	defer func() { _ = rows.Close() }()
	creds := []MemberCredential{}
	for rows.Next() {
		var c MemberCredential
		var created int64
		var used sql.NullInt64
		var keyID []byte
		if err := rows.Scan(&c.ID, &c.Name, &created, &used, &keyID, &c.UserID, &c.Username, &c.DisplayName, &c.Addresses); err != nil {
			return nil, fmt.Errorf("read an app password row: %w", err)
		}
		c.CreatedAt = time.UnixMicro(created).UTC()
		if used.Valid {
			c.LastUsedAt = time.UnixMicro(used.Int64).UTC()
		}
		c.Readable = string(keyID) == string(s.key.id[:])
		creds = append(creds, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list every member's app passwords: %w", err)
	}
	return creds, nil
}

// RemoveAny removes the live app password cred, whichever member holds
// it, as [Store.Remove] removes one of the actor's own. An id that names
// no live app password answers [ErrNotFound].
func (s *Store) RemoveAny(ctx context.Context, actor identity.Actor, cred id.ID) error {
	wctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	var holder identity.UserID
	err := s.h.Update(wctx, func(ctx context.Context, tx *store.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE app_passwords SET revoked_at = ?, secret = NULL, lookup = NULL
			WHERE id = ? AND revoked_at IS NULL RETURNING user_id`, s.now().UnixMicro(), cred).Scan(&holder)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("remove a member's app password: %w", err)
	}
	s.logger.Info("app password removed by an admin", "actor", actor.String(), "app_password", cred.String(), "member", holder.String())
	return nil
}

// SetCap sets how many live app passwords the member user may hold, or
// with a nil limit clears the member's own cap, so the cap in force
// applies. A member already holding more keeps every one and makes no
// other until they hold fewer than the cap. It refuses with
// [ErrCapRange] and with [ErrNoSuchMember] for a user who is not a live
// member.
func (s *Store) SetCap(ctx context.Context, actor identity.Actor, user identity.UserID, limit *int) error {
	if limit != nil && (*limit < 0 || *limit > maxOwnCap) {
		return ErrCapRange
	}
	wctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	err := s.h.Update(wctx, func(ctx context.Context, tx *store.Tx) error {
		var live int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = ? AND tombstoned_at IS NULL`, user).Scan(&live); err != nil {
			return err
		}
		if live != 1 {
			return ErrNoSuchMember
		}
		if limit == nil {
			_, err := tx.Exec(ctx, `DELETE FROM app_password_caps WHERE user_id = ?`, user)
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO app_password_caps (user_id, cap) VALUES (?, ?)
			ON CONFLICT (user_id) DO UPDATE SET cap = excluded.cap`, user, *limit)
		return err
	})
	if err != nil {
		return fmt.Errorf("set a member's app password cap: %w", err)
	}
	set := slog.String("cap", "cleared")
	if limit != nil {
		set = slog.Int("cap", *limit)
	}
	s.logger.Info("app password cap set", "actor", actor.String(), "member", user.String(), set)
	return nil
}
