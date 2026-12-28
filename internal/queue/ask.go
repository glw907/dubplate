package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// MaxNote is the most characters an item's note or answer holds, the
// bound of each column's CHECK.
const MaxNote = 1000

// ErrNoteTooLong refuses a note past [MaxNote].
var ErrNoteTooLong = errors.New("the note is too long")

// An AskOutcome is how an ask closed.
type AskOutcome string

// The outcomes that no admin decides.
const (
	// AskCancelled closes the ask of an upload its uploader cancelled.
	AskCancelled AskOutcome = "cancelled"
	// AskGone closes the ask of an upload whose staged files are lost.
	AskGone AskOutcome = "gone"
)

// CleanNote is a note or an answer as an item keeps it: valid UTF-8,
// trimmed, its line breaks kept and its tabs made spaces, with no other
// control character and no bidirectional formatting character, which
// could make a page show one text and mean another. A result past
// [MaxNote] is [ErrNoteTooLong].
func CleanNote(text string) (string, error) {
	note := strings.TrimSpace(strings.Map(func(r rune) rune {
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
	if utf8.RuneCountInString(note) > MaxNote {
		return "", ErrNoteTooLong
	}
	return note, nil
}

// OpenAsk records that user asks an admin for help with submission, at
// at in Unix microseconds, with a note [CleanNote] returned. The caller
// has checked that user may act on submission and that it has no open
// ask; the schema refuses a second.
func OpenAsk(ctx context.Context, tx *store.Tx, user identity.UserID, submission id.ID, note string, at int64) error {
	if _, err := tx.Exec(ctx, `INSERT INTO queue_items (id, kind, user_id, submission_id, note, opened_at)
		VALUES (?, 'ask', ?, ?, nullif(?, ''), ?)`, id.New(), user, submission, note, at); err != nil {
		return fmt.Errorf("open the ask: %w", err)
	}
	return nil
}

// CloseAsk closes submission's open ask, if it has one, with an outcome
// no admin decided.
func CloseAsk(ctx context.Context, tx *store.Tx, submission id.ID, outcome AskOutcome, at int64) error {
	if _, err := tx.Exec(ctx, `UPDATE queue_items SET closed_at = ?, outcome = ?
		WHERE submission_id = ? AND kind = 'ask' AND closed_at IS NULL`, at, outcome, submission); err != nil {
		return fmt.Errorf("close the ask: %w", err)
	}
	return nil
}
