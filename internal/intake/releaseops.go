package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// NameRelease implements [ops.Submissions]. The caller's album must wait
// on them, before the release is checked and again in the write that
// takes it, since MusicBrainz may answer long after the first read.
func (s *Service) NameRelease(ctx context.Context, actor identity.Actor, req ops.NameReleaseRequest) (ops.NameReleaseResponse, error) {
	uploader, sub := actor.UserID(), req.SubmissionID
	if err := namesSubmission(sub); err != nil {
		return ops.NameReleaseResponse{}, err
	}
	named, err := releaseFromPaste(req.Release)
	if err != nil {
		return ops.NameReleaseResponse{}, err
	}
	checking, done, err := s.in.beginCheck(ctx, uploader, named)
	if err != nil {
		return ops.NameReleaseResponse{}, err
	}
	defer done()
	// The reads run under ctx, so the check's limit passing meets
	// checkRelease's refusal rather than a failed read.
	check, err := s.uploaderCheck(ctx, uploader, sub)
	if err != nil {
		return ops.NameReleaseResponse{}, nameError(err)
	}
	check.release = named
	release, err := s.in.checkRelease(checking, check)
	if err != nil {
		return ops.NameReleaseResponse{}, err
	}
	if err := s.subs.nameRelease(ctx, uploader, sub, release); err != nil {
		return ops.NameReleaseResponse{}, nameError(err)
	}
	return ops.NameReleaseResponse{}, nil
}

// uploaderCheck is the check a release the uploader names for their
// pushed-back submission sub runs under, its release left to fill.
func (s *Service) uploaderCheck(ctx context.Context, uploader identity.UserID, sub id.ID) (releaseCheck, error) {
	var current state
	var collection id.ID
	err := s.subs.store.QueryRow(ctx, `SELECT state, collection_id FROM submissions
		WHERE id = ? AND user_id = ? AND job_id IS NULL`, sub, uploader).Scan(&current, &collection)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return releaseCheck{}, errNotFound
	case err != nil:
		return releaseCheck{}, fmt.Errorf("read the submission to name a release for: %w", err)
	case current != statePushedBack:
		return releaseCheck{}, fmt.Errorf("%w: name_release from %s", errWrongState, current)
	}
	lim, err := s.limits(ctx)
	if err != nil {
		return releaseCheck{}, fmt.Errorf("read intake limits: %w", err)
	}
	items, err := s.in.probeItems(ctx, sub, statePushedBack, lim)
	if err != nil {
		return releaseCheck{}, err
	}
	return releaseCheck{collection: collection, items: items, uploader: true}, nil
}

// nameError is [actionError] with the detail this operation gives an
// album that does not wait on the member.
func nameError(err error) error {
	if errors.Is(err, errWrongState) {
		return ops.NewError(ops.CodeConflict, "the submission is not waiting on you").WithDetail(ops.DetailNotWaiting)
	}
	return actionError(err)
}
