package playlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

var (
	// ErrNotFound reports a playlist the caller cannot see: none has the
	// id, it is another member's and private, or its owner is removed.
	// Each is one error, so no answer tells a hidden playlist from a
	// missing one (record 0092).
	ErrNotFound = errors.New("no playlist the member can see has that id")
	// ErrNotEditor reports a change to a playlist's songs asked by a
	// member who can see it but may not change them.
	ErrNotEditor = errors.New("only the playlist's owner and the members they name may change its songs")
	// ErrNotOwner reports a change only the owner may make, such as a
	// delete, asked by a member who can see the playlist but does not
	// own it.
	ErrNotOwner = errors.New("only the playlist's owner may make that change")
	// ErrNoName reports a new playlist with no name left once the name
	// is cleaned.
	ErrNoName = errors.New("a playlist needs a name")
)

// maxName bounds a playlist's name, in runes: a longer one is cut, never
// refused.
const maxName = 200

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// A Playlist is one playlist as a member sees it. Tracks are its songs
// in stored order, each song the caller cannot see included: the caller
// filters them through the catalog's reads.
type Playlist struct {
	ID    id.ID
	Owner identity.UserID
	// OwnerName is the owner's display name. No member reads another's
	// username, so a Playlist carries none.
	OwnerName        string
	Name, Comment    string
	Public           bool
	Created, Changed time.Time
	Tracks           []id.ID
}

// Config is what [New] builds a [Service] from. Both fields must be set.
type Config struct {
	Store *store.Handle
	Now   func() time.Time
}

// A Service keeps the playlists in its store. Every method takes the
// signed-in member as caller and enforces record 0092's rule for them:
// a playlist answers its owner, the members it names, and every member
// when it is public, and a removed owner's playlist answers only them.
// It is safe for concurrent use.
type Service struct {
	cfg Config
}

// New returns the service over cfg's store.
func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

// seen is the SQL condition that the playlist p is one the caller, bound
// twice, can see.
const seen = `(p.user_id = ? OR (
	NOT EXISTS (SELECT 1 FROM users o WHERE o.id = p.user_id AND o.tombstoned_at IS NOT NULL)
	AND (p.public = 1 OR EXISTS (SELECT 1 FROM playlist_collaborators pc
		WHERE pc.playlist_id = p.id AND pc.user_id = ?))))`

// headerColumns are a Playlist's fields but its tracks, joined with its
// owner's row as u.
const headerColumns = `p.id, p.user_id, u.display_name, p.name, p.comment, p.public, p.created_at, p.changed_at`

// Create makes owner's playlist name, holding tracks in their order,
// and returns its id. The caller checks owner can see each track. It
// returns [ErrNoName] for a name that is empty once cleaned.
func (s *Service) Create(ctx context.Context, owner identity.UserID, name string, tracks []id.ID) (id.ID, error) {
	name = clean(name, maxName)
	if name == "" {
		return id.ID{}, ErrNoName
	}
	playlist, now := id.New(), s.cfg.Now().UnixMicro()
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO playlists (id, user_id, name, comment, public, created_at, changed_at)
			VALUES (?, ?, ?, '', 0, ?, ?)`, playlist, owner, name, now, now); err != nil {
			return err
		}
		return insertEntries(ctx, tx, playlist, tracks)
	})
	if err != nil {
		return id.ID{}, fmt.Errorf("write a playlist: %w", err)
	}
	return playlist, nil
}

// Replace makes tracks the whole list of the caller's playlist, and its
// name too when name is not empty once cleaned. The caller checks they
// can see each track. It returns [ErrNotFound] for a playlist the caller
// cannot see, and [ErrNotEditor] for one they can see but do not own.
func (s *Service) Replace(ctx context.Context, caller identity.UserID, playlist id.ID, name string, tracks []id.ID) error {
	name = clean(name, maxName)
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := owned(ctx, tx, caller, playlist, ErrNotEditor); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE playlists SET name = coalesce(nullif(?, ''), name), changed_at = ? WHERE id = ?`,
			name, s.cfg.Now().UnixMicro(), playlist); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM playlist_entries WHERE playlist_id = ?`, playlist); err != nil {
			return err
		}
		return insertEntries(ctx, tx, playlist, tracks)
	})
	if err != nil {
		return fmt.Errorf("replace playlist %s: %w", playlist, err)
	}
	return nil
}

// Delete removes the caller's playlist, its songs, and the members it
// names. It returns [ErrNotFound] for a playlist the caller cannot see,
// and [ErrNotOwner] for one they can see but do not own.
func (s *Service) Delete(ctx context.Context, caller identity.UserID, playlist id.ID) error {
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := owned(ctx, tx, caller, playlist, ErrNotOwner); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM playlists WHERE id = ? AND user_id = ?`, playlist, caller)
		return err
	})
	if err != nil {
		return fmt.Errorf("delete playlist %s: %w", playlist, err)
	}
	return nil
}

