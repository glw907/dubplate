// Package share keeps the members' shared links: one song or one album
// each, under record 0030's bounds, enforced here for every caller
// (record 0088). The owner is always the member the caller signed in;
// no request names it.
package share

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// The bounds on a share's life, measured from its creation: an expiry
// a member leaves out, or sets in the past, becomes defaultLife, and a
// later one than maxLife becomes maxLife.
const (
	defaultLife = 7 * 24 * time.Hour
	maxLife     = 30 * 24 * time.Hour
)

// maxLive is the most live shares a member keeps. A live share is one
// whose link still serves: not deleted, and not yet expired.
const maxLive = 20

// firstPause is the listener count that first pauses a share. The one
// resume doubles it.
const firstPause = 50

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// maxDescription bounds a share's description, in runes: a longer one
// is cut, never refused.
const maxDescription = 200

var (
	// ErrNotShareable reports an item list that is not one song or one
	// album: more than one id, an artist, or a music folder.
	ErrNotShareable = errors.New("a share holds one song or one album")
	// ErrNotFound reports an id that names nothing the member can see,
	// or a share that is not theirs or is deleted. Each is one error, so
	// no answer tells a hidden row from a missing one.
	ErrNotFound = errors.New("nothing the member can see has that id")
	// ErrCapped reports a write that would leave the member more live
	// shares than they may keep.
	ErrCapped = errors.New("the member has every live share they may keep")
)

// A Share is one of a member's shared links. Exactly one of Track and
// Album is set.
type Share struct {
	ID id.ID
	// Token is the link's secret, as the link carries it.
	Token       string
	Owner       string
	Description string
	Track       id.ID
	Album       id.ID
	Created     time.Time
	Expires     time.Time
	// Listeners counts the distinct listeners the link has drawn, and
	// LastListener is the latest one's first audio byte, zero with none.
	Listeners    int
	LastListener time.Time
}

// Config is what [New] builds a [Service] from. Store and Now must be
// set.
type Config struct {
	Store *store.Handle
	Now   func() time.Time
	// Token derives a share's token from its id under the server's key
	// (record 0093). With none, Create refuses and List answers no share.
	Token func(id.ID) [16]byte
}

// errNoKey is a Create with no key to derive the share's token under.
var errNoKey = errors.New("no key derives a share's token")

// A Service keeps the shares in its store. It is safe for concurrent
// use.
type Service struct {
	cfg Config
}

// New returns the service over cfg's store.
func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

// Create makes owner's share of the one item items names, a song or an
// album owner can see, and returns it. A raw id is a catalog id or a
// music folder's wire id. expires is the expiry asked for, zero for
// none, and is clamped from the share's creation. It returns
// [ErrNotShareable] or [ErrNotFound] for an item it refuses, and an
// error wrapping [ErrCapped] when owner has 20 live shares.
func (s *Service) Create(ctx context.Context, owner string, items []string, description string, expires time.Time) (Share, error) {
	if len(items) != 1 {
		return Share{}, ErrNotShareable
	}
	if s.cfg.Token == nil {
		return Share{}, errNoKey
	}
	track, album, err := s.item(ctx, catalog.Viewer(owner), items[0])
	if err != nil {
		return Share{}, err
	}
	shareID := id.New()
	token := s.cfg.Token(shareID)
	lookup := sha256.Sum256(token[:])
	now := s.cfg.Now()
	sh := Share{
		ID:          shareID,
		Token:       base64.RawURLEncoding.EncodeToString(token[:]),
		Owner:       owner,
		Description: clean(description),
		Track:       track,
		Album:       album,
		Created:     now,
		Expires:     clamp(now, now, expires),
	}
	err = s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		var user id.ID
		err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = ? AND tombstoned_at IS NULL`, owner).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("no live member is named %q", owner)
		}
		if err != nil {
			return err
		}
		if err := checkCap(ctx, tx, user, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO shares (id, user_id, lookup, track_id, album_id, description,
			created_at, expires_at, pause_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sh.ID, user, lookup[:], nullable(track), nullable(album), sh.Description,
			now.UnixMicro(), sh.Expires.UnixMicro(), firstPause)
		return err
	})
	if err != nil {
		return Share{}, fmt.Errorf("write a share: %w", err)
	}
	return sh, nil
}

// checkCap returns [ErrCapped] when user can have no further live share
// at now. It counts in the transaction that adds the share, so two
// writes cannot both take the last place.
func checkCap(ctx context.Context, tx *store.Tx, user id.ID, now time.Time) error {
	var live int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM shares WHERE user_id = ? AND deleted_at IS NULL AND expires_at > ?`,
		user, now.UnixMicro()).Scan(&live); err != nil {
		return err
	}
	if live >= maxLive {
		return ErrCapped
	}
	return nil
}

