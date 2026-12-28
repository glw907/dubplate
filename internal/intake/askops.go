package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// AskAdmin implements [ops.Submissions].
func (s *Service) AskAdmin(ctx context.Context, actor identity.Actor, req ops.AskAdminRequest) (ops.AskAdminResponse, error) {
	if err := namesSubmission(req.SubmissionID); err != nil {
		return ops.AskAdminResponse{}, err
	}
	note, err := queue.CleanNote(req.Note)
	if errors.Is(err, queue.ErrNoteTooLong) {
		return ops.AskAdminResponse{}, ops.NewError(ops.CodeInvalidRequest,
			fmt.Sprintf("note must be at most %d characters", queue.MaxNote))
	}
	if err != nil {
		return ops.AskAdminResponse{}, err
	}
	if err := s.subs.askAdmin(ctx, actor.UserID(), req.SubmissionID, note); err != nil {
		return ops.AskAdminResponse{}, nameError(err)
	}
	s.in.mailAsk(ctx, req.SubmissionID, note)
	return ops.AskAdminResponse{}, nil
}

// askJoin joins the latest ask on submission s, with the admin who
// decided it, to a query over submissions s. An open ask is the latest
// whatever the clock said when it opened.
const askJoin = ` LEFT JOIN queue_items q ON q.id = (SELECT i.id FROM queue_items i
		WHERE i.submission_id = s.id AND i.kind = 'ask'
		ORDER BY i.closed_at IS NULL DESC, i.opened_at DESC, i.id LIMIT 1)
	LEFT JOIN users decider ON decider.id = q.decided_by`

// askColumns select what [askColumn] reads from a query with askJoin. An
// admin's username and address are never among them: a member reads only
// the display name.
const askColumns = `q.opened_at, coalesce(q.note, ''), coalesce(q.outcome, ''), coalesce(decider.display_name, ''),
	coalesce(q.answer, ''), q.closed_at`

// askColumn is a submission's latest ask, with no openedAt for none.
type askColumn struct {
	openedAt, closedAt        sql.NullInt64
	note, outcome, by, answer string
}

func (a askColumn) read() *ops.SubmissionAsk {
	if !a.openedAt.Valid {
		return nil
	}
	ask := &ops.SubmissionAsk{AskedAt: store.TimeFromMicros(a.openedAt.Int64),
		Note: a.note, Outcome: a.outcome, By: a.by, Answer: a.answer}
	if a.closedAt.Valid {
		at := store.TimeFromMicros(a.closedAt.Int64)
		ask.DecidedAt = &at
	}
	return ask
}

// expiresAt is when the sweep may expire a submission in st since
// updatedAt, or nil in a state no hold ends.
func expiresAt(st string, updatedAt time.Time, hold time.Duration) *time.Time {
	if !slices.Contains(heldStates, state(st)) {
		return nil
	}
	at := updatedAt.Add(hold)
	return &at
}

// askAdmin moves the uploader's pushed-back album to asked and opens its
// ask, with note as [queue.CleanNote] returned it.
func (s *submissions) askAdmin(ctx context.Context, uploader identity.UserID, sub id.ID, note string) error {
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if _, err := ownedState(ctx, tx, uploader, sub); err != nil {
			return err
		}
		if err := move(ctx, tx, sub, at, stateAsked, "", statePushedBack); err != nil {
			return err
		}
		return queue.OpenAsk(ctx, tx, uploader, sub, note, at)
	})
}
