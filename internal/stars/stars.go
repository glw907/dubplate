package stars

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ErrRating reports a rating outside 0 to 5.
var ErrRating = errors.New("a rating is 0 to clear, or 1 to 5")

// A Kind is what an [Item] names: a song, an album, or an artist.
type Kind int

const (
	Song Kind = iota
	Album
	Artist
)

// column is the stars and ratings column that holds a Kind's id. Each
// statement builds its SQL from this table alone, never from a request.
var column = map[Kind]string{Song: "track_id", Album: "album_id", Artist: "artist_id"}

// An Item is one song, album, or artist a member stars or rates.
type Item struct {
	Kind Kind
	ID   id.ID
}

// A Mark is a member's own star and rating on one item. Starred is zero
// when the item is not starred, and Rating 0 when it is not rated.
type Mark struct {
	Starred time.Time
	Rating  int
}

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// idsPerQuery bounds the ids one statement binds, well under SQLite's
// limit on bound parameters.
const idsPerQuery = 500

// Config is what [New] builds a [Service] from. Both fields must be set.
type Config struct {
	Store *store.Handle
	Now   func() time.Time
}

// A Service keeps each member's stars and ratings. Every method reads
// and writes the rows of the member it is given and no other's. The
// caller checks the member can see each item before a write, and
// filters every item a read returns through the catalog's reads. It is
// safe for concurrent use.
type Service struct {
	cfg Config
}

// New returns the service over cfg's store.
func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

// Star stars each of items for member, in one transaction. An item
// already starred keeps the time it was first starred.
func (s *Service) Star(ctx context.Context, member identity.UserID, items []Item) error {
	now := s.cfg.Now().UnixMicro()
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, it := range items {
			// Only a second star of one item is ignored, by the item's
			// unique index; any other refusal fails the batch.
			col := column[it.Kind]
			if _, err := tx.Exec(ctx, `INSERT INTO stars (id, user_id, `+col+`, starred_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (`+col+`, user_id) WHERE `+col+` IS NOT NULL DO NOTHING`,
				id.New(), member, it.ID, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("star %d items: %w", len(items), err)
	}
	return nil
}

// Unstar removes member's star from each of items, in one transaction.
// An item not starred is left as it is.
func (s *Service) Unstar(ctx context.Context, member identity.UserID, items []Item) error {
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, it := range items {
			if _, err := tx.Exec(ctx, `DELETE FROM stars WHERE user_id = ? AND `+column[it.Kind]+` = ?`,
				member, it.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("unstar %d items: %w", len(items), err)
	}
	return nil
}

// Rate sets member's rating of item to rating, 1 to 5, or clears it for
// 0. It returns [ErrRating] for any other rating and changes nothing.
func (s *Service) Rate(ctx context.Context, member identity.UserID, item Item, rating int) error {
	if rating < 0 || rating > 5 {
		return ErrRating
	}
	col := column[item.Kind]
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM ratings WHERE user_id = ? AND `+col+` = ?`, member, item.ID); err != nil {
			return err
		}
		if rating == 0 {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO ratings (id, user_id, `+col+`, rating) VALUES (?, ?, ?, ?)`,
			id.New(), member, item.ID, rating)
		return err
	})
	if err != nil {
		return fmt.Errorf("rate %s: %w", item.ID, err)
	}
	return nil
}

// Marks returns member's own mark on each of items that member starred
// or rated. An item with neither has no entry.
func (s *Service) Marks(ctx context.Context, member identity.UserID, items []Item) (map[Item]Mark, error) {
	out := map[Item]Mark{}
	byKind := map[Kind][]id.ID{}
	for _, it := range items {
		byKind[it.Kind] = append(byKind[it.Kind], it.ID)
	}
	for kind, ids := range byKind {
		col := column[kind]
		for chunk := range slices.Chunk(ids, idsPerQuery) {
			in := `(?` + strings.Repeat(", ?", len(chunk)-1) + `)`
			args := make([]any, 0, 2*len(chunk)+2)
			for range 2 {
				args = append(args, member)
				for _, v := range chunk {
					args = append(args, v)
				}
			}
			// A star row carries its time and a rating row its rating;
			// the other column is NULL.
			type row struct {
				item           id.ID
				starred, rated sql.NullInt64
			}
			rows, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (row, error) {
				var r row
				return r, rows.Scan(&r.item, &r.starred, &r.rated)
			}, `SELECT `+col+`, starred_at, NULL FROM stars WHERE user_id = ? AND `+col+` IN `+in+`
				UNION ALL
				SELECT `+col+`, NULL, rating FROM ratings WHERE user_id = ? AND `+col+` IN `+in, args...)
			if err != nil {
				return nil, fmt.Errorf("read stars and ratings: %w", err)
			}
			for _, r := range rows {
				k := Item{Kind: kind, ID: r.item}
				m := out[k]
				if r.starred.Valid {
					m.Starred = store.TimeFromMicros(r.starred.Int64)
				}
				if r.rated.Valid {
					m.Rating = int(r.rated.Int64)
				}
				out[k] = m
			}
		}
	}
	return out, nil
}

// Starred returns the items of kind member starred, newest first.
func (s *Service) Starred(ctx context.Context, member identity.UserID, kind Kind) ([]id.ID, error) {
	col := column[kind]
	ids, err := s.ids(ctx, `SELECT `+col+` FROM stars WHERE user_id = ? AND `+col+` IS NOT NULL
		ORDER BY starred_at DESC, `+col, member)
	if err != nil {
		return nil, fmt.Errorf("list stars: %w", err)
	}
	return ids, nil
}

// Rated returns the items of kind member rated, highest first.
func (s *Service) Rated(ctx context.Context, member identity.UserID, kind Kind) ([]id.ID, error) {
	col := column[kind]
	ids, err := s.ids(ctx, `SELECT `+col+` FROM ratings WHERE user_id = ? AND `+col+` IS NOT NULL
		ORDER BY rating DESC, `+col, member)
	if err != nil {
		return nil, fmt.Errorf("list ratings: %w", err)
	}
	return ids, nil
}

func (s *Service) ids(ctx context.Context, query string, args ...any) ([]id.ID, error) {
	return store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (id.ID, error) {
		var v id.ID
		return v, rows.Scan(&v)
	}, query, args...)
}

// write runs fn in one write transaction, bounded by writeWait.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.cfg.Store.Update(ctx, fn)
}