// write runs fn in one write transaction, bounded by writeWait.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.cfg.Store.Update(ctx, fn)
}

// item resolves raw to the song or the album v can see.
func (s *Service) item(ctx context.Context, v catalog.Viewer, raw string) (track, album id.ID, err error) {
	h := s.cfg.Store
	if wire, err := strconv.ParseInt(raw, 10, 64); err == nil {
		folders, err := catalog.MusicFolders(ctx, h, v)
		if err != nil {
			return id.ID{}, id.ID{}, err
		}
		for _, f := range folders {
			if f.WireID == wire {
				return id.ID{}, id.ID{}, ErrNotShareable
			}
		}
		return id.ID{}, id.ID{}, ErrNotFound
	}
	item, err := id.Parse(raw)
	if err != nil {
		return id.ID{}, id.ID{}, ErrNotFound
	}
	if _, err := catalog.ReadSong(ctx, h, v, item); !errors.Is(err, catalog.ErrNotFound) {
		return item, id.ID{}, err
	}
	if _, _, err := catalog.AlbumSongs(ctx, h, v, item); !errors.Is(err, catalog.ErrNotFound) {
		return id.ID{}, item, err
	}
	switch _, _, err := catalog.ArtistAlbums(ctx, h, v, item); {
	case err == nil:
		return id.ID{}, id.ID{}, ErrNotShareable
	case errors.Is(err, catalog.ErrNotFound):
		return id.ID{}, id.ID{}, ErrNotFound
	default:
		return id.ID{}, id.ID{}, err
	}
}

// An Edit is what an update changes. A nil field is left as it is.
type Edit struct {
	Description *string
	// Expires is the expiry asked for, zero for none, clamped from the
	// share's creation.
	Expires *time.Time
}

// Update applies e to owner's share named raw. A paused share that has
// not been resumed resumes, with its pause line doubled; one paused a
// second time stays paused. It returns [ErrNotFound] for a share that is
// not owner's, is deleted, or does not exist, and an error wrapping
// [ErrCapped] when e would revive an expired share past owner's 20 live
// ones.
func (s *Service) Update(ctx context.Context, owner, raw string, e Edit) error {
	shareID, err := id.Parse(raw)
	if err != nil {
		return ErrNotFound
	}
	err = s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		// Read here, after the wait for the writer: a share that expired
		// during the wait is revived, not extended, and meets the cap.
		now := s.cfg.Now()
		var user id.ID
		var created, expires, pauseAt int64
		var description string
		var pausedAt, resumedAt sql.NullInt64
		err := tx.QueryRow(ctx, `SELECT s.user_id, s.created_at, s.expires_at, s.description, s.pause_at, s.paused_at, s.resumed_at
			FROM shares s JOIN users u ON u.id = s.user_id
			WHERE s.id = ? AND s.deleted_at IS NULL AND u.username = ?`, shareID, owner).
			Scan(&user, &created, &expires, &description, &pauseAt, &pausedAt, &resumedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if e.Description != nil {
			description = clean(*e.Description)
		}
		if e.Expires != nil {
			was := expires
			expires = clamp(store.TimeFromMicros(created), now, *e.Expires).UnixMicro()
			if was <= now.UnixMicro() && expires > now.UnixMicro() {
				if err := checkCap(ctx, tx, user, now); err != nil {
					return err
				}
			}
		}
		// The first pause resumes on any update; a second one is final.
		if pausedAt.Valid && !resumedAt.Valid {
			pauseAt *= 2
			pausedAt = sql.NullInt64{}
			resumedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
		}
		_, err = tx.Exec(ctx, `UPDATE shares SET description = ?, expires_at = ?, pause_at = ?, paused_at = ?, resumed_at = ?
			WHERE id = ?`, description, expires, pauseAt, pausedAt, resumedAt, shareID)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("update share %s: %w", shareID, err)
	}
	return nil
}

