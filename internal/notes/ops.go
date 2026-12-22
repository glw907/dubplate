package notes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// MaxLength is the longest note [Write] keeps, in characters.
const MaxLength = 500

// ErrTooLong reports a note longer than [MaxLength].
var ErrTooLong = errors.New("the note is too long")

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// ForAlbums returns the note on each of albums that caller reads, as
// [Read] does. An album with none has no key. The caller passes one
// page of albums, since the read binds a parameter for each.
func ForAlbums(ctx context.Context, h *store.Handle, caller identity.UserID, albums []id.ID) (map[id.ID]string, error) {
	notes := make(map[id.ID]string, len(albums))
	if len(albums) == 0 {
		return notes, nil
	}
	type note struct {
		album id.ID
		body  string
	}
	args := []any{caller}
	for _, a := range albums {
		args = append(args, a)
	}
	found, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (note, error) {
		var n note
		return n, rows.Scan(&n.album, &n.body)
	}, `SELECT n.album_id, n.body FROM album_notes n JOIN users u ON u.id = n.user_id
		WHERE (u.tombstoned_at IS NULL OR n.user_id = ?) AND n.album_id IN (?`+strings.Repeat(", ?", len(albums)-1)+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("read album notes: %w", err)
	}
	for _, n := range found {
		notes[n.album] = n.body
	}
	return notes, nil
}

// Write makes text, once cleaned, album's one note, written by caller,
// in place of any note it had. Text that cleans to nothing deletes the
// note, but keeps one a removed member wrote, which caller cannot read
// (record 0091). A cleaned text longer than [MaxLength] returns
// [ErrTooLong] and changes nothing. allow decides whether caller may
// write the note. It runs first inside the write's transaction, and its
// error refuses the write.
func Write(ctx context.Context, h *store.Handle, caller identity.UserID, album id.ID, text string, now time.Time,
	allow func(ctx context.Context, tx *store.Tx) error) error {
	body := clean(text)
	if utf8.RuneCountInString(body) > MaxLength {
		return ErrTooLong
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	err := h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := allow(ctx, tx); err != nil {
			return err
		}
		if body == "" {
			_, err := tx.Exec(ctx, `DELETE FROM album_notes WHERE album_id = ?
				AND (user_id = ? OR user_id IN (SELECT id FROM users WHERE tombstoned_at IS NULL))`, album, caller)
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO album_notes (album_id, user_id, body, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (album_id) DO UPDATE SET user_id = excluded.user_id, body = excluded.body, updated_at = excluded.updated_at`,
			album, caller, body, now.UnixMicro())
		return err
	})
	if err != nil {
		return fmt.Errorf("write an album's note: %w", err)
	}
	return nil
}

// clean is text as a note keeps it: valid UTF-8, trimmed, its line
// breaks kept and its tabs made spaces, with no other control character
// and no bidirectional formatting character, which could make a page
// show one text and mean another.
func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "")))
}