// owned checks, inside tx, that the caller owns playlist. It returns
// [ErrNotFound] for a playlist they cannot see, and refused for one they
// can see but do not own.
func owned(ctx context.Context, tx *store.Tx, caller identity.UserID, playlist id.ID, refused error) error {
	var owner identity.UserID
	err := tx.QueryRow(ctx, `SELECT p.user_id FROM playlists p WHERE p.id = ? AND `+seen,
		playlist, caller, caller).Scan(&owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case owner != caller:
		return refused
	}
	return nil
}

func insertEntries(ctx context.Context, tx *store.Tx, playlist id.ID, tracks []id.ID) error {
	for i, t := range tracks {
		if _, err := tx.Exec(ctx, `INSERT INTO playlist_entries (id, playlist_id, position, track_id) VALUES (?, ?, ?, ?)`,
			id.New(), playlist, i, t); err != nil {
			return err
		}
	}
	return nil
}

// Get returns the playlist the caller can see under playlist, or
// [ErrNotFound].
func (s *Service) Get(ctx context.Context, caller identity.UserID, playlist id.ID) (Playlist, error) {
	list, err := s.read(ctx, `p.id = ? AND `+seen, playlist, caller, caller)
	if err != nil {
		return Playlist{}, fmt.Errorf("read playlist %s: %w", playlist, err)
	}
	if len(list) == 0 {
		return Playlist{}, ErrNotFound
	}
	return list[0], nil
}

// List returns every playlist the caller can see, by name.
func (s *Service) List(ctx context.Context, caller identity.UserID) ([]Playlist, error) {
	list, err := s.read(ctx, seen, caller, caller)
	if err != nil {
		return nil, fmt.Errorf("list playlists: %w", err)
	}
	return list, nil
}

// read returns the playlists where holds, by name, each with its tracks.
func (s *Service) read(ctx context.Context, where string, args ...any) ([]Playlist, error) {
	h := s.cfg.Store
	list, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Playlist, error) {
		var p Playlist
		var public int
		var created, changed int64
		err := rows.Scan(&p.ID, &p.Owner, &p.OwnerName, &p.Name, &p.Comment, &public, &created, &changed)
		p.Public = public == 1
		p.Created, p.Changed = store.TimeFromMicros(created), store.TimeFromMicros(changed)
		return p, err
	}, `SELECT `+headerColumns+` FROM playlists p JOIN users u ON u.id = p.user_id
		WHERE `+where+` ORDER BY p.name, p.id`, args...)
	if err != nil {
		return nil, err
	}
	// The entries are read by the ids the first read answered, never by
	// where again: a playlist that became visible between the two reads
	// would otherwise bring songs that no header holds.
	at := make(map[id.ID]int, len(list))
	ids := make([]id.ID, len(list))
	for i, p := range list {
		at[p.ID], ids[i] = i, p.ID
	}
	type entry struct{ playlist, track id.ID }
	for chunk := range slices.Chunk(ids, idsPerQuery) {
		args := make([]any, len(chunk))
		for i, v := range chunk {
			args[i] = v
		}
		entries, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (entry, error) {
			var e entry
			return e, rows.Scan(&e.playlist, &e.track)
		}, `SELECT playlist_id, track_id FROM playlist_entries
			WHERE playlist_id IN (?`+strings.Repeat(", ?", len(chunk)-1)+`)
			ORDER BY playlist_id, position`, args...)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			p := &list[at[e.playlist]]
			p.Tracks = append(p.Tracks, e.track)
		}
	}
	return list, nil
}

// idsPerQuery bounds the playlist ids one statement binds, well under
// SQLite's limit on bound parameters.
const idsPerQuery = 500

// write runs fn in one write transaction, bounded by writeWait.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.cfg.Store.Update(ctx, fn)
}

// clean is a member's text as a playlist keeps it: valid UTF-8, trimmed,
// with no control or bidirectional formatting character, which could
// make a page show one text and mean another, cut to limit runes.
func clean(s string, limit int) string {
	kept := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))))
	if len(kept) > limit {
		kept = kept[:limit]
	}
	return string(kept)
}
