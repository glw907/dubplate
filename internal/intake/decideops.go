package intake

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
)

// DecideAsk implements [ops.Submissions]. The ask must wait, before the
// move is checked and again in the write that takes it, since another
// admin or the uploader may settle it between the two.
func (s *Service) DecideAsk(ctx context.Context, actor identity.Actor, req ops.DecideAskRequest) (ops.DecideAskResponse, error) {
	if err := namesSubmission(req.SubmissionID); err != nil {
		return ops.DecideAskResponse{}, err
	}
	if err := askWaits(ctx, s.subs.store, req.SubmissionID); err != nil {
		return ops.DecideAskResponse{}, actionError(err)
	}
	move, err := s.askMove(ctx, actor, req)
	if err != nil {
		return ops.DecideAskResponse{}, err
	}
	err = s.subs.decideAsk(ctx, req.SubmissionID, actor.UserID(), move)
	if errors.Is(err, roster.ErrActorNotAdmin) {
		return ops.DecideAskResponse{}, ops.NewError(ops.CodeForbidden, "only an admin can decide an ask")
	}
	if err != nil {
		return ops.DecideAskResponse{}, actionError(err)
	}
	if req.Move == string(queue.AskBack) {
		s.in.mailHandBack(ctx, req.SubmissionID)
	}
	return ops.DecideAskResponse{}, nil
}

// askWaits refuses a submission whose ask no admin can decide now,
// saying how the ask settled when it did.
func askWaits[R interface{ Scan(...any) error }](ctx context.Context, q queue.Querier[R], sub id.ID) error {
	var current state
	err := q.QueryRow(ctx, `SELECT state FROM submissions WHERE id = ?`, sub).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return fmt.Errorf("read the asked submission: %w", err)
	}
	how, settled, err := queue.ReadSettled(ctx, q, sub)
	if err != nil {
		return err
	}
	switch {
	case settled && (how.Outcome == queue.AskCancelled || how.Outcome == queue.AskGone):
		refusal := ops.NewError(ops.CodeConflict, "the ask is closed").WithDetail(ops.DetailNotWaiting)
		refusal.Closed = &ops.Closed{Outcome: string(how.Outcome), Who: how.Who}
		return refusal
	case settled:
		refusal := ops.NewError(ops.CodeConflict, "an admin already decided this ask")
		refusal.Decided = &ops.Decided{By: how.By, Outcome: string(how.Outcome)}
		return refusal
	case current != stateAsked:
		return ops.NewError(ops.CodeConflict, "the submission is not waiting on an admin").WithDetail(ops.DetailNotWaiting)
	}
	return nil
}

// askMove checks what req's move needs and returns the write that makes
// it, to run where [askWaits] holds.
func (s *Service) askMove(ctx context.Context, actor identity.Actor, req ops.DecideAskRequest) (askMove, error) {
	admin, sub := actor.UserID(), req.SubmissionID
	switch req.Move {
	case string(queue.AskRelease):
		release, err := s.adminRelease(ctx, admin, sub, req.Release)
		if err != nil {
			return nil, err
		}
		return releaseAsk(sub, admin, release), nil
	case string(queue.AskUnlisted):
		form, err := checkEntered(req.Artist, req.Album, req.Year, req.EnteredKind, true)
		if err != nil {
			return nil, err
		}
		return s.subs.unlistAsk(sub, admin, form), nil
	case string(queue.AskBack):
		answer, err := checkAnswer(req.Note)
		if err != nil {
			return nil, err
		}
		return endAsk(sub, admin, statePushedBack, queue.AskBack, answer), nil
	case string(queue.AskReject):
		if err := s.in.cfg.RequireFresh(ctx, actor); err != nil {
			return nil, err
		}
		answer, err := checkAnswer(req.Note)
		if err != nil {
			return nil, err
		}
		return endAsk(sub, admin, stateRejected, queue.AskReject, answer), nil
	}
	return nil, ops.NewError(ops.CodeInvalidRequest, "move must be release, unlisted, back, or reject")
}

// checkAnswer is the note an admin sends the uploader with a move that
// needs one, as the ask keeps it. A note with nothing to see is blank.
func checkAnswer(note string) (string, error) {
	answer, err := queue.CleanNote(note)
	if errors.Is(err, queue.ErrNoteTooLong) {
		return "", ops.NewError(ops.CodeInvalidRequest, fmt.Sprintf("note must be at most %d characters", queue.MaxNote))
	}
	if err != nil {
		return "", err
	}
	if !strings.ContainsFunc(answer, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }) {
		return "", ops.NewError(ops.CodeInvalidRequest, "note must say something to the uploader")
	}
	return answer, nil
}

// adminRelease checks the release an admin pasted for asked submission
// sub. An ask settled while the check reads it is refused as [askWaits]
// refuses it.
func (s *Service) adminRelease(ctx context.Context, admin identity.UserID, sub id.ID, paste string) (ops.Release, error) {
	named, err := releaseFromPaste(paste)
	if err != nil {
		return ops.Release{}, err
	}
	checking, done, err := s.in.beginCheck(ctx, admin, named)
	if err != nil {
		return ops.Release{}, err
	}
	defer done()
	// The reads run under ctx, so the check's limit passing meets
	// checkRelease's refusal rather than a failed read.
	check, err := s.adminCheck(ctx, sub)
	if err != nil {
		// Settling an ask can take the files out from under the read.
		return ops.Release{}, actionError(cmp.Or(askWaits(ctx, s.subs.store, sub), err))
	}
	check.release = named
	return s.in.checkRelease(checking, check)
}

// adminCheck is the check a release an admin names for asked submission
// sub runs under, its release left to fill.
func (s *Service) adminCheck(ctx context.Context, sub id.ID) (releaseCheck, error) {
	var collection id.ID
	if err := s.subs.store.QueryRow(ctx, `SELECT collection_id FROM submissions WHERE id = ?`, sub).Scan(&collection); err != nil {
		return releaseCheck{}, fmt.Errorf("read the asked submission's collection: %w", err)
	}
	lim, err := s.limits(ctx)
	if err != nil {
		return releaseCheck{}, fmt.Errorf("read intake limits: %w", err)
	}
	items, err := s.in.probeItems(ctx, sub, stateAsked, lim)
	if err != nil {
		return releaseCheck{}, err
	}
	return releaseCheck{collection: collection, items: items}, nil
}