// Delete ends owner's share named raw. Its row stays, marked deleted, so
// the served volume can still name it. It returns [ErrNotFound] as
// [Service.Update] does.
func (s *Service) Delete(ctx context.Context, owner, raw string) error {
	shareID, err := id.Parse(raw)
	if err != nil {
		return ErrNotFound
	}
	var n int64
	err = s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.Exec(ctx, `UPDATE shares SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL
			AND user_id IN (SELECT id FROM users WHERE username = ?)`, s.cfg.Now().UnixMicro(), shareID, owner)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("delete share %s: %w", shareID, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// List returns owner's shares that are not deleted, oldest first, each
// with its token derived again. A share whose derived token no longer
// matches its lookup, one made under a replaced key, is left out: its
// link still serves until it expires, but no link to it can be listed.
// With no key, List answers no share.
func (s *Service) List(ctx context.Context, owner string) ([]Share, error) {
	if s.cfg.Token == nil {
		return nil, nil
	}
	list, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (Share, error) {
		var sh Share
		var lookup []byte
		var track, album sql.Null[id.ID]
		var created, expires int64
		var last sql.NullInt64
		err := rows.Scan(&sh.ID, &lookup, &track, &album, &sh.Description, &created, &expires, &sh.Listeners, &last)
		// A token that does not match is left empty, and the share dropped.
		token := s.cfg.Token(sh.ID)
		if sum := sha256.Sum256(token[:]); bytes.Equal(sum[:], lookup) {
			sh.Token = base64.RawURLEncoding.EncodeToString(token[:])
		}
		sh.Owner = owner
		sh.Track, sh.Album = track.V, album.V
		sh.Created, sh.Expires = store.TimeFromMicros(created), store.TimeFromMicros(expires)
		if last.Valid {
			sh.LastListener = store.TimeFromMicros(last.Int64)
		}
		return sh, err
	}, `SELECT s.id, s.lookup, s.track_id, s.album_id, s.description, s.created_at, s.expires_at,
		(SELECT count(*) FROM share_listeners l WHERE l.share_id = s.id),
		(SELECT max(first_at) FROM share_listeners l WHERE l.share_id = s.id)
		FROM shares s JOIN users u ON u.id = s.user_id
		WHERE u.username = ? AND s.deleted_at IS NULL ORDER BY s.created_at, s.id`, owner)
	if err != nil {
		return nil, fmt.Errorf("list shares: %w", err)
	}
	return slices.DeleteFunc(list, func(sh Share) bool { return sh.Token == "" }), nil
}

// clamp is the expiry asked for a share created at created, at now: no
// expiry, or one not after now, is the default life, and none reaches
// past the longest.
func clamp(created, now, asked time.Time) time.Time {
	if asked.IsZero() || !asked.After(now) {
		return created.Add(defaultLife)
	}
	if latest := created.Add(maxLife); asked.After(latest) {
		return latest
	}
	return asked
}

// clean is a description as a share keeps it: valid UTF-8, with no
// control or bidirectional formatting character, which could make the
// share page show one text and mean another, cut to maxDescription
// runes.
func clean(s string) string {
	kept := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if len(kept) > maxDescription {
		kept = kept[:maxDescription]
	}
	return string(kept)
}

// nullable is v for a column that holds NULL for the zero id.
func nullable(v id.ID) any {
	if v.IsZero() {
		return nil
	}
	return v
}
